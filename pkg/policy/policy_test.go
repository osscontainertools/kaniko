/*
Copyright 2026 OSS Container Tools

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package policy

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestLoadMissingPolicyReturnsNil(t *testing.T) {
	p, err := Load(filepath.Join(t.TempDir(), "missing.rego"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if p != nil {
		t.Fatalf("Load() = %#v, want nil", p)
	}
}

func TestLoadMissingConftestWarnsAndSkips(t *testing.T) {
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "Dockerfile.rego")
	if err := os.WriteFile(policyPath, []byte("package docker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := BinaryPath
	BinaryPath = func() string { return filepath.Join(dir, "nope-conftest") }
	t.Cleanup(func() { BinaryPath = old })
	var logs bytes.Buffer
	logger := logrus.StandardLogger()
	previousOutput := logger.Out
	logger.SetOutput(&logs)
	t.Cleanup(func() { logger.SetOutput(previousOutput) })

	p, err := Load(policyPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if p != nil {
		t.Fatalf("Load() = %#v, want nil when conftest unavailable", p)
	}
	if !strings.Contains(logs.String(), "skipping input policy enforcement") {
		t.Fatalf("missing warning: %s", logs.String())
	}
}

func TestEvaluateNilPolicy(t *testing.T) {
	var p *Policy
	if err := p.Evaluate(Input{Local: true}); err != nil {
		t.Fatalf("Evaluate() error = %v", err)
	}
}

func TestEvaluateDeny(t *testing.T) {
	dir := t.TempDir()
	// Fake conftest binary that returns a deny result.
	script := filepath.Join(dir, "conftest")
	content := "#!/bin/sh\ncat >/dev/null\necho '[{\"filename\":\"input.json\",\"namespace\":\"docker\",\"successes\":0,\"failures\":[{\"msg\":\"denied by test\"}]}]'\nexit 1\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	old := BinaryPath
	BinaryPath = func() string { return script }
	t.Cleanup(func() { BinaryPath = old })

	policyPath := filepath.Join(dir, "Dockerfile.rego")
	if err := os.WriteFile(policyPath, []byte("package docker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(policyPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if p == nil {
		t.Fatal("expected policy")
	}
	err = p.Evaluate(Input{Image: &ImageInput{Ref: "alpine:latest"}})
	if err == nil {
		t.Fatal("expected deny error")
	}
	if !strings.Contains(err.Error(), "denied by test") {
		t.Fatalf("error = %v", err)
	}
}

func TestEvaluatePass(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "conftest")
	content := "#!/bin/sh\ncat >/dev/null\necho '[{\"filename\":\"input.json\",\"namespace\":\"docker\",\"successes\":1}]'\nexit 0\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	old := BinaryPath
	BinaryPath = func() string { return script }
	t.Cleanup(func() { BinaryPath = old })

	policyPath := filepath.Join(dir, "Dockerfile.rego")
	if err := os.WriteFile(policyPath, []byte("package docker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(policyPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if err := p.Evaluate(Input{Local: true}); err != nil {
		t.Fatalf("Evaluate() error = %v", err)
	}
}

func TestEvaluateAfterPolicyFileRemoved(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "conftest")
	content := `#!/bin/sh
while [ "$1" != "--policy" ]; do shift; done
grep -q 'expected policy' "$2"/Dockerfile.rego || exit 1
echo '[{"filename":"input.json","namespace":"docker","successes":1}]'
`
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	old := BinaryPath
	BinaryPath = func() string { return script }
	t.Cleanup(func() { BinaryPath = old })
	policyPath := filepath.Join(dir, "Dockerfile.rego")
	if err := os.WriteFile(policyPath, []byte("package docker\n# expected policy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(policyPath)
	if err != nil || p == nil {
		t.Fatalf("Load() = %v, %v", p, err)
	}
	if err := os.Remove(policyPath); err != nil {
		t.Fatal(err)
	}
	if err := p.Evaluate(Input{Local: true}); err != nil {
		t.Fatalf("Evaluate() after policy file removal: %v", err)
	}
}

func TestEvaluateBadOutput(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "conftest")
	content := "#!/bin/sh\ncat >/dev/null\necho 'not json'\nexit 0\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	old := BinaryPath
	BinaryPath = func() string { return script }
	t.Cleanup(func() { BinaryPath = old })

	policyPath := filepath.Join(dir, "Dockerfile.rego")
	if err := os.WriteFile(policyPath, []byte("package docker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(policyPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	err = p.Evaluate(Input{Local: true})
	if err == nil {
		t.Fatal("expected parse error")
	}
	if !strings.Contains(err.Error(), "parsing conftest output") {
		t.Fatalf("error = %v", err)
	}
}

func TestEvaluateRejectsMalformedResults(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "conftest")
	old := BinaryPath
	BinaryPath = func() string { return script }
	t.Cleanup(func() { BinaryPath = old })
	policyPath := filepath.Join(dir, "Dockerfile.rego")
	if err := os.WriteFile(policyPath, []byte("package docker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{
		`{}`,
		`null`,
		`[]`,
		`[{}]`,
		`[{"filename":"input.json","namespace":"other","successes":1}]`,
		`[{"filename":"input.json","namespace":"docker","successes":0,"failures":[{}]}]`,
	} {
		t.Run(output, func(t *testing.T) {
			if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' '"+output+"'\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			p, err := Load(policyPath)
			if err != nil {
				t.Fatal(err)
			}
			if err := p.Evaluate(Input{Local: true}); err == nil || !strings.Contains(err.Error(), "parsing conftest output") {
				t.Fatalf("Evaluate() = %v, want parsing error", err)
			}
		})
	}
}

func TestEvaluateConftestFailure(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "conftest")
	old := BinaryPath
	BinaryPath = func() string { return script }
	t.Cleanup(func() { BinaryPath = old })
	policyPath := filepath.Join(dir, "Dockerfile.rego")
	if err := os.WriteFile(policyPath, []byte("invalid rego"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, script, want string
	}{
		{"invalid rego", "#!/bin/sh\necho 'rego_parse_error' >&2\nexit 1\n", "rego_parse_error"},
		{"cannot start", "#!/missing/conftest-interpreter\n", "evaluating input policy with conftest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(script, []byte(tc.script), 0o755); err != nil {
				t.Fatal(err)
			}
			p, err := Load(policyPath)
			if err != nil || p == nil {
				t.Fatalf("Load() = %v, %v", p, err)
			}
			if err := p.Evaluate(Input{Local: true}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Evaluate() = %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func TestNewHTTPInputStripsCredentials(t *testing.T) {
	input, err := NewHTTPInput("https://user:pass@example.com/path/file.txt?x=1", "", "sha256:abc", "text/plain")
	if err != nil {
		t.Fatalf("NewHTTPInput() error = %v", err)
	}
	if strings.Contains(input.URL, "user") || strings.Contains(input.URL, "pass") {
		t.Fatalf("URL should not contain credentials: %q", input.URL)
	}
	if !input.HasAuth {
		t.Fatal("expected HasAuth")
	}
	if input.Host != "example.com" || input.Filename != "file.txt" {
		t.Fatalf("unexpected input: %+v", input)
	}
}

func TestAvailableUsesBinaryPath(t *testing.T) {
	dir := t.TempDir()
	old := BinaryPath
	BinaryPath = func() string { return filepath.Join(dir, "conftest") }
	t.Cleanup(func() { BinaryPath = old })

	if Available() {
		t.Fatal("expected unavailable")
	}
	if err := os.WriteFile(filepath.Join(dir, "conftest"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !Available() {
		t.Fatal("expected available")
	}
}
