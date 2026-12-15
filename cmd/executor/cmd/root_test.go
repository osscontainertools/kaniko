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

package cmd

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/osscontainertools/kaniko/pkg/constants"

	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/sbom"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/osscontainertools/kaniko/testutil"
)

func TestRelocatedDryRunCleanup(t *testing.T) {
	if os.Getenv("KANIKO_TEST_RELOCATED_CLEANUP") == "1" {
		testRelocatedDryRunCleanup(t)
		return
	}

	for _, mode := range []string{"environment", "flag", "relative-flag", "flag-at-executable"} {
		t.Run(mode, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestRelocatedDryRunCleanup$")
			cmd.Env = append(os.Environ(),
				"KANIKO_TEST_RELOCATED_CLEANUP=1",
				"KANIKO_TEST_RELOCATION_MODE="+mode,
				"KANIKO_TEST_RELOCATION_ROOT="+t.TempDir(),
			)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("relocated dry run failed: %v\n%s", err, output)
			}
		})
	}
}

func testRelocatedDryRunCleanup(t *testing.T) {
	root := os.Getenv("KANIKO_TEST_RELOCATION_ROOT")
	src := filepath.Join(root, "original")
	target := filepath.Join(root, "relocated")
	workspace := filepath.Join(root, "workspace")
	for _, dir := range []string{src, workspace} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"stages", "deps", "layers", "buildcontext", "swap", "buildcontexts"} {
		if err := os.MkdirAll(filepath.Join(src, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "syft"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dockerfile := filepath.Join(workspace, "Dockerfile")
	if err := os.WriteFile(dockerfile, []byte("FROM scratch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(workspace, "secret")
	if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	config.KanikoExeDir = src
	config.KanikoSecretsBeforeDir = filepath.Join(src, "secrets") + "/"
	envDir := target
	switch os.Getenv("KANIKO_TEST_RELOCATION_MODE") {
	case "flag", "relative-flag", "flag-at-executable":
		envDir = filepath.Join(root, "environment-target")
		opts.KanikoDir = target
		if os.Getenv("KANIKO_TEST_RELOCATION_MODE") == "relative-flag" {
			if err := os.Chdir(root); err != nil {
				t.Fatal(err)
			}
			opts.KanikoDir = "relocated/"
		}
		if os.Getenv("KANIKO_TEST_RELOCATION_MODE") == "flag-at-executable" {
			target = src
			opts.KanikoDir = target
		}
	}
	config.SetKanikoDir(envDir)
	t.Setenv("KANIKO_DIR", envDir)
	opts.NoPush = true
	opts.Dryrun = true
	opts.Cleanup = true
	opts.SrcContext = workspace
	opts.DockerfilePath = dockerfile
	opts.Secrets = config.SecretOptions{"test": {Type: "file", Src: secret}}
	force = true

	if err := runBuild(opts); err != nil {
		t.Fatal(err)
	}
	if config.KanikoDir != target || os.Getenv("KANIKO_DIR") != target {
		t.Fatalf("effective directory = %q, KANIKO_DIR = %q, want %q", config.KanikoDir, os.Getenv("KANIKO_DIR"), target)
	}
	if got := opts.Secrets["test"].Src; got != filepath.Join(target, "secrets", "test") {
		t.Errorf("secret path = %q, want path under %q", got, target)
	}
	for _, entry := range []struct {
		name string
		path string
	}{
		{"Dockerfile", config.DockerfilePath},
		{"stages", config.KanikoIntermediateStagesDir},
		{"deps", config.KanikoInterStageDepsDir},
		{"layers", config.KanikoLayersDir},
		{"buildcontext", config.BuildContextDir},
		{"secrets", config.KanikoSecretsDir},
		{"swap", config.KanikoSwapDir},
		{"buildcontexts", config.KanikoBuildContextsDir},
	} {
		want := filepath.Join(target, entry.name)
		if filepath.Clean(entry.path) != want {
			t.Errorf("cleanup path = %q, want %q", entry.path, want)
		}
		if _, err := os.Stat(want); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("cleanup path %q still exists or cannot be checked: %v", want, err)
		}
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("relocated root was removed: %v", err)
	}
	if _, err := os.Stat(dockerfile); err != nil {
		t.Errorf("source Dockerfile was removed: %v", err)
	}
	if got := util.IgnoreList()[0].Path; got != target {
		t.Errorf("ignored Kaniko directory = %q, want %q", got, target)
	}
	if !sbom.Available() {
		t.Error("scanner was not found in the effective Kaniko directory")
	}
}

func TestRelocatedCleanupSafeguards(t *testing.T) {
	if mode := os.Getenv("KANIKO_TEST_CLEANUP_GUARD"); mode != "" {
		root := os.Getenv("KANIKO_TEST_CLEANUP_ROOT")
		config.RootDir = filepath.Join(root, "root")
		config.SetKanikoDir(filepath.Join(root, "kaniko"))
		config.DockerfilePath = filepath.Join(root, mode)
		if err := config.Cleanup(); err != nil {
			t.Fatal(err)
		}
		return
	}

	for _, mode := range []string{"root", "kaniko", "outside"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range []string{"root", "kaniko", "outside"} {
				if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestRelocatedCleanupSafeguards$")
			cmd.Env = append(os.Environ(), "KANIKO_TEST_CLEANUP_GUARD="+mode, "KANIKO_TEST_CLEANUP_ROOT="+root)
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), "refusing to remove") {
				t.Fatalf("cleanup did not reject %s: %v\n%s", mode, err, output)
			}
			if _, err := os.Stat(filepath.Join(root, mode)); err != nil {
				t.Fatalf("protected path %s was removed: %v", mode, err)
			}
		})
	}
}

