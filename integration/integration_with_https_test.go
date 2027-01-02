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
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestHTTPSBuildcontext(t *testing.T) {
	t.Parallel()

	// scripts/setup-tls-registry-creds.sh issues this certificate for 127.0.0.2
	caCert := os.Getenv("TLS_REGISTRY_CERT")
	if caCert == "" {
		t.Fatal("TLS_REGISTRY_CERT not set")
	}
	cert, err := tls.LoadX509KeyPair(caCert, filepath.Join(filepath.Dir(caCert), "tls.key"))
	if err != nil {
		t.Fatalf("load TLS keypair: %v", err)
	}

	tarPath := filepath.Join(t.TempDir(), "context.tar.gz")
	tarCmd := exec.Command("tar", "-czf", tarPath, "Dockerfile_test_run_2")
	tarCmd.Dir = dockerfilesPath
	out, err := tarCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("tar: %v\n%s", err, out)
	}

	listener, err := net.Listen("tcp", "127.0.0.2:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, tarPath)
		}),
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}},
	}
	go func() { _ = srv.ServeTLS(listener, "", "") }()
	defer srv.Close()

	// the docker daemon does not trust the certificate, so it gets the tarball on stdin
	f, err := os.Open(tarPath)
	if err != nil {
		t.Fatalf("open tarball: %v", err)
	}
	defer f.Close()
	dockerImage := GetDockerImage(config.imageRepo, "Dockerfile_test_https")
	dockerCmd := exec.Command("docker", "build", "--push",
		"-f", "Dockerfile_test_run_2", "-t", dockerImage, "-")
	dockerCmd.Stdin = f
	out, err = RunCommandWithoutTest(dockerCmd)
	if err != nil {
		t.Fatalf("docker build failed: %v\n%s", err, out)
	}

	kanikoImage := GetKanikoImage(config.imageRepo, "Dockerfile_test_https")
	dockerRunFlags := []string{"run", "--net=host", "-v", caCert + ":/kaniko/ssl/certs/test-server-ca.crt:ro"}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	dockerRunFlags = append(dockerRunFlags, ExecutorImage,
		"-c", fmt.Sprintf("https://%s/context.tar.gz", listener.Addr()),
		"-f", "Dockerfile_test_run_2",
		"-d", kanikoImage)
	out, err = RunCommandWithoutTest(exec.Command("docker", dockerRunFlags...))
	if err != nil {
		t.Fatalf("kaniko build failed: %v\n%s", err, out)
	}

	diffoci(t, dockerImage, kanikoImage, "--semantic", "--extra-ignore-file-content")
}
