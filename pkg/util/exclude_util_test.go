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

package util

import (
	"testing"
)

func TestExcludeMatcher_Excludes(t *testing.T) {
	tests := []struct {
		name     string
		patterns []string
		path     string
		want     bool
	}{
		{
			name:     "no patterns",
			patterns: []string{},
			path:     "test.log",
			want:     false,
		},
		{
			name:     "simple extension match",
			patterns: []string{"*.log"},
			path:     "test.log",
			want:     true,
		},
		{
			name:     "simple extension no match",
			patterns: []string{"*.log"},
			path:     "test.txt",
			want:     false,
		},
		{
			name:     "directory pattern",
			patterns: []string{"build/"},
			path:     "build/output",
			want:     true,
		},
		{
			name:     "directory pattern root",
			patterns: []string{"build/"},
			path:     "build",
			want:     true,
		},
		{
			name:     "wildcard directory",
			patterns: []string{"**/node_modules"},
			path:     "src/node_modules/pkg",
			want:     true,
		},
		{
			name:     "multiple patterns",
			patterns: []string{"*.log", "*.tmp", "build/"},
			path:     "debug.log",
			want:     true,
		},
		{
			name:     "multiple patterns no match",
			patterns: []string{"*.log", "*.tmp", "build/"},
			path:     "output.txt",
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matcher, err := NewExcludeMatcher(tt.patterns)
			if err != nil {
				t.Fatalf("NewExcludeMatcher failed: %v", err)
			}
			got := matcher.Excludes(tt.path)
			if got != tt.want {
				t.Errorf("Excludes(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestExcludeMatcher_ExcludesOrParentMatches(t *testing.T) {
	tests := []struct {
		name     string
		patterns []string
		path     string
		want     bool
	}{
		{
			name:     "no patterns",
			patterns: []string{},
			path:     "test.log",
			want:     false,
		},
		{
			name:     "parent directory excluded",
			patterns: []string{"build"},
			path:     "build/output/file.o",
			want:     true,
		},
		{
			name:     "exact path excluded",
			patterns: []string{"build"},
			path:     "build",
			want:     true,
		},
		{
			name:     "sibling not excluded",
			patterns: []string{"build"},
			path:     "src/main.go",
			want:     false,
		},
		{
			name:     "nested parent excluded",
			patterns: []string{"dist/cache"},
			path:     "dist/cache/node_modules/lib.js",
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matcher, err := NewExcludeMatcher(tt.patterns)
			if err != nil {
				t.Fatalf("NewExcludeMatcher failed: %v", err)
			}
			got := matcher.ExcludesOrParentMatches(tt.path)
			if got != tt.want {
				t.Errorf("ExcludesOrParentMatches(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestResolveExcludePatterns(t *testing.T) {
	tests := []struct {
		name     string
		patterns []string
		envs     []string
		want     []string
		wantErr  bool
	}{
		{
			name:     "no patterns",
			patterns: []string{},
			envs:     []string{},
			want:     []string{},
			wantErr:  false,
		},
		{
			name:     "patterns without env vars",
			patterns: []string{"*.log", "build/"},
			envs:     []string{},
			want:     []string{"*.log", "build/"},
			wantErr:  false,
		},
		{
			name:     "patterns with env var substitution",
			patterns: []string{"$TMPDIR/*.log"},
			envs:     []string{"TMPDIR=/tmp"},
			want:     []string{"/tmp/*.log"},
			wantErr:  false,
		},
		{
			name:     "multiple env vars",
			patterns: []string{"$BUILD_DIR/*.o", "$TEST_DIR/**"},
			envs:     []string{"BUILD_DIR=build", "TEST_DIR=test"},
			want:     []string{"build/*.o", "test/**"},
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveExcludePatterns(tt.patterns, tt.envs)
			if (err != nil) != tt.wantErr {
				t.Errorf("ResolveExcludePatterns error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !slicesEqual(got, tt.want) {
				t.Errorf("ResolveExcludePatterns got %v, want %v", got, tt.want)
			}
		})
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