func TestSkipPath(t *testing.T) {
	tests := []struct {
		description string
		path        string
		expected    bool
	}{
		{
			description: "path is a http url",
			path:        "http://test",
			expected:    true,
		},
		{
			description: "path is a https url",
			path:        "https://test",
			expected:    true,
		},
		{
			description: "path is a empty",
			path:        "",
			expected:    true,
		},
		{
			description: "path is already abs",
			path:        "/tmp/test",
			expected:    true,
		},
		{
			description: "path is relative",
			path:        ".././test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			testutil.CheckDeepEqual(t, tt.expected, shdSkip(tt.path))
		})
	}
}

func TestEffectiveSourceContextPrecedence(t *testing.T) {
	tests := []struct {
		name       string
		srcContext string
		bucket     string
		want       string
	}{
		{
			name:       "local context takes precedence over bucket",
			srcContext: "/workspace",
			bucket:     "other-bucket",
			want:       "/workspace",
		},
		{
			name:       "bucket takes precedence over remote context",
			srcContext: "https://example.com/context.tar.gz",
			bucket:     "gs://bucket",
			want:       "gs://bucket",
		},
		{
			name:       "plain bucket defaults to GCS",
			srcContext: "https://example.com/context.tar.gz",
			bucket:     "bucket",
			want:       constants.GCSBuildContextPrefix + "bucket",
		},
		{
			name:       "remote context is used when bucket is empty",
			srcContext: "https://example.com/context.tar.gz",
			want:       "https://example.com/context.tar.gz",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := effectiveSourceContext(tt.srcContext, tt.bucket); got != tt.want {
				t.Fatalf("effectiveSourceContext() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveSourceContextRecordsEffectiveBucket(t *testing.T) {
	previousInputPolicyFlag := config.FF.InputPolicy
	config.FF.InputPolicy = true
	t.Cleanup(func() { config.FF.InputPolicy = previousInputPolicyFlag })

	bucketPath := t.TempDir()
	bucketContext := constants.LocalDirBuildContextPrefix + bucketPath
	opts := &config.KanikoOptions{
		SrcContext: "https://example.com/context.tar.gz",
		Bucket:     bucketContext,
	}
	if err := resolveSourceContext(opts); err != nil {
		t.Fatal(err)
	}
	if opts.InputContext != bucketContext {
		t.Fatalf("InputContext = %q, want bucket context %q", opts.InputContext, bucketContext)
	}
	if opts.SrcContext != bucketPath {
		t.Fatalf("SrcContext = %q, want unpacked bucket context %q", opts.SrcContext, bucketPath)
	}
}

func TestIsURL(t *testing.T) {
	tests := []struct {
		description string
		path        string
		expected    bool
	}{
		{
			description: "path is a http url",
			path:        "http://test",
			expected:    true,
		},
		{
			description: "path is a https url",
			path:        "https://test",
			expected:    true,
		},
		{
			description: "path is a empty",
			path:        "",
		},
		{
			description: "path is already abs",
			path:        "/tmp/test",
		},
		{
			description: "path is relative",
			path:        ".././test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			testutil.CheckDeepEqual(t, tt.expected, util.IsURL(tt.path))
		})
	}
}
