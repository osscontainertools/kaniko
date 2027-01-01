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
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/osscontainertools/kaniko/pkg/config"
)

// the server never answers an upload before its body
func TestProbeUploadWindow(t *testing.T) {
	tests := []struct {
		description string
		window      int
		connWindow  int
		timeout     time.Duration
		expected    int64
	}{
		{description: "no response before the body", window: 65536, timeout: time.Second, expected: 65536},
		{description: "large window is not waited out", window: 2 << 20, connWindow: 4 << 20, timeout: time.Minute, expected: 2 << 20},
		{description: "small connection window", window: 2 << 20, connWindow: 65535, timeout: time.Second, expected: 65535},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			previous := uploadWindowProbeTimeout
			uploadWindowProbeTimeout = test.timeout
			defer func() { uploadWindowProbeTimeout = previous }()
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPatch {
					<-r.Context().Done()
				}
			}))
			// go-containerregistry uses plain http for 127.0.0.1 and localhost
			listener, err := net.Listen("tcp", "127.0.0.2:0")
			if err != nil {
				t.Fatal(err)
			}
			server.Listener.Close()
			server.Listener = listener
			server.EnableHTTP2 = true
			server.Config.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: test.window, MaxReceiveBufferPerConnection: test.connWindow}
			server.StartTLS()
			defer server.Close()

			repo, err := name.NewRepository(listener.Addr().String() + "/some/image")
			if err != nil {
				t.Fatal(err)
			}
			opts := config.RegistryOptions{SkipTLSVerify: true}

			start := time.Now()
			window, err := ProbeUploadWindow(opts, repo, authn.NewMultiKeychain())
			if elapsed := time.Since(start); elapsed > 30*time.Second {
				t.Errorf("probe waited out its deadline, took %s", elapsed)
			}
			if err != nil {
				t.Fatal(err)
			}
			if window != test.expected {
				t.Errorf("expected window %d, got %d", test.expected, window)
			}
		})
	}
}
