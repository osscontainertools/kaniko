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

package structuretest

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/util"
)

type tarItem struct {
	name     string
	typeflag byte
	mode     int64
	uid      int
	gid      int
	body     string
	linkname string
}

func makeLayer(t *testing.T, items []tarItem) v1.Layer {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, it := range items {
		tf := it.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		mode := it.mode
		if mode == 0 {
			if tf == tar.TypeDir {
				mode = 0o755
			} else {
				mode = 0o644
			}
		}
		hdr := &tar.Header{
			Name:     it.name,
			Typeflag: tf,
			Mode:     mode,
			Uid:      it.uid,
			Gid:      it.gid,
			Size:     int64(len(it.body)),
			Linkname: it.linkname,
		}
		if tf != tar.TypeReg {
			hdr.Size = 0
		}
		err := tw.WriteHeader(hdr)
		if err != nil {
			t.Fatalf("writing tar header %s: %v", it.name, err)
		}
		if tf == tar.TypeReg && len(it.body) > 0 {
			_, err = tw.Write([]byte(it.body))
			if err != nil {
				t.Fatalf("writing tar body %s: %v", it.name, err)
			}
		}
	}
	err := tw.Close()
	if err != nil {
		t.Fatalf("closing tar writer: %v", err)
	}
	raw := buf.Bytes()
	layer, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(raw)), nil
	})
	if err != nil {
		t.Fatalf("creating layer: %v", err)
	}
	return layer
}

func buildTestImage(t *testing.T, cfg v1.Config, layers ...v1.Layer) v1.Image {
	t.Helper()
	img := empty.Image
	if len(layers) > 0 {
		var err error
		img, err = mutate.AppendLayers(img, layers...)
		if err != nil {
			t.Fatalf("appending layers: %v", err)
		}
	}
	img, err := mutate.Config(img, cfg)
	if err != nil {
		t.Fatalf("setting config: %v", err)
	}
	return img
}

func TestParseValidation(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantErr string
	}{
		{
			name: "valid minimal",
			input: `{
				"schemaVersion": "2.0.0",
				"metadataTest": {
					"envVars": [{"key": "FOO", "value": "bar"}],
					"unboundEnvVars": ["DEBUG", {"key": "SECRET"}]
				}
			}`,
		},
		{
			name:    "unsupported schemaVersion",
			input:   `{"schemaVersion": "1.0.0"}`,
			wantErr: "unsupported schemaVersion",
		},
		{
			name:    "unknown field rejected",
			input:   `{"schemaVersion": "2.0.0", "fileExistanceTests": []}`,
			wantErr: "unknown field",
		},
		{
			name:    "unknown unboundEnvVars field rejected",
			input:   `{"metadataTest": {"unboundEnvVars": [{"key": "A", "extra": true}]}}`,
			wantErr: "unknown field",
		},
		{
			name:    "trailing JSON rejected",
			input:   `{"schemaVersion": "2.0.0"} {"extra": true}`,
			wantErr: "trailing",
		},
		{
			name:    "commandTests rejected",
			input:   `{"schemaVersion": "2.0.0", "commandTests": [{"name": "c"}]}`,
			wantErr: "commandTests are not supported",
		},
		{
			name:    "licenseTests rejected",
			input:   `{"schemaVersion": "2.0.0", "licenseTests": [{"debian": true}]}`,
			wantErr: "licenseTests are not supported",
		},
		{
			name:    "invalid env regex",
			input:   `{"metadataTest": {"envVars": [{"key": "A", "value": "[unclosed", "isRegex": true}]}}`,
			wantErr: "invalid regex",
		},
		{
			name:    "missing shouldExist rejected",
			input:   `{"fileExistenceTests": [{"name": "x", "path": "/a"}]}`,
			wantErr: "shouldExist must be set",
		},
		{
			name:    "invalid isExecutableBy",
			input:   `{"fileExistenceTests": [{"name": "x", "path": "/a", "shouldExist": true, "isExecutableBy": "world"}]}`,
			wantErr: "invalid isExecutableBy",
		},
		{
			name:    "invalid fileContent regex",
			input:   `{"fileContentTests": [{"name": "x", "path": "/a", "expectedContents": ["[bad"]}]}`,
			wantErr: "invalid expectedContents regex",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(tc.input))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %q", tc.wantErr, err.Error())
			}
		})
	}
}

