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

type fixedKeychain struct{ auth authn.Authenticator }

func (k fixedKeychain) Resolve(authn.Resource) (authn.Authenticator, error) {
	return k.auth, nil
}

func TestProbeUploadWindow(t *testing.T) {
	tests := []struct {
		description string
		http2       bool
		window      int
		connWindow  int
		silent      bool
		basicAuth   string // password the registry asks for
		password    string // password kaniko has
		timeout     time.Duration
		expected    int64
		unknown     bool
	}{
		{description: "small window", http2: true, window: 65536, expected: 65536},
		{description: "no response before the body", http2: true, window: 65536, silent: true, timeout: time.Second, expected: 65536},
		{description: "large window is not waited out", http2: true, window: 2 << 20, connWindow: 4 << 20, silent: true, timeout: time.Minute, expected: 2 << 20},
		{description: "small connection window", http2: true, window: 2 << 20, connWindow: 65535, silent: true, timeout: time.Second, expected: 65535},
		{description: "default window", http2: true, expected: 1 << 20},
		{description: "credentials accepted", http2: true, window: 65536, basicAuth: "secret", password: "secret", expected: 65536},
		{description: "credentials rejected", http2: true, window: 65536, basicAuth: "secret", password: "wrong", unknown: true},
		{description: "http/1.1 only", unknown: true},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			if test.timeout != 0 {
				previous := uploadWindowProbeTimeout
				uploadWindowProbeTimeout = test.timeout
				defer func() { uploadWindowProbeTimeout = previous }()
			}
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, password, _ := r.BasicAuth()
				if test.basicAuth != "" && password != test.basicAuth {
					w.Header().Set("WWW-Authenticate", `Basic realm="registry"`)
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				if r.Method != http.MethodPatch {
					return
				}
				if test.silent {
					<-r.Context().Done()
					return
				}
				w.WriteHeader(http.StatusNotFound)
			}))
			// go-containerregistry uses plain http for 127.0.0.1 and localhost
			listener, err := net.Listen("tcp", "127.0.0.2:0")
			if err != nil {
				t.Fatal(err)
			}
			server.Listener.Close()
			server.Listener = listener
			server.EnableHTTP2 = test.http2
			server.Config.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: test.window, MaxReceiveBufferPerConnection: test.connWindow}
			server.StartTLS()
			defer server.Close()

			repo, err := name.NewRepository(listener.Addr().String() + "/some/image")
			if err != nil {
				t.Fatal(err)
			}
			opts := config.RegistryOptions{SkipTLSVerify: true}

			keychain := authn.NewMultiKeychain()
			if test.password != "" {
				keychain = fixedKeychain{&authn.Basic{Username: "kaniko", Password: test.password}}
			}

			start := time.Now()
			window, err := ProbeUploadWindow(opts, repo, keychain)
			if elapsed := time.Since(start); elapsed > 30*time.Second {
				t.Errorf("probe waited out its deadline, took %s", elapsed)
			}
			if test.unknown != (err != nil) {
				t.Fatalf("expected unknown window to be %t, got error %v", test.unknown, err)
			}
			if window != test.expected {
				t.Errorf("expected window %d, got %d", test.expected, window)
			}
		})
	}
}
