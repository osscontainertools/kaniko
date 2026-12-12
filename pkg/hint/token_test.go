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

// The prefix is split off so the repository never holds a complete token.
const (
	gh          = "ghp" + "_"
	ghRandom    = "3ClSkgLv3iyNGctYU0i1vLfUVXDahWURXvZS"
	npm         = "npm" + "_"
	npmRandom   = "e5tL7LuakMqum8xEAOTeboI3pLo4RKCIWbTw"
	placeholder = "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
)

func TestRedactTokens(t *testing.T) {
	tests := []struct{ in, want string }{
		{"ARG TOKEN=" + gh + ghRandom, "ARG TOKEN=" + gh + "***"},
		{"RUN curl -H \"Bearer " + gh + ghRandom + "\" x", "RUN curl -H \"Bearer " + gh + "***\" x"},
		{"a=" + gh + ghRandom + " b=" + npm + npmRandom, "a=" + gh + "*** b=" + npm + "***"},
		{"ENV PLACEHOLDER=" + gh + placeholder, "ENV PLACEHOLDER=" + gh + placeholder},
		{"RUN echo hello", "RUN echo hello"},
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
