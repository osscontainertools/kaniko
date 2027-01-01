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
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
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
	"test_bake_volume": {"FF_KANIKO_SNAPSHOT_VOLUMES=0"},
	// buildx gets the same environment, so both must resolve the same variables
	"test_bake_variables": {"RELEASE_MAJOR=2.0"},
	"test_issue_mz1679":   {tracing.EndpointEnv + "=file:///dev/stdout"},
}

var bakeExpectErr = map[string]int{
	"test_bake_test_target_fail": 1,
	"test_issue_mz1679":          1,
}

var bakeOutputChecks = map[string]func(string, []byte) error{
	"test_bake_test_target": func(_ string, out []byte) error {
		for _, want := range []string{"BAKE_APP_TEST_PASSED", "BAKE_WORKER_TEST_PASSED"} {
			if !strings.Contains(string(out), want) {
				return fmt.Errorf("output must contain %s", want)
			}
		}
		return nil
	},
	"test_bake_test_target_fail": func(_ string, out []byte) error {
		if !strings.Contains(string(out), "BAKE_TEST_TARGET_FAIL") {
			return fmt.Errorf("output must contain BAKE_TEST_TARGET_FAIL")
		}
		return nil
	},
	"test_issue_mz1679": checkTrace(otlpStatusError, "missing.txt"),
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
			if expectErr {
				for _, target := range targets {
					_, imgErr := getImage(kanikoImages[target.ID])
					if imgErr == nil {
						t.Errorf("failing bake unexpectedly pushed %s", kanikoImages[target.ID])
					}
				}
				return
			}

			dockerCmd := exec.Command("docker", dockerFlags...)
			dockerCmd.Dir = ctxDir
			dockerCmd.Env = append(os.Environ(), bakeEnvs[name]...)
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
