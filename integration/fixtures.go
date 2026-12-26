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
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

var fixtureModTime = time.Unix(1600000000, 0)

type tarEntry struct {
	name     string
	typeflag byte
	mode     int64
	content  string
}

func buildTar(entries []tarEntry) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		hdr := &tar.Header{
			Name:     e.name,
			Typeflag: e.typeflag,
			Mode:     e.mode,
			ModTime:  fixtureModTime,
		}
		if e.typeflag == tar.TypeReg {
			hdr.Size = int64(len(e.content))
		}
		// a symlink's content is its target
		if e.typeflag == tar.TypeSymlink {
			hdr.Linkname = e.content
		}
		err := tw.WriteHeader(hdr)
		if err != nil {
			return nil, err
		}
		if e.typeflag == tar.TypeReg {
			_, err = tw.Write([]byte(e.content))
			if err != nil {
				return nil, err
			}
		}
	}
	err := tw.Close()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gzipBytes(in []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, err := zw.Write(in)
	if err != nil {
		return nil, err
	}
	err = zw.Close()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// bzip2Bytes and zstdBytes shell out because the standard library has no writer for either.
func bzip2Bytes(in []byte) ([]byte, error) {
	return compressBytes(in, "bzip2", "-c")
}

func zstdBytes(in []byte) ([]byte, error) {
	return compressBytes(in, "zstd", "-q", "-c")
}

func xzBytes(in []byte) ([]byte, error) {
	return compressBytes(in, "xz", "-c")
}

func compressBytes(in []byte, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Stdin = bytes.NewReader(in)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out.Bytes(), nil
}

var tarFixtureNames = []string{"file.tar", "file.tar.gz", "file.bz2", "file.tar.xz", "file.tar.zst", "sys.tar.gz", "plain.gz", "junk.gz", "mz1562.tar.gz", "mz1562_symlink.tar", "mz1702.tar", "mz1563.tar"}

func tarFixtureDir(config *integrationTestConfig) string {
	return filepath.Join(config.dir, "context", "tars")
}

// generateTarFixtures writes the tar archives consumed by the ADD integration
// tests into context/tars, so the repository holds no committed binary archives.
func generateTarFixtures(config *integrationTestConfig) error {
	dir := tarFixtureDir(config)
	err := os.MkdirAll(dir, 0o755)
	if err != nil {
		return err
	}

	plain, err := buildTar([]tarEntry{
		{name: "./", typeflag: tar.TypeDir, mode: 0o755},
		{name: "./uncompressedFile", typeflag: tar.TypeReg, mode: 0o644},
	})
	if err != nil {
		return err
	}

	gzipped, err := buildTar([]tarEntry{
		{name: "./", typeflag: tar.TypeDir, mode: 0o755},
		{name: "./compressedFile", typeflag: tar.TypeReg, mode: 0o644, content: "compressed\n"},
	})
	if err != nil {
		return err
	}

	bzipped, err := buildTar([]tarEntry{
		{name: "./", typeflag: tar.TypeDir, mode: 0o755},
		{name: "./bzCompressedFile", typeflag: tar.TypeReg, mode: 0o644, content: "bzip\n"},
	})
	if err != nil {
		return err
	}

	sys, err := buildTar([]tarEntry{
		{name: "sys/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "sys/fs/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "sys/fs/foo", typeflag: tar.TypeReg, mode: 0o644},
	})
	if err != nil {
		return err
	}

	zstded, err := buildTar([]tarEntry{
		{name: "./", typeflag: tar.TypeDir, mode: 0o755},
		{name: "./zstdCompressedFile", typeflag: tar.TypeReg, mode: 0o644, content: "zstd\n"},
	})
	if err != nil {
		return err
	}

	xzed, err := buildTar([]tarEntry{
		{name: "./", typeflag: tar.TypeDir, mode: 0o755},
		{name: "./xzCompressedFile", typeflag: tar.TypeReg, mode: 0o644, content: "xz\n"},
	})
	if err != nil {
		return err
	}

	mz1562, err := buildTar([]tarEntry{
		{name: "./", typeflag: tar.TypeDir, mode: 0o755},
		// a file before build/, otherwise the destination inherits its 0700 (mz1563)
		{name: "./main.txt", typeflag: tar.TypeReg, mode: 0o644, content: "main\n"},
		{name: "./build/", typeflag: tar.TypeDir, mode: 0o700},
		{name: "./build/artifact.txt", typeflag: tar.TypeReg, mode: 0o644, content: "artifact\n"},
		{name: "./build/other.o", typeflag: tar.TypeReg, mode: 0o644, content: "other\n"},
		{name: "./debug.log", typeflag: tar.TypeReg, mode: 0o644, content: "debug\n"},
		// an absolute name while an excluded entry is held back
		{name: "/keep.txt", typeflag: tar.TypeReg, mode: 0o644, content: "keep\n"},
		{name: "./subdir/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "./subdir/debug.log", typeflag: tar.TypeReg, mode: 0o644, content: "debug\n"},
	})
	if err != nil {
		return err
	}

	// an excluded symlink parent must not replace the existing directory a kept child lands in
	mz1562Symlink, err := buildTar([]tarEntry{
		{name: "./private", typeflag: tar.TypeSymlink, mode: 0o777, content: "/elsewhere"},
		{name: "./private/keep.txt", typeflag: tar.TypeReg, mode: 0o644, content: "keep\n"},
	})
	if err != nil {
		return err
	}

	mz1702, err := buildTar([]tarEntry{
		{name: "real/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "data", typeflag: tar.TypeSymlink, mode: 0o777, content: "/real"},
	})
	if err != nil {
		return err
	}

	mz1563, err := buildTar([]tarEntry{
		{name: "a/b/", typeflag: tar.TypeDir, mode: 0o700},
		{name: "a/b/artifact.txt", typeflag: tar.TypeReg, mode: 0o644, content: "artifact\n"},
	})
	if err != nil {
		return err
	}

	gzippedGz, err := gzipBytes(gzipped)
	if err != nil {
		return err
	}
	zstdedZst, err := zstdBytes(zstded)
	if err != nil {
		return err
	}
	xzedXz, err := xzBytes(xzed)
	if err != nil {
		return err
	}
	sysGz, err := gzipBytes(sys)
	if err != nil {
		return err
	}
	bzippedBz, err := bzip2Bytes(bzipped)
	if err != nil {
		return err
	}
	plainGz, err := gzipBytes([]byte("this is non-tar gzipped content\n"))
	if err != nil {
		return err
	}
	mz1562Gz, err := gzipBytes(mz1562)
	if err != nil {
		return err
	}

	fixtures := map[string][]byte{
		"file.tar":           plain,
		"file.tar.gz":        gzippedGz,
		"file.bz2":           bzippedBz,
		"file.tar.xz":        xzedXz,
		"file.tar.zst":       zstdedZst,
		"sys.tar.gz":         sysGz,
		"plain.gz":           plainGz,
		"junk.gz":            []byte("\x1f\x8bnot a gzip stream\n"),
		"mz1562.tar.gz":      mz1562Gz,
		"mz1562_symlink.tar": mz1562Symlink,
		"mz1702.tar":         mz1702,
		"mz1563.tar":         mz1563,
	}
	for name, data := range fixtures {
		err = os.WriteFile(filepath.Join(dir, name), data, 0o644)
		if err != nil {
			return err
		}
	}
	return nil
}

func removeTarFixtures(config *integrationTestConfig) {
	dir := tarFixtureDir(config)
	for _, name := range tarFixtureNames {
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// Credentials are split so the repository never holds a complete one.
var credentialFixtures = map[string]string{
	"env_token":      "GH_TOKEN=" + "ghp" + "_" + "3ClSkgLv3iyNGctYU0i1vLfUVXDahWURXvZS\n",
	"env_pem":        "KEY=" + "-----BEGIN " + "PRIVATE KEY-----\nMIIEvQIBADANBgkq\nhkiG9w0BAQEFAASC\n-----END " + "PRIVATE KEY-----\n",
	"env_harmless":   "PORT=8080\nDB=postgres://app:password@db:5432/app\n",
	"npmrc_token":    "//registry.npmjs.org/:_authToken=" + "npm" + "_" + "e5tL7LuakMqum8xEAOTeboI3pLo4RKCIWbTw\n",
	"npmrc_harmless": "registry=https://registry.npmjs.org/\n//registry.npmjs.org/:_authToken=${NPM_TOKEN}\n",
}

func generateCredentialFixtures(config *integrationTestConfig) error {
	dir := filepath.Join(config.dir, "context", "credentials")
	err := os.MkdirAll(dir, 0o755)
	if err != nil {
		return err
	}
	for name, content := range credentialFixtures {
		err = os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)
		if err != nil {
			return err
		}
	}
	return nil
}

func removeCredentialFixtures(config *integrationTestConfig) {
	dir := filepath.Join(config.dir, "context", "credentials")
	for name := range credentialFixtures {
		_ = os.Remove(filepath.Join(dir, name))
	}
}
