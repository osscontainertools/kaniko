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
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"testing"

	"github.com/osscontainertools/kaniko/pkg/bake"
	"github.com/osscontainertools/kaniko/pkg/tracing"
)

// Each image ships its fixture at /ctx, a mount would hide it.
var bakeExecutorImages = map[string]string{
	"test_bake_unmounted_context": ExecutorImageBakeContext,
}

var bakeSelectedTargets = map[string][]string{
	"test_context_dockerfile": {"only_context", "tools", "tools"},
}

var bakefileDirs = map[string]string{
	"test_issue_mz1418": "sub",
}

var bakeEnvs = map[string][]string{
	// volumes only reach the ignore list without FF_KANIKO_SNAPSHOT_VOLUMES
	"test_bake_volume":  {"FF_KANIKO_SNAPSHOT_VOLUMES=0"},
	"test_issue_mz1679": {tracing.EndpointEnv + "=file:///dev/stdout"},
}

var bakeExpectErr = map[string]int{
	"test_issue_mz1679": 1,
}

var bakeOutputChecks = map[string]func(string, []byte) error{
	"test_issue_mz1679": checkTrace(otlpStatusError, "missing.txt"),
}

var bakeAdditionalKanikoFlags = map[string][]string{
	"test_bake_share_cache_mounts": {"--share-cache-mounts"},
}

var bakeExtraDockerRunFlags = map[string]func(*testing.T) []string{
	"test_bake_mounted_caches": func(t *testing.T) []string {
		return []string{"-v", t.TempDir() + ":/kaniko/caches"}
	},
}

var bakeSkipDocker = map[string]bool{
	"test_bake_clean_caches":       true,
	"test_bake_share_cache_mounts": true,
	"test_bake_mounted_caches":     true,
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
			for _, env := range bakeEnvs[name] {
				kanikoFlags = append(kanikoFlags, "-e", env)
			}
			if fn, ok := bakeExtraDockerRunFlags[name]; ok {
				kanikoFlags = append(kanikoFlags, fn(t)...)
			}
			// Match buildx's OCI registry output; Kaniko otherwise inherits the base image format.
			kanikoFlags = append(kanikoFlags, executorImage, "bake", path.Join("/ctx", bakefileDir, "kaniko-bake.hcl"), "-c", "/ctx", "--image-format=oci")
			kanikoFlags = append(kanikoFlags, bakeAdditionalKanikoFlags[name]...)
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
			out, err := RunCommandWithoutTest(kanikoCmd)
			wantCode, expectErr := bakeExpectErr[name]
			if expectErr {
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) || exitErr.ExitCode() != wantCode {
					t.Fatalf("%v: want exit code %d, got %v\n%s", kanikoCmd.Args, wantCode, err, string(out))
				}
			} else if err != nil {
				t.Fatalf("%v: %v\n%s", kanikoCmd.Args, err, string(out))
			}
			if check := bakeOutputChecks[name]; check != nil {
				if err := check(name, out); err != nil {
					t.Fatalf("%v\n%s", err, string(out))
				}
			}
			if expectErr || bakeSkipDocker[name] {
				return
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
