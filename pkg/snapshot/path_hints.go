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

package snapshot

import (
	"cmp"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	securejoin "github.com/cyphar/filepath-securejoin"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

type pathRef struct {
	rule   hint.Rule
	path   string
	target string
}

type PathRefs map[pathRef]struct{}

func FindBrokenPaths() PathRefs {
	broken := PathRefs{}
	err := fs.WalkDir(util.FSys, config.RootDir, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			logrus.Debugf("Walking %s for path hints: %v", file, err)
			return nil
		}
		if file != config.RootDir && util.CheckIgnoreList(file) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			logrus.Debugf("Checking %s for path hints: %v", file, err)
			return nil
		}
		ref, ok := referenceAt(file, fi)
		if !ok {
			return nil
		}
		// a link is followed from where it is, which is what a relative target is relative to
		followed := ref.path
		if ref.rule == hint.BrokenShebang {
			followed = ref.target
		}
		if unresolved(followed) {
			broken[ref] = struct{}{}
		}
		return nil
	})
	if err != nil {
		logrus.Debugf("Walking %s for path hints: %v", config.RootDir, err)
	}
	return broken
}

func CopiedPathRefs(files []string, brokenInSource PathRefs) PathRefs {
	// a copy moves the path, so only rule and target identify a reference across stages
	excluded := PathRefs{}
	for ref := range brokenInSource {
		excluded[pathRef{rule: ref.rule, target: ref.target}] = struct{}{}
	}
	copied := PathRefs{}
	for _, file := range files {
		fi, err := os.Lstat(file)
		if err != nil {
			logrus.Debugf("Checking %s for path hints: %v", file, err)
			continue
		}
		ref, ok := referenceAt(file, fi)
		if !ok {
			continue
		}
		_, broken := excluded[pathRef{rule: ref.rule, target: ref.target}]
		if !broken {
			copied[ref] = struct{}{}
		}
	}
	return copied
}

func referenceAt(file string, fi fs.FileInfo) (pathRef, bool) {
	rel, err := filepath.Rel(config.RootDir, file)
	if err != nil {
		logrus.Debugf("Locating %s for path hints: %v", file, err)
		return pathRef{}, false
	}
	name := filepath.Join("/", rel)
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(file)
		if err != nil {
			logrus.Debugf("Reading link %s for path hints: %v", file, err)
			return pathRef{}, false
		}
		return pathRef{hint.DanglingSymlink, name, target}, true
	case fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0:
		head, err := readHead(file)
		if err != nil {
			logrus.Debugf("Reading %s for path hints: %v", file, err)
			return pathRef{}, false
		}
		shebang, ok := strings.CutPrefix(head, "#!")
		if !ok {
			return pathRef{}, false
		}
		line, _, terminated := strings.Cut(shebang, "\n")
		if !terminated && len(head) == headSize {
			return pathRef{}, false
		}
		fields := strings.Fields(line)
		if len(fields) == 0 || !filepath.IsAbs(fields[0]) {
			return pathRef{}, false
		}
		return pathRef{hint.BrokenShebang, name, fields[0]}, true
	}
	return pathRef{}, false
}

// Ignored paths and /run are populated at runtime.
func unresolved(name string) bool {
	resolved, err := securejoin.SecureJoin(config.RootDir, name)
	if errors.Is(err, syscall.ELOOP) {
		return true
	}
	if err != nil {
		logrus.Debugf("Resolving %s for path hints: %v", name, err)
		return false
	}
	if util.CheckIgnoreList(resolved) || util.HasFilepathPrefix(resolved, filepath.Join(config.RootDir, "run"), false) {
		return false
	}
	_, err = os.Stat(resolved)
	if err != nil && !isMissing(err) {
		logrus.Debugf("Checking %s for path hints: %v", resolved, err)
	}
	return isMissing(err)
}

func ReportBrokenPaths(copied, broken PathRefs) {
	byPath := func(a, b pathRef) int { return cmp.Compare(a.path, b.path) }
	for _, item := range slices.SortedFunc(maps.Keys(broken), byPath) {
		_, fromStage := copied[item]
		if !fromStage {
			continue
		}
		switch item.rule {
		case hint.DanglingSymlink:
			hint.Report(item.rule, "%s points to %s, which does not resolve in the final image, copy its target or recreate the symlink", item.path, item.target)
		case hint.BrokenShebang:
			hint.Report(item.rule, "%s names interpreter %s, which does not resolve in the final image, install the interpreter or recreate the script at its final path", item.path, item.target)
		}
	}
}
