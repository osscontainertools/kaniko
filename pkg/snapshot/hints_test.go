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

package snapshot

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCacheEnvRules(t *testing.T) {
	tests := []struct {
		name    string
		env     []string
		workdir string
		want    []string
	}{
		{name: "unset", env: []string{"PATH=/usr/bin"}},
		{name: "empty", env: []string{"PIP_CACHE_DIR="}},
		{name: "absolute", env: []string{"PIP_CACHE_DIR=/var/cache/pip"}, want: []string{"/var/cache/pip/"}},
		{name: "relative to workdir", env: []string{"UV_CACHE_DIR=../var/cache/uv"}, workdir: "/app", want: []string{"/var/cache/uv/"}},
		{name: "last value wins", env: []string{"GOCACHE=/a", "GOCACHE=/b"}, want: []string{"/b/"}},
		{name: "cache inside the home", env: []string{"CARGO_HOME=/opt/cargo"}, want: []string{"/opt/cargo/registry/", "/opt/cargo/git/"}},
		{name: "default path keeps its rule", env: []string{"PIP_CACHE_DIR=/root/.cache/pip", "CARGO_HOME=/usr/local/cargo"}, want: []string{"/usr/local/cargo/git/"}},
		{name: "root", env: []string{"PIP_CACHE_DIR=/"}},
		{name: "same target twice", env: []string{"NPM_CONFIG_CACHE=/var/toolcache", "npm_config_cache=/var/toolcache/"}, want: []string{"/var/toolcache/"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, r := range cacheEnvRules(tt.env, tt.workdir) {
				got = append(got, r.dir)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCacheEnvRulesSymlink(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	actual := filepath.Join(tmp, "actual")
	if err := os.Mkdir(actual, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tmp, "cache")
	if err := os.Symlink(actual, link); err != nil {
		t.Fatal(err)
	}
	rules := cacheEnvRules([]string{"PIP_CACHE_DIR=" + link}, "/")
	if len(rules) != 1 || rules[0].dir != actual+"/" {
		t.Fatalf("got %v, want one rule for %s/", rules, actual)
	}
	want := "use RUN --mount=type=cache,target=" + link + " or remove it in the same RUN"
	if rules[0].advice[SourceRun] != want {
		t.Errorf("got %q, want %q", rules[0].advice[SourceRun], want)
	}
}

func TestCacheEnvRulesSymlinkDotDot(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(tmp, "tool", "sub")
	pip := filepath.Join(tmp, "tool", "pip")
	for _, d := range []string{sub, pip} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(sub, link); err != nil {
		t.Fatal(err)
	}
	rules := cacheEnvRules([]string{"PIP_CACHE_DIR=link/../pip"}, tmp)
	if len(rules) != 1 || rules[0].dir != pip+"/" {
		t.Fatalf("got %v, want one rule for %s/", rules, pip)
	}
}

func TestCacheEnvRulesAdvice(t *testing.T) {
	rules := cacheEnvRules([]string{"PIP_CACHE_DIR=/var/cache/pip"}, "/")
	want := "use RUN --mount=type=cache,target=/var/cache/pip or remove it in the same RUN"
	if rules[0].advice[SourceRun] != want {
		t.Errorf("got %q, want %q", rules[0].advice[SourceRun], want)
	}
	if rules[0].advice[SourceContext] != cacheAdvice[SourceContext] {
		t.Errorf("got %q, want %q", rules[0].advice[SourceContext], cacheAdvice[SourceContext])
	}
}
