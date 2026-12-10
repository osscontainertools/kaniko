package creds

import "testing"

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
		{"auth form ok", `{"auths":{"registry.example":{"auth":"dXNlcjpwYXNz"}}}`, false},
		{"username/password rejected", `{"auths":{"registry.example":{"username":"u","password":"p"}}}`, true},
		{"missing auth rejected", `{"auths":{"registry.example":{}}}`, true},
		{"bad base64 rejected", `{"auths":{"registry.example":{"auth":"!!!not-base64!!!"}}}`, true},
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