func TestMetadataTest(t *testing.T) {
	img := buildTestImage(t, v1.Config{
		Env: []string{"PATH=/usr/bin", "APP_ENV=production", "VERSION=v1.2.3"},
		Labels: map[string]string{
			"org.example.team": "platform",
			"org.example.sha":  "abc1234",
		},
		ExposedPorts: map[string]struct{}{
			"8080/tcp": {},
			"53/udp":   {},
		},
		Volumes: map[string]struct{}{
			"/data": {},
		},
		Entrypoint: []string{"/usr/local/bin/app"},
		Cmd:        []string{"--serve"},
		WorkingDir: "/app",
		User:       "1000:1000",
	})

	passJSON := `{
		"schemaVersion": "2.0.0",
		"metadataTest": {
			"envVars": [
				{"key": "APP_ENV", "value": "production"},
				{"key": "VERSION", "value": "^v[0-9]+\\.[0-9]+\\.[0-9]+$", "isRegex": true}
			],
			"env": [
				{"key": "PATH", "value": "/usr/bin"}
			],
			"unboundEnvVars": ["DEBUG", {"key": "SECRET"}],
			"labels": [
				{"key": "org.example.team", "value": "platform"},
				{"key": "org.example.sha", "value": "^[0-9a-f]{7}$", "isRegex": true}
			],
			"exposedPorts": ["8080", "8080/tcp", "53/udp"],
			"unexposedPorts": ["22", "8080/udp"],
			"volumes": ["/data"],
			"unmountedVolumes": ["/var/log"],
			"entrypoint": ["/usr/local/bin/app"],
			"cmd": ["--serve"],
			"workdir": "/app",
			"user": "1000:1000"
		}
	}`
	cfg, err := Parse(strings.NewReader(passJSON))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	err = Run(cfg, img, t.TempDir(), false)
	if err != nil {
		t.Fatalf("expected metadata tests to pass, got: %v", err)
	}

	failJSON := `{
		"metadataTest": {
			"envVars": [{"key": "APP_ENV", "value": "staging"}],
			"unboundEnvVars": ["APP_ENV"],
			"labels": [{"key": "missing", "value": "x"}],
			"exposedPorts": ["9090"],
			"unexposedPorts": ["8080"],
			"volumes": ["/missing"],
			"unmountedVolumes": ["/data"],
			"entrypoint": [],
			"cmd": ["--other"],
			"workdir": "/other",
			"user": "root"
		}
	}`
	failCfg, err := Parse(strings.NewReader(failJSON))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	err = Run(failCfg, img, t.TempDir(), false)
	if err == nil {
		t.Fatal("expected metadata tests to fail, got nil")
	}
	for _, substr := range []string{
		`env var "APP_ENV" value "production"`,
		`env var "APP_ENV" should not be set`,
		`label "missing" is not set`,
		`port "9090" is not exposed`,
		`port "8080" should not be exposed`,
		`volume "/missing" is not mounted`,
		`volume "/data" should not be mounted`,
		`entrypoint [/usr/local/bin/app] does not match expected []`,
		`cmd [--serve] does not match expected [--other]`,
		`workdir "/app" does not match expected "/other"`,
		`user "1000:1000" does not match expected "root"`,
	} {
		if !strings.Contains(err.Error(), substr) {
			t.Errorf("expected error to contain %q, got:\n%v", substr, err)
		}
	}
}

