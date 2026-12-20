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

package integration

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/osscontainertools/kaniko/pkg/tracing"
)

type otlpSpan struct {
	TraceID string `json:"traceId"`
	Name    string `json:"name"`
	Status  struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"status"`
}

func TestTelemetryFile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		dockerfile  string
		args        []string
		wantCode    int
		wantMessage string
	}{
		{
			name:       "build",
			dockerfile: "FROM scratch\nENV FOO=bar\n",
			args:       []string{"-c", "/workspace", "-f", "/workspace/Dockerfile", "--no-push"},
			wantCode:   1,
		},
		{
			name:        "bake_failure",
			dockerfile:  "FROM scratch AS bad\nCOPY missing.txt /missing.txt\n",
			args:        []string{"bake", "/workspace/kaniko-bake.hcl", "-c", "/workspace", "-f", "/workspace/Dockerfile", "--no-push"},
			wantCode:    2,
			wantMessage: "missing.txt",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctxDir := t.TempDir()
			outDir := t.TempDir()
			err := os.WriteFile(filepath.Join(ctxDir, "Dockerfile"), []byte(tc.dockerfile), 0o644)
			if err != nil {
				t.Fatal(err)
			}
			err = os.WriteFile(filepath.Join(ctxDir, "kaniko-bake.hcl"), []byte("target \"bad\" {\n  target = \"bad\"\n}\n"), 0o644)
			if err != nil {
				t.Fatal(err)
			}

			flags := []string{"run", "--rm", "--network=none", "-v", ctxDir + ":/workspace:ro", "-v", outDir + ":/out"}
			flags = addCoverageFlags(flags)
			flags = addKanikoEnvFlags(flags, t.Name())
			// after addKanikoEnvFlags, so it overrides a collector endpoint forwarded from CI
			flags = append(flags, "-e", tracing.EndpointEnv+"=file:///out/trace.json", ExecutorImage)
			flags = append(flags, tc.args...)
			out, err := RunCommandWithoutTest(exec.Command("docker", flags...))
			if tc.wantCode == 1 && err != nil {
				t.Fatalf("executor failed: %v\n%s", err, out)
			}
			if tc.wantCode == 2 && err == nil {
				t.Fatalf("expected the build to fail:\n%s", out)
			}

			raw, err := os.ReadFile(filepath.Join(outDir, "trace.json"))
			if err != nil {
				t.Fatalf("reading trace: %v\n%s", err, out)
			}
			var doc struct {
				ResourceSpans []struct {
					ScopeSpans []struct {
						Spans []otlpSpan `json:"spans"`
					} `json:"scopeSpans"`
				} `json:"resourceSpans"`
			}
			err = json.Unmarshal(raw, &doc)
			if err != nil {
				t.Fatalf("unmarshaling trace: %v\n%s", err, raw)
			}
			if len(doc.ResourceSpans) != 1 || len(doc.ResourceSpans[0].ScopeSpans) != 1 {
				t.Fatalf("want one resource and one scope:\n%s", raw)
			}
			var root *otlpSpan
			for i, s := range doc.ResourceSpans[0].ScopeSpans[0].Spans {
				if s.Name == "build" {
					root = &doc.ResourceSpans[0].ScopeSpans[0].Spans[i]
				}
			}
			if root == nil {
				t.Fatalf("no build span:\n%s", raw)
			}
			if len(root.TraceID) != 32 {
				t.Errorf("traceId %q is not hex", root.TraceID)
			}
			if root.Status.Code != tc.wantCode {
				t.Errorf("status code = %d, want %d (%s)", root.Status.Code, tc.wantCode, root.Status.Message)
			}
			if !strings.Contains(root.Status.Message, tc.wantMessage) {
				t.Errorf("status message %q does not mention %q", root.Status.Message, tc.wantMessage)
			}
		})
	}
}
