/*
Copyright 2018 Google LLC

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

package commands

import (
	"bytes"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/sirupsen/logrus"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/seccomp"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/osscontainertools/kaniko/testutil"
)

func Test_addDefaultHOME(t *testing.T) {
	tests := []struct {
		name        string
		user        string
		mockUser    *user.User
		lookupError error
		initial     []string
		expected    []string
	}{
		{
			name: "HOME already set",
			user: "",
			initial: []string{
				"HOME=/something",
				"PATH=/something/else",
			},
			expected: []string{
				"HOME=/something",
				"PATH=/something/else",
			},
		},
		{
			name: "HOME not set and user not set",
			user: "",
			initial: []string{
				"PATH=/something/else",
			},
			expected: []string{
				"PATH=/something/else",
				"HOME=/root",
			},
		},
		{
			name: "HOME not set and user and homedir for the user set",
			user: "www-add",
			mockUser: &user.User{
				Username: "www-add",
				HomeDir:  "/home/some-other",
			},
			initial: []string{
				"PATH=/something/else",
			},
			expected: []string{
				"PATH=/something/else",
				"HOME=/home/some-other",
			},
		},
		{
			name: "USER is set using the UID",
			user: "1000",
			mockUser: &user.User{
				Username: "1000",
				HomeDir:  "/",
			},
			initial: []string{
				"PATH=/something/else",
			},
			expected: []string{
				"PATH=/something/else",
				"HOME=/",
			},
		},
		{
			name: "HOME not set and user is set to root",
			user: "root",
			mockUser: &user.User{
				Username: "root",
			},
			initial: []string{
				"PATH=/something/else",
			},
			expected: []string{
				"PATH=/something/else",
				"HOME=/root",
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			original := userLookup
			userLookup = func(_ string) (*user.User, error) { return test.mockUser, test.lookupError }
			defer func() {
				userLookup = original
			}()
			actual, err := addDefaultHOME(test.user, test.initial)
			testutil.CheckErrorAndDeepEqual(t, false, err, test.expected, actual)
		})
	}
}

func TestSetWorkDirIfExists(t *testing.T) {
	testDir := t.TempDir()
	testutil.CheckDeepEqual(t, testDir, setWorkDirIfExists(testDir))
	testutil.CheckDeepEqual(t, "", setWorkDirIfExists("doesnot-exists"))
}

func TestRunCommandWithFlags_TmpfsMount(t *testing.T) {
	previous := kConfig.FF.RunMountTmpfs
	kConfig.FF.RunMountTmpfs = true
	t.Cleanup(func() { kConfig.FF.RunMountTmpfs = previous })
	tmpDir := t.TempDir()
	originalSwapDir := kConfig.KanikoSwapDir
	kConfig.KanikoSwapDir = filepath.Join(tmpDir, "swap")
	defer func() {
		kConfig.KanikoSwapDir = originalSwapDir
	}()

	targetPath := filepath.Join(tmpDir, "tmpfs_target")

	// Pre-create target directory with a file to test existing target swap & restoration
	if err := os.MkdirAll(targetPath, 0o755); err != nil {
		t.Fatalf("failed to create target dir: %v", err)
	}
	existingFilePath := filepath.Join(targetPath, "existing.txt")
	if err := os.WriteFile(existingFilePath, []byte("pre-existing content"), 0o644); err != nil {
		t.Fatalf("failed to write existing file: %v", err)
	}

	dockerfileSnippet := "RUN --mount=type=tmpfs,target=" + targetPath + " echo 'hello tmpfs' > " + filepath.Join(targetPath, "newfile.txt")
	res, err := parser.Parse(strings.NewReader(dockerfileSnippet))
	if err != nil {
		t.Fatalf("failed to parse Dockerfile snippet: %v", err)
	}
	inst, err := instructions.ParseInstruction(res.AST.Children[0])
	if err != nil {
		t.Fatalf("failed to parse instruction: %v", err)
	}
	cmdRun, ok := inst.(*instructions.RunCommand)
	if !ok {
		t.Fatalf("expected *instructions.RunCommand, got %T", inst)
	}

	cfg := &v1.Config{}
	buildArgs := dockerfile.NewBuildArgs([]string{})
	fileContext := util.FileContext{Root: tmpDir}

	err = runCommandWithFlags(cfg, buildArgs, cmdRun, fileContext, nil)
	if err != nil {
		t.Fatalf("runCommandWithFlags returned error: %v", err)
	}

	// Verify that the pre-existing file content is restored after RUN execution
	content, err := os.ReadFile(existingFilePath)
	if err != nil {
		t.Fatalf("failed to read restored existing file: %v", err)
	}
	if string(content) != "pre-existing content" {
		t.Errorf("expected pre-existing content %q, got %q", "pre-existing content", string(content))
	}

	// Verify that newfile.txt created inside tmpfs mount was cleaned up / discarded
	newFilePath := filepath.Join(targetPath, "newfile.txt")
	if _, err := os.Stat(newFilePath); !os.IsNotExist(err) {
		t.Errorf("expected newfile.txt to be discarded after RUN command, but it exists")
	}
}

func TestRunCommandWithFlags_TmpfsMount_NonExistentTarget(t *testing.T) {
	previous := kConfig.FF.RunMountTmpfs
	kConfig.FF.RunMountTmpfs = true
	t.Cleanup(func() { kConfig.FF.RunMountTmpfs = previous })
	tmpDir := t.TempDir()
	targetPath := filepath.Join(tmpDir, "new_dir", "tmpfs_target")

	dockerfileSnippet := "RUN --mount=type=tmpfs,target=" + targetPath + " echo 'hello tmpfs' > " + filepath.Join(targetPath, "newfile.txt")
	res, err := parser.Parse(strings.NewReader(dockerfileSnippet))
	if err != nil {
		t.Fatalf("failed to parse Dockerfile snippet: %v", err)
	}
	inst, err := instructions.ParseInstruction(res.AST.Children[0])
	if err != nil {
		t.Fatalf("failed to parse instruction: %v", err)
	}
	cmdRun, ok := inst.(*instructions.RunCommand)
	if !ok {
		t.Fatalf("expected *instructions.RunCommand, got %T", inst)
	}

	cfg := &v1.Config{}
	buildArgs := dockerfile.NewBuildArgs([]string{})
	fileContext := util.FileContext{Root: tmpDir}

	err = runCommandWithFlags(cfg, buildArgs, cmdRun, fileContext, nil)
	if err != nil {
		t.Fatalf("runCommandWithFlags returned error: %v", err)
	}

	// Verify target path created by ensureDir was cleaned up after RUN
	if _, err := os.Stat(targetPath); !os.IsNotExist(err) {
		t.Errorf("expected targetPath %s to be cleaned up, but it exists", targetPath)
	}
}

func parseTestRunCommand(t *testing.T, snippet string) *instructions.RunCommand {
	t.Helper()
	res, err := parser.Parse(strings.NewReader(snippet))
	if err != nil {
		t.Fatalf("failed to parse Dockerfile snippet: %v", err)
	}
	inst, err := instructions.ParseInstruction(res.AST.Children[0])
	if err != nil {
		t.Fatalf("failed to parse instruction: %v", err)
	}
	cmdRun, ok := inst.(*instructions.RunCommand)
	if !ok {
		t.Fatalf("expected *instructions.RunCommand, got %T", inst)
	}
	return cmdRun
}

func TestRunNetworkMode(t *testing.T) {
	tests := map[string]instructions.NetworkMode{
		"RUN echo hi":                   instructions.NetworkDefault,
		"RUN --network=default echo hi": instructions.NetworkDefault,
		"RUN --network=none echo hi":    instructions.NetworkNone,
		"RUN --network=host echo hi":    instructions.NetworkHost,
	}
	for snippet, want := range tests {
		t.Run(snippet, func(t *testing.T) {
			if got := runNetworkMode(parseTestRunCommand(t, snippet)); got != want {
				t.Errorf("runNetworkMode() = %q, want %q", got, want)
			}
		})
	}
	// Hand-built commands have no parser state; runNetworkMode must not call GetNetwork.
	if got := runNetworkMode(&instructions.RunCommand{}); got != instructions.NetworkDefault {
		t.Errorf("runNetworkMode(empty) = %q, want %q", got, instructions.NetworkDefault)
	}
}

// The vendored parser validates the literal mode, so --network=$MODE fails at parse time
// and never reaches the cache key or the runner as an expanded value.
func TestRunNetworkModeVariableIsRejected(t *testing.T) {
	res, err := parser.Parse(strings.NewReader("RUN --network=$MODE echo hi"))
	if err != nil {
		t.Fatalf("failed to parse Dockerfile snippet: %v", err)
	}
	if _, err := instructions.ParseInstruction(res.AST.Children[0]); err == nil {
		t.Fatal("expected a variable network mode to be rejected at parse time")
	}
}

func TestWarnUnsupportedRunFlags(t *testing.T) {
	tests := []struct {
		name     string
		snippet  string
		flag     bool
		wantWarn bool
	}{
		{"flag off none warns", "RUN --network=none echo hi", false, true},
		{"flag off default warns", "RUN --network=default echo hi", false, true},
		{"flag on none is quiet", "RUN --network=none echo hi", true, false},
		{"flag on default is quiet", "RUN --network=default echo hi", true, false},
		{"flag on host warns", "RUN --network=host echo hi", true, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			previous := kConfig.FF.RunNetworkNone
			kConfig.FF.RunNetworkNone = test.flag
			t.Cleanup(func() { kConfig.FF.RunNetworkNone = previous })

			cmdRun := parseTestRunCommand(t, test.snippet)
			var output bytes.Buffer
			previousOutput := logrus.StandardLogger().Out
			logrus.SetOutput(&output)
			t.Cleanup(func() { logrus.SetOutput(previousOutput) })

			warnUnsupportedRunFlags(cmdRun, runNetworkMode(cmdRun))
			if got := strings.Contains(output.String(), "#969"); got != test.wantWarn {
				t.Errorf("warning emitted = %v, want %v; output: %s", got, test.wantWarn, output.String())
			}
		})
	}
}

func TestRunnerCommand(t *testing.T) {
	direct := []string{"/bin/sh", "-c", "true"}

	t.Run("flag off runs command directly", func(t *testing.T) {
		previous := kConfig.FF.RunNetworkNone
		kConfig.FF.RunNetworkNone = false
		t.Cleanup(func() { kConfig.FF.RunNetworkNone = previous })

		cmd, err := runnerCommand(direct, instructions.NetworkNone)
		if err != nil {
			t.Fatal(err)
		}
		if cmd.Path != direct[0] || strings.Join(cmd.Args, " ") != strings.Join(direct, " ") {
			t.Errorf("runnerCommand() = %q %q, want %q", cmd.Path, cmd.Args, direct)
		}
	})

	t.Run("flag on default runs command directly", func(t *testing.T) {
		previous := kConfig.FF.RunNetworkNone
		kConfig.FF.RunNetworkNone = true
		t.Cleanup(func() { kConfig.FF.RunNetworkNone = previous })

		cmd, err := runnerCommand(direct, instructions.NetworkDefault)
		if err != nil {
			t.Fatal(err)
		}
		if cmd.Path != direct[0] {
			t.Errorf("runnerCommand() path = %q, want %q", cmd.Path, direct[0])
		}
	})

	t.Run("flag on host runs command directly", func(t *testing.T) {
		previous := kConfig.FF.RunNetworkNone
		kConfig.FF.RunNetworkNone = true
		t.Cleanup(func() { kConfig.FF.RunNetworkNone = previous })

		cmd, err := runnerCommand(direct, instructions.NetworkHost)
		if err != nil {
			t.Fatal(err)
		}
		if cmd.Path != direct[0] {
			t.Errorf("runnerCommand() path = %q, want %q", cmd.Path, direct[0])
		}
	})

	t.Run("flag on none runs through the helper", func(t *testing.T) {
		previous := kConfig.FF.RunNetworkNone
		kConfig.FF.RunNetworkNone = true
		t.Cleanup(func() { kConfig.FF.RunNetworkNone = previous })

		cmd, err := runnerCommand(direct, instructions.NetworkNone)
		if err != nil {
			t.Fatal(err)
		}
		want := append([]string{"/proc/self/exe", seccomp.RunnerArg, string(seccomp.ProfileNetworkNone), direct[0]}, direct...)
		if cmd.Path != "/proc/self/exe" || strings.Join(cmd.Args, " ") != strings.Join(want, " ") {
			t.Errorf("runnerCommand() = %q %q, want %q", cmd.Path, cmd.Args, want)
		}
	})

	t.Run("bare command is resolved for the helper", func(t *testing.T) {
		previous := kConfig.FF.RunNetworkNone
		kConfig.FF.RunNetworkNone = true
		t.Cleanup(func() { kConfig.FF.RunNetworkNone = previous })

		cmd, err := runnerCommand([]string{"sh", "-c", "true"}, instructions.NetworkNone)
		if err != nil {
			t.Fatal(err)
		}
		if len(cmd.Args) != 7 || !filepath.IsAbs(cmd.Args[3]) || cmd.Args[4] != "sh" {
			t.Errorf("runnerCommand() args = %q, want an absolute path at args[3] and argv[0] sh at args[4]", cmd.Args)
		}
	})

	t.Run("relative command keeps its path", func(t *testing.T) {
		previous := kConfig.FF.RunNetworkNone
		kConfig.FF.RunNetworkNone = true
		t.Cleanup(func() { kConfig.FF.RunNetworkNone = previous })

		cmd, err := runnerCommand([]string{"./tool", "arg"}, instructions.NetworkNone)
		if err != nil {
			t.Fatal(err)
		}
		if len(cmd.Args) != 6 || cmd.Args[3] != "./tool" || cmd.Args[4] != "./tool" {
			t.Errorf("runnerCommand() args = %q, want ./tool at args[3] and args[4]", cmd.Args)
		}
	})

	t.Run("missing bare command is an error", func(t *testing.T) {
		previous := kConfig.FF.RunNetworkNone
		kConfig.FF.RunNetworkNone = true
		t.Cleanup(func() { kConfig.FF.RunNetworkNone = previous })

		_, err := runnerCommand([]string{"kaniko-no-such-command-for-seccomp-test"}, instructions.NetworkNone)
		if err == nil {
			t.Fatal("expected an error for a missing command")
		}
	})
}
