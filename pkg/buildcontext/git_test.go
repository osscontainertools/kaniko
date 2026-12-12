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
	type envVars struct {
		username string
		password string
		token    string
	}

	tests := []struct {
		name        string
		opts        BuildOptions
		env         envVars
		fileContent *string
		missingFile bool
		want        transport.AuthMethod
		wantErr     bool
	}{
		// Env-only cases (rows 4-6): behaviour is unchanged when neither new
		// flag is set.
		{name: "noEnv", want: nil},
		{name: "emptyUsernameEnv", env: envVars{username: ""}, want: nil},
		{name: "emptyPasswordEnv", env: envVars{password: ""}, want: nil},
		{name: "emptyEnv", want: nil},
		{
			name: "withUsername",
			env:  envVars{username: "foo"},
			want: &http.BasicAuth{Username: "foo"},
		},
		{
			name: "withPassword",
			env:  envVars{password: "super-secret-password-1234"},
			want: &http.BasicAuth{Password: "super-secret-password-1234"},
		},
		{
			name: "withUsernamePassword",
			env:  envVars{username: "foo", password: "super-secret-password-1234"},
			want: &http.BasicAuth{Username: "foo", Password: "super-secret-password-1234"},
		},
		{
			name: "withToken",
			env:  envVars{token: "some-other-token"},
			want: &http.BasicAuth{Username: "some-other-token"},
		},
		{
			name: "withTokenUsernamePassword",
			env:  envVars{username: "foo-user", password: "some-password-12345", token: "some-token-45678"},
			want: &http.BasicAuth{Username: "some-token-45678"},
		},

		// File token cases (rows 1-2).
		{
			name:        "fileOnly",
			fileContent: new("file-token\n"),
			want:        &http.BasicAuth{Username: "file-token"},
		},
		{
			name:        "fileWithFlagUser",
			opts:        BuildOptions{GitTokenUser: "oauth2"},
			fileContent: new("file-token\n"),
			want:        &http.BasicAuth{Username: "oauth2", Password: "file-token"},
		},
		{
			name:        "fileWithEnvUsername",
			env:         envVars{username: "env-user"},
			fileContent: new("  file-token  \n"),
			want:        &http.BasicAuth{Username: "env-user", Password: "file-token"},
		},
		{
			name:        "fileOverridesTokenAndPassword",
			env:         envVars{password: "env-password", token: "env-token"},
			fileContent: new("file-token"),
			want:        &http.BasicAuth{Username: "file-token"},
		},
		{
			name:        "fileWithEnvUsernameAndPassword",
			env:         envVars{username: "env-user", password: "env-password"},
			fileContent: new("file-token"),
			want:        &http.BasicAuth{Username: "env-user", Password: "file-token"},
		},
		{
			name:        "fileWithFlagUserAndEnvUsername",
			opts:        BuildOptions{GitTokenUser: "flag-user"},
			env:         envVars{username: "env-user"},
			fileContent: new("file-token"),
			want:        &http.BasicAuth{Username: "flag-user", Password: "file-token"},
		},
		{
			name:        "fileMissing",
			missingFile: true,
			wantErr:     true,
		},
		{
			name:        "fileWhitespaceOnly",
			fileContent: new(" \t\n "),
			wantErr:     true,
		},

		// --git-token-user without a token file (rows 3-5).
		{
			name: "flagUserWithToken",
			opts: BuildOptions{GitTokenUser: "flag-user"},
			env:  envVars{token: "env-token"},
			want: &http.BasicAuth{Username: "flag-user", Password: "env-token"},
		},
		{
			name: "flagUserWithPassword",
			opts: BuildOptions{GitTokenUser: "flag-user"},
			env:  envVars{password: "env-password"},
			want: &http.BasicAuth{Username: "flag-user", Password: "env-password"},
		},
		{
			name: "flagUserOnly",
			opts: BuildOptions{GitTokenUser: "flag-user"},
			want: &http.BasicAuth{Username: "flag-user"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// t.Setenv restores the environment after the subtest; setting empty
			// values also overrides anything inherited from the parent process.
			t.Setenv(gitAuthUsernameEnvKey, tt.env.username)
			t.Setenv(gitAuthPasswordEnvKey, tt.env.password)
			t.Setenv(gitAuthTokenEnvKey, tt.env.token)

			switch {
			case tt.missingFile:
				tt.opts.GitTokenFile = filepath.Join(t.TempDir(), "does-not-exist")
			case tt.fileContent != nil:
				path := filepath.Join(t.TempDir(), "token")
				if err := os.WriteFile(path, []byte(*tt.fileContent), 0o600); err != nil {
					t.Fatalf("writing token file: %v", err)
				}
				tt.opts.GitTokenFile = path
			}

			got, err := getGitAuth(tt.opts)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("getGitAuth() error = nil, want an error")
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
