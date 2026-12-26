/*
Copyright 2020 Google LLC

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

package executor

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	"github.com/osscontainertools/kaniko/testutil"
)

func readDirectory(dirName string) ([]fs.FileInfo, error) {
	entries, err := os.ReadDir(dirName)
	if err != nil {
		return nil, err
	}

	testDir := make([]fs.FileInfo, 0, len(entries))

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		testDir = append(testDir, info)
	}
	return testDir, err
}

func TestCopyCommand_Multistage(t *testing.T) {
	t.Run("copy a file across multistage", func(t *testing.T) {
		testDir, fn := setupMultistageTests(t)
		defer fn()
		dockerFile := `
FROM scratch as first
COPY foo/bam.txt copied/
ENV test test

From scratch as second
COPY --from=first copied/bam.txt output/bam.txt`
		err := os.WriteFile(filepath.Join(testDir, "workspace", "Dockerfile"), []byte(dockerFile), 0o755)
		if err != nil {
			t.Fatal(err)
		}
		opts := &config.KanikoOptions{
			DockerfilePath: filepath.Join(testDir, "workspace", "Dockerfile"),
			SrcContext:     filepath.Join(testDir, "workspace"),
			SnapshotMode:   constants.SnapshotModeFull,
		}
		err = DoBuild(opts, make(chan *Output, 1))
		testutil.CheckNoError(t, err)
		// Check Image has one layer bam.txt
		files, err := readDirectory(filepath.Join(testDir, "output"))
		if err != nil {
			t.Fatal(err)
		}
		testutil.CheckDeepEqual(t, 1, len(files))
		testutil.CheckDeepEqual(t, files[0].Name(), "bam.txt")
	})

	t.Run("copy a file across multistage into a directory", func(t *testing.T) {
		testDir, fn := setupMultistageTests(t)
		defer fn()
		dockerFile := `
FROM scratch as first
COPY foo/bam.txt copied/
ENV test test

From scratch as second
COPY --from=first copied/bam.txt output/`
		err := os.WriteFile(filepath.Join(testDir, "workspace", "Dockerfile"), []byte(dockerFile), 0o755)
		if err != nil {
			t.Fatal(err)
		}
		opts := &config.KanikoOptions{
			DockerfilePath: filepath.Join(testDir, "workspace", "Dockerfile"),
			SrcContext:     filepath.Join(testDir, "workspace"),
			SnapshotMode:   constants.SnapshotModeFull,
		}
		err = DoBuild(opts, make(chan *Output, 1))
		testutil.CheckNoError(t, err)
		files, err := readDirectory(filepath.Join(testDir, "output"))
		if err != nil {
			t.Fatal(err)
		}
		testutil.CheckDeepEqual(t, 1, len(files))
		testutil.CheckDeepEqual(t, files[0].Name(), "bam.txt")
	})

	t.Run("copy directory across multistage into a directory", func(t *testing.T) {
		testDir, fn := setupMultistageTests(t)
		defer fn()
		dockerFile := `
FROM scratch as first
COPY foo copied
ENV test test

From scratch as second
COPY --from=first copied another`
		err := os.WriteFile(filepath.Join(testDir, "workspace", "Dockerfile"), []byte(dockerFile), 0o755)
		if err != nil {
			t.Fatal(err)
		}
		opts := &config.KanikoOptions{
			DockerfilePath: filepath.Join(testDir, "workspace", "Dockerfile"),
			SrcContext:     filepath.Join(testDir, "workspace"),
			SnapshotMode:   constants.SnapshotModeFull,
		}
		err = DoBuild(opts, make(chan *Output, 1))
		testutil.CheckNoError(t, err)
		// Check Image has one layer bam.txt
		files, err := readDirectory(filepath.Join(testDir, "another"))
		if err != nil {
			t.Fatal(err)
		}
		testutil.CheckDeepEqual(t, 2, len(files))
		testutil.CheckDeepEqual(t, files[0].Name(), "bam.link")
		testutil.CheckDeepEqual(t, files[1].Name(), "bam.txt")
		path := filepath.Join(testDir, "another", "bam.link")
		linkName, err := os.Readlink(path)
		if err != nil {
			t.Fatal(err)
		}
		testutil.CheckDeepEqual(t, linkName, "bam.txt")
	})

	t.Run("copy root across multistage", func(t *testing.T) {
		testDir, fn := setupMultistageTests(t)
		defer fn()
		dockerFile := `
FROM scratch as first
COPY foo copied
ENV test test

From scratch as second
COPY --from=first / output/`
		err := os.WriteFile(filepath.Join(testDir, "workspace", "Dockerfile"), []byte(dockerFile), 0o755)
		if err != nil {
			t.Fatal(err)
		}
		opts := &config.KanikoOptions{
			DockerfilePath: filepath.Join(testDir, "workspace", "Dockerfile"),
			SrcContext:     filepath.Join(testDir, "workspace"),
			SnapshotMode:   constants.SnapshotModeFull,
		}
		err = DoBuild(opts, make(chan *Output, 1))
		testutil.CheckNoError(t, err)

		filesUnderRoot, err := os.ReadDir(filepath.Join(testDir, "output/"))
		if err != nil {
			t.Fatal(err)
		}
		testutil.CheckDeepEqual(t, 3, len(filesUnderRoot))

		files, err := os.ReadDir(filepath.Join(testDir, "output/workspace/foo"))
		if err != nil {
			t.Fatal(err)
		}
		testutil.CheckDeepEqual(t, 2, len(files))
		testutil.CheckDeepEqual(t, "bam.link", files[0].Name())
		testutil.CheckDeepEqual(t, "bam.txt", files[1].Name())
	})
}

func setupMultistageTests(t *testing.T) (string, func()) {
	testDir := t.TempDir()

	// Create workspace with files, dirs, and symlinks
	// workspace tree:
	// /root
	//    /kaniko
	//    /workspace
	//     - /foo
	//          - bam.txt
	//          - bam.link -> bam.txt
	//     - /bin
	//          - exec.link -> ../exec
	//      exec

	// Overwrite permissions used to create folder for stage,
	// otherwise executor will create it using 0664
	// and we will run into issue https://github.com/golang/go/issues/22323
	mkdirPermissions = 0o755
	if err := os.MkdirAll(filepath.Join(testDir, "kaniko"), 0o755); err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(testDir, "workspace")
	// Make foo
	if err := os.MkdirAll(filepath.Join(workspace, "foo"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(workspace, "foo", "bam.txt")
	if err := os.WriteFile(file, []byte("meow"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := os.Symlink("bam.txt", filepath.Join(workspace, "foo", "bam.link"))
	if err != nil {
		t.Fatal(err)
	}

	// Make a file with contents link
	file = filepath.Join(workspace, "exec")
	if err := os.WriteFile(file, []byte("woof"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Make bin
	if err := os.MkdirAll(filepath.Join(workspace, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	err = os.Symlink("../exec", filepath.Join(workspace, "bin", "exec.link"))
	if err != nil {
		t.Fatal(err)
	}

	// set up config
	config.RootDir = testDir
	config.KanikoDir = fmt.Sprintf("%s/%s", testDir, "kaniko")
	config.KanikoInterStageDepsDir = config.KanikoDir
	config.KanikoLayersDir = config.KanikoDir

	// Write path to ignore list
	if err := os.MkdirAll(filepath.Join(testDir, "proc"), 0o755); err != nil {
		t.Fatal(err)
	}
	mFile := filepath.Join(testDir, "proc/mountinfo")
	mountInfo := fmt.Sprintf(
		`36 35 98:0 /kaniko %s/kaniko rw,noatime master:1 - ext3 /dev/root rw,errors=continue
36 35 98:0 /proc %s/proc rw,noatime master:1 - ext3 /dev/root rw,errors=continue
`, testDir, testDir)
	if err := os.WriteFile(mFile, []byte(mountInfo), 0o644); err != nil {
		t.Fatal(err)
	}
	config.MountInfoPath = mFile
	return testDir, func() {
		config.RootDir = constants.RootDir
		config.MountInfoPath = constants.MountInfoPath
	}
}
