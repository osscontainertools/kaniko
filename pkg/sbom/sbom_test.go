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

package sbom

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/testutil"
)

func TestBinaryPathUsesKanikoDir(t *testing.T) {
	restore := config.KanikoDir
	t.Cleanup(func() { config.KanikoDir = restore })
	config.KanikoDir = t.TempDir()

	if got, want := BinaryPath(config.KanikoDir), filepath.Join(config.KanikoDir, "syft"); got != want {
		t.Fatalf("BinaryPath() = %q, want %q", got, want)
	}
}

func TestParseFormat(t *testing.T) {
	tests := []struct {
		value   string
		want    Format
		wantErr string
	}{
		{value: "", want: SPDXJSON},
		{value: "spdx-json", want: SPDXJSON},
		{value: "cyclonedx-json", want: CycloneDXJSON},
		{value: "spdx", wantErr: `unsupported --sbom-format "spdx", use "spdx-json" or "cyclonedx-json"`},
		{value: "CycloneDX", wantErr: `unsupported --sbom-format "CycloneDX", use "spdx-json" or "cyclonedx-json"`},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			got, err := ParseFormat(tt.value)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("ParseFormat(%q) error = %v, want %q", tt.value, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			testutil.CheckDeepEqual(t, tt.want, got)
		})
	}
}

func TestPredicateType(t *testing.T) {
	testutil.CheckDeepEqual(t, "https://spdx.dev/Document", SPDXJSON.PredicateType())
	testutil.CheckDeepEqual(t, "https://cyclonedx.org/bom", CycloneDXJSON.PredicateType())
	testutil.CheckDeepEqual(t, "https://spdx.dev/Document", Format("unknown").PredicateType())
}

func TestNormalizeSPDX(t *testing.T) {
	document := []byte(`{"spdxVersion":"SPDX-2.3","documentNamespace":"https://anchore.com/syft/image/old","creationInfo":{"created":"2026-12-13T12:00:00Z","creators":["syft"]}}`)
	out, err := Normalize(document, SPDXJSON, "sha256:abc123")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	creation := doc["creationInfo"].(map[string]any)
	testutil.CheckDeepEqual(t, reproducibleTimestamp, creation["created"])
	testutil.CheckDeepEqual(t, "https://github.com/osscontainertools/kaniko/sbom/sha256/abc123", doc["documentNamespace"])
	testutil.CheckDeepEqual(t, "SPDX-2.3", doc["spdxVersion"])
}

func TestNormalizeCycloneDX(t *testing.T) {
	document := []byte(`{"bomFormat":"CycloneDX","serialNumber":"urn:uuid:old","metadata":{"timestamp":"2026-12-13T12:00:00Z"}}`)
	out, err := Normalize(document, CycloneDXJSON, "sha256:abc123")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	metadata := doc["metadata"].(map[string]any)
	testutil.CheckDeepEqual(t, reproducibleTimestamp, metadata["timestamp"])
	serial, _ := doc["serialNumber"].(string)
	if !strings.HasPrefix(serial, "urn:uuid:") || serial == "urn:uuid:old" {
		t.Errorf("serialNumber = %q, want a stable digest-derived UUID", serial)
	}
}

func TestNormalizeRejectsInvalidJSON(t *testing.T) {
	if _, err := Normalize([]byte("not json"), SPDXJSON, "sha256:abc"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestAvailable(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "syft")
	restore := BinaryPath
	t.Cleanup(func() { BinaryPath = restore })
	BinaryPath = func(string) string { return binary }

	if Available(dir) {
		t.Fatal("missing binary reported as available")
	}
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Available(dir) {
		t.Fatal("non-executable binary reported as available")
	}
	if err := os.Chmod(binary, 0o755); err != nil {
		t.Fatal(err)
	}
	if !Available(dir) {
		t.Fatal("executable binary reported as unavailable")
	}
	if err := os.Remove(binary); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(binary, 0o755); err != nil {
		t.Fatal(err)
	}
	if Available(dir) {
		t.Fatal("directory reported as an available binary")
	}
}

func TestGenerate(t *testing.T) {
	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	fakeSyft(t, `#!/bin/sh
echo "{\"spdxVersion\":\"SPDX-2.3\",\"name\":\"$6\"}" > "${4#*=}"
`)
	document, err := Generate(image, SPDXJSON)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := image.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\"spdxVersion\":\"SPDX-2.3\",\"name\":\"" + digest.String() + "\"}\n"; string(document) != want {
		t.Fatalf("Generate document = %q, want %q", document, want)
	}
}

func TestGenerateUnavailable(t *testing.T) {
	restore := BinaryPath
	t.Cleanup(func() { BinaryPath = restore })
	BinaryPath = func(string) string { return filepath.Join(t.TempDir(), "missing") }

	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(image, SPDXJSON); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Generate error = %v, want %v", err, ErrUnavailable)
	}
}

func TestGenerateScannerFailure(t *testing.T) {
	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	fakeSyft(t, `#!/bin/sh
echo "cataloger exploded" >&2
exit 1
`)
	_, err = Generate(image, CycloneDXJSON)
	if err == nil || !strings.Contains(err.Error(), "cataloger exploded") {
		t.Fatalf("Generate error = %v, want the scanner stderr", err)
	}
}

func TestGenerateEmptyOutput(t *testing.T) {
	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	fakeSyft(t, `#!/bin/sh
: > "${4#*=}"
`)
	if _, err := Generate(image, SPDXJSON); err == nil || !strings.Contains(err.Error(), "empty SBOM") {
		t.Fatalf("Generate error = %v, want an empty SBOM error", err)
	}
}

// fakeSyft installs a stand-in scanner and leaves the OCI layout it was given
// intact when the script runs.
func fakeSyft(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	binary := filepath.Join(dir, "syft")
	if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	restore := BinaryPath
	t.Cleanup(func() { BinaryPath = restore })
	BinaryPath = func(string) string { return binary }
}
