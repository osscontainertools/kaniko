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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	securejoin "github.com/cyphar/filepath-securejoin"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
)

func hasProtectedNonMountEntry(cleanedPath string) bool {
	if HasFilepathPrefix(filepath.Clean(config.KanikoDir), cleanedPath, false) {
		return true
	}
	for _, entry := range defaultIgnoreList {
		if HasFilepathPrefix(entry.Path, cleanedPath, false) {
			return true
		}
	}
	for _, v := range volumes {
		if HasFilepathPrefix(filepath.Clean(v), cleanedPath, false) {
			return true
		}
	}
	return false
}

// A mount can be neither unlinked nor renamed, but a directory holding one can be renamed and the
// mount travels with it. That frees the name for the base image symlink, and since the two are one
// directory the mount stays reachable at the path the runtime gave it.
func relocateMountedPaths(dest, path, linkname string) (bool, error) {
	cleanedPath := filepath.Clean(path)
	if hasProtectedNonMountEntry(cleanedPath) {
		logrus.Warnf("Not moving paths under %s to %s: contains a non-mount ignored path", path, linkname)
		return false, nil
	}
	mountPoints, err := readMountPoints(config.MountInfoPath)
	if err != nil {
		return false, fmt.Errorf("reading mountinfo before relocating %s: %w", path, err)
	}
	mountSet := make(map[string]bool, len(mountPoints))
	hasMountUnderPath := false
	for _, mp := range mountPoints {
		mountSet[mp] = true
		if HasFilepathPrefix(mp, cleanedPath, false) {
			hasMountUnderPath = true
		}
	}
	if !hasMountUnderPath {
		logrus.Warnf("Not moving paths under %s to %s: no mounted filesystem resides under %s", path, linkname, path)
		return false, nil
	}
	for _, entry := range ignorelist {
		entryPath := filepath.Clean(entry.Path)
		if HasFilepathPrefix(entryPath, cleanedPath, false) && !mountSet[entryPath] {
			logrus.Warnf("Not moving paths under %s to %s: contains a non-mount ignored path %s", path, linkname, entry.Path)
			return false, nil
		}
	}

	name := linkname
	if !filepath.IsAbs(linkname) {
		rel, err := filepath.Rel(dest, filepath.Dir(path))
		if err != nil {
			return false, err
		}
		name = filepath.Join(rel, linkname)
	}
	target, err := securejoin.SecureJoin(dest, name)
	if err != nil {
		return false, fmt.Errorf("cannot restore symlink %s -> %s: %w", path, linkname, err)
	}
	if target == path {
		return false, nil
	}
	protected := false
	err = fs.WalkDir(FSys, path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		moved := target + strings.TrimPrefix(p, path)
		resolved, err := containedJoin(dest, strings.TrimPrefix(moved, dest))
		if err != nil {
			return err
		}
		if CheckCleanedPathAgainstIgnoreList(resolved) {
			protected = true
			return filepath.SkipAll
		}
		if CheckCleanedPathAgainstIgnoreList(p) {
			if !mountSet[filepath.Clean(p)] {
				protected = true
				return filepath.SkipAll
			}
			if d.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if protected {
		logrus.Warnf("Not moving the mounts under %s to %s, which leads into an ignored path", path, target)
		return false, nil
	}
	logrus.Debugf("Moving the mounts under %s to %s, %s is the name the base image ships as a symlink", path, target, path)
	if err := moveMounts(path, target, true); err != nil {
		return false, err
	}
	if err := InitIgnoreList(); err != nil {
		return false, fmt.Errorf("refreshing the ignore list after moving the mounts under %s: %w", path, err)
	}
	// Keep in sync with RemoveVolumePathFromIgnoreList: volumes are the last len(volumes) entries.
	for _, v := range volumes {
		AddToIgnoreList(IgnoreListEntry{Path: v, PrefixMatchOnly: true})
	}
	return true, nil
}

// with mounted, everything the ignore list does not pin is already gone from src, so what is left to
// move is the mounts and the directories holding them. without it, src is what the base image ships
// and dst holds the mounts, which shadow it
func moveMounts(src, dst string, mounted bool) error {
	srcInfo, err := os.Lstat(src)
	if err != nil {
		return err
	}
	dstInfo, err := os.Stat(dst)
	if err == nil && srcInfo.IsDir() && dstInfo.IsDir() {
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			err := moveMounts(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name()), mounted)
			if mounted && (errors.Is(err, syscall.EBUSY) || errors.Is(err, os.ErrExist)) {
				// the entry is a mount itself or the base image ships a file at its name, so src moves
				// whole and what dst holds moves into it
				err := unix.Renameat2(unix.AT_FDCWD, src, unix.AT_FDCWD, dst, unix.RENAME_EXCHANGE)
				if err != nil {
					return fmt.Errorf("cannot exchange the mounted path %s with %s: %w", src, dst, err)
				}
				stat := dstInfo.Sys().(*syscall.Stat_t)
				if err := os.Lchown(dst, int(stat.Uid), int(stat.Gid)); err != nil {
					return err
				}
				if err := os.Chmod(dst, dstInfo.Mode()); err != nil {
					return err
				}
				return moveMounts(src, dst, false)
			}
			if err != nil {
				return err
			}
		}
		return os.Remove(src)
	}
	if err == nil && !mounted {
		return os.RemoveAll(src)
	}
	if err == nil {
		return fmt.Errorf("cannot move the mounted path %s to %s: the base image ships a file there: %w", src, dst, os.ErrExist)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("cannot move the mounted path %s to %s: %w", src, dst, err)
	}
	return nil
}
