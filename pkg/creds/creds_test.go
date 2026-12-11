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

package creds

import (
	"os"
	"sync"
	"testing"

	"github.com/docker/cli/cli/config/configfile"
)

var dockerAuthConfigs = []struct {
	name   string
	raw    string
	usable bool
}{
	{"auth entry", `{"auths":{"registry.example.com":{"auth":"dXNlcjpwYXNz"}}}`, true},
	{"password with colon", `{"auths":{"registry.example.com":{"auth":"dXNlcjpwYTpzcw=="}}}`, true},
	{"no auths", `{}`, true},
	{"whitespace", " \n", true},
	{"username and password", `{"auths":{"registry.example.com":{"username":"u","password":"p"}}}`, false},
	{"missing auth", `{"auths":{"registry.example.com":{}}}`, false},
	{"invalid base64", `{"auths":{"registry.example.com":{"auth":"!!"}}}`, false},
	{"no colon", `{"auths":{"registry.example.com":{"auth":"dXNlcg=="}}}`, false},
	{"empty user", `{"auths":{"registry.example.com":{"auth":"OnBhc3M="}}}`, false},
	{"unknown top-level field", `{"auths":{},"credsStore":"desktop"}`, false},
	{"two objects", `{"auths":{}} {"auths":{}}`, false},
	{"malformed", `{"auths":`, false},
}

func TestCheckDockerAuthConfig(t *testing.T) {
	for _, tc := range dockerAuthConfigs {
		t.Run(tc.name, func(t *testing.T) {
			err := checkDockerAuthConfig(tc.raw)
			if (err == nil) != tc.usable {
				t.Errorf("checkDockerAuthConfig(%q) = %v, want usable %v", tc.raw, err, tc.usable)
			}
		})
	}
}

// the check has to agree with the docker/cli parser it stands in for
func TestCheckDockerAuthConfigMatchesDockerCLI(t *testing.T) {
	for _, tc := range dockerAuthConfigs {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DOCKER_AUTH_CONFIG", tc.raw)
			stderr := captureStderr(t)
			_, err := configfile.New("").GetAuthConfig("registry.example.com")
			if err != nil {
				t.Fatal(err)
			}
			rejected := stderr() != ""
			if rejected == tc.usable {
				t.Errorf("docker/cli rejected %q: %v, want usable %v", tc.raw, rejected, tc.usable)
			}
		})
	}
}

func TestDockerAuthConfigStaysInEnvironment(t *testing.T) {
	raw := `{"auths":{"registry.example.com":{"username":"u","password":"p"}}}`
	t.Setenv("DOCKER_AUTH_CONFIG", raw)
	DockerAuthConfigUnusable = sync.OnceValue(dockerAuthConfigUnusable)
	if !DockerAuthConfigUnusable() {
		t.Fatal("expected the username/password form to be unusable")
	}
	if got := os.Getenv("DOCKER_AUTH_CONFIG"); got != raw {
		t.Errorf("DOCKER_AUTH_CONFIG = %q, a --secret must still read %q", got, raw)
	}
}
