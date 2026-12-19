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
	"archive/tar"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/osscontainertools/kaniko/pkg/tracing"
)

type otlpTraceFile struct {
	ResourceSpans []struct {
		Resource struct {
			Attributes []otlpAttr `json:"attributes"`
		} `json:"resource"`
		ScopeSpans []struct {
			Spans []otlpSpan `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

type otlpAttr struct {
	Key   string `json:"key"`
	Value struct {
		StringValue *string `json:"stringValue"`
		BoolValue   *bool   `json:"boolValue"`
		IntValue    *string `json:"intValue"`
	} `json:"value"`
}

type otlpSpan struct {
	TraceID      string     `json:"traceId"`
	SpanID       string     `json:"spanId"`
	ParentSpanID string     `json:"parentSpanId"`
	Name         string     `json:"name"`
	Attributes   []otlpAttr `json:"attributes"`
	Status       struct {
		Code    int32  `json:"code"`
		Message string `json:"message"`
	} `json:"status"`
}

func otlpStringAttr(attrs []otlpAttr, key string) (string, bool) {
	for _, a := range attrs {
		if a.Key == key && a.Value.StringValue != nil {
			return *a.Value.StringValue, true
		}
	}
	return "", false
}

func readOTLPTraceFile(t *testing.T, path string) otlpTraceFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading trace file %s: %v", path, err)
	}
	if !bytes.HasSuffix(raw, []byte("\n")) {
		t.Fatalf("trace file missing trailing newline")
	}
	if bytes.Count(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n")) != 0 {
		t.Fatalf("trace file is not single-line OTLP/JSON:\n%s", raw)
	}
	var doc otlpTraceFile
	err = json.Unmarshal(raw, &doc)
	if err != nil {
		t.Fatalf("unmarshaling trace file: %v\n%s", err, raw)
	}
	if len(doc.ResourceSpans) != 1 {
		t.Fatalf("len(resourceSpans) = %d, want 1", len(doc.ResourceSpans))
	}
	if len(doc.ResourceSpans[0].ScopeSpans) != 1 {
		t.Fatalf("len(scopeSpans) = %d, want 1", len(doc.ResourceSpans[0].ScopeSpans))
	}
	for _, s := range doc.ResourceSpans[0].ScopeSpans[0].Spans {
		if len(s.TraceID) != 32 {
			t.Errorf("span %q traceId %q length = %d, want 32 hex chars", s.Name, s.TraceID, len(s.TraceID))
		}
		_, err := hex.DecodeString(s.TraceID)
		if err != nil {
			t.Errorf("span %q traceId %q is not valid hex: %v", s.Name, s.TraceID, err)
		}
		if len(s.SpanID) != 16 {
			t.Errorf("span %q spanId %q length = %d, want 16 hex chars", s.Name, s.SpanID, len(s.SpanID))
		}
		_, err = hex.DecodeString(s.SpanID)
		if err != nil {
			t.Errorf("span %q spanId %q is not valid hex: %v", s.Name, s.SpanID, err)
		}
	}
	return doc
}

func TestTelemetryFile(t *testing.T) {
	t.Parallel()

	runExecutor := func(t *testing.T, ctxDir, outDir string, extraDockerFlags, executorArgs []string) ([]byte, error) {
		t.Helper()
		flags := []string{
			"run", "--rm", "--network=none",
			"-v", ctxDir + ":/workspace:ro",
			"-v", outDir + ":/out",
		}
		flags = addCoverageFlags(flags)
		flags = addKanikoEnvFlags(flags, t.Name())
		// Placed after addKanikoEnvFlags so file:// overrides any CI collector env.
		flags = append(flags, extraDockerFlags...)
		flags = append(flags, ExecutorImage)
		flags = append(flags, executorArgs...)
		return RunCommandWithoutTest(exec.Command("docker", flags...))
	}

	t.Run("success", func(t *testing.T) {
		t.Parallel()
		ctxDir := t.TempDir()
		outDir := t.TempDir()
		dockerfile := "FROM scratch AS builder\nCOPY hello.txt /a.txt\nFROM scratch\nCOPY --from=builder /a.txt /b.txt\nENV FOO=bar\n"
		err := os.WriteFile(filepath.Join(ctxDir, "Dockerfile"), []byte(dockerfile), 0o644)
		if err != nil {
			t.Fatal(err)
		}
		err = os.WriteFile(filepath.Join(ctxDir, "hello.txt"), []byte("hi\n"), 0o644)
		if err != nil {
			t.Fatal(err)
		}

		createFlags := []string{
			"create", "--network=none",
			"-v", ctxDir + ":/workspace:ro",
			"-v", outDir + ":/out",
		}
		createFlags = addCoverageFlags(createFlags)
		createFlags = addKanikoEnvFlags(createFlags, t.Name())
		// Write the trace outside the /out mount so snapshot safety is exercised
		// without relying on the mount-derived ignore list.
		createFlags = append(createFlags,
			"-e", tracing.EndpointEnv+"=file:///kaniko-trace/trace.json",
			"-e", tracing.TokenExchangeEndpointEnv+"=http://127.0.0.1:1/token",
			ExecutorImage,
			"-c", "/workspace",
			"-f", "/workspace/Dockerfile",
			"--no-push",
			"--cleanup",
			"--tar-path", "/out/image.tar",
		)
		idOut, err := RunCommandWithoutTest(exec.Command("docker", createFlags...))
		if err != nil {
			t.Fatalf("creating container: %v\n%s", err, idOut)
		}
		containerID := strings.TrimSpace(string(idOut))
		defer func() {
			rmOut, rmErr := RunCommandWithoutTest(exec.Command("docker", "rm", "-f", containerID))
			if rmErr != nil {
				t.Errorf("removing container %s: %v\n%s", containerID, rmErr, rmOut)
			}
		}()

		out, err := RunCommandWithoutTest(exec.Command("docker", "start", "-a", containerID))
		if err != nil {
			t.Fatalf("executor failed: %v\n%s", err, out)
		}

		traceLocal := filepath.Join(outDir, "trace.json")
		cpOut, err := RunCommandWithoutTest(exec.Command("docker", "cp", containerID+":/kaniko-trace/trace.json", traceLocal))
		if err != nil {
			t.Fatalf("copying trace from container: %v\n%s", err, cpOut)
		}

		doc := readOTLPTraceFile(t, traceLocal)
		svc, ok := otlpStringAttr(doc.ResourceSpans[0].Resource.Attributes, "service.name")
		if !ok || svc != "kaniko" {
			t.Errorf("service.name = %q (ok=%v), want kaniko", svc, ok)
		}

		var root *otlpSpan
		var stages int
		commands := map[string]bool{}
		for i := range doc.ResourceSpans[0].ScopeSpans[0].Spans {
			s := &doc.ResourceSpans[0].ScopeSpans[0].Spans[i]
			switch s.Name {
			case "build":
				root = s
			case "Stage":
				stages++
			case "Command":
				cmd, ok := otlpStringAttr(s.Attributes, "kaniko.command")
				if ok {
					commands[cmd] = true
				}
			case "Exchanging telemetry token":
				t.Error("unexpected token exchange span for file:// endpoint")
			}
		}

		if root == nil {
			t.Fatal("missing root build span")
		}
		if root.Status.Code != 1 {
			t.Errorf("root status.code = %d, want 1 (OK)", root.Status.Code)
		}
		plan, ok := otlpStringAttr(root.Attributes, "kaniko.plan")
		if !ok || plan == "" {
			t.Error("missing kaniko.plan on root span")
		}
		dfContent, ok := otlpStringAttr(root.Attributes, "kaniko.dockerfile.content")
		if !ok || !strings.Contains(dfContent, "COPY --from=builder") {
			t.Errorf("unexpected kaniko.dockerfile.content: %q (ok=%v)", dfContent, ok)
		}
		_, hasAuth := otlpStringAttr(root.Attributes, "kaniko.telemetry.auth")
		if hasAuth {
			t.Error("kaniko.telemetry.auth must not be set for file:// endpoint")
		}
		if stages != 2 {
			t.Errorf("stage spans = %d, want 2", stages)
		}
		for _, want := range []string{"COPY --from=builder /a.txt /b.txt", "ENV FOO=bar"} {
			if !commands[want] {
				t.Errorf("missing Command span for %q (got %v)", want, commands)
			}
		}

		img, err := tarball.ImageFromPath(filepath.Join(outDir, "image.tar"), nil)
		if err != nil {
			t.Fatalf("reading output tar: %v", err)
		}
		layers, err := img.Layers()
		if err != nil {
			t.Fatalf("reading image layers: %v", err)
		}
		for _, l := range layers {
			rc, err := l.Uncompressed()
			if err != nil {
				t.Fatalf("opening layer: %v", err)
			}
			tr := tar.NewReader(rc)
			for {
				hdr, err := tr.Next()
				if err == io.EOF {
					break
				}
				if err != nil {
					rc.Close()
					t.Fatalf("reading layer tar: %v", err)
				}
				if strings.Contains(hdr.Name, "trace.json") {
					t.Errorf("trace file leaked into image layer: %s", hdr.Name)
				}
			}
			rc.Close()
		}
	})

	t.Run("failure", func(t *testing.T) {
		t.Parallel()
		ctxDir := t.TempDir()
		outDir := t.TempDir()
		err := os.WriteFile(filepath.Join(ctxDir, "Dockerfile"), []byte("FROM scratch\nCOPY missing.txt /missing.txt\n"), 0o644)
		if err != nil {
			t.Fatal(err)
		}

		out, err := runExecutor(t, ctxDir, outDir,
			[]string{"-e", tracing.EndpointEnv + "=file:///out/trace.json"},
			[]string{"-c", "/workspace", "-f", "/workspace/Dockerfile", "--no-push"},
		)
		if err == nil {
			t.Fatalf("expected build failure, got success:\n%s", out)
		}

		doc := readOTLPTraceFile(t, filepath.Join(outDir, "trace.json"))
		var root *otlpSpan
		for i := range doc.ResourceSpans[0].ScopeSpans[0].Spans {
			s := &doc.ResourceSpans[0].ScopeSpans[0].Spans[i]
			if s.Name == "build" {
				root = s
				break
			}
		}
		if root == nil {
			t.Fatal("missing root build span")
		}
		if root.Status.Code != 2 {
			t.Errorf("root status.code = %d, want 2 (ERROR)", root.Status.Code)
		}
		if !strings.Contains(root.Status.Message, "missing.txt") {
			t.Errorf("root status.message = %q, want mention of missing.txt", root.Status.Message)
		}
	})

	t.Run("omit_dockerfile", func(t *testing.T) {
		t.Parallel()
		ctxDir := t.TempDir()
		outDir := t.TempDir()
		err := os.WriteFile(filepath.Join(ctxDir, "Dockerfile"), []byte("FROM scratch\nENV SECRET=topsecret\n"), 0o644)
		if err != nil {
			t.Fatal(err)
		}

		out, err := runExecutor(t, ctxDir, outDir,
			[]string{
				"-e", tracing.EndpointEnv + "=file:///out/trace.json",
				"-e", tracing.OmitDockerfileEnv + "=true",
			},
			[]string{"-c", "/workspace", "-f", "/workspace/Dockerfile", "--no-push"},
		)
		if err != nil {
			t.Fatalf("executor failed: %v\n%s", err, out)
		}

		doc := readOTLPTraceFile(t, filepath.Join(outDir, "trace.json"))
		for _, s := range doc.ResourceSpans[0].ScopeSpans[0].Spans {
			if s.Name == "build" {
				_, hasDF := otlpStringAttr(s.Attributes, "kaniko.dockerfile.content")
				if hasDF {
					t.Error("kaniko.dockerfile.content must be omitted")
				}
				_, hasPlan := otlpStringAttr(s.Attributes, "kaniko.plan")
				if hasPlan {
					t.Error("kaniko.plan must be omitted")
				}
			}
			if s.Name == "Command" {
				cmd, ok := otlpStringAttr(s.Attributes, "kaniko.command")
				if ok && strings.Contains(cmd, "topsecret") {
					t.Errorf("ENV value leaked in kaniko.command: %q", cmd)
				}
			}
		}
	})

	t.Run("relative_path", func(t *testing.T) {
		t.Parallel()
		ctxDir := t.TempDir()
		outDir := t.TempDir()
		err := os.WriteFile(filepath.Join(ctxDir, "Dockerfile"), []byte("FROM scratch\nENV A=1\n"), 0o644)
		if err != nil {
			t.Fatal(err)
		}

		out, err := runExecutor(t, ctxDir, outDir,
			[]string{
				"-w", "/out",
				"-e", tracing.EndpointEnv + "=file:rel-trace.json",
			},
			[]string{"-c", "/workspace", "-f", "/workspace/Dockerfile", "--no-push"},
		)
		if err != nil {
			t.Fatalf("executor failed: %v\n%s", err, out)
		}

		readOTLPTraceFile(t, filepath.Join(outDir, "rel-trace.json"))
	})

	t.Run("bake_success", func(t *testing.T) {
		t.Parallel()
		ctxDir := t.TempDir()
		outDir := t.TempDir()
		dockerfile := "FROM scratch AS one\nENV ONE=1\nFROM scratch AS two\nENV TWO=2\n"
		err := os.WriteFile(filepath.Join(ctxDir, "Dockerfile"), []byte(dockerfile), 0o644)
		if err != nil {
			t.Fatal(err)
		}
		bakefile := "target \"one\" {\n  target = \"one\"\n}\ntarget \"two\" {\n  target = \"two\"\n}\n"
		err = os.WriteFile(filepath.Join(ctxDir, "kaniko-bake.hcl"), []byte(bakefile), 0o644)
		if err != nil {
			t.Fatal(err)
		}

		out, err := runExecutor(t, ctxDir, outDir,
			[]string{"-e", tracing.EndpointEnv + "=file:///out/trace.json"},
			[]string{"bake", "/workspace/kaniko-bake.hcl", "-c", "/workspace", "-f", "/workspace/Dockerfile", "--no-push"},
		)
		if err != nil {
			t.Fatalf("executor bake failed: %v\n%s", err, out)
		}

		doc := readOTLPTraceFile(t, filepath.Join(outDir, "trace.json"))
		var root *otlpSpan
		var stages int
		for i := range doc.ResourceSpans[0].ScopeSpans[0].Spans {
			s := &doc.ResourceSpans[0].ScopeSpans[0].Spans[i]
			switch s.Name {
			case "build":
				root = s
			case "Stage":
				stages++
			}
		}
		if root == nil {
			t.Fatal("missing root build span")
		}
		if root.Status.Code != 1 {
			t.Errorf("root status.code = %d, want 1 (OK)", root.Status.Code)
		}
		if stages != 2 {
			t.Errorf("stage spans = %d, want 2", stages)
		}
	})

	t.Run("bake_failure", func(t *testing.T) {
		t.Parallel()
		ctxDir := t.TempDir()
		outDir := t.TempDir()
		err := os.WriteFile(filepath.Join(ctxDir, "Dockerfile"), []byte("FROM scratch AS bad\nCOPY missing.txt /missing.txt\n"), 0o644)
		if err != nil {
			t.Fatal(err)
		}
		bakefile := "target \"bad\" {\n  target = \"bad\"\n}\n"
		err = os.WriteFile(filepath.Join(ctxDir, "kaniko-bake.hcl"), []byte(bakefile), 0o644)
		if err != nil {
			t.Fatal(err)
		}

		out, err := runExecutor(t, ctxDir, outDir,
			[]string{"-e", tracing.EndpointEnv + "=file:///out/trace.json"},
			[]string{"bake", "/workspace/kaniko-bake.hcl", "-c", "/workspace", "-f", "/workspace/Dockerfile", "--no-push"},
		)
		if err == nil {
			t.Fatalf("expected bake failure, got success:\n%s", out)
		}

		doc := readOTLPTraceFile(t, filepath.Join(outDir, "trace.json"))
		var root *otlpSpan
		for i := range doc.ResourceSpans[0].ScopeSpans[0].Spans {
			s := &doc.ResourceSpans[0].ScopeSpans[0].Spans[i]
			if s.Name == "build" {
				root = s
				break
			}
		}
		if root == nil {
			t.Fatal("missing root build span")
		}
		if root.Status.Code != 2 {
			t.Errorf("root status.code = %d, want 2 (ERROR)", root.Status.Code)
		}
		if !strings.Contains(root.Status.Message, "missing.txt") {
			t.Errorf("root status.message = %q, want mention of missing.txt", root.Status.Message)
		}
	})

	t.Run("fifo_rejected", func(t *testing.T) {
		t.Parallel()
		ctxDir := t.TempDir()
		outDir := t.TempDir()
		err := os.WriteFile(filepath.Join(ctxDir, "Dockerfile"), []byte("FROM scratch\nENV A=1\n"), 0o644)
		if err != nil {
			t.Fatal(err)
		}
		err = syscall.Mkfifo(filepath.Join(outDir, "trace.fifo"), 0o644)
		if err != nil {
			t.Fatal(err)
		}

		out, err := runExecutor(t, ctxDir, outDir,
			[]string{"-e", tracing.EndpointEnv + "=file:///out/trace.fifo"},
			[]string{"-c", "/workspace", "-f", "/workspace/Dockerfile", "--no-push"},
		)
		if err != nil {
			t.Fatalf("executor failed on FIFO trace target: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "not a regular file") {
			t.Errorf("expected warning about non-regular trace file, got:\n%s", out)
		}
	})
}