func TestImageLayersInspection(t *testing.T) {
	baseLayer := makeLayer(t, []tarItem{
		{name: "usr", typeflag: tar.TypeDir, mode: 0o755},
		{name: "usr/bin", typeflag: tar.TypeDir, mode: 0o755},
		{name: "usr/bin/tool", typeflag: tar.TypeReg, mode: 0o755, uid: 0, gid: 0, body: "#!/bin/sh\necho ok\n"},
		{name: "bin", typeflag: tar.TypeSymlink, linkname: "usr/bin"},
		{name: "etc", typeflag: tar.TypeDir, mode: 0o755},
		{name: "etc/old.conf", typeflag: tar.TypeReg, mode: 0o644, body: "legacy=true\n"},
		{name: "var", typeflag: tar.TypeDir, mode: 0o755},
		{name: "var/cache", typeflag: tar.TypeDir, mode: 0o755},
		{name: "var/cache/stale", typeflag: tar.TypeReg, mode: 0o644, body: "stale"},
	})
	topLayer := makeLayer(t, []tarItem{
		{name: "etc/.wh.old.conf", typeflag: tar.TypeReg},
		{name: "var/cache/.wh..wh..opq", typeflag: tar.TypeReg},
		{name: "var/cache/fresh", typeflag: tar.TypeReg, mode: 0o640, uid: 1000, gid: 2000, body: "mode=prod\n"},
		{name: "app", typeflag: tar.TypeDir, mode: 0o755},
		{name: "app/config.ini", typeflag: tar.TypeReg, mode: 0o644, uid: 0, gid: 0, body: "port=8080\nenv=prod\n"},
		{name: "app/config.link", typeflag: tar.TypeSymlink, linkname: "config.ini"},
		{name: "app/config.hard", typeflag: tar.TypeLink, linkname: "app/config.ini"},
		{name: "app/dangling", typeflag: tar.TypeSymlink, linkname: "/does/not/exist"},
	})
	img := buildTestImage(t, v1.Config{}, baseLayer, topLayer)

	cfgJSON := `{
		"schemaVersion": "2.0.0",
		"fileExistenceTests": [
			{"name": "tool via symlink dir", "path": "/bin/tool", "shouldExist": true, "permissions": "-rwxr-xr-x", "uid": 0, "gid": 0, "isExecutableBy": "owner"},
			{"name": "whited out file", "path": "/etc/old.conf", "shouldExist": false},
			{"name": "opaque dir old file", "path": "/var/cache/stale", "shouldExist": false},
			{"name": "opaque dir new file", "path": "/var/cache/fresh", "shouldExist": true, "permissions": "-rw-r-----", "uid": 1000, "gid": 2000},
			{"name": "hard link file", "path": "/app/config.hard", "shouldExist": true, "permissions": "-rw-r--r--"},
			{"name": "dangling symlink absent", "path": "/app/dangling", "shouldExist": false}
		],
		"fileContentTests": [
			{"name": "config via symlink", "path": "/app/config.link", "expectedContents": ["port=8080", "env=prod"], "excludedContents": ["debug=true"]},
			{"name": "config via hardlink", "path": "/app/config.hard", "expectedContents": ["port=8080"]},
			{"name": "fresh cache file", "path": "/var/cache/fresh", "expectedContents": ["mode=prod"]}
		]
	}`
	cfg, err := Parse(strings.NewReader(cfgJSON))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	err = Run(cfg, img, t.TempDir(), false)
	if err != nil {
		t.Fatalf("expected layer-based tests to pass, got: %v", err)
	}
}

