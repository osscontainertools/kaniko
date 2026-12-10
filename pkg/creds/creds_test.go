package creds

import (
	"os"
	"strings"
	"testing"
)

// Regression tests for #1678: GitLab-Runner-style username/password
// DOCKER_AUTH_CONFIG must be judged unusable (once, via logrus), while
// the docker/cli-accepted `auth` form passes untouched.
func TestParseDockerAuthConfig(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{"empty is ok", ``, false},
		{"json whitespace is ok", " \t\r\n", false},
		{"nbsp only rejected", "\u00a0", true},
		{"nbsp before json rejected", "\u00a0{\"auths\":{}}", true},
		{"auth form ok", `{"auths":{"registry.example":{"auth":"dXNlcjpwYXNz"}}}`, false},
		{"username/password rejected", `{"auths":{"registry.example":{"username":"u","password":"p"}}}`, true},
		{"missing auth rejected", `{"auths":{"registry.example":{}}}`, true},
		{"bad base64 rejected", `{"auths":{"registry.example":{"auth":"!!!not-base64!!!"}}}`, true},
		{"no separator rejected", `{"auths":{"registry.example":{"auth":"dXNlcg=="}}}`, true},        // "user"
		{"empty user rejected", `{"auths":{"registry.example":{"auth":"OnBhc3M="}}}`, true},          // ":pass"
		{"password with colon ok", `{"auths":{"registry.example":{"auth":"dXNlcjpwYTpzcw=="}}}`, false}, // "user:pa:ss"
		{"unknown top-level field rejected", `{"auths":{},"bogus":1}`, true},
		{"two objects rejected", `{"auths":{}} {"auths":{}}`, true},
		{"malformed json rejected", `{"auths":`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := parseDockerAuthConfig(tt.raw)
			if tt.wantErr && err == nil {
				t.Fatalf("expected error for %q, got nil", tt.raw)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("expected ok for %q, got %v", tt.raw, err)
			}
		})
	}
}

// TestValidateDockerAuthConfigEnv is the integration regression (#1678
// review): an unusable DOCKER_AUTH_CONFIG is unset for the process (so
// vendored docker/cli stops re-printing per lookup), a usable one stays.
func TestValidateDockerAuthConfigEnv(t *testing.T) {
	const key = "DOCKER_AUTH_CONFIG"
	restore := func(old string, had bool) {
		if had {
			_ = os.Setenv(key, old)
		} else {
			_ = os.Unsetenv(key)
		}
	}
	old, had := os.LookupEnv(key)
	defer restore(old, had)

	t.Run("unusable username/password form is unset", func(t *testing.T) {
		_ = os.Setenv(key, `{"auths":{"registry.example":{"username":"u","password":"p"}}}`)
		validateDockerAuthConfig()
		if _, present := os.LookupEnv(key); present {
			t.Fatal("expected DOCKER_AUTH_CONFIG to be unset")
		}
	})

	t.Run("usable auth form stays set", func(t *testing.T) {
		_ = os.Setenv(key, `{"auths":{"registry.example":{"auth":"dXNlcjpwYXNz"}}}`)
		validateDockerAuthConfig()
		got, present := os.LookupEnv(key)
		if !present || !strings.Contains(got, `"auth"`) {
			t.Fatalf("expected DOCKER_AUTH_CONFIG to stay set, got present=%v value=%q", present, got)
		}
	})
}
