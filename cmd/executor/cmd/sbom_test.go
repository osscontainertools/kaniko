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

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/sbom"
)

func TestValidateSBOMFlags(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "syft")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	restore := sbom.BinaryPath
	t.Cleanup(func() { sbom.BinaryPath = restore })
	sbom.BinaryPath = func(string) string { return binary }

	tests := []struct {
		name string
		opts config.KanikoOptions
		want string
	}{
		{name: "sbom defaults to spdx", opts: config.KanikoOptions{SBOM: true}},
		{name: "explicit spdx", opts: config.KanikoOptions{SBOM: true, SBOMFormat: "spdx-json"}},
		{name: "cyclonedx", opts: config.KanikoOptions{SBOM: true, SBOMFormat: "cyclonedx-json"}},
		{name: "sbom file", opts: config.KanikoOptions{SBOM: true, SBOMFile: "/tmp/sbom.json"}},
		{name: "sbom with provenance", opts: config.KanikoOptions{SBOM: true, Provenance: true}},
		{name: "dryrun needs no scanner", opts: config.KanikoOptions{SBOM: true, Dryrun: true}},
		{name: "format without sbom", opts: config.KanikoOptions{SBOMFormat: "spdx-json"}, want: "--sbom-format requires --sbom"},
		{name: "file without sbom", opts: config.KanikoOptions{SBOMFile: "/tmp/sbom.json"}, want: "--sbom-file requires --sbom"},
		{name: "unknown format", opts: config.KanikoOptions{SBOM: true, SBOMFormat: "spdx"}, want: "unsupported --sbom-format"},
		{name: "index without attestation", opts: config.KanikoOptions{IndexFile: "/tmp/index.json"}, want: "--index-file requires --provenance or --sbom"},
		{name: "tar without index", opts: config.KanikoOptions{SBOM: true, TarPath: "/tmp/image.tar"}, want: "--tar-path with --provenance or --sbom requires --index-file"},
		{name: "no push tar", opts: config.KanikoOptions{SBOM: true, NoPush: true, TarPath: "/tmp/image.tar", IndexFile: "/tmp/index.json"}, want: "--provenance or --sbom with --no-push stores the attestation only in --oci-layout-path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateOutputFlags(&tt.opts)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestValidateSBOMRequiresAlpineCI(t *testing.T) {
	restore := sbom.BinaryPath
	t.Cleanup(func() { sbom.BinaryPath = restore })
	sbom.BinaryPath = func(string) string { return filepath.Join(t.TempDir(), "missing") }

	err := validateOutputFlags(&config.KanikoOptions{SBOM: true})
	if err == nil || !strings.Contains(err.Error(), "only supported in the executor:alpine-ci image") {
		t.Fatalf("error = %v, want the unsupported image message", err)
	}
}

func TestSBOMFlags(t *testing.T) {
	for _, name := range []string{"sbom", "sbom-format", "sbom-file"} {
		if RootCmd.Flags().Lookup(name) == nil {
			t.Errorf("--%s is not registered", name)
		}
	}
	for _, name := range []string{"sbom-generator", "sbom-opt"} {
		if RootCmd.Flags().Lookup(name) != nil {
			t.Errorf("--%s should not be registered", name)
		}
	}
}

func TestMoveKanikoDirUpdatesEffectiveDirectory(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	target := filepath.Join(root, "target")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	restoreDir := config.KanikoDir
	restoreEnv, hadEnv := os.LookupEnv("KANIKO_DIR")
	t.Cleanup(func() {
		config.SetKanikoDir(restoreDir)
		if hadEnv {
			_ = os.Setenv("KANIKO_DIR", restoreEnv)
		} else {
			_ = os.Unsetenv("KANIKO_DIR")
		}
	})

	if err := moveKanikoDir(src, target); err != nil {
		t.Fatal(err)
	}
	if config.KanikoDir != target {
		t.Fatalf("config.KanikoDir = %q, want %q", config.KanikoDir, target)
	}
	if got := os.Getenv("KANIKO_DIR"); got != target {
		t.Fatalf("KANIKO_DIR = %q, want %q", got, target)
	}
}