func TestUnpackedRootFSInspection(t *testing.T) {
	origFS := util.FSys
	util.FSys = util.OSFS{}
	defer func() { util.FSys = origFS }()

	root := t.TempDir()
	appDir := filepath.Join(root, "app")
	err := os.MkdirAll(appDir, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	binPath := filepath.Join(appDir, "run.sh")
	err = os.WriteFile(binPath, []byte("#!/bin/sh\necho ready\n"), 0o750)
	if err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	err = os.Symlink("run.sh", filepath.Join(appDir, "latest.sh"))
	if err != nil {
		t.Fatalf("symlink: %v", err)
	}

	img := buildTestImage(t, v1.Config{})
	passJSON := `{
		"schemaVersion": "2.0.0",
		"fileExistenceTests": [
			{"name": "script exists", "path": "/app/run.sh", "shouldExist": true, "permissions": "-rwxr-x---", "isExecutableBy": "group"},
			{"name": "missing absent", "path": "/app/nope", "shouldExist": false}
		],
		"fileContentTests": [
			{"name": "script contents via symlink", "path": "/app/latest.sh", "expectedContents": ["echo ready"], "excludedContents": ["secret"]}
		]
	}`
	cfg, err := Parse(strings.NewReader(passJSON))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	err = Run(cfg, img, root, true)
	if err != nil {
		t.Fatalf("expected unpacked tests to pass, got: %v", err)
	}

	failJSON := `{
		"fileExistenceTests": [
			{"name": "not other executable", "path": "/app/run.sh", "shouldExist": true, "isExecutableBy": "other"}
		],
		"fileContentTests": [
			{"name": "excluded matches", "path": "/app/run.sh", "excludedContents": ["ready"]}
		]
	}`
	failCfg, err := Parse(strings.NewReader(failJSON))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	err = Run(failCfg, img, root, true)
	if err == nil {
		t.Fatal("expected unpacked tests to fail, got nil")
	}
	if !strings.Contains(err.Error(), "not executable by other") || !strings.Contains(err.Error(), `excluded content "ready" found`) {
		t.Fatalf("unexpected error output: %v", err)
	}
}

func TestKanikoDirExcluded(t *testing.T) {
	origFS := util.FSys
	util.FSys = util.OSFS{}
	defer func() { util.FSys = origFS }()

	root := t.TempDir()
	kanikoDir := filepath.Join(root, "kaniko")
	err := os.MkdirAll(kanikoDir, 0o755)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	err = os.WriteFile(filepath.Join(kanikoDir, "secret.txt"), []byte("top-secret"), 0o600)
	if err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	err = os.Symlink("/kaniko/secret.txt", filepath.Join(root, "escape"))
	if err != nil {
		t.Fatalf("symlink: %v", err)
	}

	origRoot := config.RootDir
	origKaniko := config.KanikoDir
	config.RootDir = root
	config.KanikoDir = kanikoDir
	defer func() {
		config.RootDir = origRoot
		config.KanikoDir = origKaniko
	}()

	img := buildTestImage(t, v1.Config{})

	// Direct check against kaniko dir must report absent.
	absentJSON := `{
		"fileExistenceTests": [
			{"name": "kaniko secret absent", "path": "/kaniko/secret.txt", "shouldExist": false}
		]
	}`
	cfg, err := Parse(strings.NewReader(absentJSON))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	err = Run(cfg, img, root, true)
	if err != nil {
		t.Fatalf("expected kaniko dir path to be absent, got: %v", err)
	}

	// Symlink escaping into kaniko dir must fail.
	escapeJSON := `{
		"fileContentTests": [
			{"name": "escape symlink", "path": "/escape", "expectedContents": ["top-secret"]}
		]
	}`
	escapeCfg, err := Parse(strings.NewReader(escapeJSON))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	err = Run(escapeCfg, img, root, true)
	if err == nil || !strings.Contains(err.Error(), "kaniko directory") {
		t.Fatalf("expected kaniko directory error, got: %v", err)
	}
}

func TestVolumePathInspectedFromImageLayers(t *testing.T) {
	origFS := util.FSys
	util.FSys = util.OSFS{}
	defer func() { util.FSys = origFS }()

	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	appDir := filepath.Join(root, "app")
	err := os.MkdirAll(dataDir, 0o755)
	if err != nil {
		t.Fatalf("mkdir data: %v", err)
	}
	err = os.MkdirAll(appDir, 0o755)
	if err != nil {
		t.Fatalf("mkdir app: %v", err)
	}
	err = os.WriteFile(filepath.Join(dataDir, "before.txt"), []byte("from-layer\n"), 0o644)
	if err != nil {
		t.Fatalf("writeFile before: %v", err)
	}
	err = os.WriteFile(filepath.Join(dataDir, "after.txt"), []byte("ephemeral\n"), 0o644)
	if err != nil {
		t.Fatalf("writeFile after: %v", err)
	}
	err = os.Symlink("/data/after.txt", filepath.Join(appDir, "after-link"))
	if err != nil {
		t.Fatalf("symlink: %v", err)
	}

	origRoot := config.RootDir
	config.RootDir = root
	defer func() { config.RootDir = origRoot }()

	util.AddVolumePathToIgnoreList(dataDir)
	defer util.RemoveVolumePathFromIgnoreList(dataDir)

	layer := makeLayer(t, []tarItem{
		{name: "data", typeflag: tar.TypeDir, mode: 0o755},
		{name: "data/before.txt", typeflag: tar.TypeReg, mode: 0o644, body: "from-layer\n"},
		{name: "app", typeflag: tar.TypeDir, mode: 0o755},
		{name: "app/after-link", typeflag: tar.TypeSymlink, linkname: "/data/after.txt"},
	})
	img := buildTestImage(t, v1.Config{
		Volumes: map[string]struct{}{"/data": {}},
	}, layer)

	cfgJSON := `{
		"schemaVersion": "2.0.0",
		"fileExistenceTests": [
			{"name": "pre-volume file in image", "path": "/data/before.txt", "shouldExist": true, "permissions": "-rw-r--r--"},
			{"name": "post-volume file omitted from image", "path": "/data/after.txt", "shouldExist": false},
			{"name": "symlink to post-volume file omitted", "path": "/app/after-link", "shouldExist": false}
		],
		"fileContentTests": [
			{"name": "pre-volume content from layer", "path": "/data/before.txt", "expectedContents": ["from-layer"]}
		]
	}`
	cfg, err := Parse(strings.NewReader(cfgJSON))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	err = Run(cfg, img, root, true)
	if err != nil {
		t.Fatalf("expected volume layer checks to pass, got: %v", err)
	}
}

func TestImplicitDirectoriesInImageLayers(t *testing.T) {
	baseLayer := makeLayer(t, []tarItem{
		{name: "custom", typeflag: tar.TypeDir, mode: 0o750, uid: 1000, gid: 2000},
		{name: "removed/old.txt", typeflag: tar.TypeReg, mode: 0o644, body: "old"},
		{name: "recreated", typeflag: tar.TypeDir, mode: 0o700, uid: 500, gid: 500},
		{name: "recreated/old.txt", typeflag: tar.TypeReg, mode: 0o644, body: "old"},
	})
	topLayer := makeLayer(t, []tarItem{
		{name: "implicit/nested/file.txt", typeflag: tar.TypeReg, mode: 0o644, body: "hello"},
		{name: "custom/child.txt", typeflag: tar.TypeReg, mode: 0o644, body: "child"},
		{name: ".wh.removed", typeflag: tar.TypeReg},
		{name: ".wh.recreated", typeflag: tar.TypeReg},
		{name: "recreated/new.txt", typeflag: tar.TypeReg, mode: 0o644, body: "new"},
	})
	img := buildTestImage(t, v1.Config{}, baseLayer, topLayer)

	passJSON := `{
		"schemaVersion": "2.0.0",
		"fileExistenceTests": [
			{"name": "implicit parent exists", "path": "/implicit", "shouldExist": true, "permissions": "drwxr-xr-x", "uid": 0, "gid": 0},
			{"name": "implicit nested dir exists", "path": "/implicit/nested", "shouldExist": true, "permissions": "drwxr-xr-x"},
			{"name": "explicit base dir metadata preserved", "path": "/custom", "shouldExist": true, "permissions": "drwxr-x---", "uid": 1000, "gid": 2000},
			{"name": "whited out implicit dir absent", "path": "/removed", "shouldExist": false},
			{"name": "recreated implicit dir uses default metadata", "path": "/recreated", "shouldExist": true, "permissions": "drwxr-xr-x", "uid": 0, "gid": 0}
		]
	}`
	cfg, err := Parse(strings.NewReader(passJSON))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	err = Run(cfg, img, t.TempDir(), false)
	if err != nil {
		t.Fatalf("expected implicit directory checks to pass, got: %v", err)
	}

	contentErrJSON := `{
		"fileContentTests": [
			{"name": "implicit dir not regular file", "path": "/implicit", "expectedContents": ["anything"]}
		]
	}`
	contentCfg, err := Parse(strings.NewReader(contentErrJSON))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	err = Run(contentCfg, img, t.TempDir(), false)
	if err == nil || !strings.Contains(err.Error(), "is not a regular file") {
		t.Fatalf("expected non-regular file error, got: %v", err)
	}
}
