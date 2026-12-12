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
	"os"
	"path/filepath"
	"testing"

	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/osscontainertools/kaniko/testutil"
)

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

func TestResolveGitTokenFile(t *testing.T) {
	t.Run("token file is added to the ignore list", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "token")
		if err := os.WriteFile(path, []byte("token"), 0o600); err != nil {
			t.Fatalf("writing token file: %v", err)
		}

		abs, err := resolveGitTokenFile(path)
		if err != nil {
			t.Fatalf("resolveGitTokenFile() unexpected error: %v", err)
		}
		if !filepath.IsAbs(abs) {
			t.Fatalf("resolveGitTokenFile() = %q, want an absolute path", abs)
		}

		if err := util.InitIgnoreList(); err != nil {
			t.Fatalf("InitIgnoreList() error: %v", err)
		}
		if !util.CheckIgnoreList(abs) {
			t.Errorf("CheckIgnoreList(%q) = false, want true", abs)
		}
		if !util.IsInIgnoreList(abs) {
			t.Errorf("IsInIgnoreList(%q) = false, want true", abs)
		}
	})

	t.Run("missing file is ignored without error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "does-not-exist")

		abs, err := resolveGitTokenFile(path)
		if err != nil {
			t.Fatalf("resolveGitTokenFile() unexpected error: %v", err)
		}

		if err := util.InitIgnoreList(); err != nil {
			t.Fatalf("InitIgnoreList() error: %v", err)
		}
		if !util.CheckIgnoreList(abs) {
			t.Errorf("CheckIgnoreList(%q) = false, want true", abs)
		}
	})

	t.Run("resolved symlink target is added to the ignore list", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "target")
		if err := os.WriteFile(target, []byte("token"), 0o600); err != nil {
			t.Fatalf("writing token file: %v", err)
		}
		link := filepath.Join(dir, "link")
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("cannot create symlink: %v", err)
		}

		if _, err := resolveGitTokenFile(link); err != nil {
			t.Fatalf("resolveGitTokenFile() unexpected error: %v", err)
		}

		if err := util.InitIgnoreList(); err != nil {
			t.Fatalf("InitIgnoreList() error: %v", err)
		}
		if !util.CheckIgnoreList(target) {
			t.Errorf("CheckIgnoreList(%q) = false, want true", target)
		}
	})
}
