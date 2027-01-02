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

package integration

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHTTPVersion(t *testing.T) {
	registry, err := url.Parse("http://localhost:5000")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		description string
		flags       []string
		window      int
		connWindow  int
		holdProbe   bool
		basicAuth   bool
		warning     bool
		proto       string
	}{
		{description: "auto with a small window", flags: []string{"--http-version=auto"}, window: 64 << 10, warning: true, proto: "HTTP/1.1"},
		{description: "auto with a small window and a server that waits for the body", flags: []string{"--http-version=auto"}, window: 64 << 10, holdProbe: true, warning: true, proto: "HTTP/1.1"},
		{description: "auto with a small connection window", flags: []string{"--http-version=auto"}, window: 2 << 20, connWindow: 65535, warning: true, proto: "HTTP/1.1"},
		{description: "auto with a small window behind basic auth", flags: []string{"--http-version=auto"}, window: 64 << 10, basicAuth: true, warning: true, proto: "HTTP/1.1"},
		{description: "auto with a large window", flags: []string{"--http-version=auto"}, window: 2 << 20, connWindow: 4 << 20, holdProbe: true, proto: "HTTP/2.0"},
		{description: "2 with a small window", flags: []string{"--http-version=2"}, window: 64 << 10, proto: "HTTP/2.0"},
		{description: "feature flag with a small window", window: 64 << 10, warning: true, proto: "HTTP/1.1"},
	}

	for i, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			var mu sync.Mutex
			uploads := map[string]string{}
			probeHeld := make(chan time.Duration, 1)
			proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
				r.SetURL(registry)
				// the registry builds upload locations from these
				r.Out.Host = r.In.Host
				r.SetXForwarded()
			}}
			credentials := base64.StdEncoding.EncodeToString([]byte("kaniko:secret"))
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if test.basicAuth && r.Header.Get("Authorization") != "Basic "+credentials {
					w.Header().Set("WWW-Authenticate", `Basic realm="registry"`)
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				// the probe patches the all-zero upload
				probe := strings.HasSuffix(r.URL.Path, "/00000000-0000-0000-0000-000000000000")
				if probe && test.holdProbe {
					start := time.Now()
					<-r.Context().Done()
					probeHeld <- time.Since(start)
					return
				}
				data := r.Method == http.MethodPatch || r.Method == http.MethodPut
				if data && !probe && strings.Contains(r.URL.Path, "/blobs/uploads/") {
					mu.Lock()
					uploads[r.Method+" "+r.URL.Path] = r.Proto
					mu.Unlock()
				}
				proxy.ServeHTTP(w, r)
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
			addr := listener.Addr().String()

			// blobs the registry already has are not uploaded
			contextDir := t.TempDir()
			content := fmt.Sprintf("%s %d", t.Name(), time.Now().UnixNano())
			for name, data := range map[string]string{"Dockerfile": "FROM scratch\nCOPY content /\n", "content": content} {
				err = os.WriteFile(filepath.Join(contextDir, name), []byte(data), 0o644)
				if err != nil {
					t.Fatal(err)
				}
			}

			dockerRunFlags := []string{"run", "--rm", "--net=host", "-v", contextDir + ":/workspace:ro"}
			dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
			dockerRunFlags = append(dockerRunFlags, "-e", "FF_KANIKO_DISABLE_HTTP2=0", "-e", "FF_KANIKO_PROBE_UPLOAD_WINDOW=1")
			dockerRunFlags = addCoverageFlags(dockerRunFlags)
			if test.basicAuth {
				dockerConfig := filepath.Join(t.TempDir(), "config.json")
				err = os.WriteFile(dockerConfig, fmt.Appendf(nil, `{"auths":{%q:{"auth":%q}}}`, addr, credentials), 0o644)
				if err != nil {
					t.Fatal(err)
				}
				dockerRunFlags = append(dockerRunFlags, "-v", dockerConfig+":/kaniko/.docker/config.json:ro")
			}
			dockerRunFlags = append(dockerRunFlags, ExecutorImage,
				"-c", "/workspace",
				"-f", "/workspace/Dockerfile",
				"-d", fmt.Sprintf("%s/http-version-%d", addr, i),
				"--skip-tls-verify-registry", addr)
			dockerRunFlags = append(dockerRunFlags, test.flags...)
			out, err := RunCommandWithoutTest(exec.Command("docker", dockerRunFlags...))
			t.Logf("%s", out)
			if err != nil {
				t.Fatal(err)
			}

			warning := strings.Contains(string(out), "of HTTP/2 upload window")
			if warning != test.warning {
				t.Errorf("expected upload window warning to be %t", test.warning)
			}
			if test.holdProbe {
				select {
				case held := <-probeHeld:
					// a small window is only known once the 5s probe timeout passes
					if !test.warning && held > 3*time.Second {
						t.Errorf("probe waited out a large window, held for %s", held)
					}
				case <-time.After(10 * time.Second):
					t.Error("no probe recorded")
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if len(uploads) == 0 {
				t.Error("no blob uploads recorded")
			}
			for request, proto := range uploads {
				if proto != test.proto {
					t.Errorf("expected %s, got %s for %s", test.proto, proto, request)
				}
			}
		})
	}
}
