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
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const gitServerToken = "s3cret"

type gitServer struct {
	// http is for docker, whose daemon does not trust the certificate
	http   *httptest.Server
	https  *httptest.Server
	caCert string
	commit string
}

func startGitServer(dir string) (*gitServer, error) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return nil, err
	}
	repo := filepath.Join(dir, "repo.git")
	var commit string
	for _, args := range [][]string{
		{"init", "--bare", "-b", "main", repo},
		{"--git-dir", repo, "config", "uploadpack.allowAnySHA1InWant", "true"},
		{"--git-dir", repo, "--work-tree", "..", "add", "."},
		{"--git-dir", repo, "--work-tree", "..", "commit", "-q", "-m", "integration"},
		// the default branch differs from every other ref, so a build of the wrong ref fails the image comparison
		{"--git-dir", repo, "--work-tree", "..", "rm", "-q", "--cached", "context/bar/baz"},
		{"--git-dir", repo, "--work-tree", "..", "commit", "-q", "-m", "tip"},
		{"--git-dir", repo, "tag", "v1", "main~"},
		{"--git-dir", repo, "branch", "dev", "main~"},
		{"--git-dir", repo, "rev-parse", "main~"},
	} {
		cmd := exec.Command(gitPath, args...)
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_AUTHOR_NAME=kaniko", "GIT_AUTHOR_EMAIL=kaniko@example.com",
			"GIT_COMMITTER_NAME=kaniko", "GIT_COMMITTER_EMAIL=kaniko@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("git %v: %w\n%s", args, err, out)
		}
		commit = strings.TrimSpace(string(out))
	}

	backend := func(root string) http.Handler {
		return &cgi.Handler{
			Path: gitPath,
			Root: root,
			Args: []string{"http-backend"},
			Env:  []string{"GIT_PROJECT_ROOT=" + dir, "GIT_HTTP_EXPORT_ALL=1"},
		}
	}
	private := backend("/private")
	mux := http.NewServeMux()
	mux.Handle("/public/", backend("/public"))
	mux.HandleFunc("/private/", func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		if (user != gitServerToken || pass != "") && (user != "oauth2" || pass != gitServerToken) {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		private.ServeHTTP(w, r)
	})

	https := httptest.NewTLSServer(mux)
	caCert := filepath.Join(dir, "ca.crt")
	err = os.WriteFile(caCert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: https.Certificate().Raw}), 0o644)
	if err != nil {
		https.Close()
		return nil, err
	}
	return &gitServer{http: httptest.NewServer(mux), https: https, caCert: caCert, commit: commit}, nil
}

func (s *gitServer) Close() {
	s.http.Close()
	s.https.Close()
}

func (s *gitServer) dockerContext(ref string) string {
	return s.http.URL + "/public/repo.git" + ref
}

func (s *gitServer) kanikoFlags() []string {
	return []string{"-v", s.caCert + ":/kaniko/ssl/certs/test-git-ca.crt:ro"}
}

func (s *gitServer) kanikoContext(visibility, ref string) string {
	return "git://" + strings.TrimPrefix(s.https.URL, "https://") + "/" + visibility + "/repo.git" + ref
}
