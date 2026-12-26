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
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/osscontainertools/kaniko/pkg/config"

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

func TestResolveSourceContextLocalSubPath(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("flag=%t", enabled), func(t *testing.T) {
			prev := config.FF.LocalContextSubPath
			config.FF.LocalContextSubPath = enabled
			t.Cleanup(func() { config.FF.LocalContextSubPath = prev })

			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
			opts := &config.KanikoOptions{SrcContext: root, ContextSubPath: "sub"}
			if err := resolveSourceContext(opts); err != nil {
				t.Fatal(err)
			}
			expected := root
			if enabled {
				expected = filepath.Join(root, "sub")
			}
			testutil.CheckDeepEqual(t, expected, opts.SrcContext)
		})
	}
}

func TestResolveSourceContextLocalSubPathBelowFile(t *testing.T) {
	prev := config.FF.LocalContextSubPath
	config.FF.LocalContextSubPath = true
	t.Cleanup(func() { config.FF.LocalContextSubPath = prev })

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := &config.KanikoOptions{SrcContext: root, ContextSubPath: "file/child"}
	if err := resolveSourceContext(opts); err == nil {
		t.Fatalf("expected an error for a sub-path below a regular file, got SrcContext %q", opts.SrcContext)
	}
}
