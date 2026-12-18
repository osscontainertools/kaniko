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
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/osscontainertools/kaniko/pkg/bake"
)

// Each image ships its fixture at /ctx, a mount would hide it.
var bakeExecutorImages = map[string]string{
	"test_bake_unmounted_context": ExecutorImageBakeContext,
}

func TestBakeInputPolicy(t *testing.T) {
	for _, tt := range []struct {
		name         string
		firstPolicy  string
		secondPolicy string
		wantMessage  string
		wantTarget   string
	}{
		{
			name:         "first policy",
			firstPolicy:  "package docker\ndeny contains \"first policy denied\" if { input.local }\n",
			secondPolicy: "package docker\n",
			wantMessage:  "first policy denied",
			wantTarget:   "first",
		},
		{
			name:         "second policy after filesystem cleanup",
			firstPolicy:  "package docker\n",
			secondPolicy: "package docker\ndeny contains \"second policy denied\" if { input.local }\n",
			wantMessage:  "second policy denied",
			wantTarget:   "second",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{
				"kaniko-bake.hcl": `group "default" { targets = ["first", "second"] }
target "first" {
  context = "/policy-src"
  dockerfile = "Dockerfile.first"
}
target "second" {
  context = "/policy-src"
  dockerfile = "Dockerfile.second"
}
`,
				"Dockerfile.first":       "FROM scratch AS first\n",
				"Dockerfile.first.rego":  tt.firstPolicy,
				"Dockerfile.second":      "FROM scratch AS second\n",
				"Dockerfile.second.rego": tt.secondPolicy,
			}
			for name, content := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			flags := []string{"run", "--rm", "-v", dir + ":/fixtures:ro", "-e", "KANIKO_PRE_CLEANUP=0", "-e", "KANIKO_PRESERVE_CONTEXT=0"}
			flags = addKanikoEnvFlags(flags, t.Name())
			flags = append(flags, "-e", "FF_KANIKO_INPUT_POLICY=1", "--entrypoint", "/bin/sh", ExecutorImageAlpineCI, "-c",
				"cp -R /fixtures /policy-src && exec /kaniko/executor bake /policy-src/kaniko-bake.hcl --no-push")
			out, err := RunCommandWithoutTest(exec.Command("docker", flags...))
			if err == nil || !strings.Contains(string(out), tt.wantMessage) || !strings.Contains(string(out), `Building target "`+tt.wantTarget+`"`) {
				t.Fatalf("bake error = %v, want %q at target %q:\n%s", err, tt.wantMessage, tt.wantTarget, out)
			}
		})
	}
}

func TestInputPolicyInvalidRego(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"Dockerfile":      "FROM scratch\n",
		"Dockerfile.rego": "package docker\ninvalid syntax {\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	flags := []string{"run", "--rm", "-v", dir + ":/ctx:ro"}
	flags = addKanikoEnvFlags(flags, t.Name())
	flags = append(flags, "-e", "FF_KANIKO_INPUT_POLICY=1", ExecutorImageAlpineCI, "--context=/ctx", "--dockerfile=/ctx/Dockerfile", "--no-push")
	out, err := RunCommandWithoutTest(exec.Command("docker", flags...))
	if err == nil || !strings.Contains(string(out), "rego_parse_error") {
		t.Fatalf("build error = %v, want rego_parse_error:\n%s", err, out)
	}
}

var bakeSelectedTargets = map[string][]string{
	"test_context_dockerfile": {"only_context", "tools", "tools"},
}

var bakefileDirs = map[string]string{
	"test_issue_mz1418": "sub",
}

// TestBake is a smoke test for the bake subcommand. For each folder under
// bakefiles/ it builds the bakefile's target with kaniko and the equivalent
// docker bake HCL with buildx, then checks the two images match. The push
// destinations are injected with --set, so the fixtures stay registry-agnostic.
func TestBake(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cwd, "bakefiles")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		ctxDir := filepath.Join(dir, name)

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			bakefileDir := bakefileDirs[name]
			bakefile, err := bake.Parse(filepath.Join(ctxDir, bakefileDir, "kaniko-bake.hcl"), nil)
			if err != nil {
				t.Fatal(err)
			}
			selected := bakeSelectedTargets[name]
			targets, err := bakefile.Resolve(selected)
			if err != nil {
				t.Fatal(err)
			}

			kanikoImages := map[string]string{}
			dockerImages := map[string]string{}
			kanikoFlags := []string{"run", "--rm", "--net=host", "-w", "/ctx"}
			executorImage, ok := bakeExecutorImages[name]
			if !ok {
				executorImage = ExecutorImage
				kanikoFlags = append(kanikoFlags, "-v", ctxDir+":/ctx")
			}
			kanikoFlags = addAuthFlags(kanikoFlags)
			kanikoFlags = addCoverageFlags(kanikoFlags)
			kanikoFlags = addKanikoEnvFlags(kanikoFlags, t.Name())
			// Match buildx's OCI registry output; Kaniko otherwise inherits the base image format.
			kanikoFlags = append(kanikoFlags, executorImage, "bake", path.Join("/ctx", bakefileDir, "kaniko-bake.hcl"), "-c", "/ctx", "--image-format=oci")
			dockerFlags := []string{"buildx", "bake", "-f", filepath.Join(bakefileDir, "docker-bake.hcl")}
			var dockerTargets []string
			for _, target := range targets {
				imageName := name + "-" + target.ID
				kanikoImages[target.ID] = GetKanikoImage(config.imageRepo, imageName)
				dockerImages[target.ID] = GetDockerImage(config.imageRepo, imageName)
				kanikoFlags = append(kanikoFlags, "--set", target.ID+".destination="+kanikoImages[target.ID])
				dockerFlags = append(dockerFlags, "--set", target.ID+".tags="+dockerImages[target.ID])
				// type=registry pushes, so --push is not needed.
				dockerFlags = append(dockerFlags,
					"--set", target.ID+".attest=type=provenance,disabled=true",
					"--set", target.ID+".output=type=registry")
				dockerTargets = append(dockerTargets, target.ID)
			}
			// buildx bake builds the "default" group when no target is named, and most
			// fixtures define no such group.
			dockerFlags = append(dockerFlags, dockerTargets...)
			kanikoFlags = append(kanikoFlags, selected...)

			kanikoCmd := exec.Command("docker", kanikoFlags...)
			if out, err := RunCommandWithoutTest(kanikoCmd); err != nil {
				t.Fatalf("%v: %v\n%s", kanikoCmd.Args, err, string(out))
			}

			dockerCmd := exec.Command("docker", dockerFlags...)
			dockerCmd.Dir = ctxDir
			if out, err := RunCommandWithoutTest(dockerCmd); err != nil {
				t.Fatalf("%v: %v\n%s", dockerCmd.Args, err, string(out))
			}

			for _, target := range targets {
				t.Run(target.ID, func(t *testing.T) {
					diffoci(t, dockerImages[target.ID], kanikoImages[target.ID], "--semantic", "--extra-ignore-file-content")
				})
			}
		})
	}
}
