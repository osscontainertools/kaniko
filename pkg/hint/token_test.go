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

package hint

import "testing"

// Credentials are split so the repository never holds a complete one.
const (
	gh          = "ghp" + "_"
	ghRandom    = "3ClSkgLv3iyNGctYU0i1vLfUVXDahWURXvZS"
	npm         = "npm" + "_"
	npmRandom   = "e5tL7LuakMqum8xEAOTeboI3pLo4RKCIWbTw"
	placeholder = "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
	password    = "Zq8vT2mK" + "9xLw4Rb7"
	pemBegin    = "-----BEGIN " + "PRIVATE KEY-----"
	pemEnd      = "-----END " + "PRIVATE KEY-----"
	pemBody     = "MIIEvQIBADANBgkq" + "\n" + "hkiG9w0BAQEFAASC"
)

func TestRedactTokens(t *testing.T) {
	tests := []struct{ in, want string }{
		{"ARG TOKEN=" + gh + ghRandom, "ARG TOKEN=" + gh + "***"},
		{"RUN curl -H \"Bearer " + gh + ghRandom + "\" x", "RUN curl -H \"Bearer " + gh + "***\" x"},
		{"a=" + gh + ghRandom + " b=" + npm + npmRandom, "a=" + gh + "*** b=" + npm + "***"},
		{"ENV PLACEHOLDER=" + gh + placeholder, "ENV PLACEHOLDER=" + gh + placeholder},
		{"RUN echo hello", "RUN echo hello"},
		{"ARG AUTH=prefix_" + gh + ghRandom, "ARG AUTH=prefix_" + gh + "***"},
		{"DB=postgres://app:" + password + "@db:5432/app", "DB=postgres://app:***@db:5432/app"},
		{"RUN git clone https://oauth2:" + password + "@gitlab.com/g/r.git", "RUN git clone https://oauth2:***@gitlab.com/g/r.git"},
		{"HTTP_PROXY=http://u:" + password + "@proxy:3128", "HTTP_PROXY=http://u:***@proxy:3128"},
		{"RUN git clone https://" + gh + ghRandom + ":x@github.com/o/r.git", "RUN git clone https://" + gh + "***:x@github.com/o/r.git"},
		{"RUN git clone https://" + gh + ghRandom + ":" + password + "@github.com/o/r.git", "RUN git clone https://" + gh + "***:***@github.com/o/r.git"},
		{"HTTP_PROXY=http://u:x@" + password + "@proxy:3128", "HTTP_PROXY=http://u:***@proxy:3128"},
		{"DB=postgres://app:password@db:5432/app", "DB=postgres://app:password@db:5432/app"},
		{"DB=postgres://app:${DB_PASS}@db:5432/app", "DB=postgres://app:${DB_PASS}@db:5432/app"},
		{"FROM localhost:5000/busybox@sha256:abc", "FROM localhost:5000/busybox@sha256:abc"},
		{"KEY=" + pemBegin + "\n" + pemBody + "\n" + pemEnd, "KEY=" + pemBegin + "***" + pemEnd},
	}
	for _, tt := range tests {
		if got := RedactTokens(tt.in); got != tt.want {
			t.Errorf("RedactTokens(%q) = %q, want %q", tt.in, got, tt.want)
		}
		if got, want := ContainsToken(tt.in), tt.in != tt.want; got != want {
			t.Errorf("ContainsToken(%q) = %v, want %v", tt.in, got, want)
		}
	}
}

func TestIsSecretValue(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"", false},
		{"x", false},
		{"password", false},
		{"REDACTED", false},
		{"${DOCKER_PASSWORD}", false},
		{"$TOKEN", false},
		{"<your-access-token>", false},
		{"your-token-here", false},
		{"my-secret-password", false},
		{password, true},
		{gh + ghRandom, true},
		{"eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJhZG1pbiJ9", true},
	}
	for _, tt := range tests {
		got := IsSecretValue(tt.in)
		if got != tt.want {
			t.Errorf("IsSecretValue(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
