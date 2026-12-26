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

func OutwardPathRefs(files []string, dest, workdir string, envs []string) PathRefs {
	outward := PathRefs{}
	named, err := util.ResolveEnvironmentReplacement(dest, envs, true)
	if err != nil {
		logrus.Debugf("Resolving %s for path hints: %v", dest, err)
		return outward
	}
	if !filepath.IsAbs(named) {
		named = filepath.Join("/", workdir, named)
	}
	// COPY writes through symlinked directories, so the files can be below another path than the one named
	parent, err := securejoin.SecureJoin(config.RootDir, filepath.Dir(filepath.Clean(named)))
	if err != nil {
		logrus.Debugf("Resolving %s for path hints: %v", named, err)
		return outward
	}
	resolved := filepath.Join(parent, filepath.Base(named))
	fi, err := os.Lstat(resolved)
	// a symlink that was copied to the destination is what COPY wrote, not a way to it
	if err != nil || fi.Mode()&fs.ModeSymlink == 0 || !slices.Contains(files, resolved) {
		resolved, err = securejoin.SecureJoin(config.RootDir, named)
		if err != nil {
			logrus.Debugf("Resolving %s for path hints: %v", named, err)
			return outward
		}
	}
	written, err := filepath.Rel(config.RootDir, resolved)
	if err != nil {
		logrus.Debugf("Locating %s for path hints: %v", resolved, err)
		return outward
	}
	written = filepath.Join("/", written)
	for _, file := range files {
		ref, ok := referenceAt(file)
		if !ok {
			continue
		}
		target := ref.target
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(ref.path), target)
		}
		if !util.HasFilepathPrefix(target, named, false) && !util.HasFilepathPrefix(target, written, false) {
			outward[ref] = struct{}{}
		}
	}
	return outward
}

func referenceAt(file string) (pathRef, bool) {
	fi, err := os.Lstat(file)
	if err != nil {
		logrus.Debugf("Checking %s for path hints: %v", file, err)
		return pathRef{}, false
	}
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

func ReportBrokenPaths(refs PathRefs) {
	byPath := func(a, b pathRef) int { return cmp.Compare(a.path, b.path) }
	for _, item := range slices.SortedFunc(maps.Keys(refs), byPath) {
		file := filepath.Join(config.RootDir, item.path)
		if util.CheckIgnoreList(file) {
			continue
		}
		// a later command can turn a parent directory into a symlink
		err := util.CheckSource(file, util.FileContext{})
		if err != nil {
			logrus.Debugf("Checking %s for path hints: %v", file, err)
			continue
		}
		current, ok := referenceAt(file)
		if !ok || current != item {
			continue
		}
		// a link is followed from where it is, which is what a relative target is relative to
		followed := item.path
		if item.rule == hint.BrokenShebang {
			followed = item.target
		}
		if !unresolved(followed) {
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
