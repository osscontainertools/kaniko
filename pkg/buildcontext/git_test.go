//go:build git

/*
Copyright 2020 Google LLC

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

package buildcontext

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/osscontainertools/kaniko/testutil"
)

func TestGetGitPullMethod(t *testing.T) {
	tests := []struct {
		testName string
		setEnv   func() string
	}{
		{
			testName: "noEnv",
			setEnv: func() (expectedValue string) {
				return gitPullMethodHTTPS
			},
		},
		{
			testName: "emptyEnv",
			setEnv: func() (expectedValue string) {
				_ = os.Setenv(gitPullMethodEnvKey, "")
				return gitPullMethodHTTPS
			},
		},
		{
			testName: "httpEnv",
			setEnv: func() (expectedValue string) {
				err := os.Setenv(gitPullMethodEnvKey, gitPullMethodHTTP)
				if nil != err {
					return gitPullMethodHTTPS
				} else {
					return gitPullMethodHTTP
				}
			},
		},
		{
			testName: "httpsEnv",
			setEnv: func() (expectedValue string) {
				_ = os.Setenv(gitPullMethodEnvKey, gitPullMethodHTTPS)
				return gitPullMethodHTTPS
			},
		},
		{
			testName: "unknownEnv",
			setEnv: func() (expectedValue string) {
				_ = os.Setenv(gitPullMethodEnvKey, "unknown")
				return gitPullMethodHTTPS
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.testName, func(t *testing.T) {
			expectedValue := tt.setEnv()
			testutil.CheckDeepEqual(t, expectedValue, getGitPullMethod())
		})
	}
}

func TestGetGitAuth(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		files   map[string]string // _FILE env key to file contents
		missing string            // _FILE env key pointing at a missing file
		want    transport.AuthMethod
		wantErr bool
	}{
		{name: "noEnv", want: nil},
		{name: "emptyEnv", env: map[string]string{"GIT_USERNAME": "", "GIT_PASSWORD": ""}, want: nil},
		{
			name: "withUsername",
			env:  map[string]string{"GIT_USERNAME": "foo"},
			want: &http.BasicAuth{Username: "foo"},
		},
		{
			name: "withPassword",
			env:  map[string]string{"GIT_PASSWORD": "super-secret-password-1234"},
			want: &http.BasicAuth{Password: "super-secret-password-1234"},
		},
		{
			name: "withUsernamePassword",
			env:  map[string]string{"GIT_USERNAME": "foo", "GIT_PASSWORD": "super-secret-password-1234"},
			want: &http.BasicAuth{Username: "foo", Password: "super-secret-password-1234"},
		},
		{
			name: "withToken",
			env:  map[string]string{"GIT_TOKEN": "some-other-token"},
			want: &http.BasicAuth{Username: "some-other-token"},
		},
		{
			name: "withTokenUsernamePassword",
			env:  map[string]string{"GIT_USERNAME": "foo-user", "GIT_PASSWORD": "some-password-12345", "GIT_TOKEN": "some-token-45678"},
			want: &http.BasicAuth{Username: "some-token-45678"},
		},
		{
			name:  "withTokenFile",
			env:   map[string]string{"GIT_USERNAME": "foo-user"},
			files: map[string]string{"GIT_TOKEN_FILE": "  file-token\n"},
			want:  &http.BasicAuth{Username: "file-token"},
		},
		{
			name:  "withUsernamePasswordFile",
			env:   map[string]string{"GIT_USERNAME": "oauth2"},
			files: map[string]string{"GIT_PASSWORD_FILE": "file-password\n"},
			want:  &http.BasicAuth{Username: "oauth2", Password: "file-password"},
		},
		{
			name:  "withTokenFilePasswordFile",
			files: map[string]string{"GIT_TOKEN_FILE": "file-token", "GIT_PASSWORD_FILE": "file-password"},
			want:  &http.BasicAuth{Username: "file-token"},
		},
		{
			name:    "withTokenAndTokenFile",
			env:     map[string]string{"GIT_TOKEN": "env-token"},
			files:   map[string]string{"GIT_TOKEN_FILE": "file-token"},
			wantErr: true,
		},
		{
			name:    "withPasswordAndPasswordFile",
			env:     map[string]string{"GIT_PASSWORD": "env-password"},
			files:   map[string]string{"GIT_PASSWORD_FILE": "file-password"},
			wantErr: true,
		},
		{
			name:    "withMissingTokenFile",
			missing: "GIT_TOKEN_FILE",
			wantErr: true,
		},
		{
			name:    "withEmptyPasswordFile",
			files:   map[string]string{"GIT_PASSWORD_FILE": " \t\n "},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, key := range []string{"GIT_USERNAME", "GIT_PASSWORD", "GIT_TOKEN", "GIT_PASSWORD_FILE", "GIT_TOKEN_FILE"} {
				t.Setenv(key, tt.env[key])
			}
			dir := t.TempDir()
			for key, contents := range tt.files {
				path := filepath.Join(dir, key)
				if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
					t.Fatal(err)
				}
				t.Setenv(key, path)
			}
			if tt.missing != "" {
				t.Setenv(tt.missing, filepath.Join(dir, "does-not-exist"))
			}

			got, err := getGitAuth()
			if tt.wantErr {
				if err == nil {
					t.Fatal("getGitAuth() error = nil, want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("getGitAuth() unexpected error: %v", err)
			}
			testutil.CheckDeepEqual(t, tt.want, got)
		})
	}
}
