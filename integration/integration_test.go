/*
Copyright 2018 Google LLC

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
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/docker/cli/cli/config/configfile"
	"github.com/docker/cli/cli/config/types"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	ggcrtypes "github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/osscontainertools/kaniko/pkg/provenance"
	"github.com/osscontainertools/kaniko/testutil"
)

var (
	config         *integrationTestConfig
	imageBuilder   *DockerFileBuilder
	allDockerfiles []string
	gitContexts    *gitServer
)

const (
	integrationPath = "integration"
	dockerfilesPath = "dockerfiles"
)

// can be removed once buildkit releases this fix
// https://github.com/moby/buildkit/issues/6712
var imageChecks = map[string]func(*testing.T, string){
	"Dockerfile_test_issue_mz334": func(t *testing.T, kanikoImage string) {
		t.Helper()
		// inspect reads the daemon, the build only pushed to the registry
		out, err := exec.Command("docker", "pull", kanikoImage).CombinedOutput()
		if err != nil {
			t.Errorf("docker pull: %v %s", err, out)
			return
		}
		out, err = exec.Command("docker", "inspect", "--format", `{{index .Config.Labels "from"}}`, kanikoImage).Output()
		if err != nil {
			t.Errorf("docker inspect: %v", err)
			return
		}
		// final stage is based on first; if second's LABEL mutated first's shared map the value is "second"
		if got, want := strings.TrimSpace(string(out)), "first"; got != want {
			t.Errorf("final stage label 'from': got %q, want %q (shallow-copy corruption from second stage)", got, want)
		}
	},
	"Dockerfile_test_issue_mz1559_scratch": func(t *testing.T, kanikoImage string) {
		t.Helper()
		ref, err := name.ParseReference(kanikoImage, name.WeakValidation)
		if err != nil {
			t.Errorf("parse %s: %v", kanikoImage, err)
			return
		}
		img, err := remote.Image(ref)
		if err != nil {
			t.Errorf("fetch %s: %v", kanikoImage, err)
			return
		}
		cfg, err := img.ConfigFile()
		if err != nil {
			t.Errorf("config of %s: %v", kanikoImage, err)
			return
		}
		if cfg.Architecture != crossCompileArch {
			t.Errorf("architecture: got %q, want %q", cfg.Architecture, crossCompileArch)
		}
	},
	"Dockerfile_test_issue_mz1713": func(t *testing.T, kanikoImage string) {
		t.Helper()
		base, err := getImage(config.mz1713BaseImage)
		if err != nil {
			t.Fatalf("getImage %s: %v", config.mz1713BaseImage, err)
		}
		built, err := getImage(kanikoImage)
		if err != nil {
			t.Fatalf("getImage %s: %v", kanikoImage, err)
		}
		baseManifest, err := base.Manifest()
		if err != nil {
			t.Fatalf("manifest of %s: %v", config.mz1713BaseImage, err)
		}
		builtManifest, err := built.Manifest()
		if err != nil {
			t.Fatalf("manifest of %s: %v", kanikoImage, err)
		}
		if baseManifest.Config.MediaType != ggcrtypes.MediaType("application/octet-stream") {
			t.Fatalf("base config media type: got %q, want application/octet-stream", baseManifest.Config.MediaType)
		}
		got, want := len(builtManifest.Layers), len(baseManifest.Layers)+1
		if got != want {
			t.Errorf("output layers: got %d, want %d", got, want)
		}
		if builtManifest.Config.Digest == baseManifest.Config.Digest {
			t.Error("output config digest is unchanged from the base")
		}
		if builtManifest.Config.MediaType != ggcrtypes.DockerConfigJSON && builtManifest.Config.MediaType != ggcrtypes.OCIConfigJSON {
			t.Errorf("output config media type: got %q, want an image config type", builtManifest.Config.MediaType)
		}

		baseConfig, err := base.ConfigFile()
		if err != nil {
			t.Fatalf("config of %s: %v", config.mz1713BaseImage, err)
		}
		builtConfig, err := built.ConfigFile()
		if err != nil {
			t.Fatalf("config of %s: %v", kanikoImage, err)
		}
		got, want = len(builtConfig.RootFS.DiffIDs), len(builtManifest.Layers)
		if got != want {
			t.Errorf("config diff_ids: got %d, want %d", got, want)
		}
		if len(builtConfig.History) <= len(baseConfig.History) {
			t.Errorf("config history: got %d entries, want more than base's %d", len(builtConfig.History), len(baseConfig.History))
		}
		env := false
		for _, entry := range builtConfig.Config.Env {
			env = env || entry == "MZ1713=fixed"
		}
		if !env {
			t.Errorf("ENV missing from config: %v", builtConfig.Config.Env)
		}
		var history strings.Builder
		for _, entry := range builtConfig.History {
			history.WriteString(entry.CreatedBy)
			history.WriteString("\n")
		}
		if !strings.Contains(history.String(), "echo mz1713") {
			t.Errorf("history missing the RUN command: %s", history.String())
		}

		out, err := exec.Command("docker", "pull", kanikoImage).CombinedOutput()
		if err != nil {
			t.Fatalf("docker pull %s: %v\n%s", kanikoImage, err, out)
		}
		out, err = exec.Command("docker", "run", "--rm", kanikoImage, "cat", "/hello").CombinedOutput()
		if err != nil {
			t.Fatalf("docker run %s: %v\n%s", kanikoImage, err, out)
		}
		hello := strings.TrimSpace(string(out))
		if hello != "mz1713" {
			t.Errorf("/hello: got %q, want mz1713", hello)
		}
	},
}

func getDockerMajorVersion() int {
	out, err := exec.Command("docker", "version", "--format", "{{.Server.Version}}").Output()
	if err != nil {
		log.Fatal("Error getting docker version of server:", err)
	}
	versionArr := strings.Split(string(out), ".")

	ver, err := strconv.Atoi(versionArr[0])
	if err != nil {
		log.Fatal("Error getting docker version of server during parsing version string:", err)
	}
	return ver
}

func launchTests(m *testing.M) (int, error) {
	if err := buildRequiredImages(); err != nil {
		return 1, fmt.Errorf("Error while building images: %w", err)
	}

	imageBuilder = NewDockerFileBuilder()

	return m.Run(), nil
}

func TestMain(m *testing.M) {
	os.Exit(runIntegrationTests(m))
}

func runIntegrationTests(m *testing.M) int {
	if !meetsRequirements() {
		fmt.Println("Missing required tools")
		return 1
	}

	// buildkit wraps the export in an index when it attaches provenance, kaniko never does
	os.Setenv("BUILDX_NO_DEFAULT_ATTESTATIONS", "1")

	config = initIntegrationTestConfig()

	defer removeTarFixtures(config)
	err := generateTarFixtures(config)
	if err != nil {
		fmt.Println("Couldn't generate tar fixtures", err)
		return 1
	}

	allDockerfiles, err = FindDockerFiles(dockerfilesPath, config.dockerfilesPattern)
	if err != nil {
		fmt.Println("Coudn't create map of dockerfiles", err)
		return 1
	}

	gitDir, err := os.MkdirTemp("", "kaniko-git-server-")
	if err != nil {
		fmt.Println("Couldn't create the git server directory", err)
		return 1
	}
	defer os.RemoveAll(gitDir)
	gitContexts, err = startGitServer(gitDir)
	if err != nil {
		fmt.Println("Couldn't start the git server", err)
		return 1
	}
	defer gitContexts.Close()

	exitCode, err := launchTests(m)
	if err != nil {
		fmt.Println(err)
	}
	return exitCode
}

func buildRequiredImages() error {
	if coverageDir != "" {
		if err := os.MkdirAll(coverageDir, 0o777); err != nil {
			return fmt.Errorf("failed to create coverage dir %s: %w", coverageDir, err)
		}
	}

	cover := ""
	if coverageDir != "" {
		cover = "1"
	}

	fmt.Println("Building images")
	cmd := exec.Command("docker", "buildx", "bake", "--allow=fs.read=..", "-f", "docker-bake.hcl")
	cmd.Env = append(os.Environ(), "IMAGE_REPO="+config.imageRepo, "COVER="+cover)
	out, err := RunCommandWithoutTest(cmd)
	if err != nil {
		return fmt.Errorf("building images failed: %s: %w", string(out), err)
	}

	maliciousRef := strings.ToLower(config.imageRepo + "path-traversal-malicious:latest")
	err = pushMaliciousPathTraversalImage(maliciousRef)
	if err != nil {
		return err
	}

	symlinkMaliciousRef := strings.ToLower(config.imageRepo + "symlink-traversal-malicious:latest")
	err = pushMaliciousSymlinkTraversalImage(symlinkMaliciousRef)
	if err != nil {
		return err
	}

	oversizedIDRef := strings.ToLower(config.imageRepo + "oversized-id:latest")
	err = pushOversizedIDImage(oversizedIDRef)
	if err != nil {
		return err
	}

	excessDotdotRef := strings.ToLower(config.imageRepo + "excess-dotdot-symlink:latest")
	err = pushExcessDotdotSymlinkImage(excessDotdotRef)
	if err != nil {
		return err
	}

	err = mutateMalformedOCIImageConfig(config.malformedOCIImage)
	if err != nil {
		return err
	}

	err = serveCutBlobImage(config.busyboxBaseImage, config.imageRepo)
	if err != nil {
		return err
	}

	err = pushMixedMediaTypeImage(config.busyboxBaseImage, config.mixedMediaTypeImage)
	if err != nil {
		return err
	}

	err = pushOctetStreamConfigBaseImage(config.busyboxBaseImage, config.mz1713BaseImage)
	if err != nil {
		return err
	}

	err = pushOctetStreamConfigBaseImage(config.busyboxBaseImage, config.imageRepo+"test-issue-mz1713-artifact-base:latest", static.NewLayer([]byte("artifact"), ggcrtypes.DockerLayer))
	if err != nil {
		return err
	}

	err = pushRehistoriedImage(config.busyboxBaseImage, config.mz1469BaseImage, func([]v1.History) []v1.History {
		return nil
	})
	if err != nil {
		return err
	}

	err = pushRehistoriedImage(config.busyboxBaseImage, config.mz1469SurplusBaseImage, func(history []v1.History) []v1.History {
		return append(history, v1.History{CreatedBy: "surplus"})
	})
	if err != nil {
		return err
	}

	err = pushExtractionBaseImage(config.busyboxBaseImage, config.extractionBaseImage)
	if err != nil {
		return err
	}

	hardlinkEscapeRef := strings.ToLower(config.imageRepo + "hardlink-escape:latest")
	err = pushHardlinkEscapeImage(config.busyboxBaseImage, hardlinkEscapeRef)
	if err != nil {
		return err
	}

	err = serveCorruptedLayerImage(config.busyboxBaseImage, config.imageRepo)
	if err != nil {
		return err
	}

	mirrorSrc, err := name.ParseReference(config.busyboxBaseImage, name.WeakValidation)
	if err != nil {
		return err
	}
	mirrorImg, err := remote.Image(mirrorSrc, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return err
	}
	mirrorDst, err := name.ParseReference(config.imageRepo+"mirror.example.com/busybox:latest", name.WeakValidation)
	if err != nil {
		return err
	}
	err = remote.Write(mirrorDst, mirrorImg, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return err
	}

	return nil
}

// serveCorruptedLayerImage pushes verify-layer-digest:latest to the root of the imageRepo registry
// and serves it on localhost:5003 with its top layer blob corrupted, the way a broken mirror would.
// It also pushes digest-retry:latest, whose top layer the proxy replaces on the first two fetches
// with a valid layer that holds an extra /tampered file.
func serveCorruptedLayerImage(baseRef, imageRepo string) error {
	src, err := name.ParseReference(baseRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing base ref %s: %v", baseRef, err)
	}
	base, err := remote.Image(src, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pulling verify-layer-digest base image: %v", err)
	}
	man, err := base.Manifest()
	if err != nil {
		return fmt.Errorf("reading verify-layer-digest base manifest: %v", err)
	}
	mediaType := ggcrtypes.DockerLayer
	if strings.Contains(string(man.MediaType), ggcrtypes.OCIVendorPrefix) {
		mediaType = ggcrtypes.OCILayer
	}

	probe, err := buildTar([]tarEntry{{"probe", tar.TypeReg, 0o644, "genuine\n"}})
	if err != nil {
		return err
	}
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(probe)), nil
	}, tarball.WithMediaType(mediaType), tarball.WithCompressionLevel(gzip.NoCompression))
	if err != nil {
		return fmt.Errorf("creating verify-layer-digest layer: %v", err)
	}
	rc, err := layer.Compressed()
	if err != nil {
		return err
	}
	blob, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		return err
	}
	// stored deflate blocks carry the file bytes verbatim, so the same-size edit still inflates and only the gzip CRC and the digest disagree
	corrupted := bytes.Replace(blob, []byte("genuine\n"), []byte("corrupt\n"), 1)
	if bytes.Equal(corrupted, blob) {
		return fmt.Errorf("the verify-layer-digest blob does not hold the file bytes verbatim")
	}
	digest, err := layer.Digest()
	if err != nil {
		return err
	}

	img, err := mutate.AppendLayers(base, layer)
	if err != nil {
		return err
	}
	registry, _, _ := strings.Cut(imageRepo, "/")
	ref, err := name.ParseReference(registry+"/verify-layer-digest:latest", name.WeakValidation)
	if err != nil {
		return err
	}
	err = remote.Write(ref, img, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pushing verify-layer-digest image: %v", err)
	}

	// both blobs are stored deflate of tars with equally long entries, so the tampered one has the genuine size
	// and is read to its end, past /tampered, before its digest is checked
	genuineTar, err := buildTar([]tarEntry{
		{"probe", tar.TypeReg, 0o644, "retry\n"},
		{"intact", tar.TypeReg, 0o644, "x\n"},
	})
	if err != nil {
		return err
	}
	retryLayer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(genuineTar)), nil
	}, tarball.WithMediaType(mediaType), tarball.WithCompressionLevel(gzip.NoCompression))
	if err != nil {
		return fmt.Errorf("creating digest-retry layer: %v", err)
	}
	retryDigest, err := retryLayer.Digest()
	if err != nil {
		return err
	}
	retrySize, err := retryLayer.Size()
	if err != nil {
		return err
	}
	tamperedTar, err := buildTar([]tarEntry{
		{"probe", tar.TypeReg, 0o644, "retry\n"},
		{"tampered", tar.TypeReg, 0o644, "x\n"},
	})
	if err != nil {
		return err
	}
	tamperedLayer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(tamperedTar)), nil
	}, tarball.WithMediaType(mediaType), tarball.WithCompressionLevel(gzip.NoCompression))
	if err != nil {
		return fmt.Errorf("creating digest-retry tampered layer: %v", err)
	}
	rc, err = tamperedLayer.Compressed()
	if err != nil {
		return err
	}
	tampered, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		return err
	}
	if int64(len(tampered)) != retrySize {
		return fmt.Errorf("the tampered digest-retry blob is %d bytes, the genuine one %d", len(tampered), retrySize)
	}
	retryImg, err := mutate.AppendLayers(base, retryLayer)
	if err != nil {
		return err
	}
	retryRef, err := name.ParseReference(registry+"/digest-retry:latest", name.WeakValidation)
	if err != nil {
		return err
	}
	err = remote.Write(retryRef, retryImg, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pushing digest-retry image: %v", err)
	}
	var tamperedFetches atomic.Int32
	tamperedFetches.Store(2)

	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: registry})
	ln, err := net.Listen("tcp", "localhost:5003")
	if err != nil {
		return fmt.Errorf("listening for the verify-layer-digest proxy: %v", err)
	}
	go func() {
		err := http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			isGet := r.Method == http.MethodGet
			switch {
			case isGet && strings.HasSuffix(r.URL.Path, "/blobs/"+digest.String()):
				_, err := w.Write(corrupted)
				if err != nil {
					log.Printf("serving the corrupted verify-layer-digest blob: %v", err)
				}
			case isGet && strings.HasSuffix(r.URL.Path, "/blobs/"+retryDigest.String()) && tamperedFetches.Add(-1) >= 0:
				_, err := w.Write(tampered)
				if err != nil {
					log.Printf("serving the tampered digest-retry blob: %v", err)
				}
			default:
				proxy.ServeHTTP(w, r)
			}
		}))
		log.Printf("verify-layer-digest proxy stopped: %v", err)
	}()
	return nil
}

func pushHardlinkEscapeImage(baseRef, imageRef string) error {
	src, err := name.ParseReference(baseRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing base ref %s: %v", baseRef, err)
	}
	base, err := remote.Image(src, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pulling hardlink-escape base image: %v", err)
	}
	man, err := base.Manifest()
	if err != nil {
		return fmt.Errorf("reading hardlink-escape base manifest: %v", err)
	}
	mediaType := ggcrtypes.DockerLayer
	if strings.Contains(string(man.MediaType), ggcrtypes.OCIVendorPrefix) {
		mediaType = ggcrtypes.OCILayer
	}

	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		for _, hdr := range []tar.Header{
			{Name: "escape", Typeflag: tar.TypeSymlink, Linkname: "/kaniko", Mode: 0o777},
			{Name: "probe", Typeflag: tar.TypeLink, Linkname: "escape/executor", Mode: 0o755},
		} {
			if err := tw.WriteHeader(&hdr); err != nil {
				return nil, err
			}
		}
		tw.Close()
		return io.NopCloser(bytes.NewReader(buf.Bytes())), nil
	}, tarball.WithMediaType(mediaType))
	if err != nil {
		return fmt.Errorf("creating hardlink-escape layer: %v", err)
	}
	img, err := mutate.AppendLayers(base, layer)
	if err != nil {
		return fmt.Errorf("appending hardlink-escape layer: %v", err)
	}

	dst, err := name.ParseReference(imageRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing image ref %s: %v", imageRef, err)
	}
	if err := remote.Write(dst, img, remote.WithAuthFromKeychain(authn.DefaultKeychain)); err != nil {
		return fmt.Errorf("pushing hardlink-escape image to %s: %v", imageRef, err)
	}
	return nil
}

// pushExtractionBaseImage appends two layers to the busybox base. The first ships
// non-empty directories, the second replaces each of them with a regular file, a
// symlink and a hardlink, without whiteouts.
func pushExtractionBaseImage(baseRef, imageRef string) error {
	src, err := name.ParseReference(baseRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing base ref %s: %v", baseRef, err)
	}
	base, err := remote.Image(src, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pulling extraction base image: %v", err)
	}
	man, err := base.Manifest()
	if err != nil {
		return fmt.Errorf("reading extraction base manifest: %v", err)
	}
	mediaType := ggcrtypes.DockerLayer
	if strings.Contains(string(man.MediaType), ggcrtypes.OCIVendorPrefix) {
		mediaType = ggcrtypes.OCILayer
	}

	layerOf := func(headers []tar.Header) (v1.Layer, error) {
		return tarball.LayerFromOpener(func() (io.ReadCloser, error) {
			var buf bytes.Buffer
			tw := tar.NewWriter(&buf)
			for _, hdr := range headers {
				if err := tw.WriteHeader(&hdr); err != nil {
					return nil, err
				}
				if hdr.Size > 0 {
					if _, err := tw.Write([]byte("extraction\n")); err != nil {
						return nil, err
					}
				}
			}
			tw.Close()
			return io.NopCloser(bytes.NewReader(buf.Bytes())), nil
		}, tarball.WithMediaType(mediaType))
	}
	dirs, err := layerOf([]tar.Header{
		{Name: "reg/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "reg/file", Typeflag: tar.TypeReg, Mode: 0o644, Size: 11},
		{Name: "sym/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "sym/file", Typeflag: tar.TypeReg, Mode: 0o644, Size: 11},
		{Name: "hard/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "hard/file", Typeflag: tar.TypeReg, Mode: 0o644, Size: 11},
	})
	if err != nil {
		return fmt.Errorf("creating directory layer: %v", err)
	}
	replacements, err := layerOf([]tar.Header{
		{Name: "target", Typeflag: tar.TypeReg, Mode: 0o644, Size: 11},
		{Name: "reg", Typeflag: tar.TypeReg, Mode: 0o644, Size: 11},
		{Name: "sym", Typeflag: tar.TypeSymlink, Linkname: "target", Mode: 0o777},
		{Name: "hard", Typeflag: tar.TypeLink, Linkname: "target", Mode: 0o644},
	})
	if err != nil {
		return fmt.Errorf("creating replacement layer: %v", err)
	}
	img, err := mutate.AppendLayers(base, dirs, replacements)
	if err != nil {
		return fmt.Errorf("appending extraction layers: %v", err)
	}

	dst, err := name.ParseReference(imageRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing image ref %s: %v", imageRef, err)
	}
	if err := remote.Write(dst, img, remote.WithAuthFromKeychain(authn.DefaultKeychain)); err != nil {
		return fmt.Errorf("pushing extraction base image to %s: %v", imageRef, err)
	}
	return nil
}

func pushOctetStreamConfigBaseImage(baseRef, imageRef string, unlistedLayers ...v1.Layer) error {
	src, err := name.ParseReference(baseRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing base ref %s: %v", baseRef, err)
	}
	base, err := remote.Image(src, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pulling octet-stream-config base image: %v", err)
	}
	man, err := base.Manifest()
	if err != nil {
		return fmt.Errorf("reading octet-stream-config base manifest: %v", err)
	}
	if len(man.Layers) == 0 {
		return fmt.Errorf("base %s has no layers", baseRef)
	}

	img, err := mutate.AppendLayers(mutate.ConfigMediaType(base, ggcrtypes.MediaType("application/octet-stream")), unlistedLayers...)
	if err != nil {
		return fmt.Errorf("appending to octet-stream-config image: %v", err)
	}
	dst, err := name.ParseReference(imageRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing image ref %s: %v", imageRef, err)
	}
	err = remote.Write(dst, img, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pushing octet-stream-config image to %s: %v", imageRef, err)
	}
	return nil
}

// pushMixedMediaTypeImage appends a layer whose descriptor carries the vendor the
// base manifest does not use. docker build cannot produce such an image, buildkit
// relabels every descriptor to the format it exports, but a base assembled by
// several tools ends up this way and the OCI spec asks consumers to tolerate it.
func pushMixedMediaTypeImage(baseRef, imageRef string) error {
	src, err := name.ParseReference(baseRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing base ref %s: %v", baseRef, err)
	}
	base, err := remote.Image(src, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pulling mixed-media-type base image: %v", err)
	}
	man, err := base.Manifest()
	if err != nil {
		return fmt.Errorf("reading mixed-media-type base manifest: %v", err)
	}
	mediaType := ggcrtypes.OCILayer
	if strings.Contains(string(man.MediaType), ggcrtypes.OCIVendorPrefix) {
		mediaType = ggcrtypes.DockerLayer
	}

	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		if err := tw.WriteHeader(&tar.Header{
			Name:     "mixed-media-type",
			Typeflag: tar.TypeReg,
			Size:     0,
			Mode:     0o644,
		}); err != nil {
			return nil, err
		}
		tw.Close()
		return io.NopCloser(bytes.NewReader(buf.Bytes())), nil
	}, tarball.WithMediaType(mediaType))
	if err != nil {
		return fmt.Errorf("creating %s layer: %v", mediaType, err)
	}
	img, err := mutate.AppendLayers(base, layer)
	if err != nil {
		return fmt.Errorf("appending %s layer: %v", mediaType, err)
	}

	dst, err := name.ParseReference(imageRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing image ref %s: %v", imageRef, err)
	}
	err = remote.Write(dst, img, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pushing mixed-media-type image to %s: %v", imageRef, err)
	}
	return nil
}

func TestRun(t *testing.T) {
	t.Parallel()
	for _, dockerfile := range allDockerfiles {
		t.Run("test_"+dockerfile, func(t *testing.T) {
			dockerfile := dockerfile
			t.Parallel()
			if _, ok := imageBuilder.DockerfilesToIgnore[dockerfile]; ok {
				t.SkipNow()
			}
			if _, ok := imageBuilder.TestCacheDockerfiles[dockerfile]; ok {
				t.SkipNow()
			}
			if _, ok := imageBuilder.TestWarmerDockerfiles[dockerfile]; ok {
				t.SkipNow()
			}
			if _, ok := imageBuilder.TestMountDockerfiles[dockerfile]; ok {
				t.SkipNow()
			}
			if _, ok := expectErr[dockerfile]; ok {
				t.SkipNow()
			}
			if _, ok := imageBuilder.TestReproducibleDockerfiles[dockerfile]; ok {
				t.SkipNow()
			}
			if _, ok := imageBuilder.TestKanikoOnlyDockerfiles[dockerfile]; ok {
				t.SkipNow()
			}

			buildImage(t, dockerfile, imageBuilder)

			dockerImage := GetDockerImage(config.imageRepo, dockerfile)
			kanikoImage := GetKanikoImage(config.imageRepo, dockerfile)

			diffoci(t, dockerImage, kanikoImage, "--semantic", "--extra-ignore-file-content")
			checkAnnotations(t, dockerfile, kanikoImage)
			if check, ok := imageChecks[dockerfile]; ok {
				check(t, kanikoImage)
			}
		})
	}
}

func TestInputPolicy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		dockerfile  string
		buildArg    string
		wantErr     string
		wantRequest bool
		useHTTP     bool
		redirect    bool
	}{
		{
			name:        "allow HTTP ADD",
			dockerfile:  "Dockerfile_test_input_policy_allow",
			wantRequest: true,
			useHTTP:     true,
		},
		{
			name:       "deny HTTP ADD before download",
			dockerfile: "Dockerfile_test_input_policy_deny",
			wantErr:    "input denied by policy",
			useHTTP:    true,
		},
		{
			name:        "deny redirected HTTP ADD before following",
			dockerfile:  "Dockerfile_test_input_policy_allow",
			wantErr:     "input denied by policy",
			wantRequest: true,
			useHTTP:     true,
			redirect:    true,
		},
		{
			name:       "deny local context",
			dockerfile: "Dockerfile_test_input_policy_context_deny",
			wantErr:    "local input denied by policy",
		},
		{
			name:       "allow approved base image",
			dockerfile: "Dockerfile_test_input_policy_image_allow",
			buildArg:   "BASE_IMAGE=" + config.alpineBaseImage,
		},
		{
			name:       "deny unapproved base image",
			dockerfile: "Dockerfile_test_input_policy_image_deny",
			buildArg:   "BASE_IMAGE=" + config.alpineBaseImage,
			wantErr:    "input denied by policy",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			var payloadRequests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if tt.redirect && r.URL.Path == "/redirect" {
					host := strings.Replace(r.Host, "127.0.0.1", "localhost", 1)
					http.Redirect(w, r, "http://"+host+"/payload", http.StatusFound)
					return
				}
				payloadRequests.Add(1)
				_, _ = io.WriteString(w, "policy integration payload\n")
			}))
			defer server.Close()

			executorImage := ExecutorImage
			if img, ok := executorImages[tt.dockerfile]; ok {
				executorImage = img
			}
			dockerRunFlags := []string{
				"run", "--rm", "--net=host",
				"-v", config.dir + ":/workspace:ro",
			}
			dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
			dockerRunFlags = append(dockerRunFlags,
				"-e", "FF_KANIKO_INPUT_POLICY=1",
				executorImage,
				"-f", filepath.Join(buildContextPath, dockerfilesPath, tt.dockerfile),
				"-c", filepath.Join(buildContextPath, dockerfilesPath),
				"--no-push",
			)
			if tt.useHTTP {
				urlPath := "/payload"
				if tt.redirect {
					urlPath = "/redirect"
				}
				dockerRunFlags = append(dockerRunFlags, "--build-arg=INPUT_URL="+server.URL+urlPath)
			}
			if tt.buildArg != "" {
				dockerRunFlags = append(dockerRunFlags, "--build-arg="+tt.buildArg)
			}

			out, err := RunCommandWithoutTest(exec.Command("docker", dockerRunFlags...))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Kaniko build failed: %v\n%s", err, out)
				}
			} else {
				if err == nil {
					t.Fatalf("Kaniko build succeeded, want error containing %q", tt.wantErr)
				}
				if !strings.Contains(string(out), tt.wantErr) {
					t.Fatalf("Kaniko build error does not contain %q:\n%s", tt.wantErr, out)
				}
			}
			if got := requests.Load() > 0; got != tt.wantRequest {
				t.Fatalf("HTTP server received request = %t, want %t", got, tt.wantRequest)
			}
			if tt.redirect && payloadRequests.Load() != 0 {
				t.Fatal("redirect target received a request despite policy denial")
			}
		})
	}
}

func TestCacheFromTo(t *testing.T) {
	t.Parallel()
	const dockerfile = "Dockerfile_test_cache_from_to"
	if match, _ := filepath.Match(config.dockerfilesPattern, dockerfile); !match {
		t.Skip()
	}
	run := strconv.FormatInt(time.Now().UnixNano(), 10)
	build := func(t *testing.T, version int, args ...string) string {
		t.Helper()
		err := imageBuilder.buildCachedImage(t, config, "", dockerfilesPath, dockerfile, version, args)
		if err != nil {
			t.Fatalf("error building version %d: %v", version, err)
		}
		return GetVersionedKanikoImage(config.imageRepo, dockerfile, version)
	}

	// buildCachedImage names its images after the dockerfile and the version, so each subtest takes its own versions.
	t.Run("branch", func(t *testing.T) {
		t.Parallel()
		mainCache := filepath.Join(config.imageRepo, "cache-from-to", run, "main")
		featureCache := filepath.Join(config.imageRepo, "cache-from-to", run, "feature")
		build(t, 0, "--build-arg=V=main", "--cache-to="+mainCache)
		feature := build(t, 1, "--build-arg=V=feature", "--cache-from="+mainCache, "--cache-to="+featureCache)
		both := build(t, 2, "--build-arg=V=feature", "--cache-from="+featureCache, "--cache-from="+mainCache)
		diffoci(t, feature, both)
		mainOnly := build(t, 3, "--build-arg=V=feature", "--cache-from="+mainCache)
		out, err := RunCommandWithoutTest(diffociCmd(feature, mainOnly, "", "--ignore-image-name", "--ignore-image-timestamps"))
		if err == nil {
			t.Errorf("--cache-to pushed to a --cache-from source:\n%s", out)
		}
	})

	t.Run("read_only", func(t *testing.T) {
		t.Parallel()
		cache := filepath.Join(config.imageRepo, "cache-from-to", run, "read-only")
		first := build(t, 4, "--build-arg=V=main", "--cache-to="+cache)
		second := build(t, 5, "--build-arg=V=main", "--cache-from="+cache)
		diffoci(t, first, second)
	})

	t.Run("oci_layout", func(t *testing.T) {
		t.Parallel()
		cache := "oci:" + filepath.Join(cacheDir, "cache-from-to", run)
		first := build(t, 6, "--build-arg=V=main", "--cache-to="+cache)
		second := build(t, 7, "--build-arg=V=main", "--cache-from="+cache)
		diffoci(t, first, second)
	})
}

// TestKanikoOnly asserts kaniko survives the build.
func TestKanikoOnly(t *testing.T) {
	t.Parallel()
	baseRefs := map[string]string{
		"Dockerfile_test_issue_mz1066": config.mixedMediaTypeImage,
	}
	for dockerfile := range imageBuilder.TestKanikoOnlyDockerfiles {
		if match, _ := filepath.Match(config.dockerfilesPattern, dockerfile); !match {
			continue
		}
		t.Run("test_"+dockerfile, func(t *testing.T) {
			dockerfile := dockerfile
			t.Parallel()

			_, err := imageBuilder.BuildKanikoImage(t, config, dockerfilesPath, dockerfile)
			if err != nil {
				t.Fatal(err)
			}
			if base, ok := baseRefs[dockerfile]; ok {
				kanikoImage := GetKanikoImage(config.imageRepo, dockerfile)
				diffoci(t, base, kanikoImage, "--semantic")
				testutil.CheckDeepEqual(t, manifestMediaTypes(t, base), manifestMediaTypes(t, kanikoImage))
			}
			checkAnnotations(t, dockerfile, GetKanikoImage(config.imageRepo, dockerfile))
			checkProvenance(t, dockerfile, GetKanikoImage(config.imageRepo, dockerfile))
			checkSBOM(t, dockerfile, GetKanikoImage(config.imageRepo, dockerfile))
			checkIndexFile(t, dockerfile, GetKanikoImage(config.imageRepo, dockerfile))
			checkHistory(t, dockerfile, GetKanikoImage(config.imageRepo, dockerfile))
		})
	}
}

func TestExpectError(t *testing.T) {
	t.Parallel()
	for dockerfile, expectedExitCode := range expectErr {
		t.Run("test_"+dockerfile, func(t *testing.T) {
			dockerfile := dockerfile
			expectedExitCode := expectedExitCode
			t.Parallel()

			expectedOutput, ok := expectErrOutput[dockerfile]
			if !ok {
				t.Fatalf("%s has no entry in expectErrOutput", dockerfile)
			}

			out, err := imageBuilder.BuildKanikoImage(t, config, dockerfilesPath, dockerfile)

			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == expectedExitCode {
				if !strings.Contains(string(out), expectedOutput) {
					t.Errorf("expected output %q not found in failing build output:\n%s", expectedOutput, string(out))
				}
				return
			}
			if err == nil {
				t.Errorf("expected exit code %d but command succeeded", expectedExitCode)
			} else {
				t.Errorf("expected exit code %d but got: %v", expectedExitCode, err)
			}
		})
	}
}

func testGitBuildcontextHelper(t *testing.T, dockerRef, kanikoRef, imageName string) {
	dockerfile := fmt.Sprintf("%s/%s/Dockerfile_test_run_2", integrationPath, dockerfilesPath)

	// Build with docker
	dockerImage := GetDockerImage(config.imageRepo, imageName)
	dockerCmd := exec.Command("docker",
		[]string{
			"build",
			"--push",
			"-t", dockerImage,
			"-f", dockerfile,
			gitContexts.dockerContext(dockerRef),
		}...)
	out, err := RunCommandWithoutTest(dockerCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with docker command %q: %s %s", dockerImage, dockerCmd.Args, err, string(out))
	}

	// Build with kaniko
	kanikoImage := GetKanikoImage(config.imageRepo, imageName)
	dockerRunFlags := append([]string{"run", "--net=host"}, gitContexts.kanikoFlags()...)
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	dockerRunFlags = append(dockerRunFlags, ExecutorImage,
		"-f", dockerfile,
		"-d", kanikoImage,
		"-c", gitContexts.kanikoContext("public", kanikoRef))

	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	out, err = RunCommandWithoutTest(kanikoCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with kaniko command %q: %v %s", dockerImage, kanikoCmd.Args, err, string(out))
	}

	diffoci(t, dockerImage, kanikoImage, "--semantic", "--extra-ignore-file-content")
}

// TestGitBuildcontext explicitly names the main branch
// Example:
//
//	git://github.com/myuser/repo#refs/heads/main
func TestGitBuildcontext(t *testing.T) {
	t.Parallel()
	testGitBuildcontextHelper(t, "#main", "#refs/heads/main", "Dockerfile_test_git_branch")
}

// TestGitBuildcontextNoRef builds without any commit / branch reference
// Example:
//
//	git://github.com/myuser/repo
func TestGitBuildcontextNoRef(t *testing.T) {
	t.Parallel()
	testGitBuildcontextHelper(t, "", "", "Dockerfile_test_git_noref")
}

// TestGitBuildcontextExplicitCommit uses an explicit commit hash instead of named reference
// Example:
//
//	git://github.com/myuser/repo#b873088c4a7b60bb7e216289c58da945d0d771b6
func TestGitBuildcontextExplicitCommit(t *testing.T) {
	t.Parallel()
	ref := "#" + gitContexts.commit
	testGitBuildcontextHelper(t, ref, ref, "Dockerfile_test_git_commit")
}

func TestGitBuildcontextSubPath(t *testing.T) {
	t.Parallel()
	dockerfile := "Dockerfile_test_run_2"

	// Build with docker
	dockerImage := GetDockerImage(config.imageRepo, "Dockerfile_test_git_subpath")
	dockerCmd := exec.Command("docker",
		[]string{
			"build",
			"--push",
			"-t", dockerImage,
			"-f", filepath.Join(integrationPath, dockerfilesPath, dockerfile),
			gitContexts.dockerContext("#main"),
		}...)
	out, err := RunCommandWithoutTest(dockerCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with docker command %q: %s %s", dockerImage, dockerCmd.Args, err, string(out))
	}

	// Build with kaniko
	kanikoImage := GetKanikoImage(config.imageRepo, "Dockerfile_test_git_subpath")
	dockerRunFlags := append([]string{"run", "--net=host"}, gitContexts.kanikoFlags()...)
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	dockerRunFlags = append(
		dockerRunFlags,
		ExecutorImage,
		"-f", dockerfile,
		"-d", kanikoImage,
		"-c", gitContexts.kanikoContext("public", "#refs/heads/main"),
		"--context-sub-path", filepath.Join(integrationPath, dockerfilesPath),
	)

	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	out, err = RunCommandWithoutTest(kanikoCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with kaniko command %q: %v %s", dockerImage, kanikoCmd.Args, err, string(out))
	}

	diffoci(t, dockerImage, kanikoImage, "--semantic", "--extra-ignore-file-content")
}

func TestGitBuildcontextAuth(t *testing.T) {
	t.Parallel()
	secrets := t.TempDir()
	err := os.WriteFile(filepath.Join(secrets, "token"), []byte(gitServerToken+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		env     []string
		succeed bool
	}{
		{name: "token file", env: []string{"GIT_TOKEN_FILE=/secrets/token"}, succeed: true},
		{name: "password file", env: []string{"GIT_USERNAME=oauth2", "GIT_PASSWORD_FILE=/secrets/token"}, succeed: true},
		{name: "no credentials"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dockerRunFlags := []string{"run", "--net=host", "-v", secrets + ":/secrets:ro"}
			dockerRunFlags = append(dockerRunFlags, gitContexts.kanikoFlags()...)
			for _, e := range tc.env {
				dockerRunFlags = append(dockerRunFlags, "-e", e)
			}
			dockerRunFlags = addCoverageFlags(dockerRunFlags)
			dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
			dockerRunFlags = append(dockerRunFlags, ExecutorImage,
				"-f", filepath.Join(integrationPath, dockerfilesPath, "Dockerfile_test_healthcheck"),
				"-c", gitContexts.kanikoContext("private", "#refs/heads/main"),
				"--no-push")
			out, err := RunCommandWithoutTest(exec.Command("docker", dockerRunFlags...))
			if tc.succeed && err != nil {
				t.Errorf("build failed: %v\n%s", err, out)
			}
			if !tc.succeed && err == nil {
				t.Errorf("build succeeded without credentials:\n%s", out)
			}
		})
	}
}

func TestBuildViaRegistryMirrors(t *testing.T) {
	t.Parallel()
	contextDir, err := filepath.Abs(dockerfilesPath)
	if err != nil {
		t.Fatal(err)
	}

	// Build with docker
	dockerImage := GetDockerImage(config.imageRepo, "Dockerfile_registry_mirror")
	dockerCmd := exec.Command("docker",
		[]string{
			"build",
			"--push",
			"-t", dockerImage,
			"-f", filepath.Join(contextDir, "Dockerfile_registry_mirror"),
			contextDir,
		}...)
	out, err := RunCommandWithoutTest(dockerCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with docker command %q: %s %s", dockerImage, dockerCmd.Args, err, string(out))
	}

	// Build with kaniko
	kanikoImage := GetKanikoImage(config.imageRepo, "Dockerfile_registry_mirror")
	dockerRunFlags := []string{"run", "--net=host", "-v", contextDir + ":/workspace:ro"}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	dockerRunFlags = append(dockerRunFlags, ExecutorImage,
		"-f", "/workspace/Dockerfile_registry_mirror",
		"-d", kanikoImage,
		"--registry-mirror", "doesnotexist.example.com",
		"--registry-mirror", "us-mirror.gcr.io",
		"-c", "/workspace")

	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	out, err = RunCommandWithoutTest(kanikoCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with kaniko command %q: %v %s", dockerImage, kanikoCmd.Args, err, string(out))
	}

	diffoci(t, dockerImage, kanikoImage, "--semantic", "--extra-ignore-file-content")
}

func TestBuildViaRegistryMap(t *testing.T) {
	t.Parallel()
	contextDir, err := filepath.Abs(dockerfilesPath)
	if err != nil {
		t.Fatal(err)
	}

	// Build with docker
	dockerImage := GetDockerImage(config.imageRepo, "Dockerfile_registry_map")
	dockerCmd := exec.Command("docker",
		[]string{
			"build",
			"-t", dockerImage,
			"-f", filepath.Join(contextDir, "Dockerfile_registry_mirror"),
			"--push",
			contextDir,
		}...)
	out, err := RunCommandWithoutTest(dockerCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with docker command %q: %s %s", dockerImage, dockerCmd.Args, err, string(out))
	}

	// Build with kaniko
	kanikoImage := GetKanikoImage(config.imageRepo, "Dockerfile_registry_map")
	dockerRunFlags := []string{"run", "--net=host", "-v", contextDir + ":/workspace:ro"}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	dockerRunFlags = append(dockerRunFlags, ExecutorImage,
		"-f", "/workspace/Dockerfile_registry_mirror",
		"-d", kanikoImage,
		"--registry-map", "index.docker.io=doesnotexist.example.com",
		"--registry-map", "index.docker.io=us-mirror.gcr.io",
		"-c", "/workspace")

	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	out, err = RunCommandWithoutTest(kanikoCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with kaniko command %q: %v %s", dockerImage, kanikoCmd.Args, err, string(out))
	}

	diffoci(t, dockerImage, kanikoImage, "--semantic", "--extra-ignore-file-content")
}

func TestBuildSkipFallback(t *testing.T) {
	t.Parallel()
	contextDir, err := filepath.Abs(dockerfilesPath)
	if err != nil {
		t.Fatal(err)
	}

	// Build with kaniko
	kanikoImage := GetKanikoImage(config.imageRepo, "Dockerfile_registry_skip_fallback")
	dockerRunFlags := []string{"run", "--net=host", "-v", contextDir + ":/workspace:ro"}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	dockerRunFlags = append(dockerRunFlags, ExecutorImage,
		"-f", "/workspace/Dockerfile_registry_mirror",
		"-d", kanikoImage,
		"--registry-mirror", "doesnotexist.example.com",
		"--skip-default-registry-fallback",
		"-c", "/workspace")

	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	_, err = RunCommandWithoutTest(kanikoCmd)
	if err == nil {
		t.Errorf("Build should fail after using skip-default-registry-fallback and registry-mirror fail to pull")
	}
}

// TestKanikoDir tests that a build that sets --kaniko-dir produces the same output as the equivalent docker build.
func TestKanikoDir(t *testing.T) {
	t.Parallel()
	contextDir, err := filepath.Abs(dockerfilesPath)
	if err != nil {
		t.Fatal(err)
	}

	// Build with docker
	dockerImage := GetDockerImage(config.imageRepo, "Dockerfile_kaniko_dir")
	dockerCmd := exec.Command("docker",
		[]string{
			"build",
			"-t", dockerImage,
			"-f", filepath.Join(contextDir, "Dockerfile_registry_mirror"),
			"--push",
			contextDir,
		}...)
	out, err := RunCommandWithoutTest(dockerCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with docker command %q: %s %s", dockerImage, dockerCmd.Args, err, string(out))
	}

	// Build with kaniko
	kanikoImage := GetKanikoImage(config.imageRepo, "Dockerfile_kaniko_dir")
	dockerRunFlags := []string{"run", "--net=host", "-v", contextDir + ":/workspace:ro"}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	dockerRunFlags = append(dockerRunFlags, ExecutorImage,
		"-f", "/workspace/Dockerfile_registry_mirror",
		"-d", kanikoImage,
		"-c", "/workspace")

	kanikoCmd := exec.Command("docker", dockerRunFlags...)
	kanikoCmd.Env = append(kanikoCmd.Env, "KANIKO_DIR=/not-kaniko")

	out, err = RunCommandWithoutTest(kanikoCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with kaniko command %q: %v %s", dockerImage, kanikoCmd.Args, err, string(out))
	}

	diffoci(t, dockerImage, kanikoImage, "--semantic", "--extra-ignore-file-content")
}

func TestBuildWithLabels(t *testing.T) {
	t.Parallel()
	contextDir, err := filepath.Abs(dockerfilesPath)
	if err != nil {
		t.Fatal(err)
	}

	testLabel := "mylabel=myvalue"

	// Build with docker
	dockerImage := GetDockerImage(config.imageRepo, "Dockerfile_test_label")
	dockerCmd := exec.Command("docker",
		[]string{
			"build",
			"--push",
			"-t", dockerImage,
			"-f", filepath.Join(contextDir, "Dockerfile_test_label"),
			"--label", testLabel,
			contextDir,
		}...)
	out, err := RunCommandWithoutTest(dockerCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with docker command %q: %s %s", dockerImage, dockerCmd.Args, err, string(out))
	}

	// Build with kaniko
	kanikoImage := GetKanikoImage(config.imageRepo, "Dockerfile_test_label")
	dockerRunFlags := []string{"run", "--net=host", "-v", contextDir + ":/workspace:ro"}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	dockerRunFlags = append(dockerRunFlags, ExecutorImage,
		"-f", "/workspace/Dockerfile_test_label",
		"-d", kanikoImage,
		"--label", testLabel,
		"-c", "/workspace",
	)

	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	out, err = RunCommandWithoutTest(kanikoCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with kaniko command %q: %v %s", dockerImage, kanikoCmd.Args, err, string(out))
	}

	diffoci(t, dockerImage, kanikoImage, "--semantic", "--extra-ignore-file-content")
}

func TestBuildWithMaintainer(t *testing.T) {
	t.Parallel()
	dockerfile := "Dockerfile_test_maintainer"
	buildImage(t, dockerfile, imageBuilder)

	dockerImage := GetDockerImage(config.imageRepo, dockerfile)
	kanikoImage := GetKanikoImage(config.imageRepo, dockerfile)

	want, err := getImageConfig(dockerImage)
	if err != nil {
		t.Fatal(err)
	}
	got, err := getImageConfig(kanikoImage)
	if err != nil {
		t.Fatal(err)
	}
	if want.Author == "" {
		t.Fatalf("docker image %s has no author to compare against", dockerImage)
	}
	if got.Author != want.Author {
		t.Errorf("author: got %q, want %q", got.Author, want.Author)
	}
}

func TestBuildWithHTTPError(t *testing.T) {
	t.Parallel()
	contextDir, err := filepath.Abs(dockerfilesPath)
	if err != nil {
		t.Fatal(err)
	}

	// Build with docker
	dockerImage := GetDockerImage(config.imageRepo, "Dockerfile_test_add_404")
	dockerCmd := exec.Command("docker",
		[]string{
			"build",
			"-t", dockerImage,
			"-f", filepath.Join(contextDir, "Dockerfile_test_add_404"),
			contextDir,
		}...)
	out, err := RunCommandWithoutTest(dockerCmd)
	if err == nil {
		t.Errorf("an error was expected, got %s", string(out))
	}

	// Build with kaniko
	kanikoImage := GetKanikoImage(config.imageRepo, "Dockerfile_test_add_404")
	dockerRunFlags := []string{"run", "--net=host", "-v", contextDir + ":/workspace:ro"}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	dockerRunFlags = append(dockerRunFlags, ExecutorImage,
		"-f", "/workspace/Dockerfile_test_add_404",
		"-d", kanikoImage,
		"-c", "/workspace",
	)

	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	out, err = RunCommandWithoutTest(kanikoCmd)
	if err == nil {
		t.Errorf("an error was expected, got %s", string(out))
	}
}

func TestLayers(t *testing.T) {
	t.Parallel()
	// offset is caused because for those three files we use
	// --single-snapshot option, compressing all layers into one
	offset := map[string]int{
		"Dockerfile_test_add":        12,
		"Dockerfile_test_scratch":    3,
		"Dockerfile_test_maintainer": 1,
	}

	for _, dockerfile := range allDockerfiles {
		t.Run("test_layer_"+dockerfile, func(t *testing.T) {
			dockerfileTest := dockerfile

			t.Parallel()
			if _, ok := imageBuilder.DockerfilesToIgnore[dockerfileTest]; ok {
				t.SkipNow()
			}
			if _, ok := imageBuilder.TestMountDockerfiles[dockerfileTest]; ok {
				t.SkipNow()
			}
			if _, ok := expectErr[dockerfile]; ok {
				t.SkipNow()
			}
			if _, ok := imageBuilder.TestKanikoOnlyDockerfiles[dockerfileTest]; ok {
				t.SkipNow()
			}

			buildImage(t, dockerfileTest, imageBuilder)

			dockerImage := GetDockerImage(config.imageRepo, dockerfileTest)
			kanikoImage := GetKanikoImage(config.imageRepo, dockerfileTest)
			pushCmd := exec.Command("docker", "push", dockerImage)
			RunCommand(pushCmd, t)
			checkLayers(t, dockerImage, kanikoImage, offset[dockerfileTest])
			onBuildDiff(t, dockerImage, kanikoImage)
		})
	}
}

// pushMaliciousPathTraversalImage creates and pushes a minimal OCI image whose
// single layer contains a tar entry with a "../" path-traversal sequence.
// Docker cannot produce such layers, so the image is crafted programmatically.
func pushMaliciousPathTraversalImage(imageRef string) error {
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		if err := tw.WriteHeader(&tar.Header{
			Name:     "blubb",
			Typeflag: tar.TypeReg,
			Size:     0,
			Mode:     0o644,
		}); err != nil {
			return nil, err
		}
		payload := "#!/bin/sh\necho WARN HIJACKED"
		if err := tw.WriteHeader(&tar.Header{
			Name:     "../../../tini",
			Typeflag: tar.TypeReg,
			Size:     int64(len(payload)),
			Mode:     0o755,
		}); err != nil {
			return nil, err
		}
		if _, err := tw.Write([]byte(payload)); err != nil {
			return nil, err
		}
		tw.Close()
		return io.NopCloser(bytes.NewReader(buf.Bytes())), nil
	})
	if err != nil {
		return fmt.Errorf("creating path-traversal layer: %v", err)
	}

	img, err := mutate.AppendLayers(empty.Image, layer)
	if err != nil {
		return fmt.Errorf("appending layer to empty image: %v", err)
	}

	ref, err := name.ParseReference(imageRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing image ref %s: %v", imageRef, err)
	}
	if err := remote.Write(ref, img, remote.WithAuthFromKeychain(authn.DefaultKeychain)); err != nil {
		return fmt.Errorf("pushing malicious image to %s: %v", imageRef, err)
	}
	return nil
}

// pushOversizedIDImage creates and pushes a minimal OCI image whose single layer
// holds a regular file owned by an id that does not fit 32 bits. Docker cannot
// produce such a layer, so the image is crafted programmatically.
func pushOversizedIDImage(imageRef string) error {
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		if err := tw.WriteHeader(&tar.Header{
			Name:     "blubb",
			Typeflag: tar.TypeReg,
			Size:     0,
			Mode:     0o644,
			Uid:      math.MaxUint32 + 1,
			Gid:      math.MaxUint32 + 1,
			Format:   tar.FormatPAX,
		}); err != nil {
			return nil, err
		}
		tw.Close()
		return io.NopCloser(bytes.NewReader(buf.Bytes())), nil
	})
	if err != nil {
		return fmt.Errorf("creating oversized-id layer: %v", err)
	}

	img, err := mutate.AppendLayers(empty.Image, layer)
	if err != nil {
		return fmt.Errorf("appending layer to empty image: %v", err)
	}

	ref, err := name.ParseReference(imageRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing image ref %s: %v", imageRef, err)
	}
	if err := remote.Write(ref, img, remote.WithAuthFromKeychain(authn.DefaultKeychain)); err != nil {
		return fmt.Errorf("pushing oversized-id image to %s: %v", imageRef, err)
	}
	return nil
}

// pushMaliciousSymlinkTraversalImage creates and pushes a minimal OCI image whose
// single layer escapes the extraction dir through a symlink. The layer holds a
// symlink "evil" -> "/kaniko" followed by a regular file "evil/tini". Docker
// cannot produce such a layer, so the image is crafted programmatically.
func pushMaliciousSymlinkTraversalImage(imageRef string) error {
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		if err := tw.WriteHeader(&tar.Header{
			Name:     "marker",
			Typeflag: tar.TypeReg,
			Size:     0,
			Mode:     0o644,
		}); err != nil {
			return nil, err
		}
		if err := tw.WriteHeader(&tar.Header{
			Name:     "evil",
			Typeflag: tar.TypeSymlink,
			Linkname: "../../..",
			Mode:     0o777,
		}); err != nil {
			return nil, err
		}
		payload := "#!/bin/sh\necho WARN HIJACKED"
		if err := tw.WriteHeader(&tar.Header{
			Name:     "evil/tini",
			Typeflag: tar.TypeReg,
			Size:     int64(len(payload)),
			Mode:     0o755,
		}); err != nil {
			return nil, err
		}
		if _, err := tw.Write([]byte(payload)); err != nil {
			return nil, err
		}
		tw.Close()
		return io.NopCloser(bytes.NewReader(buf.Bytes())), nil
	})
	if err != nil {
		return fmt.Errorf("creating symlink-traversal layer: %v", err)
	}

	img, err := mutate.AppendLayers(empty.Image, layer)
	if err != nil {
		return fmt.Errorf("appending layer to empty image: %v", err)
	}

	ref, err := name.ParseReference(imageRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing image ref %s: %v", imageRef, err)
	}
	if err := remote.Write(ref, img, remote.WithAuthFromKeychain(authn.DefaultKeychain)); err != nil {
		return fmt.Errorf("pushing malicious image to %s: %v", imageRef, err)
	}
	return nil
}

// pushExcessDotdotSymlinkImage pushes a minimal image whose layer holds a
// symlink with more ".." than its depth, mirroring the Corretto-via-RPM cacerts
// link (e.g. sonarsource/sonar-scanner-cli). The OS clamps it at the root.
func pushExcessDotdotSymlinkImage(imageRef string) error {
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		if err := tw.WriteHeader(&tar.Header{
			Name:     "marker",
			Typeflag: tar.TypeReg,
			Size:     0,
			Mode:     0o644,
		}); err != nil {
			return nil, err
		}
		if err := tw.WriteHeader(&tar.Header{
			Name:     "usr/lib/jvm/java-21-amazon-corretto.x86_64/lib/security/cacerts",
			Typeflag: tar.TypeSymlink,
			Linkname: "../../../../../../../../../../etc/pki/java/cacerts",
			Mode:     0o777,
		}); err != nil {
			return nil, err
		}
		tw.Close()
		return io.NopCloser(bytes.NewReader(buf.Bytes())), nil
	})
	if err != nil {
		return fmt.Errorf("creating excess-dotdot-symlink layer: %v", err)
	}

	img, err := mutate.AppendLayers(empty.Image, layer)
	if err != nil {
		return fmt.Errorf("appending layer to empty image: %v", err)
	}

	ref, err := name.ParseReference(imageRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing image ref %s: %v", imageRef, err)
	}
	if err := remote.Write(ref, img, remote.WithAuthFromKeychain(authn.DefaultKeychain)); err != nil {
		return fmt.Errorf("pushing excess-dotdot-symlink image to %s: %v", imageRef, err)
	}
	return nil
}

func pushRehistoriedImage(baseRef, imageRef string, rewrite func([]v1.History) []v1.History) error {
	src, err := name.ParseReference(baseRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing base ref %s: %v", baseRef, err)
	}
	base, err := remote.Image(src, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pulling base image %s: %v", baseRef, err)
	}
	cf, err := base.ConfigFile()
	if err != nil {
		return fmt.Errorf("reading base image config %s: %v", baseRef, err)
	}
	cf = cf.DeepCopy()
	cf.History = rewrite(cf.History)
	img, err := mutate.ConfigFile(base, cf)
	if err != nil {
		return fmt.Errorf("rewriting history: %v", err)
	}
	ref, err := name.ParseReference(imageRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing image ref %s: %v", imageRef, err)
	}
	err = remote.Write(ref, img, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pushing %s: %v", imageRef, err)
	}
	return nil
}

// mutateMalformedOCIImageConfig mutest a base image
// in a way that is impossible with regular build tools
func mutateMalformedOCIImageConfig(imageRef string) error {
	ref, err := name.ParseReference(imageRef, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("parsing image ref %s: %v", imageRef, err)
	}
	base, err := remote.Image(ref, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pulling malformed-oci base image: %v", err)
	}

	cf, err := base.ConfigFile()
	if err != nil {
		return fmt.Errorf("reading malformed-oci base image config: %v", err)
	}
	cf = cf.DeepCopy()
	cf.Config.Env = []string{"GOOD=value", "MALFORMED_NO_EQUALS"}
	cf.Config.WorkingDir = "relwd"
	cf.Config.User = "root"
	img, err := mutate.ConfigFile(base, cf)
	if err != nil {
		return fmt.Errorf("mutating malformed-oci image config: %v", err)
	}

	err = remote.Write(ref, img, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	if err != nil {
		return fmt.Errorf("pushing mutated malformed-oci image to %s: %v", imageRef, err)
	}
	return nil
}

func TestReplaceFolderWithFileOrLink(t *testing.T) {
	t.Parallel()
	dockerfiles := []string{"TestReplaceFolderWithFile", "TestReplaceFolderWithLink"}
	for _, dockerfile := range dockerfiles {
		t.Run(dockerfile, func(t *testing.T) {
			t.Parallel()
			buildImage(t, dockerfile, imageBuilder)
			kanikoImage := GetKanikoImage(config.imageRepo, dockerfile)

			kanikoFiles, err := getLastLayerFiles(kanikoImage)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Println(kanikoFiles)

			for _, file := range kanikoFiles {
				if strings.HasPrefix(file, "a/.wh.") {
					t.Errorf("Last layer should not add whiteout files to deleted directory but found %s", file)
				}
			}
		})
	}
}

func TestSnapshotModes(t *testing.T) {
	t.Parallel()
	const dockerfile = "Dockerfile_test_run"

	cwd := config.dir

	buildArgs := []string{
		"--build-arg", "file=/file",
		"--build-arg", "IMAGE_REPO=" + config.imageRepo,
	}

	build := func(t *testing.T, mode string) string {
		t.Helper()
		tag := GetKanikoImage(config.imageRepo, dockerfile+"-snapshot-"+mode)
		kanikoArgs := []string{"-c", buildContextPath, "--snapshot-mode=" + mode}
		if _, err := buildKanikoImage(t, dockerfilesPath, dockerfile, buildArgs, kanikoArgs, tag, cwd, "", ""); err != nil {
			t.Fatalf("kaniko build with --snapshot-mode=%s: %v", mode, err)
		}
		return tag
	}

	refImage := build(t, "full")

	for _, mode := range []string{"redo", "time"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			modeImage := build(t, mode)
			diffoci(t, refImage, modeImage, "--ignore-timestamps")
		})
	}
}

func buildImage(t *testing.T, dockerfile string, imageBuilder *DockerFileBuilder) {
	t.Logf("Building image '%v'...", dockerfile)

	if err := imageBuilder.BuildImage(t, config, dockerfilesPath, dockerfile); err != nil {
		t.Errorf("Error building image: %s", err)
		t.FailNow()
	}
}

// Build each image with kaniko twice, and then make sure they're exactly the same
func TestReproducible(t *testing.T) {
	t.Parallel()
	cwd := config.dir

	build := func(t *testing.T, dockerfile, ref string) {
		t.Helper()
		var buildArgs []string
		for _, arg := range argsMap[dockerfile] {
			buildArgs = append(buildArgs, "--build-arg", arg)
		}
		buildArgs = append(buildArgs, "--build-arg", "IMAGE_REPO="+config.imageRepo)
		flags := []string{"-c", buildContextPath, "--reproducible"}
		flags = append(flags, additionalKanikoFlagsMap[dockerfile]...)
		_, err := buildKanikoImage(t, dockerfilesPath, dockerfile, buildArgs, flags, ref,
			cwd, "", "")
		if err != nil {
			t.Fatalf("build %s -> %s: %v", dockerfile, ref, err)
		}
	}
	baseRefs := map[string]string{
		"Dockerfile_test_copy_reproducible":         "alpine@sha256:5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a",
		"Dockerfile_test_issue_mz731":               "alpine@sha256:5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a",
		"Dockerfile_test_issue_mz851":               "debian@sha256:15a71cc87173e191d5046f9c4288db4e8954b67f92e48d9587087826b0afe562",
		"Dockerfile_test_issue_mz1365":              "alpine@sha256:5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a",
		"Dockerfile_test_reproducible_mounted_base": config.busyboxBaseImage,
	}
	layerMediaTypes := map[string][]ggcrtypes.MediaType{
		"Dockerfile_test_copy_reproducible":         append([]ggcrtypes.MediaType{ggcrtypes.DockerManifestSchema2, ggcrtypes.DockerConfigJSON}, slices.Repeat([]ggcrtypes.MediaType{ggcrtypes.DockerLayer}, 18)...),
		"Dockerfile_test_issue_mz731":               {ggcrtypes.DockerManifestSchema2, ggcrtypes.DockerConfigJSON, ggcrtypes.DockerLayer, ggcrtypes.DockerLayer},
		"Dockerfile_test_issue_mz851":               {ggcrtypes.OCIManifestSchema1, ggcrtypes.OCIConfigJSON, ggcrtypes.OCILayer, ggcrtypes.OCILayerZStd},
		"Dockerfile_test_issue_mz1365":              {ggcrtypes.DockerManifestSchema2, ggcrtypes.DockerConfigJSON, ggcrtypes.DockerLayer, ggcrtypes.DockerLayer, ggcrtypes.DockerLayer},
		"Dockerfile_test_reproducible_mounted_base": {ggcrtypes.OCIManifestSchema1, ggcrtypes.OCIConfigJSON, ggcrtypes.OCILayer, ggcrtypes.OCILayer, ggcrtypes.OCILayer},
	}
	for dockerfile := range imageBuilder.TestReproducibleDockerfiles {
		if match, _ := filepath.Match(config.dockerfilesPattern, dockerfile); !match {
			continue
		}
		t.Run("test_reproducible_"+dockerfile, func(t *testing.T) {
			dockerfile := dockerfile
			t.Parallel()
			ref0 := GetVersionedKanikoImage(config.imageRepo, dockerfile, 0)
			ref1 := GetVersionedKanikoImage(config.imageRepo, dockerfile, 1)
			build(t, dockerfile, ref0)
			build(t, dockerfile, ref1)
			diffoci(t, ref0, ref1)
			img0, err := getImageDetails(ref0)
			if err != nil {
				t.Fatal(err)
			}
			img1, err := getImageDetails(ref1)
			if err != nil {
				t.Fatal(err)
			}
			testutil.CheckDeepEqual(t, img0.digest, img1.digest)

			// mz731: make sure the inherited base layers were not mutated.
			base := layerDigests(t, baseRefs[dockerfile])
			kaniko := layerDigests(t, ref0)
			testutil.CheckDeepEqual(t, base, kaniko[:len(base)])

			// mz998: base layers are preserved as they were pushed upstream, so only kaniko's own layer follows --compression.
			testutil.CheckDeepEqual(t, layerMediaTypes[dockerfile], manifestMediaTypes(t, ref0))

			checkLayerMagics(t, ref0, layerMediaTypes[dockerfile][2:])
		})
	}
}

func TestCache(t *testing.T) {
	t.Parallel()
	// Build dockerfiles with registry cache
	for dockerfile := range imageBuilder.TestCacheDockerfiles {
		if match, _ := filepath.Match(config.dockerfilesPattern, dockerfile); !match {
			continue
		}
		t.Run("test_cache_"+dockerfile, func(t *testing.T) {
			dockerfile := dockerfile
			cache := filepath.Join(config.imageRepo, "cache", strconv.FormatInt(time.Now().UnixNano(), 10))
			t.Parallel()
			verifyBuildWith(t, cache, dockerfile)
		})
	}

	// Build dockerfiles with layout cache
	for dockerfile := range imageBuilder.TestOCICacheDockerfiles {
		if match, _ := filepath.Match(config.dockerfilesPattern, dockerfile); !match {
			continue
		}
		t.Run("test_oci_cache_"+dockerfile, func(t *testing.T) {
			dockerfile := dockerfile
			cache := filepath.Join("oci:", cacheDir, "cached", strconv.FormatInt(time.Now().UnixNano(), 10))
			t.Parallel()
			verifyBuildWith(t, cache, dockerfile)
		})
	}
}

func TestWarmer(t *testing.T) {
	t.Parallel()
	err := populateVolumeCache(t, config)
	if err != nil {
		t.Fatal(err)
	}

	for dockerfile := range imageBuilder.TestWarmerDockerfiles {
		t.Run("test_warmer_"+dockerfile, func(t *testing.T) {
			t.Parallel()
			if dockerfile == "Dockerfile_test_warmer_remote_bind_mnt" || dockerfile == "Dockerfile_test_issue_mz1559_warmer" {
				dockerfilePath := filepath.Join(buildContextPath, dockerfilesPath, dockerfile)
				if err := populateDockerfileCache(t, config, dockerfilePath); err != nil {
					t.Fatal(err)
				}
			}

			args, ok := additionalKanikoFlagsMap[dockerfile]
			imageRepo := config.imageRepo
			if !ok {
				args = []string{}
			}

			// Build the initial without warmer
			if err := imageBuilder.buildWarmerImage(t, config, dockerfilesPath, dockerfile, 0, args, false); err != nil {
				t.Fatalf("error building cached image for the first time: %v", err)
			}

			// Build the second with warmer
			if err := imageBuilder.buildWarmerImage(t, config, dockerfilesPath, dockerfile, 1, args, true); err != nil {
				t.Fatalf("error building cached image for the second time: %v", err)
			}

			// Make sure both images are the same
			kanikoVersion0 := GetKanikoImage(imageRepo, "test_warmer_"+dockerfile) + strconv.Itoa(0)
			kanikoVersion1 := GetKanikoImage(imageRepo, "test_warmer_"+dockerfile) + strconv.Itoa(1)

			diffoci(t, kanikoVersion0, kanikoVersion1)
		})
	}
}

func TestAddCache(t *testing.T) {
	t.Parallel()

	runWarmer := func(t *testing.T, cacheDir, contextDir string, args ...string) ([]byte, error) {
		t.Helper()
		cmdArgs := []string{
			"run", "--rm", "--net=host",
			"-u", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
			"-v", contextDir + ":/workspace:ro",
			"-v", cacheDir + ":/cache",
		}
		for _, envVariable := range WarmerEnv {
			cmdArgs = append(cmdArgs, "-e", envVariable)
		}
		cmdArgs = addAuthFlags(cmdArgs)
		cmdArgs = addCoverageFlags(cmdArgs)
		cmdArgs = append(cmdArgs, WarmerImage,
			"--cache-dir=/cache",
			"--dockerfile=/workspace/Dockerfile",
		)
		cmdArgs = append(cmdArgs, args...)
		cmd := exec.Command("docker", cmdArgs...)
		out, err := RunCommandWithoutTest(cmd)
		t.Logf("warmer output:\n%s", out)
		return out, err
	}

	runExecutor := func(t *testing.T, cacheDir, contextDir string, networkNone bool, args ...string) ([]byte, error) {
		t.Helper()
		cmdArgs := []string{
			"run", "--rm",
		}
		if networkNone {
			cmdArgs = append(cmdArgs, "--network=none")
		} else {
			cmdArgs = append(cmdArgs, "--net=host")
		}
		cmdArgs = append(cmdArgs,
			"-v", contextDir+":/workspace:ro",
			"-v", cacheDir+":/cache",
		)
		cmdArgs = addKanikoEnvFlags(cmdArgs, t.Name())
		cmdArgs = addAuthFlags(cmdArgs)
		cmdArgs = addCoverageFlags(cmdArgs)
		cmdArgs = append(cmdArgs,
			ExecutorImage,
			"--dockerfile=/workspace/Dockerfile",
			"--context=/workspace",
			"--destination="+GetKanikoImage(config.imageRepo, "test_add_cache"),
			"--no-push",
			"--cache=true",
			"--cache-dir=/cache",
			"--cache-run-layers=false",
			"--no-push-cache",
		)
		cmdArgs = append(cmdArgs, args...)
		cmd := exec.Command("docker", cmdArgs...)
		out, err := RunCommandWithoutTest(cmd)
		t.Logf("executor output:\n%s", out)
		return out, err
	}

	t.Run("warmer cache hit", func(t *testing.T) {
		body := []byte("remote add cache payload")
		sum := sha256.Sum256(body)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(body)
		}))

		contextDir := t.TempDir()
		cacheDir := t.TempDir()
		dockerfile := fmt.Sprintf("FROM scratch\nADD --checksum=sha256:%x %s/payload.txt /payload.txt\n", sum, server.URL)
		if err := os.WriteFile(filepath.Join(contextDir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
			t.Fatal(err)
		}

		if out, err := runWarmer(t, cacheDir, contextDir); err != nil {
			t.Fatalf("warmer failed: %v\n%s", err, out)
		}
		server.Close()

		out, err := runExecutor(t, cacheDir, contextDir, true)
		if err != nil {
			t.Fatalf("executor cache hit failed: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "Using cached ADD source") {
			t.Fatalf("expected executor cache hit log, got:\n%s", out)
		}
	})

	t.Run("executor corrupt entry falls back to download", func(t *testing.T) {
		body := []byte("executor corrupt entry fallback")
		sum := sha256.Sum256(body)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(body)
		}))
		defer server.Close()

		contextDir := t.TempDir()
		cacheDir := t.TempDir()
		entry := filepath.Join(cacheDir, "add", fmt.Sprintf("sha256:%x", sum))
		if err := os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(entry, []byte("corrupt"), 0o644); err != nil {
			t.Fatal(err)
		}
		dockerfile := fmt.Sprintf("FROM scratch\nADD --checksum=sha256:%x %s/payload.txt /payload.txt\n", sum, server.URL)
		if err := os.WriteFile(filepath.Join(contextDir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
			t.Fatal(err)
		}

		out, err := runExecutor(t, cacheDir, contextDir, false)
		if err != nil {
			t.Fatalf("executor fallback failed: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "Ignoring cached ADD source") {
			t.Fatalf("expected executor to ignore the corrupt entry, got:\n%s", out)
		}
	})

	t.Run("credentials in the source are redacted", func(t *testing.T) {
		// Credentials are split so the repository never holds a complete one.
		ghRandom := "3ClSkgLv3iyNGctYU0i1vLfUVXDahWURXvZS"
		password := "Zq8vT2mK" + "9xLw4Rb7"
		body := []byte("redacted add source")
		sum := sha256.Sum256(body)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(body)
		}))
		defer server.Close()

		contextDir := t.TempDir()
		cacheDir := t.TempDir()
		host := strings.TrimPrefix(server.URL, "http://")
		dockerfile := fmt.Sprintf("FROM scratch\nADD --checksum=sha256:%x http://ghp_%s:%s@%s/payload.txt /payload.txt\n", sum, ghRandom, password, host)
		if err := os.WriteFile(filepath.Join(contextDir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
			t.Fatal(err)
		}
		redacted := fmt.Sprintf("http://ghp_***:***@%s/payload.txt", host)

		warmerOut, err := runWarmer(t, cacheDir, contextDir, "--dryrun", "--verbosity=debug")
		if err != nil {
			t.Fatalf("warmer failed: %v\n%s", err, warmerOut)
		}
		executorOut, err := runExecutor(t, cacheDir, contextDir, false, "--verbosity=debug")
		if err != nil {
			t.Fatalf("executor failed: %v\n%s", err, executorOut)
		}
		server.Close()
		failedOut, err := runWarmer(t, t.TempDir(), contextDir)
		if err == nil {
			t.Fatalf("warmer must fail for an unreachable ADD source:\n%s", failedOut)
		}
		warmerErr := "failed to cache 1/1 ADD source(s): " + redacted
		if !strings.Contains(string(failedOut), warmerErr) {
			t.Errorf("warmer output must contain %s", warmerErr)
		}
		warmerPlan := "ADD " + redacted
		if !strings.Contains(string(warmerOut), warmerPlan) {
			t.Errorf("warmer output must contain %s", warmerPlan)
		}
		executorPlan := fmt.Sprintf("ADD --checksum=sha256:%x %s /payload.txt", sum, redacted)
		if !strings.Contains(string(executorOut), executorPlan) {
			t.Errorf("executor output must contain %s", executorPlan)
		}
		for _, out := range [][]byte{warmerOut, executorOut, failedOut} {
			if strings.Contains(string(out), ghRandom) || strings.Contains(string(out), password) {
				t.Error("output must not contain the credentials")
			}
		}
	})

	t.Run("warmer missing checksum", func(t *testing.T) {
		contextDir := t.TempDir()
		cacheDir := t.TempDir()
		dockerfile := "FROM scratch\nADD https://example.com/file.txt /file.txt\n"
		if err := os.WriteFile(filepath.Join(contextDir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
			t.Fatal(err)
		}

		out, err := runWarmer(t, cacheDir, contextDir)
		if err != nil {
			t.Fatalf("warmer must skip a remote ADD without --checksum: %v\n%s", err, out)
		}
		if !strings.Contains(string(out), "Not caching ADD source") {
			t.Fatalf("expected skipped ADD source, got:\n%s", out)
		}
	})

	t.Run("warmer fetch and checksum failures", func(t *testing.T) {
		t.Run("404", func(t *testing.T) {
			server := httptest.NewServer(http.NotFoundHandler())
			defer server.Close()
			contextDir := t.TempDir()
			cacheDir := t.TempDir()
			sum := sha256.Sum256([]byte("missing"))
			dockerfile := fmt.Sprintf("FROM scratch\nADD --checksum=sha256:%x %s/missing.txt /missing.txt\n", sum, server.URL)
			if err := os.WriteFile(filepath.Join(contextDir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := runWarmer(t, cacheDir, contextDir)
			if err == nil {
				t.Fatalf("warmer must fail for a 404 ADD source:\n%s", out)
			}
			if !strings.Contains(string(out), "failed to cache 1/1") || !strings.Contains(string(out), "invalid response status 404") {
				t.Fatalf("expected aggregated 404 failure, got:\n%s", out)
			}
		})

		t.Run("checksum mismatch", func(t *testing.T) {
			body := []byte("actual payload")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(body)
			}))
			defer server.Close()
			contextDir := t.TempDir()
			cacheDir := t.TempDir()
			wrong := sha256.Sum256([]byte("wrong payload"))
			dockerfile := fmt.Sprintf("FROM scratch\nADD --checksum=sha256:%x %s/payload.txt /payload.txt\n", wrong, server.URL)
			if err := os.WriteFile(filepath.Join(contextDir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := runWarmer(t, cacheDir, contextDir)
			if err == nil {
				t.Fatalf("warmer must reject a checksum mismatch:\n%s", out)
			}
			if !strings.Contains(string(out), "digest mismatch") {
				t.Fatalf("expected digest mismatch, got:\n%s", out)
			}
		})
	})

	t.Run("executor negative cases", func(t *testing.T) {
		t.Run("missing checksum", func(t *testing.T) {
			contextDir := t.TempDir()
			cacheDir := t.TempDir()
			dockerfile := "FROM scratch\nADD https://example.com/file.txt /file.txt\n"
			if err := os.WriteFile(filepath.Join(contextDir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := runExecutor(t, cacheDir, contextDir, false, "--require-add-checksum")
			if err == nil {
				t.Fatalf("executor must reject a remote ADD without --checksum:\n%s", out)
			}
			if !strings.Contains(string(out), "--require-add-checksum") {
				t.Fatalf("expected require-checksum error, got:\n%s", out)
			}
		})

		t.Run("checksum mismatch", func(t *testing.T) {
			body := []byte("actual payload")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(body)
			}))
			defer server.Close()
			contextDir := t.TempDir()
			cacheDir := t.TempDir()
			wrong := sha256.Sum256([]byte("wrong payload"))
			dockerfile := fmt.Sprintf("FROM scratch\nADD --checksum=sha256:%x %s/payload.txt /payload.txt\n", wrong, server.URL)
			if err := os.WriteFile(filepath.Join(contextDir, "Dockerfile"), []byte(dockerfile), 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := runExecutor(t, cacheDir, contextDir, false)
			if err == nil {
				t.Fatalf("executor must reject a checksum mismatch:\n%s", out)
			}
			if !strings.Contains(string(out), "digest mismatch") {
				t.Fatalf("expected digest mismatch, got:\n%s", out)
			}
		})
	})
}

// Attempt to warm an image two times : first time should populate the cache, second time should find the image in the cache.
func TestWarmerTwice(t *testing.T) {
	t.Parallel()
	// mz364: subtests share one cache volume so concurrent warmers exercise the TOCTOU race
	tmpDir := t.TempDir()
	// mz364: pre-place a broken tarball-format cache entry
	brokenPath := filepath.Join(tmpDir, "sha256:15a71cc87173e191d5046f9c4288db4e8954b67f92e48d9587087826b0afe562")
	if err := os.WriteFile(brokenPath, []byte("legacy tarball"), 0o644); err != nil {
		t.Fatal(err)
	}
	dockerfiles := map[string]bool{
		"debian:trixie-slim": true,
		"debian:13.7@sha256:4c25275446ca371766b8b093c696782eabce06263fccacb8d5d813b3dc44b308": false, // image-index can skip lookup
		"debian:13.7@sha256:15a71cc87173e191d5046f9c4288db4e8954b67f92e48d9587087826b0afe562": false, // image-manifest can skip lookup
	}
	for dockerfile, remoteLookup := range dockerfiles {
		t.Run("test_warmer_twice_"+dockerfile, func(t *testing.T) {
			t.Parallel()

			// Start a sleeping warmer container
			dockerRunFlags := []string{"run", "--net=host"}
			// mz364: run as host user so cache files can be removed
			dockerRunFlags = append(dockerRunFlags, "-u", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()))
			dockerRunFlags = addAuthFlags(dockerRunFlags)
			for _, envVariable := range WarmerEnv {
				dockerRunFlags = append(dockerRunFlags, "-e", envVariable)
			}
			dockerRunFlags = append(dockerRunFlags,
				"-v", tmpDir+":/cache",
				WarmerImage,
				"--cache-dir=/cache",
				"-i", dockerfile)

			warmCmd := exec.Command("docker", dockerRunFlags...)
			out, err := RunCommandWithoutTest(warmCmd)
			t.Logf("First warm output:\n%s", out)
			if err != nil {
				t.Fatalf("Unable to perform first warming: %s", err)
			}

			warmCmd = exec.Command("docker", dockerRunFlags...)
			out, err = RunCommandWithoutTest(warmCmd)
			t.Logf("Second warm output:\n%s", out)
			if err != nil {
				t.Fatalf("Unable to perform second warming: %s", err)
			}

			s := "Image already in cache: " + dockerfile
			if !strings.Contains(string(out), s) {
				t.Fatalf("output must contain %s", s)
			}
			s = fmt.Sprintf("Retrieving image %s from registry index.docker.io", dockerfile)
			if remoteLookup && !strings.Contains(string(out), s) {
				t.Fatalf("output must contain %s", s)
			} else if !remoteLookup && strings.Contains(string(out), s) {
				t.Fatalf("output must not contain %s", s)
			}
		})
	}
}

func TestWarmerIndexAcrossPlatforms(t *testing.T) {
	t.Parallel()
	tmpDir := t.TempDir()
	image := "debian:13.7@sha256:4c25275446ca371766b8b093c696782eabce06263fccacb8d5d813b3dc44b308"
	warm := func(platform string) string {
		dockerRunFlags := []string{"run", "--net=host", "-u", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())}
		dockerRunFlags = addAuthFlags(dockerRunFlags)
		for _, envVariable := range WarmerEnv {
			dockerRunFlags = append(dockerRunFlags, "-e", envVariable)
		}
		dockerRunFlags = append(dockerRunFlags,
			"-v", tmpDir+":/cache",
			WarmerImage,
			"--cache-dir=/cache",
			"--customPlatform="+platform,
			"-i", image)
		out, err := RunCommandWithoutTest(exec.Command("docker", dockerRunFlags...))
		t.Logf("Warm %s output:\n%s", platform, out)
		if err != nil {
			t.Fatalf("Unable to warm %s: %s", platform, err)
		}
		return string(out)
	}

	warm("linux/arm64")
	out := warm("linux/amd64")
	s := fmt.Sprintf("Resolved sha256:4c25275446ca371766b8b093c696782eabce06263fccacb8d5d813b3dc44b308 to sha256:%s through cached image index", debian137Digest)
	if !strings.Contains(out, s) {
		t.Fatalf("output must contain %s", s)
	}
	s = "Image already in cache: " + image
	if strings.Contains(out, s) {
		t.Fatalf("output must not contain %s", s)
	}
}

func TestWarmerFailOnError(t *testing.T) {
	t.Parallel()
	tmpDir := t.TempDir()
	good := config.busyboxBaseImage
	bad := config.imageRepo + "test_issue_mz1433:missing"
	warm := func(failOnError string) (string, error) {
		dockerRunFlags := []string{"run", "--rm", "--net=host", "-u", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())}
		dockerRunFlags = addAuthFlags(dockerRunFlags)
		dockerRunFlags = addCoverageFlags(dockerRunFlags)
		dockerRunFlags = append(dockerRunFlags,
			"-e", "FF_KANIKO_WARMER_FAIL_ON_ERROR="+failOnError,
			"-v", tmpDir+":/cache",
			WarmerImage,
			"--cache-dir=/cache",
			"-i", bad,
			"-i", good)
		out, err := RunCommandWithoutTest(exec.Command("docker", dockerRunFlags...))
		t.Logf("Warm with FF_KANIKO_WARMER_FAIL_ON_ERROR=%s output:\n%s", failOnError, out)
		return string(out), err
	}

	out, err := warm("1")
	if err == nil {
		t.Fatal("warmer must fail when an image fails to warm")
	}
	s := "failed to warm 1/2 image(s): " + bad
	if !strings.Contains(out, s) {
		t.Fatalf("output must contain %s", s)
	}

	// The failing run above warmed the image that comes after the failure.
	out, err = warm("0")
	if err != nil {
		t.Fatalf("warmer must only warn when some images warm: %s", err)
	}
	for _, s := range []string{"Image already in cache: " + good, "Failed to warm 1/2 image(s): " + bad} {
		if !strings.Contains(out, s) {
			t.Fatalf("output must contain %s", s)
		}
	}
}

func verifyBuildWith(t *testing.T, cache, dockerfile string) {
	args, ok := additionalKanikoFlagsMap[dockerfile]
	if !ok {
		args = []string{}
	}

	// Build the initial image which will cache layers
	if err := imageBuilder.buildCachedImage(t, config, cache, dockerfilesPath, dockerfile, 0, args); err != nil {
		t.Fatalf("error building cached image for the first time: %v", err)
	}
	// Build the second image which should pull from the cache
	if err := imageBuilder.buildCachedImage(t, config, cache, dockerfilesPath, dockerfile, 1, args); err != nil {
		t.Fatalf("error building cached image for the second time: %v", err)
	}
	// Make sure both images are the same
	kanikoVersion0 := GetVersionedKanikoImage(config.imageRepo, dockerfile, 0)
	kanikoVersion1 := GetVersionedKanikoImage(config.imageRepo, dockerfile, 1)

	diffoci(t, kanikoVersion0, kanikoVersion1)
	if check, ok := imageChecks[dockerfile]; ok {
		check(t, kanikoVersion0)
	}
}

// mz762: with a `*` + `!test.txt` allowlist .dockerignore, the allowlisted file's
// `/kaniko/...` COPY --from source was matched by `*` and dropped from the cache key,
// serving a stale layer when only that file changed. The two contexts are identical
// but for test.txt; built against one cache repo the images must differ — but be
// identical once test.txt is ignored.
func TestCacheInvalidatesOnAllowlistedFileChange(t *testing.T) {
	t.Parallel()

	cacheRepo := filepath.Join(config.imageRepo, "cache", "mz762", strconv.FormatInt(time.Now().UnixNano(), 10))

	const dockerfile = "testdata/test_issue_mz762/Dockerfile"
	// FF_KANIKO_SCOPED_DOCKERIGNORE would mask FF_KANIKO_COPY_FROM_SKIP_DOCKERIGNORE
	const scoped = "FF_KANIKO_SCOPED_DOCKERIGNORE=0"

	if err := imageBuilder.buildCachedImageInContext(t, config, cacheRepo, dockerfile, "testdata/test_issue_mz762/original", 0, scoped); err != nil {
		t.Fatalf("error building original image: %v", err)
	}

	if err := imageBuilder.buildCachedImageInContext(t, config, cacheRepo, dockerfile, "testdata/test_issue_mz762/changed", 0, scoped); err != nil {
		t.Fatalf("error building changed image: %v", err)
	}

	original := GetVersionedKanikoImage(config.imageRepo, "original", 0)
	changed := GetVersionedKanikoImage(config.imageRepo, "changed", 0)

	if out, err := RunCommandWithoutTest(diffociCmd(original, changed, "", "--semantic")); err == nil {
		t.Errorf("mz762: images identical after changing the allowlisted COPY --from source — stale cached layer served:\n%s", out)
	}

	diffoci(t, original, changed, "--semantic", "--ignore-path=app/test.txt")
}

// https://github.com/GoogleContainerTools/kaniko/issues/2567
// The host and the foreign architecture crosstalk through one cache repo. The base image
// is a single manifest, an index would already resolve to a different digest per platform.
func TestPlatformScopedCacheKey(t *testing.T) {
	t.Parallel()

	cwd := config.dir
	dockerfile := filepath.Join(buildContextPath, dockerfilesPath, "Dockerfile_test_issue_2567")
	cacheRepo := filepath.Join(config.imageRepo, "cache", "2567", strconv.FormatInt(time.Now().UnixNano(), 10))

	build := func(arch string) []byte {
		t.Helper()
		dockerRunFlags := []string{"run", "--rm", "--net=host", "-v", cwd + ":/workspace:ro"}
		for _, envVariable := range KanikoEnv {
			dockerRunFlags = append(dockerRunFlags, "-e", envVariable)
		}
		dockerRunFlags = addAuthFlags(dockerRunFlags)
		dockerRunFlags = addCoverageFlags(dockerRunFlags)
		dockerRunFlags = append(dockerRunFlags, ExecutorImage,
			"-f", dockerfile, "-c", buildContextPath,
			"--no-push", "--cache=true", "--cache-repo", cacheRepo,
			"--custom-platform=linux/"+arch, "--build-arg", "BASE="+config.singleManifestBaseImage)
		out, err := RunCommandWithoutTest(exec.Command("docker", dockerRunFlags...))
		if err != nil {
			t.Fatalf("build for linux/%s failed: %v\n%s", arch, err, out)
		}
		return out
	}

	cacheHit := []byte("Using caching version of cmd: RUN echo 2567 > /2567")

	build(runtime.GOARCH)
	if out := build(crossCompileArch); bytes.Contains(out, cacheHit) {
		t.Errorf("%s build served a layer built for %s:\n%s", crossCompileArch, runtime.GOARCH, out)
	}
	if out := build(runtime.GOARCH); !bytes.Contains(out, cacheHit) {
		t.Errorf("%s rebuild missed its own cache:\n%s", runtime.GOARCH, out)
	}
}

func TestRelativePaths(t *testing.T) {
	t.Parallel()
	dockerfile := "Dockerfile_relative_copy"

	t.Run("test_relative_"+dockerfile, func(t *testing.T) {
		t.Parallel()

		dockerfile = filepath.Join("./dockerfiles", dockerfile)

		contextPath := "./context"

		err := imageBuilder.buildRelativePathsImage(
			t,
			config,
			dockerfile,
			contextPath,
		)
		if err != nil {
			t.Fatal(err)
		}

		dockerImage := GetDockerImage(config.imageRepo, "test_relative_"+dockerfile)
		kanikoImage := GetKanikoImage(config.imageRepo, "test_relative_"+dockerfile)

		diffoci(t, dockerImage, kanikoImage, "--semantic", "--extra-ignore-file-content")
	})
}

func TestExitCodePropagation(t *testing.T) {
	t.Parallel()
	currentDir, err := os.Getwd()
	if err != nil {
		t.Fatal("Could not get working dir")
	}

	context := currentDir + "/testdata/exit-code-propagation"
	dockerfile := context + "/Dockerfile_exit_code_propagation"

	t.Run("test error code propagation", func(t *testing.T) {
		t.Parallel()
		// building the image with docker should fail with exit code 42
		dockerImage := GetDockerImage(config.imageRepo, "Dockerfile_exit_code_propagation")
		dockerFlags := []string{
			"build",
			"-t", dockerImage,
			"-f", dockerfile,
		}
		dockerCmd := exec.Command("docker", append(dockerFlags, context)...)
		dockerCmd.Env = append(dockerCmd.Env, "DOCKER_BUILDKIT=0")

		out, kanikoErr := RunCommandWithoutTest(dockerCmd)
		if kanikoErr == nil {
			t.Fatalf("docker build did not produce an error:\n%s", out)
		}
		var dockerExitCode int

		dockerCmdExitErr, ok := errors.AsType[*exec.ExitError](kanikoErr)
		if ok {
			dockerExitCode = dockerCmdExitErr.ExitCode()
			testutil.CheckDeepEqual(t, 42, dockerExitCode)
			if t.Failed() {
				t.Fatalf("Output was:\n%s", out)
			}
		} else {
			t.Fatalf("did not produce the expected error:\n%s", out)
		}

		// try to build the same image with kaniko the error code should match with the one from the plain docker build
		contextVolume := context + ":/workspace"

		dockerFlags = []string{
			"run",
			"-v", contextVolume,
		}
		dockerFlags = addAuthFlags(dockerFlags)
		dockerFlags = addCoverageFlags(dockerFlags)
		dockerFlags = addKanikoEnvFlags(dockerFlags, t.Name())
		dockerFlags = append(dockerFlags, ExecutorImage,
			"-c", "dir:///workspace/",
			"-f", "./Dockerfile_exit_code_propagation",
			"--no-push",
		)

		dockerCmdWithKaniko := exec.Command("docker", dockerFlags...)

		out, kanikoErr = RunCommandWithoutTest(dockerCmdWithKaniko)
		if kanikoErr == nil {
			t.Fatalf("the kaniko build did not produce the expected error:\n%s", out)
		}

		kanikoExitErr, ok := errors.AsType[*exec.ExitError](kanikoErr)
		if ok {
			testutil.CheckDeepEqual(t, dockerExitCode, kanikoExitErr.ExitCode())
			if t.Failed() {
				t.Fatalf("Output was:\n%s", out)
			}
		} else {
			t.Fatalf("did not produce the expected error:\n%s", out)
		}
	})
}

func TestBuildWithAnnotations(t *testing.T) {
	t.Parallel()
	contextDir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}

	annotationKey := "myannotation"
	annotationValue := "myvalue"

	// Build with docker
	dockerImage := GetDockerImage(config.imageRepo, "Dockerfile_test_annotation")
	dockerCmd := exec.Command("docker",
		"build",
		"--push",
		"-t", dockerImage,
		"-f", filepath.Join(contextDir, "Dockerfile.trivial"),
		"--annotation", fmt.Sprintf("%s=%s", annotationKey, annotationValue),
		contextDir,
	)
	out, err := RunCommandWithoutTest(dockerCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with docker command %q: %s %s", dockerImage, dockerCmd.Args, err, string(out))
	}

	// Build with kaniko
	kanikoImage := GetKanikoImage(config.imageRepo, "Dockerfile_test_annotation")
	dockerRunFlags := []string{"run", "--net=host", "-v", contextDir + ":/workspace:ro"}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	dockerRunFlags = append(dockerRunFlags, ExecutorImage,
		"-f", "/workspace/Dockerfile.trivial",
		"-d", kanikoImage,
		"--annotation", fmt.Sprintf("%s=%s", annotationKey, annotationValue),
		"-c", "/workspace",
	)
	kanikoCmd := exec.Command("docker", dockerRunFlags...)
	out, err = RunCommandWithoutTest(kanikoCmd)
	if err != nil {
		t.Errorf("Failed to build image %s with kaniko command %q: %v %s", dockerImage, kanikoCmd.Args, err, string(out))
	}
	diffoci(t, dockerImage, kanikoImage, "--ignore-history")
}

func TestCompressionLevel(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	sizes := map[string]int64{}
	for _, level := range []string{"-1", "0", "1"} {
		image := GetKanikoImage(config.imageRepo, "compression-gzip"+level)
		_, err := buildKanikoImage(t, "testdata", "Dockerfile_test_issue_mz1061", nil,
			[]string{"--compression=gzip", "--compression-level=" + level}, image, cwd, "", "")
		if err != nil {
			t.Fatalf("building at --compression-level=%s: %v", level, err)
		}
		sizes[level] = lastLayerSize(t, image)
	}

	// 0 stores the layer, 1 is the fastest deflate, -1 is the gzip default of 6
	if sizes["0"] <= sizes["1"] || sizes["1"] <= sizes["-1"] {
		t.Errorf("layer should shrink as the gzip level rises, got 0=%d 1=%d -1=%d", sizes["0"], sizes["1"], sizes["-1"])
	}
}

func TestInheritCompression(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	base := GetKanikoImage(config.imageRepo, "inherit-compression-base")
	_, err = buildKanikoImage(t, "testdata", "Dockerfile_test_issue_mz1484", []string{"--build-arg", "BASE=" + config.busyboxBaseImage},
		[]string{"--image-format=oci", "--compression=zstd"}, base, cwd, "", "")
	if err != nil {
		t.Fatalf("building zstd base: %v", err)
	}
	child := GetKanikoImage(config.imageRepo, "inherit-compression-child")
	_, err = buildKanikoImage(t, "testdata", "Dockerfile_test_issue_mz1484", []string{"--build-arg", "BASE=" + base},
		nil, child, cwd, "", "")
	if err != nil {
		t.Fatalf("building on zstd base: %v", err)
	}

	mediaTypes := manifestMediaTypes(t, child)
	testutil.CheckDeepEqual(t, ggcrtypes.OCILayerZStd, mediaTypes[len(mediaTypes)-1])
}

func lastLayerSize(t *testing.T, image string) int64 {
	t.Helper()
	img, err := getImage(image)
	if err != nil {
		t.Fatalf("getImage %s: %v", image, err)
	}
	layers, err := img.Layers()
	if err != nil {
		t.Fatalf("%s layers: %v", image, err)
	}
	size, err := layers[len(layers)-1].Size()
	if err != nil {
		t.Fatalf("%s last layer size: %v", image, err)
	}
	return size
}

func TestProvenanceMatchesBuildKit(t *testing.T) {
	t.Parallel()
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, dockerfile := range []string{"Dockerfile_test_issue_mz1230_buildkit", "Dockerfile_test_issue_mz1559_provenance"} {
		t.Run(dockerfile, func(t *testing.T) {
			t.Parallel()
			dockerImage := GetDockerImage(config.imageRepo, dockerfile)
			kanikoImage := GetKanikoImage(config.imageRepo, dockerfile)

			RunCommand(exec.Command("docker", "build", "--provenance=mode=min,version=v1", "-f", filepath.Join(testdata, dockerfile), "-t", dockerImage, testdata), t)
			RunCommand(exec.Command("docker", "push", dockerImage), t)

			flags := []string{"run", "--rm", "--net=host", "-v", testdata + ":/workspace:ro"}
			flags = addKanikoEnvFlags(flags, t.Name())
			flags = addAuthFlags(flags)
			flags = append(flags, ExecutorImage, "-f", "/workspace/"+dockerfile, "-c", "/workspace", "-d", kanikoImage, "--provenance")
			RunCommand(exec.Command("docker", flags...), t)

			images := func(image string) []provenance.ResourceDescriptor {
				_, statement := readAttestation(t, image)
				predicate, err := statement.ProvenancePredicate()
				if err != nil {
					t.Fatal(err)
				}
				var out []provenance.ResourceDescriptor
				for _, dep := range predicate.BuildDefinition.ResolvedDependencies {
					if strings.HasPrefix(dep.URI, "pkg:docker/") {
						out = append(out, dep)
					}
				}
				return out
			}
			testutil.CheckDeepEqual(t, images(dockerImage), images(kanikoImage))
		})
	}
}

func TestPushFromArtifact(t *testing.T) {
	t.Parallel()
	contextDir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}

	for _, artifactFlags := range [][]string{{"--tar-path"}, {"--oci-layout-path"}, {"--oci-layout-path", "--provenance"}} {
		outFlag := strings.ReplaceAll(strings.Join(artifactFlags, ""), "--", "_")[1:]
		t.Run(outFlag, func(t *testing.T) {
			t.Parallel()

			directImage := GetKanikoImage(config.imageRepo, "Dockerfile_push_from_"+outFlag+"_direct")
			fromArtifactImage := GetKanikoImage(config.imageRepo, "Dockerfile_push_from_"+outFlag)

			out, err := exec.Command("docker", "volume", "create", outFlag).CombinedOutput()
			if err != nil {
				t.Fatalf("docker volume create %s: %v\n%s", outFlag, err, out)
			}
			t.Cleanup(func() {
				out, err := exec.Command("docker", "volume", "rm", outFlag).CombinedOutput()
				if err != nil {
					t.Errorf("docker volume rm %s: %v\n%s", outFlag, err, out)
				}
			})

			runExecutor := func(executorArgs ...string) {
				t.Helper()
				flags := []string{"run", "--rm", "--net=host", "-v", outFlag + ":/out", "-v", contextDir + ":/workspace:ro"}
				flags = addKanikoEnvFlags(flags, t.Name())
				// mz731 keeps OCI base layers verbatim on the direct push, but the
				// docker-archive --tar-path writer rewrites them to docker mediatypes, so
				// the push-from-artifact image would not match. Disable it (after the
				// KanikoEnv default) so both paths re-tar the base identically.
				flags = append(flags, "-e", "FF_KANIKO_REPRODUCIBLE_PRESERVE_BASE_LAYERS=0")
				if outFlag == "tar-path" {
					flags = append(flags, "-e", "FF_KANIKO_REPRODUCIBLE_PRESERVE_FORMAT=0")
				}
				flags = addAuthFlags(flags)
				flags = addCoverageFlags(flags)
				flags = append(flags, ExecutorImage)
				flags = append(flags, executorArgs...)
				cmd := exec.Command("docker", flags...)
				if out, err := RunCommandWithoutTest(cmd); err != nil {
					t.Fatalf("%v: %v\n%s", cmd.Args, err, string(out))
				}
			}

			// Reference: direct kaniko build & push, reproducible.
			runExecutor(
				"-f", "/workspace/Dockerfile.trivial",
				"-c", "/workspace",
				"-d", directImage,
				"--reproducible",
			)

			// Two-step: build to an artifact (no push), then push from it.
			runExecutor(append([]string{
				"-f", "/workspace/Dockerfile.trivial",
				"-c", "/workspace",
				"--no-push",
				artifactFlags[0], "/out/image",
				"--reproducible",
			}, artifactFlags[1:]...)...)
			runExecutor(
				"push", "/out/image",
				"-d", fromArtifactImage,
			)

			pushedImage := fromArtifactImage
			if slices.Contains(artifactFlags, "--provenance") {
				ref, err := name.ParseReference(fromArtifactImage, name.WeakValidation)
				if err != nil {
					t.Fatal(err)
				}
				idx, err := remote.Index(ref)
				if err != nil {
					t.Fatal(err)
				}
				manifest, err := idx.IndexManifest()
				if err != nil {
					t.Fatal(err)
				}
				var types []string
				for _, m := range manifest.Manifests {
					types = append(types, m.Annotations["vnd.docker.reference.type"])
				}
				testutil.CheckDeepEqual(t, []string{"", "attestation-manifest"}, types)
				pushedImage = ref.Context().Digest(manifest.Manifests[0].Digest.String()).String()
			}
			diffoci(t, directImage, pushedImage)
		})
	}
}

func onBuildDiff(t *testing.T, image1, image2 string) {
	opts := platformRemoteOpts(t.Name())
	img1, err := getImageConfig(image1, opts...)
	if err != nil {
		t.Fatalf("Failed to get image config for (%s): %s", image1, err)
	}
	img2, err := getImageConfig(image2, opts...)
	if err != nil {
		t.Fatalf("Failed to get image config for (%s): %s", image2, err)
	}
	testutil.CheckDeepEqual(t, img1.Config.OnBuild, img2.Config.OnBuild)
}

func platformRemoteOpts(testName string) []remote.Option {
	if p, ok := platformMap[testName]; ok {
		return []remote.Option{remote.WithPlatform(p)}
	}
	return nil
}

func checkLayers(t *testing.T, image1, image2 string, offset int) {
	t.Helper()
	opts := platformRemoteOpts(t.Name())
	img1, err := getImageDetails(image1, opts...)
	if err != nil {
		t.Fatalf("Couldn't get details from image reference for (%s): %s", image1, err)
	}

	img2, err := getImageDetails(image2, opts...)
	if err != nil {
		t.Fatalf("Couldn't get details from image reference for (%s): %s", image2, err)
	}

	actualOffset := int(math.Abs(float64(img1.numLayers - img2.numLayers)))
	if actualOffset != offset {
		t.Fatalf("Difference in number of layers in each image is %d but should be %d. Image 1: %s, Image 2: %s", actualOffset, offset, img1, img2)
	}
}

func getImageConfig(image string, opts ...remote.Option) (*v1.ConfigFile, error) {
	ref, err := name.ParseReference(image, name.WeakValidation)
	if err != nil {
		return nil, fmt.Errorf("Couldn't parse reference to image %s: %w", image, err)
	}
	imgRef, err := remote.Image(ref, opts...)
	if err != nil {
		return nil, fmt.Errorf("Couldn't get reference to image %s from remote: %w", image, err)
	}
	cfg, err := imgRef.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("Couldn't get Config for image %s: %w", image, err)
	}
	return cfg, nil
}

func getImage(image string, opts ...remote.Option) (v1.Image, error) {
	ref, err := name.ParseReference(image, name.WeakValidation)
	if err != nil {
		return nil, fmt.Errorf("Couldn't parse reference to image %s: %w", image, err)
	}
	return remote.Image(ref, opts...)
}

func layerDigests(t *testing.T, image string) []string {
	t.Helper()
	img, err := getImage(image)
	if err != nil {
		t.Fatalf("getImage %s: %v", image, err)
	}
	layers, err := img.Layers()
	if err != nil {
		t.Fatalf("%s layers: %v", image, err)
	}
	out := make([]string, len(layers))
	for i, l := range layers {
		d, err := l.Digest()
		if err != nil {
			t.Fatalf("%s[%d] digest: %v", image, i, err)
		}
		out[i] = d.String()
	}
	return out
}

// manifestMediaTypes returns the manifest media type followed by each layer's.
func manifestMediaTypes(t *testing.T, image string) []ggcrtypes.MediaType {
	t.Helper()
	img, err := getImage(image)
	if err != nil {
		t.Fatalf("getImage %s: %v", image, err)
	}
	man, err := img.Manifest()
	if err != nil {
		t.Fatalf("%s manifest: %v", image, err)
	}
	out := []ggcrtypes.MediaType{man.MediaType, man.Config.MediaType}
	for _, l := range man.Layers {
		out = append(out, l.MediaType)
	}
	return out
}

func checkAnnotations(t *testing.T, dockerfile, image string) {
	t.Helper()
	want, ok := expectedAnnotations[dockerfile]
	if !ok {
		return
	}
	ref, err := name.ParseReference(image, name.WeakValidation)
	if err != nil {
		t.Fatal(err)
	}
	desc, err := remote.Get(ref)
	if err != nil {
		t.Fatal(err)
	}
	var images []v1.Image
	if desc.MediaType.IsIndex() {
		idx, err := desc.ImageIndex()
		if err != nil {
			t.Fatal(err)
		}
		manifest, err := idx.IndexManifest()
		if err != nil {
			t.Fatal(err)
		}
		compareAnnotations(t, "index", want.Index, manifest.Annotations)
		for _, m := range manifest.Manifests {
			if m.Annotations["vnd.docker.reference.type"] != "attestation-manifest" {
				img, err := idx.Image(m.Digest)
				if err != nil {
					t.Fatal(err)
				}
				images = append(images, img)
			}
		}
	} else {
		if want.Index != nil {
			t.Errorf("%s is %s, not an index", image, desc.MediaType)
		}
		img, err := desc.Image()
		if err != nil {
			t.Fatal(err)
		}
		images = append(images, img)
	}
	for _, img := range images {
		manifest, err := img.Manifest()
		if err != nil {
			t.Fatal(err)
		}
		compareAnnotations(t, "manifest", want.Manifest, manifest.Annotations)
	}
}

func checkHistory(t *testing.T, dockerfile, image string) {
	t.Helper()
	createdBy, ok := historyDockerfiles[dockerfile]
	if !ok {
		return
	}
	cfg, err := getImageConfig(image)
	if err != nil {
		t.Fatal(err)
	}
	var described []v1.History
	for _, h := range cfg.History {
		if !h.EmptyLayer {
			described = append(described, h)
		}
	}
	testutil.CheckDeepEqual(t, len(cfg.RootFS.DiffIDs), len(described))
	if len(described) > 0 {
		testutil.CheckDeepEqual(t, createdBy, described[len(described)-1].CreatedBy)
	}
}

func checkIndexFile(t *testing.T, dockerfile, image string) {
	t.Helper()
	_, ok := indexFileDockerfiles[dockerfile]
	if !ok {
		return
	}
	raw, err := os.ReadFile(filepath.Join(indexFileDir(dockerfile), "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	ref, err := name.ParseReference(image, name.WeakValidation)
	if err != nil {
		t.Fatal(err)
	}
	desc, err := remote.Get(ref)
	if err != nil {
		t.Fatal(err)
	}
	testutil.CheckDeepEqual(t, string(desc.Manifest), string(raw))
}

// sbomExpectation describes the SBOM attestation a Dockerfile must produce.
type sbomExpectation struct {
	PredicateType  string
	Format         string
	Reproducible   bool
	File           string
	WithProvenance bool
}

var expectedSBOMs = map[string]sbomExpectation{
	"Dockerfile_test_sbom":                {PredicateType: provenance.PredicateTypeSPDX, Format: "spdx-json", File: "sbom.json"},
	"Dockerfile_test_sbom_cyclonedx":      {PredicateType: provenance.PredicateTypeCycloneDX, Format: "cyclonedx-json"},
	"Dockerfile_test_sbom_reproducible":   {PredicateType: provenance.PredicateTypeSPDX, Format: "spdx-json", Reproducible: true},
	"Dockerfile_test_sbom_and_provenance": {PredicateType: provenance.PredicateTypeSPDX, Format: "spdx-json", WithProvenance: true},
}

func checkSBOM(t *testing.T, dockerfile, image string) {
	t.Helper()
	want, ok := expectedSBOMs[dockerfile]
	if !ok {
		return
	}
	img, statement, raw := readSBOM(t, image, want.PredicateType)
	if len(statement.Subject) != 1 || statement.Subject[0].Digest["sha256"] != strings.TrimPrefix(img.Digest.String(), "sha256:") {
		t.Fatalf("SBOM statement of %s does not name the image digest %s: %+v", image, img.Digest, statement.Subject)
	}

	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("SBOM of %s is not JSON: %v", image, err)
	}
	switch want.Format {
	case "spdx-json":
		if document["spdxVersion"] != "SPDX-2.3" || document["SPDXID"] != "SPDXRef-DOCUMENT" {
			t.Fatalf("SBOM of %s is not an SPDX 2.3 document: %v %v", image, document["spdxVersion"], document["SPDXID"])
		}
		creation, _ := document["creationInfo"].(map[string]any)
		if creation == nil {
			t.Fatalf("SBOM of %s has no creationInfo", image)
		}
		if want.Reproducible {
			namespace, _ := document["documentNamespace"].(string)
			if creation["created"] != "1970-01-01T00:00:00Z" || !strings.Contains(namespace, strings.ReplaceAll(img.Digest.String(), ":", "/")) {
				t.Errorf("reproducible SPDX SBOM of %s is not normalized: created %v, namespace %q", image, creation["created"], namespace)
			}
		}
	case "cyclonedx-json":
		if document["bomFormat"] != "CycloneDX" {
			t.Fatalf("SBOM of %s is not a CycloneDX document: %v", image, document["bomFormat"])
		}
		if serial, _ := document["serialNumber"].(string); !strings.HasPrefix(serial, "urn:uuid:") {
			t.Errorf("CycloneDX SBOM of %s has serial number %q", image, serial)
		}
	}
	// Syft only catalogues files it can attribute to a package, so the test
	// image overwrites /etc/motd, which belongs to alpine-baselayout. The
	// checksum proves the scanner read the final layer's content instead of
	// only the base image.
	const sbomSentinel = "kaniko-sbom\n"
	sentinelSum := sha256.Sum256([]byte(sbomSentinel))
	sentinelHash := fmt.Sprintf("%x", sentinelSum)
	switch want.Format {
	case "spdx-json":
		var document struct {
			Files []struct {
				FileName  string `json:"fileName"`
				Comment   string `json:"comment"`
				Checksums []struct {
					Algorithm     string `json:"algorithm"`
					ChecksumValue string `json:"checksumValue"`
				} `json:"checksums"`
			} `json:"files"`
		}
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatalf("parsing SPDX SBOM of %s: %v", image, err)
		}
		imgRef, err := getImage(image)
		if err != nil {
			t.Fatal(err)
		}
		layers, err := imgRef.Layers()
		if err != nil || len(layers) == 0 {
			t.Fatalf("reading layers of %s: %v", image, err)
		}
		finalLayer, err := layers[len(layers)-1].DiffID()
		if err != nil {
			t.Fatal(err)
		}
		var found bool
		for _, file := range document.Files {
			if file.FileName != "etc/motd" {
				continue
			}
			found = true
			var checksum string
			for _, sum := range file.Checksums {
				if sum.Algorithm == "SHA256" {
					checksum = sum.ChecksumValue
				}
			}
			if checksum != sentinelHash {
				t.Errorf("SBOM of %s lists etc/motd with checksum %q, want %q", image, checksum, sentinelHash)
			}
			if !strings.Contains(file.Comment, finalLayer.String()) {
				t.Errorf("SBOM of %s attributes etc/motd to %q, want the final layer %s", image, file.Comment, finalLayer)
			}
		}
		if !found {
			t.Errorf("SBOM of %s does not list the file written by the final layer", image)
		}
	case "cyclonedx-json":
		var document struct {
			Components []struct {
				Type   string `json:"type"`
				Name   string `json:"name"`
				Hashes []struct {
					Alg     string `json:"alg"`
					Content string `json:"content"`
				} `json:"hashes"`
			} `json:"components"`
		}
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatalf("parsing CycloneDX SBOM of %s: %v", image, err)
		}
		var found bool
		for _, component := range document.Components {
			if component.Type != "file" || component.Name != "/etc/motd" {
				continue
			}
			found = true
			var checksum string
			for _, sum := range component.Hashes {
				if sum.Alg == "SHA-256" {
					checksum = sum.Content
				}
			}
			if checksum != sentinelHash {
				t.Errorf("SBOM of %s lists /etc/motd with checksum %q, want %q", image, checksum, sentinelHash)
			}
		}
		if !found {
			t.Errorf("SBOM of %s does not list the file written by the final layer", image)
		}
	}
	// The image is scanned from a temporary OCI layout so files keep the layer
	// they come from, as buildx does.
	if !strings.Contains(string(raw), "layerID") {
		t.Errorf("SBOM of %s has no layer attribution", image)
	}

	if want.WithProvenance {
		_, statements, _ := readAttestations(t, image)
		if len(statements) != 2 || statements[0].PredicateType != provenance.PredicateType || statements[1].PredicateType != want.PredicateType {
			t.Errorf("attestation of %s does not hold a provenance and an SBOM statement: %+v", image, statements)
		}
	}

	if want.File != "" {
		file, err := os.ReadFile(filepath.Join(indexFileDir(dockerfile), want.File))
		if err != nil {
			t.Fatalf("reading --sbom-file: %v", err)
		}
		var saved, attached any
		if err := json.Unmarshal(file, &saved); err != nil {
			t.Fatalf("--sbom-file is not JSON: %v", err)
		}
		if err := json.Unmarshal(raw, &attached); err != nil {
			t.Fatal(err)
		}
		testutil.CheckDeepEqual(t, attached, saved)
	}
}

func checkProvenance(t *testing.T, dockerfile, image string) {
	t.Helper()
	want, ok := expectedAttestations[dockerfile]
	if !ok {
		return
	}
	img, statement := readAttestation(t, image)
	predicate, err := statement.ProvenancePredicate()
	if err != nil {
		t.Fatal(err)
	}

	got := attestation{
		ImageMediaType: img.MediaType,
		BuilderID:      predicate.RunDetails.Builder.ID,
		Dependencies:   predicate.BuildDefinition.ResolvedDependencies,
		Timestamps:     predicate.RunDetails.Metadata != nil && predicate.RunDetails.Metadata.StartedOn != nil,
	}
	for _, subject := range statement.Subject {
		got.Subjects = append(got.Subjects, "sha256:"+subject.Digest["sha256"])
	}

	placeholders := strings.NewReplacer("{image.digest}", img.Digest.String(), "{git.revision}", gitRevision("."))
	var subjects []string
	for _, subject := range want.Subjects {
		subjects = append(subjects, placeholders.Replace(subject))
	}
	want.Subjects = subjects
	var dependencies []provenance.ResourceDescriptor
	for _, dep := range want.Dependencies {
		digest := map[string]string{}
		for algorithm, value := range dep.Digest {
			digest[algorithm] = placeholders.Replace(value)
		}
		dependencies = append(dependencies, provenance.ResourceDescriptor{URI: dep.URI, Name: dep.Name, Digest: digest})
	}
	want.Dependencies = dependencies
	testutil.CheckDeepEqual(t, want, got)
}

// readAttestations returns every in-toto statement in the single attestation
// manifest linked to the image. Predicates stay raw so SBOM documents survive
// unchanged.
func readAttestations(t *testing.T, image string) (v1.Descriptor, []provenance.Statement, [][]byte) {
	t.Helper()
	ref, err := name.ParseReference(image, name.WeakValidation)
	if err != nil {
		t.Fatal(err)
	}
	idx, err := remote.Index(ref)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := idx.IndexManifest()
	if err != nil {
		t.Fatal(err)
	}
	if manifest.MediaType != ggcrtypes.OCIImageIndex || len(manifest.Manifests) != 2 {
		t.Fatalf("%s is a %s of %d manifests, want an OCI index of the image and its attestation", image, manifest.MediaType, len(manifest.Manifests))
	}
	img, att := manifest.Manifests[0], manifest.Manifests[1]
	linked := att.Annotations["vnd.docker.reference.type"] == "attestation-manifest" &&
		att.Annotations["vnd.docker.reference.digest"] == img.Digest.String() &&
		att.Platform != nil && att.Platform.OS == "unknown" && att.Platform.Architecture == "unknown"
	if !linked {
		t.Fatalf("second manifest of %s is not an attestation of the first", image)
	}

	attestationImage, err := idx.Image(att.Digest)
	if err != nil {
		t.Fatal(err)
	}
	layers, err := attestationImage.Layers()
	if err != nil {
		t.Fatal(err)
	}
	var statements []provenance.Statement
	var predicates [][]byte
	for _, layer := range layers {
		rc, err := layer.Uncompressed()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		var statement provenance.Statement
		if err := json.Unmarshal(data, &statement); err != nil {
			t.Fatal(err)
		}
		if statement.Type != "https://in-toto.io/Statement/v1" {
			t.Fatalf("attestation of %s has a %s statement, want in-toto v1", image, statement.Type)
		}
		var envelope struct {
			Predicate json.RawMessage `json:"predicate"`
		}
		if err := json.Unmarshal(data, &envelope); err != nil {
			t.Fatal(err)
		}
		statements = append(statements, statement)
		predicates = append(predicates, envelope.Predicate)
	}
	return img, statements, predicates
}

func readAttestation(t *testing.T, image string) (v1.Descriptor, provenance.Statement) {
	t.Helper()
	img, statements, _ := readAttestations(t, image)
	if len(statements) != 1 {
		t.Fatalf("attestation of %s holds %d statements, want one", image, len(statements))
	}
	statement := statements[0]
	if statement.PredicateType != provenance.PredicateType {
		t.Fatalf("attestation of %s has a %s predicate, want a SLSA v1 predicate", image, statement.PredicateType)
	}
	return img, statement
}

func readSBOM(t *testing.T, image, predicateType string) (v1.Descriptor, provenance.Statement, []byte) {
	t.Helper()
	img, statements, predicates := readAttestations(t, image)
	for i, statement := range statements {
		if statement.PredicateType == predicateType {
			return img, statement, predicates[i]
		}
	}
	t.Fatalf("attestation of %s has no %s predicate", image, predicateType)
	return v1.Descriptor{}, provenance.Statement{}, nil
}

func compareAnnotations(t *testing.T, level string, want, got map[string]string) {
	t.Helper()
	for key, value := range want {
		switch value {
		case "{git.revision}":
			value = gitRevision(".")
			if value == "" {
				t.Fatal("cannot determine the commit of this checkout")
			}
		case "{base.digest}":
			img, err := getImage(got["org.opencontainers.image.base.name"])
			if err != nil {
				t.Fatal(err)
			}
			digest, err := img.Digest()
			if err != nil {
				t.Fatal(err)
			}
			value = digest.String()
		}
		actual, set := got[key]
		switch value {
		case "":
			if set {
				t.Errorf("%s annotation %s = %q, want unset", level, key, actual)
			}
		case "{present}":
			if !set {
				t.Errorf("%s annotation %s is unset", level, key)
			}
		default:
			if actual != value {
				t.Errorf("%s annotation %s = %q, want %q", level, key, actual, value)
			}
		}
	}
}

var (
	gzipMagic = []byte{0x1f, 0x8b}
	zstdMagic = []byte{0x28, 0xb5, 0x2f, 0xfd}
)

var layerMagics = map[ggcrtypes.MediaType][]byte{
	ggcrtypes.DockerLayer:  gzipMagic,
	ggcrtypes.OCILayer:     gzipMagic,
	ggcrtypes.OCILayerZStd: zstdMagic,
}

func checkLayerMagics(t *testing.T, image string, want []ggcrtypes.MediaType) {
	t.Helper()
	img, err := getImage(image)
	if err != nil {
		t.Fatalf("getImage %s: %v", image, err)
	}
	layers, err := img.Layers()
	if err != nil {
		t.Fatalf("%s layers: %v", image, err)
	}
	if len(layers) != len(want) {
		t.Fatalf("%s has %d layers, want %d", image, len(layers), len(want))
	}
	for i, l := range layers {
		magic, ok := layerMagics[want[i]]
		if !ok {
			t.Fatalf("%s: no magic bytes known for layer media type %s", image, want[i])
		}
		rc, err := l.Compressed()
		if err != nil {
			t.Fatalf("%s compressed: %v", image, err)
		}
		got := make([]byte, len(magic))
		_, err = io.ReadFull(rc, got)
		rc.Close()
		if err != nil {
			t.Fatalf("%s read magic: %v", image, err)
		}
		testutil.CheckDeepEqual(t, magic, got)
	}
}

func getImageDetails(image string, opts ...remote.Option) (*imageDetails, error) {
	imgRef, err := getImage(image, opts...)
	if err != nil {
		return nil, fmt.Errorf("Couldn't get reference to image %s from remote: %w", image, err)
	}
	layers, err := imgRef.Layers()
	if err != nil {
		return nil, fmt.Errorf("Error getting layers for image %s: %w", image, err)
	}
	digest, err := imgRef.Digest()
	if err != nil {
		return nil, fmt.Errorf("Error getting digest for image %s: %w", image, err)
	}
	return &imageDetails{
		name:      image,
		numLayers: len(layers),
		digest:    digest.Hex,
	}, nil
}

func getLastLayerFiles(image string) ([]string, error) {
	imgRef, err := getImage(image)
	if err != nil {
		return nil, fmt.Errorf("Couldn't get reference to image %s from daemon: %w", image, err)
	}
	layers, err := imgRef.Layers()
	if err != nil {
		return nil, fmt.Errorf("Error getting layers for image %s: %w", image, err)
	}
	readCloser, err := layers[len(layers)-1].Uncompressed()
	if err != nil {
		return nil, err
	}

	tr := tar.NewReader(readCloser)
	var files []string
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		files = append(files, hdr.Name)
	}
	return files, nil
}

type imageDetails struct {
	name      string
	numLayers int
	digest    string
}

func (i imageDetails) String() string {
	return fmt.Sprintf("Image: [%s] Digest: [%s] Number of Layers: [%d]", i.name, i.digest, i.numLayers)
}

func initIntegrationTestConfig() *integrationTestConfig {
	var c integrationTestConfig

	flag.StringVar(&c.imageRepo, "repo", cmp.Or(os.Getenv("IMAGE_REPO"), "localhost:5000"), "The (docker) image repo to build and push images to during the test.")
	// adds the possibility to run a single dockerfile. This is useful since running all images can exhaust the dockerhub pull limit
	flag.StringVar(&c.dockerfilesPattern, "dockerfiles-pattern", "Dockerfile_test*", "The pattern to match dockerfiles with")
	flag.StringVar(&coverageDir, "coverage-dir", "", "Collect executor coverage data into this directory.")
	flag.Parse()

	if c.imageRepo == "" {
		log.Fatal("You must provide a image repository")
	}
	if !strings.HasSuffix(c.imageRepo, "/") {
		c.imageRepo = c.imageRepo + "/"
	}

	dir, err := os.Getwd()
	if err != nil {
		log.Fatalf("Failed to get working directory: %v", err)
	}
	c.dir = dir

	c.dockerMajorVersion = getDockerMajorVersion()
	c.busyboxBaseImage = c.imageRepo + "busybox:latest"
	c.alpineBaseImage = c.imageRepo + "alpine:latest"
	c.onbuildBaseImage = c.imageRepo + "onbuild-base:latest"
	c.onbuildCopyImage = c.imageRepo + "onbuild-copy:latest"
	c.hardlinkBaseImage = c.imageRepo + "hardlink-base:latest"
	c.extractionBaseImage = c.imageRepo + "extraction-base-image:latest"
	c.hijackBaseImage = c.imageRepo + "hijack:latest"
	c.malformedOCIImage = c.imageRepo + "malformed-oci:latest"
	c.mixedMediaTypeImage = c.imageRepo + "mixed-media-type:latest"
	c.nvidiaOperatorBaseImage = c.imageRepo + "nvidia-operator-base:latest"
	c.mz1073BaseImage = c.imageRepo + "test-issue-mz1073-base:latest"
	c.mz1113BaseImage = c.imageRepo + "test-issue-mz1113-base:latest"
	c.mz1172BaseImage = c.imageRepo + "test-issue-mz1172-base:latest"
	c.mz1469BaseImage = c.imageRepo + "test-issue-mz1469-base:latest"
	c.mz1469SurplusBaseImage = c.imageRepo + "test-issue-mz1469-surplus-base:latest"
	c.mz1713BaseImage = c.imageRepo + "test-issue-mz1713-base:latest"
	c.mountedSymlinkBaseImage = c.imageRepo + "mounted-symlink-kaniko-base:latest"
	c.singleManifestBaseImage = c.imageRepo + "single-manifest-base:latest"
	return &c
}

func meetsRequirements() bool {
	requiredTools := []string{"diffoci", "git", "bzip2", "zstd", "xz"}
	hasRequirements := true
	for _, tool := range requiredTools {
		_, err := exec.LookPath(tool)
		if err != nil {
			fmt.Printf("You must have %s installed and on your PATH\n", tool)
			hasRequirements = false
		}
	}
	return hasRequirements
}

// mz677: verify that the kaniko-alpine executor can push with tls
func TestAlpineTLS(t *testing.T) {
	caCert := os.Getenv("TLS_REGISTRY_CERT")
	if caCert == "" {
		t.Fatal("TLS_REGISTRY_CERT not set")
	}

	dockerConfigDir, err := os.MkdirTemp("", "kaniko-docker-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dockerConfigDir)

	loginCmd := exec.Command("docker", "run", "--rm", "--net=host",
		"-v", dockerConfigDir+":/kaniko/.docker",
		"-v", caCert+":/kaniko/ssl/certs/test-registry-ca.crt:ro",
		AlpineImage, "login",
		"--username", "kanikotest",
		"--password", "kanikotest",
		"127.0.0.2:5001",
	)
	out, err := loginCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("kaniko login failed: %v\n%s", err, out)
	}

	cwd := config.dir
	dest := "127.0.0.2:5001/kaniko/mz595-tls:latest"
	_, err = buildKanikoImage(
		t,
		dockerfilesPath,
		"Dockerfile_test_issue_mz595",
		nil,
		[]string{"-c", buildContextPath},
		dest,
		cwd,
		caCert, filepath.Join(dockerConfigDir, "config.json"),
	)
	if err != nil {
		t.Error(err)
	}
}

func writeDockerConfig(t *testing.T, auths map[string]types.AuthConfig) string {
	t.Helper()
	config := configfile.ConfigFile{
		Filename:    filepath.Join(t.TempDir(), "config.json"),
		AuthConfigs: auths,
	}
	err := config.Save()
	if err != nil {
		t.Fatal(err)
	}
	return config.Filename
}

// mz1008: only the usera credential may push to usera/* on the test registry, so a push
// credential resolved at registry scope picks an entry the registry refuses.
func TestPushRepositoryScopedAuth(t *testing.T) {
	caCert := os.Getenv("TLS_REGISTRY_CERT")
	if caCert == "" {
		t.Fatal("TLS_REGISTRY_CERT not set")
	}

	tests := []struct {
		name        string
		auths       map[string]types.AuthConfig
		destination string
	}{{
		name: "repository credential wins over the host credential",
		auths: map[string]types.AuthConfig{
			"127.0.0.2:5001":              {Username: "nouser", Password: "nopassword"},
			"127.0.0.2:5001/usera/mz1008": {Username: "usera", Password: "usera"},
		},
		destination: "127.0.0.2:5001/usera/mz1008:latest",
	}, {
		name: "sibling repository credential is never consulted",
		auths: map[string]types.AuthConfig{
			"127.0.0.2:5001/usera/mz1008": {Username: "usera", Password: "usera"},
			"127.0.0.2:5001/userb/mz1008": {Username: "nouser", Password: "nopassword"},
		},
		destination: "127.0.0.2:5001/usera/mz1008:latest",
	}}

	cwd := config.dir
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := buildKanikoImage(
				t,
				dockerfilesPath,
				"Dockerfile_test_label",
				nil,
				[]string{"-c", buildContextPath},
				tc.destination,
				cwd,
				caCert, writeDockerConfig(t, tc.auths),
			)
			if err != nil {
				t.Error(err)
			}
		})
	}
}

func registryLog(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("docker", "logs", "kaniko-tls-registry").CombinedOutput()
	if err != nil {
		t.Fatalf("reading registry log: %v\n%s", err, out)
	}
	return string(out)
}

// mz1007: the base lives in userb/*, so a push credential that may read it mounts the base
// layers into the destination, and one that may not has to upload them instead.
func TestCrossRepoMountFallback(t *testing.T) {
	caCert := os.Getenv("TLS_REGISTRY_CERT")
	if caCert == "" {
		t.Fatal("TLS_REGISTRY_CERT not set")
	}

	cwd := config.dir
	base := "127.0.0.2:5001/userb/test_issue_mz1007:base"

	seed := writeDockerConfig(t, map[string]types.AuthConfig{
		"127.0.0.2:5001/userb/test_issue_mz1007": {Username: "userb", Password: "userb"},
	})
	_, err := buildKanikoImage(
		t,
		dockerfilesPath,
		"Dockerfile_test_label",
		nil,
		[]string{"-c", buildContextPath},
		base,
		cwd,
		caCert, seed,
	)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		auths      map[string]types.AuthConfig
		repo       string
		mountReply string
	}{{
		name: "mounts the base layers when the push credential may read the source",
		auths: map[string]types.AuthConfig{
			"127.0.0.2:5001": {Username: "kanikotest", Password: "kanikotest"},
		},
		repo:       "mounted",
		mountReply: "201",
	}, {
		name: "uploads the base layers when the mount is refused",
		auths: map[string]types.AuthConfig{
			"127.0.0.2:5001":                         {Username: "usera", Password: "usera"},
			"127.0.0.2:5001/userb/test_issue_mz1007": {Username: "userb", Password: "userb"},
		},
		repo:       "fallback",
		mountReply: "401",
	}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			destination := fmt.Sprintf("127.0.0.2:5001/usera/test_issue_mz1007-%s-%d", tc.repo, time.Now().UnixNano())
			_, err = buildKanikoImage(
				t,
				dockerfilesPath,
				"Dockerfile_test_issue_mz1007",
				[]string{"--build-arg", "BASE=" + base},
				[]string{"-c", buildContextPath},
				destination+":latest",
				cwd,
				caCert, writeDockerConfig(t, tc.auths),
			)
			if err != nil {
				t.Fatal(err)
			}

			repo := strings.TrimPrefix(destination, "127.0.0.2:5001/")
			mounted := false
			for line := range strings.SplitSeq(registryLog(t), "\n") {
				if strings.Contains(line, "/v2/"+repo+"/blobs/uploads/?") && strings.Contains(line, "mount=") && strings.Contains(line, `HTTP/2.0" `+tc.mountReply) {
					mounted = true
				}
			}
			if !mounted {
				t.Errorf("no mount attempt answered %s for %s", tc.mountReply, repo)
			}
		})
	}
}

// TestPathScopedRegistryAuth proves FF_KANIKO_PATH_SCOPED_REGISTRY_AUTH selects a
// credential per repository namespace, not just per registry host. Every case pairs a
// host-level entry the registry refuses for the destination with a namespace-level one it
// accepts, so only a lookup that walks the repository path can push.
func TestPathScopedRegistryAuth(t *testing.T) {
	caCert := os.Getenv("TLS_REGISTRY_CERT")
	if caCert == "" {
		t.Fatal("TLS_REGISTRY_CERT not set")
	}

	// usera and userb each hold only their own namespace, see setup-tls-registry-creds.sh
	const (
		registry = "127.0.0.2:5001"
		anyRepo  = "kanikotest:kanikotest"
		owner    = "usera:usera"
		stranger = "userb:userb"
	)

	cwd := config.dir
	pushDockerfile := filepath.Join(buildContextPath, "testdata", "Dockerfile.trivial")
	pullDockerfile := filepath.Join(buildContextPath, dockerfilesPath, "Dockerfile_test_arg_from_quotes")

	authConfig := func(entries map[string]string) string {
		auths := map[string]map[string]string{}
		for key, cred := range entries {
			auths[key] = map[string]string{"auth": base64.StdEncoding.EncodeToString([]byte(cred))}
		}
		out, err := json.Marshal(map[string]any{"auths": auths})
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}

	writeConfig := func(config string) []string {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
		return []string{"-v", path + ":/kaniko/.docker/config.json:ro"}
	}

	configFile := func(entries map[string]string) []string {
		return writeConfig(authConfig(entries))
	}

	configEnv := func(entries map[string]string) []string {
		return []string{"-e", "DOCKER_AUTH_CONFIG=" + authConfig(entries)}
	}

	run := func(credFlags []string, dockerfile string, args ...string) ([]byte, error) {
		dockerRunFlags := []string{
			"run", "--rm", "--net=host",
			"-v", cwd + ":/workspace:ro",
			"-v", caCert + ":/kaniko/ssl/certs/test-registry-ca.crt:ro",
			"-e", "FF_KANIKO_PATH_SCOPED_REGISTRY_AUTH=1",
		}
		dockerRunFlags = append(dockerRunFlags, credFlags...)
		dockerRunFlags = addCoverageFlags(dockerRunFlags)
		dockerRunFlags = append(dockerRunFlags, ExecutorImage,
			"-f", dockerfile,
			"-c", buildContextPath,
		)
		dockerRunFlags = append(dockerRunFlags, args...)
		return RunCommandWithoutTest(exec.Command("docker", dockerRunFlags...))
	}

	namespaceAuth := map[string]string{
		registry:            stranger,
		registry + "/usera": owner,
	}
	dest := registry + "/usera/mz1002:latest"

	// the pull cases below need this image, so the push runs outside a subtest
	out, err := run(configFile(namespaceAuth), pushDockerfile, "--destination", dest, "--no-push-cache")
	if err != nil {
		t.Fatalf("push with the namespace credential failed: %v\n%s", err, out)
	}

	t.Run("most specific namespace wins", func(t *testing.T) {
		auths := map[string]string{
			registry:                     stranger,
			registry + "/usera":          stranger,
			registry + "/usera/specific": owner,
		}
		out, err := run(configFile(auths), pushDockerfile, "--destination", registry+"/usera/specific/mz1002:latest", "--no-push-cache")
		if err != nil {
			t.Fatalf("push failed for the most specific namespace: %v\n%s", err, out)
		}
	})

	t.Run("credential helper for the exact repository is consulted", func(t *testing.T) {
		// The helper does not exist, so reaching it is what fails the pull.
		// A working host credential proves the failure is not the fallback.
		config, err := json.Marshal(map[string]any{
			"auths":       map[string]map[string]string{registry: {"auth": base64.StdEncoding.EncodeToString([]byte(anyRepo))}},
			"credHelpers": map[string]string{strings.TrimSuffix(dest, ":latest"): "mz1002-missing"},
		})
		if err != nil {
			t.Fatal(err)
		}

		out, err := run(writeConfig(string(config)), pullDockerfile, "--build-arg", "IMAGE_NAME="+dest, "--no-push", "--no-push-cache")
		if err == nil {
			t.Fatalf("expected the credential helper for the exact repository to be consulted, got success:\n%s", out)
		}
		if !bytes.Contains(out, []byte("docker-credential-mz1002-missing")) {
			t.Fatalf("expected the missing credential helper to be reported, got: %v\n%s", err, out)
		}
	})

	t.Run("namespace credential is selected for pull", func(t *testing.T) {
		out, err := run(configFile(namespaceAuth), pullDockerfile, "--build-arg", "IMAGE_NAME="+dest, "--no-push", "--no-push-cache")
		if err != nil {
			t.Fatalf("pull failed: %v\n%s", err, out)
		}
	})

	t.Run("env-only config selects the namespace credential", func(t *testing.T) {
		out, err := run(configEnv(namespaceAuth), pushDockerfile, "--destination", registry+"/usera/mz1002-env:latest", "--no-push-cache")
		if err != nil {
			t.Fatalf("push with DOCKER_AUTH_CONFIG failed: %v\n%s", err, out)
		}
	})

	t.Run("unusable env config is skipped once", func(t *testing.T) {
		// userb cannot push to usera/, so the push succeeds only through config.json
		flags := append(configFile(namespaceAuth),
			"-e", `DOCKER_AUTH_CONFIG={"auths":{"`+registry+`":{"username":"userb","password":"userb"}}}`,
		)
		out, err := run(flags, pullDockerfile, "--build-arg", "IMAGE_NAME="+dest, "--destination", registry+"/usera/mz1678:latest", "--no-push-cache")
		if err != nil {
			t.Fatalf("push with an unusable DOCKER_AUTH_CONFIG failed: %v\n%s", err, out)
		}
		if bytes.Contains(out, []byte("Failed to create credential store")) {
			t.Errorf("docker/cli printed its DOCKER_AUTH_CONFIG parse error:\n%s", out)
		}
		warnings := bytes.Count(out, []byte("ignoring DOCKER_AUTH_CONFIG"))
		keychains := bytes.Count(out, []byte("credential providers by priority"))
		if warnings == 0 || warnings != keychains {
			t.Errorf("expected one skip warning per keychain, got %d warnings for %d keychains:\n%s", warnings, keychains, out)
		}
		if bytes.Contains(out, []byte("env:DOCKER_AUTH_CONFIG")) {
			t.Errorf("the unusable DOCKER_AUTH_CONFIG is listed as a credential provider:\n%s", out)
		}
	})

	// DOCKER_AUTH_CONFIG answers first with userb, only the env helper's usera may access usera/
	probeFlags := append(configEnv(map[string]string{registry: stranger}),
		"-e", "FF_KANIKO_PROBE_CREDENTIALS=1",
		"-e", "KANIKO_127_0_0_2:5001_USER=usera",
		"-e", "KANIKO_127_0_0_2:5001_PASSWORD=usera",
	)

	t.Run("probe skips a credential that cannot push", func(t *testing.T) {
		out, err := run(probeFlags, pushDockerfile, "--destination", registry+"/usera/mz1396:latest", "--cache=true", "--cache-repo", registry+"/usera/mz1396-cache")
		if err != nil {
			t.Fatalf("push with the probed credential failed: %v\n%s", err, out)
		}
	})

	t.Run("probe skips a credential that cannot pull", func(t *testing.T) {
		out, err := run(probeFlags, pullDockerfile, "--build-arg", "IMAGE_NAME="+dest, "--no-push", "--no-push-cache")
		if err != nil {
			t.Fatalf("pull with the probed credential failed: %v\n%s", err, out)
		}
	})

	t.Run("an entry is not offered to a namespace it does not cover", func(t *testing.T) {
		// the registry accepts kanikotest for every namespace, so a push that succeeds here
		// was authenticated with an entry that covers userb only
		auths := map[string]string{registry + "/userb": anyRepo}
		out, err := run(configFile(auths), pushDockerfile, "--destination", registry+"/usera/mz1002-uncovered:latest", "--no-push-cache")
		if err == nil {
			t.Fatalf("expected the userb entry not to authenticate a usera push, got success:\n%s", out)
		}
		if !bytes.Contains(out, []byte("401 Unauthorized")) {
			t.Fatalf("expected an anonymous token request, got: %v\n%s", err, out)
		}
	})
}

// mz745: in kaniko v1.27.0 --custom-platform folds an architecture variant like linux/arm/v7
// into Architecture="arm/v7". diffoci ignores the config platform fields, so rather than a
// docker diff we reuse the cross_compile dockerfile and assert OS/Architecture/Variant directly.
func TestCustomPlatformVariant(t *testing.T) {
	cwd := config.dir
	kanikoImage := GetKanikoImage(config.imageRepo, "issue_mz745")
	_, err := buildKanikoImage(
		t,
		dockerfilesPath,
		"Dockerfile_test_cross_compile",
		nil,
		[]string{"--custom-platform=linux/arm/v7", "-c", buildContextPath},
		kanikoImage,
		cwd,
		"", "",
	)
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := getImageConfig(kanikoImage)
	if err != nil {
		t.Fatal(err)
	}
	testutil.CheckDeepEqual(t, "linux", cfg.OS)
	testutil.CheckDeepEqual(t, "arm", cfg.Architecture)
	testutil.CheckDeepEqual(t, "v7", cfg.Variant)
}

func diffociCmd(image1, image2, platform string, flags ...string) *exec.Cmd {
	if platform != "" {
		flags = append(flags, "--platform="+platform)
	}
	// tests reuse tags, so a cached copy of an earlier run's image would be compared instead
	flags = append([]string{"diff", "--pull=always"}, flags...)
	flags = append(flags, image1, image2)

	return exec.Command("diffoci", flags...)
}

func TestWarmerBake(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	ctxDir := filepath.Join(cwd, "testdata", "test_warmer_bake")
	cacheDir := t.TempDir()

	warmFlags := []string{"run", "--rm", "--net=host", "-u", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())}
	warmFlags = addAuthFlags(warmFlags)
	warmFlags = addCoverageFlags(warmFlags)
	for _, envVariable := range WarmerEnv {
		warmFlags = append(warmFlags, "-e", envVariable)
	}
	warmFlags = append(warmFlags, "-v", ctxDir+":/workspace", "-v", cacheDir+":/cache", WarmerImage,
		"bake", "/workspace/kaniko-bake.hcl", "--cache-dir=/cache")
	out, err := RunCommandWithoutTest(exec.Command("docker", warmFlags...))
	t.Logf("warmer bake output:\n%s", out)
	if err != nil {
		t.Fatalf("warmer bake failed: %v", err)
	}
	// target "app" does not build the unused stage
	unused := "ubuntu:24.04@sha256:68ee22004a9109b44973313b02ff7b1de250f1de0f5ecb628d73f579aaff33ac"
	if strings.Contains(string(out), unused) {
		t.Fatalf("warmer bake output must not contain %s", unused)
	}

	// Without a network, the base images can only come from the warmed cache.
	buildFlags := []string{"run", "--rm", "--network=none", "-v", ctxDir + ":/workspace", "-v", cacheDir + ":/cache"}
	buildFlags = addCoverageFlags(buildFlags)
	buildFlags = addKanikoEnvFlags(buildFlags, t.Name())
	buildFlags = append(buildFlags, ExecutorImage,
		"bake", "/workspace/kaniko-bake.hcl", "--no-push", "--cache=true", "--no-push-cache", "--cache-dir=/cache")
	out, err = RunCommandWithoutTest(exec.Command("docker", buildFlags...))
	t.Logf("executor bake output:\n%s", out)
	if err != nil {
		t.Fatalf("executor bake failed: %v", err)
	}
}

func TestWarmerBakeFailLate(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	ctxDir := filepath.Join(cwd, "testdata", "test_warmer_bake")
	cacheDir := t.TempDir()
	warm := func(args ...string) (string, error) {
		warmFlags := []string{"run", "--rm", "--net=host", "-u", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())}
		warmFlags = addAuthFlags(warmFlags)
		warmFlags = addCoverageFlags(warmFlags)
		warmFlags = append(warmFlags, "-v", ctxDir+":/workspace", "-v", cacheDir+":/cache", WarmerImage, "--cache-dir=/cache")
		out, err := RunCommandWithoutTest(exec.Command("docker", append(warmFlags, args...)...))
		t.Logf("warmer output:\n%s", out)
		return string(out), err
	}

	out, err := warm("bake", "/workspace/kaniko-bake-mz1433.hcl")
	if err == nil {
		t.Fatal("warmer bake must fail when a target fails to warm")
	}
	s := `target "missing"`
	if !strings.Contains(out, s) {
		t.Fatalf("output must contain %s", s)
	}

	// The failing run above warmed the target that comes after the failing one.
	image := "alpine:3.12@sha256:cb64bbe7fa613666c234e1090e91427314ee18ec6420e9426cf4e7f314056813"
	out, err = warm("-i", image)
	if err != nil {
		t.Fatalf("Unable to warm %s: %s", image, err)
	}
	s = "Image already in cache: " + image
	if !strings.Contains(out, s) {
		t.Fatalf("output must contain %s", s)
	}
}

// diffoci compares the container images image1 and image2 and fails if they differ.
func diffoci(t *testing.T, image1, image2 string, flags ...string) {
	var platform string
	if p, ok := platformMap[t.Name()]; ok {
		platform = fmt.Sprintf("%s/%s", p.OS, p.Architecture)
	}
	flags = append(flags, "--ignore-image-name", "--ignore-image-timestamps")
	flags = append(flags, diffArgsMap[t.Name()]...)
	diff := RunCommand(diffociCmd(image1, image2, platform, flags...), t)
	t.Logf("diff = %s", string(diff))
}
