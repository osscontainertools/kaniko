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

package util

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	securejoin "github.com/cyphar/filepath-securejoin"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/go-archive"
	"github.com/moby/patternmatcher"
	"github.com/moby/patternmatcher/ignorefile"
	"github.com/opencontainers/go-digest"
	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/timing"
	otiai10Cpy "github.com/otiai10/copy"
	"github.com/sirupsen/logrus"
	mode "github.com/tonistiigi/dchapes-mode"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sys/unix"
)

// for testing
var (
	FSys fs.FS = NoAtimeFS{}
)

// A nil *Owner leaves ownership alone.
type Owner struct {
	UID uint32
	GID uint32
}

const (
	snapshotTimeout = "SNAPSHOT_TIMEOUT_DURATION"
	defaultTimeout  = "90m"
)

type IgnoreListEntry struct {
	Path            string
	PrefixMatchOnly bool
}

var defaultIgnoreList = []IgnoreListEntry{
	{
		Path:            filepath.Clean(config.KanikoDir),
		PrefixMatchOnly: false,
	},
	{
		// similarly, we ignore /etc/mtab, since there is no way to know if the file was mounted or came
		// from the base image
		Path:            "/etc/mtab",
		PrefixMatchOnly: false,
	},
	{
		// we ingore /tmp/apt-key-gpghome, since the apt keys are added temporarily in this directory.
		// from the base image
		Path:            "/tmp/apt-key-gpghome",
		PrefixMatchOnly: true,
	},
}

var ignorelist = append([]IgnoreListEntry{}, defaultIgnoreList...)

var volumes = []string{}

type FileContext struct {
	Root          string
	ExcludedFiles []string
	AllowedPath   string
	matcher       *patternmatcher.PatternMatcher
}

func CheckSource(src string, context FileContext) error {
	// The last component stays unresolved because a symlink source is copied as a symlink.
	parent, err := filepath.EvalSymlinks(filepath.Dir(src))
	if err != nil {
		return err
	}
	resolved := filepath.Join(parent, filepath.Base(src))
	if !hasCleanedFilepathPrefix(resolved, filepath.Clean(config.KanikoDir), false) {
		return nil
	}
	// Compared unresolved: a root that is a symlink into the kaniko directory does not vouch for it.
	if context.Root != "" && hasCleanedFilepathPrefix(resolved, filepath.Clean(context.Root), false) {
		return nil
	}
	if context.AllowedPath != "" && HasFilepathPrefix(resolved, context.AllowedPath, false) {
		return nil
	}
	return fmt.Errorf("source %s resolves to %s in the kaniko directory", src, resolved)
}

// A write follows every symlink on the way, a dangling last one included.
func CheckDest(dest string) error {
	resolved, err := containedJoin("/", filepath.Clean(dest))
	if err != nil {
		return err
	}
	if hasCleanedFilepathPrefix(resolved, filepath.Clean(config.KanikoDir), false) {
		return fmt.Errorf("destination %s resolves to %s in the kaniko directory", dest, resolved)
	}
	return nil
}

// A file placed into a directory replaces a symlink in its place, a destination that names the file is written through.
func ConfineDest(dest string, intoDir bool) error {
	if !intoDir {
		return CheckDest(dest)
	}
	if err := CheckDest(filepath.Dir(dest)); err != nil {
		return err
	}
	fi, err := os.Lstat(dest)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case IsSymlink(fi):
		return os.Remove(dest)
	}
	return nil
}

type ExtractFunction func(string, *tar.Header, string, io.Reader) error

type FSConfig struct {
	includeWhiteout bool
	extractFunc     ExtractFunction
}

type FSOpt func(*FSConfig)

func IgnoreList() []IgnoreListEntry {
	return ignorelist
}

func AddToIgnoreList(entry IgnoreListEntry) {
	ignorelist = append(ignorelist, IgnoreListEntry{
		Path:            filepath.Clean(entry.Path),
		PrefixMatchOnly: entry.PrefixMatchOnly,
	})
}

func AddToDefaultIgnoreList(entry IgnoreListEntry) {
	defaultIgnoreList = append(defaultIgnoreList, IgnoreListEntry{
		Path:            filepath.Clean(entry.Path),
		PrefixMatchOnly: entry.PrefixMatchOnly,
	})
}

func IncludeWhiteout() FSOpt {
	return func(opts *FSConfig) {
		opts.includeWhiteout = true
	}
}

func ExtractFunc(extractFunc ExtractFunction) FSOpt {
	return func(opts *FSConfig) {
		opts.extractFunc = extractFunc
	}
}

// GetFSFromImage extracts the layers of img to root
// It returns a list of all files extracted
func GetFSFromImage(root string, img v1.Image, extract ExtractFunction) ([]string, error) {
	if img == nil {
		return nil, errors.New("image cannot be nil")
	}

	layers, err := img.Layers()
	if err != nil {
		return nil, err
	}

	extracted, _, err := GetFSFromLayers(root, layers, ExtractFunc(extract))
	return extracted, err
}

// GetFSFromLayers extracts layers to root. It returns the extracted files and the paths their whiteouts removed.
func GetFSFromLayers(root string, layers []v1.Layer, opts ...FSOpt) ([]string, []string, error) {
	volumes = []string{}
	cfg := new(FSConfig)
	if err := InitIgnoreList(); err != nil {
		return nil, nil, fmt.Errorf("initializing filesystem ignore list: %w", err)
	}
	logrus.Debugf("Ignore list: %v", ignorelist)

	for _, opt := range opts {
		opt(cfg)
	}

	if cfg.extractFunc == nil {
		return nil, nil, errors.New("must supply an extract function")
	}

	extractedFiles := []string{}
	whitedOut := []string{}
	for i, l := range layers {
		extracted, removed, err := extractLayer(i, l, root, cfg)
		if err != nil {
			return nil, nil, err
		}
		extractedFiles = append(extractedFiles, extracted...)
		whitedOut = append(whitedOut, removed...)
	}
	return extractedFiles, whitedOut, nil
}

func extractLayer(i int, l v1.Layer, root string, cfg *FSConfig) ([]string, []string, error) {
	if mediaType, err := l.MediaType(); err == nil {
		logrus.Tracef("Extracting layer %d of media type %s", i, mediaType)
	} else {
		logrus.Tracef("Extracting layer %d", i)
	}

	r, err := l.Uncompressed()
	if err != nil {
		return nil, nil, err
	}
	defer r.Close()

	extractedFiles := []string{}
	whitedOut := []string{}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, nil, fmt.Errorf("error reading tar %d: %w", i, err)
		}

		cleanedName := filepath.Clean(hdr.Name)
		if cleanedName == ".." || strings.HasPrefix(cleanedName, "../") {
			return nil, nil, fmt.Errorf("tar entry %q is not allowed: references parent directory", hdr.Name)
		}
		path := filepath.Join(root, cleanedName)
		base := filepath.Base(path)

		if strings.HasPrefix(base, archive.WhiteoutPrefix) {
			securePath, err := containedJoin(root, cleanedName)
			if err != nil {
				return nil, nil, fmt.Errorf("resolving whiteout path for %q: %w", hdr.Name, err)
			}
			dir := filepath.Dir(securePath)

			name := strings.TrimPrefix(base, archive.WhiteoutPrefix)
			if config.FF.StrictWhiteouts && (name == "" || name == "." || name == "..") {
				return nil, nil, fmt.Errorf("invalid whiteout entry %q", hdr.Name)
			}
			path := filepath.Join(dir, name)
			logrus.Tracef("Whiting out %s", path)

			if CheckCleanedPathAgainstIgnoreList(path) && !(config.FF.StrictWhiteouts && checkIgnoreListRoot(root)) {
				logrus.Tracef("Not deleting %s, as it's ignored", path)
				continue
			}
			if childDirInIgnoreList(path) {
				logrus.Tracef("Not deleting %s, as it contains a ignored path", path)
				continue
			}

			if err := os.RemoveAll(path); err != nil {
				return nil, nil, fmt.Errorf("removing whiteout %s: %w", hdr.Name, err)
			}
			whitedOut = append(whitedOut, path)

			// mz774: whiteout deletion is already applied, the marker is not needed in the filesystem
			if !cfg.includeWhiteout || config.FF.SkipWriteWhiteouts {
				logrus.Trace("Not including whiteout files")
				continue
			}
		}

		if err := cfg.extractFunc(root, hdr, cleanedName, tr); err != nil {
			return nil, nil, err
		}

		extractedFiles = append(extractedFiles, filepath.Join(root, cleanedName))
		timing.ExtractedBytes.Add(hdr.Size)
	}
	timing.ExtractedEntries.Add(int64(len(extractedFiles)))
	if config.FF.VerifyLayerDigest {
		// the blob digest is only checked once the stream hits EOF, and tar stops at its end-of-archive marker
		_, err = io.Copy(io.Discard, r)
		if err != nil {
			return nil, nil, fmt.Errorf("verifying layer %d: %w", i, err)
		}
	}
	return extractedFiles, whitedOut, nil
}

// DeleteFilesystem deletes the extracted image file system
func DeleteFilesystem() error {
	t := timing.Start("FS Cleaning")
	defer t.End()
	logrus.Info("Deleting filesystem...")
	if config.FF.ParallelDelete {
		return deleteFilesystemParallel(max(min(runtime.GOMAXPROCS(0), 8), 1))
	}
	return walkDeletablePaths(func(path string, _ fs.DirEntry) error {
		return os.RemoveAll(path)
	})
}

func walkDeletablePaths(onEntry func(path string, info fs.DirEntry) error) error {
	return fs.WalkDir(FSys, config.RootDir, func(path string, info fs.DirEntry, err error) error {
		if err != nil {
			// ignore errors when deleting.
			return nil //nolint:nilerr
		}

		if CheckCleanedPathAgainstIgnoreList(path) {
			if !isExist(path) {
				logrus.Debugf("Path %s ignored, but not exists", path)
				return nil
			}
			if info.IsDir() {
				return filepath.SkipDir
			}
			logrus.Debugf("Not deleting %s, as it's ignored", path)
			return nil
		}
		if childDirInIgnoreList(path) {
			logrus.Debugf("Not deleting %s, as it contains a ignored path", path)
			return nil
		}
		if path == config.RootDir {
			return nil
		}
		return onEntry(path, info)
	})
}

const deleteExpandDepth = 2

func deleteFilesystemParallel(workers int) error {
	var targets []string
	var parents []string

	err := walkDeletablePaths(func(path string, info fs.DirEntry) error {
		if info.IsDir() {
			expandDeleteDir(path, info, deleteExpandDepth, &targets, &parents)
			return filepath.SkipDir
		}
		targets = append(targets, path)
		return nil
	})
	if err != nil {
		return err
	}

	if len(targets) > 0 {
		nWorkers := min(workers, len(targets))
		logrus.Debugf("Deleting %d filesystem entries across %d workers", len(targets), nWorkers)
		var next atomic.Int64
		g, ctx := errgroup.WithContext(context.Background())
		for range nWorkers {
			g.Go(func() error {
				for ctx.Err() == nil {
					i := next.Add(1) - 1
					if i >= int64(len(targets)) {
						return nil
					}
					err := os.RemoveAll(targets[i])
					if err != nil {
						return err
					}
				}
				return nil
			})
		}
		err = g.Wait()
		if err != nil {
			return err
		}
	}

	for _, dir := range slices.Backward(parents) {
		err = os.RemoveAll(dir)
		if err != nil {
			return err
		}
	}
	return nil
}

// expandDeleteDir splits a non-ignored directory tree up to depth levels deep so
// large subtrees like /usr fan out across delete workers. Parent directories are
// appended in preorder so removing them in reverse deletes children before parents.
func expandDeleteDir(dir string, entry fs.DirEntry, depth int, targets *[]string, parents *[]string) {
	if depth <= 0 {
		*targets = append(*targets, dir)
		return
	}
	info, err := entry.Info()
	if err != nil || info.Mode().Perm()&0o300 != 0o300 {
		// read-only or unreadable directories stay intact so os.RemoveAll can chmod them
		*targets = append(*targets, dir)
		return
	}
	entries, err := fs.ReadDir(FSys, dir)
	if err != nil {
		*targets = append(*targets, dir)
		return
	}
	*parents = append(*parents, dir)
	for _, childEntry := range entries {
		child := filepath.Join(dir, childEntry.Name())
		if childEntry.IsDir() {
			expandDeleteDir(child, childEntry, depth-1, targets, parents)
		} else {
			*targets = append(*targets, child)
		}
	}
}

// isExists returns true if path exists
func isExist(path string) bool {
	if _, err := os.Stat(path); err == nil {
		return true
	}
	return false
}

// childDirInIgnoreList returns true if there is a child file or directory of the path in the ignorelist
func childDirInIgnoreList(path string) bool {
	for _, d := range ignorelist {
		if HasFilepathPrefix(d.Path, path, d.PrefixMatchOnly) {
			return true
		}
	}
	return false
}

func removeAllSkipIgnored(path string) (skip bool, err error) {
	if !childDirInIgnoreList(path) {
		return false, os.RemoveAll(path)
	}
	logrus.Debugf("Not removing %s, as it contains an ignored path", path)
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if p == path {
			return nil
		}
		if CheckCleanedPathAgainstIgnoreList(p) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if childDirInIgnoreList(p) {
			return nil
		}
		rmErr := os.RemoveAll(p)
		if rmErr != nil {
			return rmErr
		}
		if d.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
	return true, err
}

// the walk must visit parents first: an excluded entry is held back until a negated pattern keeps something below it
func excludeVisit[T any](exclude *patternmatcher.PatternMatcher, held map[string]T, name string, v T) ([]T, error) {
	excluded := false
	if name != "." {
		matched, err := exclude.MatchesOrParentMatches(name)
		if err != nil {
			return nil, fmt.Errorf("matching exclude patterns: %w", err)
		}
		excluded = matched
	}
	var emit []T
	if excluded {
		held[name] = v
	} else {
		if len(held) > 0 {
			var parents []string
			for dir := filepath.Dir(name); dir != "." && dir != "/"; dir = filepath.Dir(dir) {
				parents = append(parents, dir)
			}
			for _, dir := range slices.Backward(parents) {
				parent, ok := held[dir]
				if ok {
					emit = append(emit, parent)
					delete(held, dir)
				}
			}
		}
		emit = append(emit, v)
	}
	return emit, nil
}

func UnTar(r io.Reader, dest string, chownOwner *Owner, exclude *patternmatcher.PatternMatcher) ([]string, error) {
	var extractedFiles []string
	held := map[string]*tar.Header{}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		cleanedName := filepath.Clean(hdr.Name)
		if cleanedName == "." && config.FF.UntarSkipRoot {
			continue
		}
		if exclude == nil {
			if err := ExtractFileWithChown(dest, hdr, cleanedName, tr, chownOwner); err != nil {
				return nil, err
			}
			extractedFiles = append(extractedFiles, filepath.Join(dest, cleanedName))
		} else {
			emit, err := excludeVisit(exclude, held, cleanedName, hdr)
			if err != nil {
				return nil, err
			}
			for _, h := range emit {
				// tar -x never writes an excluded entry, a held parent is replayed only as a directory
				if h != hdr && h.Typeflag != tar.TypeDir {
					continue
				}
				name := filepath.Clean(h.Name)
				// a held directory was read earlier, only the current entry has content
				var content io.Reader = tr
				if h != hdr {
					content = strings.NewReader("")
				}
				err := ExtractFileWithChown(dest, h, name, content, chownOwner)
				if err != nil {
					return nil, err
				}
				extractedFiles = append(extractedFiles, filepath.Join(dest, name))
			}
		}
	}
	return extractedFiles, nil
}

func ExtractFile(dest string, hdr *tar.Header, cleanedName string, tr io.Reader) error {
	return ExtractFileWithChown(dest, hdr, cleanedName, tr, nil)
}

func ExtractFileWithChown(dest string, hdr *tar.Header, cleanedName string, tr io.Reader, chownOwner *Owner) error {
	if cleanedName == ".." || strings.HasPrefix(cleanedName, "../") {
		return fmt.Errorf("tar entry %q is not allowed: references parent directory", hdr.Name)
	}

	var path string
	// cg330: SecureJoin the parent only, then append the basename lexically. Joining
	// the full name would resolve the final component when it is a symlink we
	// mean to overwrite, writing through it and creating loops like
	// bin/sh -> dash -> dash.
	secureDir, err := containedJoin(dest, filepath.Dir(cleanedName))
	if err != nil {
		if !errors.Is(err, syscall.ELOOP) {
			return fmt.Errorf("resolving path for %q: %w", hdr.Name, err)
		}
		logrus.Warnf("Skipping %q: parent path cannot be securely resolved (symlink loop)", hdr.Name)
		return nil
	}
	path = filepath.Join(secureDir, filepath.Base(cleanedName))
	base := filepath.Base(path)
	dir := filepath.Dir(path)
	mode := hdr.FileInfo().Mode()
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}

	if CheckCleanedPathAgainstIgnoreList(abs) && !checkIgnoreListRoot(dest) {
		logrus.Debugf("Not adding %s because it is ignored", path)
		return nil
	}
	var owner Owner
	if chownOwner != nil {
		owner = *chownOwner
	} else {
		if int64(hdr.Uid) > math.MaxUint32 || int64(hdr.Gid) > math.MaxUint32 {
			return fmt.Errorf("user-id %d and group-id %d must fit a 32 bit id", hdr.Uid, hdr.Gid)
		}
		owner = Owner{UID: uint32(hdr.Uid), GID: uint32(hdr.Gid)}
	}

	switch hdr.Typeflag {
	case tar.TypeReg:
		logrus.Tracef("Creating file %s", path)

		// It's possible a file is in the tar before its directory,
		// or a file was copied over a directory prior to now
		fi, err := os.Stat(dir)
		if err != nil || !fi.IsDir() {
			logrus.Debugf("Base %s for file %s does not exist. Creating.", base, path)

			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}

		// Check if something already exists at path (symlinks etc.)
		// If so, delete it
		if FilepathExists(path) {
			skip, err := removeAllSkipIgnored(path)
			if err != nil {
				return fmt.Errorf("error removing %s to make way for new file: %w", path, err)
			}
			if skip {
				return nil
			}
		}

		currFile, err := os.Create(path)
		if err != nil {
			return err
		}

		buf := copyBufPool.Get().(*[]byte)
		defer copyBufPool.Put(buf)
		// hide currFile's ReaderFrom, otherwise CopyBuffer ignores buf
		if _, err = io.CopyBuffer(struct{ io.Writer }{currFile}, tr, *buf); err != nil {
			return err
		}

		if err = setFilePermissions(path, mode, owner); err != nil {
			return err
		}

		if err = writeSecurityXattrToTarFile(path, hdr); err != nil {
			return err
		}

		if err = setFileTimes(path, hdr.AccessTime, hdr.ModTime); err != nil {
			return err
		}

		err = currFile.Close()
		if err != nil {
			return err
		}
	case tar.TypeDir:
		logrus.Tracef("Creating dir %s", path)
		fi, lerr := os.Lstat(path)
		if lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			if err := os.Remove(path); err != nil {
				return fmt.Errorf("error removing symlink %s to make way for new directory: %w", path, err)
			}
		}
		parentMode := mode
		if config.FF.TarImplicitDirMode {
			parentMode = 0o755
		}
		err := mkdirAllWithParentMode(path, mode, parentMode, owner, false)
		if err != nil {
			return err
		}
		// For existing directories, MkdirAll doesn't change the permissions, so run Chmod
		// To force permissions into what is configured in the tarball
		if err = os.Chmod(path, mode); err != nil {
			return err
		}

	case tar.TypeLink:
		logrus.Tracef("Link from %s to %s", hdr.Linkname, path)
		if !config.FF.ConfineHardlinkTarget {
			abs, err := filepath.Abs(hdr.Linkname)
			if err != nil {
				return err
			}
			if CheckCleanedPathAgainstIgnoreList(abs) {
				logrus.Tracef("Skipping link from %s to %s because %s is ignored", hdr.Linkname, path, hdr.Linkname)
				return nil
			}
		}
		var link string
		if config.FF.ConfineHardlinkTarget {
			cleanedLink := filepath.Clean(hdr.Linkname)
			if cleanedLink == ".." || strings.HasPrefix(cleanedLink, "../") {
				return fmt.Errorf("hardlink target %q is not allowed: references parent directory", hdr.Linkname)
			}
			resolved, err := securejoin.SecureJoin(dest, hdr.Linkname)
			if err != nil {
				return fmt.Errorf("invalid hardlink target %q: %w", hdr.Linkname, err)
			}
			absLink, err := filepath.Abs(resolved)
			if err != nil {
				return err
			}
			// SecureJoin follows symlinks, so an earlier entry can route Linkname into an ignored path.
			if CheckCleanedPathAgainstIgnoreList(absLink) && !checkIgnoreListRoot(dest) {
				logrus.Warnf("Skipping hardlink %s: its target %s resolves to ignored path %s", hdr.Name, hdr.Linkname, absLink)
				return nil
			}
			link = resolved
		}
		// The base directory for a link may not exist before it is created.
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		// Check if something already exists at path
		// If so, delete it
		if FilepathExists(path) {
			skip, err := removeAllSkipIgnored(path)
			if err != nil {
				return fmt.Errorf("error removing %s to make way for new link: %w", hdr.Name, err)
			}
			if skip {
				return nil
			}
		}
		if !config.FF.ConfineHardlinkTarget {
			cleanedLink := filepath.Clean(hdr.Linkname)
			if cleanedLink == ".." || strings.HasPrefix(cleanedLink, "../") {
				return fmt.Errorf("hardlink target %q is not allowed: references parent directory", hdr.Linkname)
			}
			resolved, err := securejoin.SecureJoin(dest, hdr.Linkname)
			if err != nil {
				return fmt.Errorf("invalid hardlink target %q: %w", hdr.Linkname, err)
			}
			link = resolved
		}
		if err := os.Link(link, path); err != nil {
			return err
		}
		if chownOwner != nil {
			if err := os.Lchown(path, int(owner.UID), int(owner.GID)); err != nil {
				return err
			}
		}

	case tar.TypeSymlink:
		logrus.Tracef("Symlink from %s to %s", hdr.Linkname, path)
		// The base directory for a symlink may not exist before it is created.
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		// Check if something already exists at path
		// If so, delete it
		if FilepathExists(path) {
			skip, err := removeAllSkipIgnored(path)
			if err != nil {
				return fmt.Errorf("error removing %s to make way for new symlink: %w", hdr.Name, err)
			}
			if skip && config.FF.PreserveMountedSymlinks {
				freed, err := relocateMountedPaths(dest, path, hdr.Linkname)
				if err != nil {
					return err
				}
				skip = !freed
			}
			if skip {
				return nil
			}
		}
		if err := os.Symlink(hdr.Linkname, path); err != nil {
			return err
		}
		if chownOwner != nil || config.FF.CopySymlinkOwner {
			if err := os.Lchown(path, int(owner.UID), int(owner.GID)); err != nil {
				return err
			}
		}
	case tar.TypeFifo:
		if !config.FF.ExtractFifos {
			return nil
		}
		logrus.Tracef("Creating fifo %s", path)
		err := os.MkdirAll(dir, 0o755)
		if err != nil {
			return err
		}
		if FilepathExists(path) {
			skip, err := removeAllSkipIgnored(path)
			if err != nil {
				return fmt.Errorf("error removing %s to make way for new fifo: %w", path, err)
			}
			if skip {
				return nil
			}
		}
		err = unix.Mkfifo(path, uint32(mode.Perm()))
		if err != nil {
			return fmt.Errorf("creating fifo %s: %w", path, err)
		}
		err = setFilePermissions(path, mode, owner)
		if err != nil {
			return err
		}
		err = setFileTimes(path, hdr.AccessTime, hdr.ModTime)
		if err != nil {
			return err
		}
	}
	return nil
}

func IsInProvidedIgnoreList(path string, wl []IgnoreListEntry) bool {
	path = filepath.Clean(path)
	for _, entry := range wl {
		if !entry.PrefixMatchOnly && path == entry.Path {
			return true
		}
	}

	return false
}

func IsInIgnoreList(path string) bool {
	return IsInProvidedIgnoreList(path, ignorelist)
}

func CheckCleanedPathAgainstProvidedIgnoreList(path string, _ []IgnoreListEntry) bool {
	for _, wl := range ignorelist {
		if hasCleanedFilepathPrefix(path, wl.Path, wl.PrefixMatchOnly) {
			return true
		}
	}

	return false
}

func CheckIgnoreList(path string) bool {
	return CheckCleanedPathAgainstIgnoreList(filepath.Clean(path))
}

func CheckCleanedPathAgainstIgnoreList(path string) bool {
	return CheckCleanedPathAgainstProvidedIgnoreList(path, ignorelist)
}

// volumes are the last len(volumes) entries; only live mounts and default ignored paths are skipped
func checkMountIgnoreList(path string) bool {
	cleaned := filepath.Clean(path)
	mounts := len(ignorelist) - len(volumes)
	for _, wl := range ignorelist[:mounts] {
		if hasCleanedFilepathPrefix(cleaned, wl.Path, wl.PrefixMatchOnly) {
			return true
		}
	}
	return false
}

func checkIgnoreListRoot(root string) bool {
	if root == config.RootDir {
		return false
	}
	return CheckIgnoreList(root)
}

// mountinfo fields are octal-escaped: \040 is a space, \011 a tab, \012 a
// newline and \134 a backslash.
func unescapeMountinfoField(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			v, err := strconv.ParseUint(s[i+1:i+4], 8, 8)
			if err != nil {
				// not an escape, keep the backslash
				b.WriteByte(s[i])
				continue
			}
			b.WriteByte(byte(v))
			i += 3
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// Get ignorelist from roots of mounted files
// Each line of /proc/self/mountinfo is in the form:
// 36 35 98:0 /mnt1 /mnt2 rw,noatime master:1 - ext3 /dev/root rw,errors=continue
// (1)(2)(3)   (4)   (5)      (6)      (7)   (8) (9)   (10)         (11)
// Where (5) is the mount point relative to the process's root
// From: https://www.kernel.org/doc/Documentation/filesystems/proc.txt
func DetectFilesystemIgnoreList(path string) error {
	logrus.Trace("Detecting filesystem ignore list")
	f, err := FSys.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadString('\n')
		logrus.Tracef("Read the following line from %s: %s", path, line)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		lineArr := strings.Split(line, " ")
		if len(lineArr) < 5 {
			if err == io.EOF {
				logrus.Tracef("Reached end of file %s", path)
				break
			}
			continue
		}
		mountPoint := lineArr[4]
		if config.FF.UnescapeMountPaths {
			mountPoint = unescapeMountinfoField(mountPoint)
		}
		if mountPoint != config.RootDir {
			logrus.Tracef("Adding ignore list entry %s from line: %s", mountPoint, line)
			AddToIgnoreList(IgnoreListEntry{
				Path:            mountPoint,
				PrefixMatchOnly: false,
			})
		}
		if err == io.EOF {
			logrus.Tracef("Reached end of file %s", path)
			break
		}
	}
	return nil
}

// RelativeFiles returns a list of all files at the filepath relative to root
func RelativeFiles(fp string, root string) ([]string, error) {
	var files []string
	fullPath := filepath.Join(root, fp)
	cleanedRoot := filepath.Clean(root)
	logrus.Debugf("Getting files and contents at root %s for %s", root, fullPath)
	// TODO: #155 somehow fs.WalkDir here causes unittests to fail
	err := filepath.WalkDir(fullPath, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		var underRoot bool
		if config.FF.GlobCharPaths {
			// the root is a literal path, its glob characters match only themselves
			underRoot = strings.HasPrefix(filepath.Clean(path)+"/", cleanedRoot+"/")
		} else {
			underRoot = hasCleanedFilepathPrefix(filepath.Clean(path), cleanedRoot, false)
		}
		if CheckCleanedPathAgainstIgnoreList(path) && !underRoot {
			return nil
		}
		relPath, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, relPath)
		return nil
	})
	return files, err
}

// ParentDirectories returns a list of paths to all parent directories
// Ex. /some/temp/dir -> [/, /some, /some/temp, /some/temp/dir]
func ParentDirectories(path string) []string {
	dir := filepath.Clean(path)
	var paths []string
	for !(dir == filepath.Clean(config.RootDir) || dir == "" || dir == ".") {
		dir, _ = filepath.Split(dir)
		dir = filepath.Clean(dir)
		paths = append([]string{dir}, paths...)
	}
	if len(paths) == 0 {
		paths = []string{config.RootDir}
	}
	return paths
}

// FilepathExists returns true if the path exists
func FilepathExists(path string) bool {
	_, err := os.Lstat(path)
	return !os.IsNotExist(err)
}

// resetFileOwnershipIfNotMatching function changes ownership of the file at path to newUID and newGID.
// If the ownership already matches, chown is not executed.
func resetFileOwnershipIfNotMatching(path string, newUID, newGID uint32) error {
	fsInfo, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("getting stat of present file: %w", err)
	}
	stat, ok := fsInfo.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("can't convert fs.FileInfo of %v to linux syscall.Stat_t", path)
	}
	if stat.Uid != newUID && stat.Gid != newGID {
		err = os.Chown(path, int(newUID), int(newGID))
		if err != nil {
			return fmt.Errorf("reseting file ownership to root: %w", err)
		}
	}
	return nil
}

// CreateFile creates a file at path and copies over contents from the reader
func CreateFile(path string, reader io.Reader, perm os.FileMode, owner *Owner, dirPerm ...os.FileMode) error {
	// Create directory path if it doesn't exist
	if err := createParentDirectory(path, owner, dirPerm...); err != nil {
		return fmt.Errorf("creating parent dir: %w", err)
	}

	dest, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
	if errors.Is(err, fs.ErrExist) {
		// if the file is already created with ownership other than root, reset the ownership
		logrus.Debugf("file at %v already exists, resetting file ownership to root", path)
		err = resetFileOwnershipIfNotMatching(path, 0, 0)
		if err != nil {
			return fmt.Errorf("reseting file ownership: %w", err)
		}
		dest, err = os.Create(path)
	}
	if err != nil {
		return fmt.Errorf("creating file: %w", err)
	}
	defer dest.Close()
	if _, err := io.Copy(dest, reader); err != nil {
		return fmt.Errorf("copying file: %w", err)
	}
	if owner != nil {
		if err := dest.Chown(int(owner.UID), int(owner.GID)); err != nil {
			return err
		}
	}
	// manually set permissions on file, since the default umask (022) will interfere
	// Must chmod after chown because chown resets the file mode.
	return dest.Chmod(perm)
}

// AddVolumePath adds the given path to the volume ignorelist.
func AddVolumePathToIgnoreList(path string) {
	logrus.Infof("Adding volume %s to ignorelist", path)
	AddToIgnoreList(IgnoreListEntry{
		Path:            path,
		PrefixMatchOnly: true,
	})
	volumes = append(volumes, path)
}

// RemoveVolumePathFromIgnoreList keeps a mount at the same path ignored: volumes are the last len(volumes) entries.
func RemoveVolumePathFromIgnoreList(path string) {
	mounts := len(ignorelist) - len(volumes)
	volumes = slices.DeleteFunc(volumes, func(v string) bool { return filepath.Clean(v) == filepath.Clean(path) })
	kept := slices.DeleteFunc(ignorelist[mounts:], func(e IgnoreListEntry) bool { return e.Path == filepath.Clean(path) })
	ignorelist = ignorelist[:mounts+len(kept)]
}

// DownloadFileToDest downloads the file at rawurl to the given dest for the ADD command
// From add command docs:
//  1. If <src> is a remote file URL:
//     - destination will have permissions of 0600 by default if not specified with chmod
//     - If remote file has HTTP Last-Modified header, we set the mtime of the file to that timestamp
func DownloadFileToDest(rawurl, dest string, owner *Owner, chmod fs.FileMode, checksum digest.Digest, dirChmod ...fs.FileMode) error {
	resp, err := http.Get(rawurl) //nolint:noctx
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("invalid response status %d", resp.StatusCode)
	}

	body := io.Reader(resp.Body)
	var digester digest.Digester
	if checksum != "" {
		// buildkit's http source hardcodes sha256, so any other algorithm can never match
		digester = digest.Canonical.Digester()
		body = io.TeeReader(resp.Body, digester.Hash())
	}

	if err := CreateFile(dest, body, chmod, owner, dirChmod...); err != nil {
		return err
	}

	if digester != nil {
		got := digester.Digest()
		if got != checksum {
			return fmt.Errorf("digest mismatch %s: %s", got, checksum)
		}
	}
	mTime := time.Time{}
	lastMod := resp.Header.Get("Last-Modified")
	if lastMod != "" {
		if parsedMTime, err := http.ParseTime(lastMod); err == nil {
			mTime = parsedMTime
		}
	}
	return os.Chtimes(dest, mTime, mTime)
}

// DetermineTargetFileOwnership returns the user provided ownership, falling
// back to the ownership of the original file.
func DetermineTargetFileOwnership(fi os.FileInfo, owner *Owner) Owner {
	if owner != nil {
		return *owner
	}
	stat := fi.Sys().(*syscall.Stat_t)
	return Owner{UID: stat.Uid, GID: stat.Gid}
}

type timestampUpdate struct {
	src  os.FileInfo
	dest string
}

type fileTransferMode int

const (
	fileTransferCopy fileTransferMode = iota
	fileTransferHardlink
	fileTransferMove
)

// CopyDir copies the file or directory at src to dest
// It returns a list of files it copied over
func CopyDir(src, dest string, context FileContext, owner *Owner, chmod mode.Set, useDefaultChmod bool, exclude *patternmatcher.PatternMatcher, excludePrefix string) ([]string, error) {
	return copyDir(src, dest, context, owner, chmod, useDefaultChmod, exclude, excludePrefix, fileTransferCopy)
}

func MoveOrCopyDir(src, dest string, context FileContext, owner *Owner, chmod mode.Set, useDefaultChmod bool, exclude *patternmatcher.PatternMatcher, excludePrefix string) ([]string, error) {
	return copyDir(src, dest, context, owner, chmod, useDefaultChmod, exclude, excludePrefix, fileTransferMove)
}

func copyDir(src, dest string, context FileContext, owner *Owner, chmod mode.Set, useDefaultChmod bool, exclude *patternmatcher.PatternMatcher, excludePrefix string, transfer fileTransferMode) ([]string, error) {
	if config.FF.ConfineCopySource {
		err := CheckSource(src, context)
		if err != nil {
			return nil, err
		}
	}
	files, err := RelativeFiles("", src)
	if err != nil {
		return nil, fmt.Errorf("copying dir: %w", err)
	}
	if exclude != nil {
		var kept []string
		held := map[string]string{}
		for _, file := range files {
			emit, err := excludeVisit(exclude, held, filepath.Join(excludePrefix, file), file)
			if err != nil {
				return nil, err
			}
			kept = append(kept, emit...)
		}
		files = kept
	}
	return copyDirInner(files, src, dest, context, owner, chmod, useDefaultChmod, false, true, config.FF.CopyKeepDestOwner, transfer)
}

func copyDirInner(files []string, src, dest string, context FileContext, owner *Owner, chmod mode.Set, useDefaultChmod bool, skipIgnoreList bool, collect bool, keepDestOwner bool, transfer fileTransferMode) ([]string, error) {
	var copiedFiles []string
	var updates []timestampUpdate
	hardlinksSeen := make(map[hardlinkKey]string)
	for _, file := range files {
		fullPath := filepath.Join(src, file)
		if context.ExcludesFile(fullPath) {
			logrus.Debugf("%s found in .dockerignore, ignoring", src)
			continue
		}
		fi, err := os.Lstat(fullPath)
		if err != nil {
			return nil, fmt.Errorf("copying dir: %w", err)
		}
		destPath := filepath.Join(dest, file)
		if !skipIgnoreList && CheckIgnoreList(destPath) {
			logrus.Debugf("Skipping copy for ignored path: %s", destPath)
			continue
		}
		if fi.IsDir() && !skipIgnoreList && config.FF.ConfineCopyDest {
			// MkdirAll replaces a symlink at destPath but follows those above it
			if err := CheckDest(filepath.Dir(destPath)); err != nil {
				return nil, err
			}
		}
		if file == "." && fi.IsDir() {
			logrus.Tracef("Creating directory %s", destPath)

			perm := os.FileMode(0o755)
			if !useDefaultChmod && config.FF.CopyChmodOnImplicitDirs {
				perm = chmod.Apply(fi.Mode())
			}

			if err := MkdirAllWithPermissions(destPath, perm, DetermineTargetFileOwnership(fi, owner), keepDestOwner); err != nil {
				return nil, err
			}
			updates = append(updates, timestampUpdate{src: fi, dest: destPath})
		} else if fi.IsDir() {
			logrus.Tracef("Creating directory %s", destPath)

			if err := MkdirAllWithPermissions(destPath, fi.Mode(), DetermineTargetFileOwnership(fi, owner), false); err != nil {
				return nil, err
			}
			if !useDefaultChmod || config.FF.CopySubdirMode {
				// For existing directories, MkdirAll doesn't change the permissions, so run Chmod
				// To force permissions into what is configured via the chmod parameter
				if err = os.Chmod(destPath, chmod.Apply(fi.Mode())); err != nil {
					return nil, err
				}
			}
			updates = append(updates, timestampUpdate{src: fi, dest: destPath})
		} else if IsSymlink(fi) {
			// If file is a symlink, we want to create the same relative symlink
			exclude, err := copySymlink(fullPath, destPath, fi, context, owner, skipIgnoreList)
			if err != nil {
				return nil, err
			}
			// This loop already skipped matches
			assert.Assert("util.copydir.symlink-not-excluded", !exclude, "CopySymlink refused to copy %s to %s", fullPath, destPath)
		} else if linkDst, ok := checkCopyHardlink(fi, destPath, hardlinksSeen); ok {
			// #2594: inode already copied — create a hardlink instead of duplicating content.
			logrus.Tracef("Creating hardlink %s -> %s", destPath, linkDst)
			linkOwner := DetermineTargetFileOwnership(fi, owner)
			var dirPerm []os.FileMode
			if config.FF.CopyChmodOnImplicitDirs {
				dirPerm = append(dirPerm, chmod.Apply(0o755))
			}
			if !skipIgnoreList && config.FF.ConfineCopyDest {
				if err := CheckDest(filepath.Dir(destPath)); err != nil {
					return nil, err
				}
			}
			if err := createParentDirectory(destPath, &linkOwner, dirPerm...); err != nil {
				return nil, err
			}
			if err := os.Link(linkDst, destPath); err != nil {
				return nil, err
			}
		} else if fi.Mode()&os.ModeNamedPipe != 0 {
			// Opening a fifo blocks until it has a writer, so recreate it instead.
			exclude, err := CreateFifo(fullPath, destPath, fi, context, owner, chmod, useDefaultChmod, skipIgnoreList)
			if err != nil {
				return nil, err
			}
			// This loop already skipped matches
			assert.Assert("util.copydir.fifo-not-excluded", !exclude, "CreateFifo refused to copy %s to %s", fullPath, destPath)
			updates = append(updates, timestampUpdate{src: fi, dest: destPath})
		} else if !fi.Mode().IsRegular() && config.FF.CopySkipSpecialFiles {
			logrus.Warnf("Ignoring special file %s, not copying to %s", fullPath, destPath)
			continue
		} else {
			// ... Else, we want to copy over a file
			exclude, err := transferFile(fullPath, destPath, fi, context, owner, chmod, useDefaultChmod, skipIgnoreList, true, transfer)
			if err != nil {
				return nil, err
			}
			// This loop already skipped matches
			assert.Assert("util.copydir.file-not-excluded", !exclude, "CopyFile refused to copy %s to %s", fullPath, destPath)
		}
		if collect {
			copiedFiles = append(copiedFiles, destPath)
		}
	}
	// deferred to here because writing a child moves the parent directory's mtime
	for _, u := range updates {
		err := CopyTimestamps(u.src, u.dest)
		if err != nil {
			return nil, err
		}
	}
	return copiedFiles, nil
}

// CreateFifo recreates the fifo at src as dest. Opening a fifo blocks until it
// has a writer, so it can never be copied by reading it.
func CreateFifo(src, dest string, fi os.FileInfo, context FileContext, owner *Owner, chmod mode.Set, useDefaultChmod bool, skipIgnoreList bool) (bool, error) {
	if context.ExcludesFile(src) {
		logrus.Debugf("%s found in .dockerignore, ignoring", src)
		return true, nil
	}
	if !skipIgnoreList && HasFilepathPrefix(dest, config.KanikoDir, false) {
		logrus.Warnf("Skipping copy targeting kaniko directory: %s", dest)
		logrus.Info("Writes to the kaniko directory are blocked to prevent overwriting the executor.")
		logrus.Info("To copy files there, relocate kaniko with KANIKO_DIR: https://github.com/osscontainertools/kaniko#bootstrapping-kaniko")
		return true, nil
	}
	if src == dest {
		// Recreating the fifo in place would drop it and take its readers with it.
		return false, nil
	}
	if !skipIgnoreList && config.FF.ConfineCopyDest {
		if err := CheckDest(filepath.Dir(dest)); err != nil {
			return false, err
		}
	}
	fifoOwner := DetermineTargetFileOwnership(fi, owner)
	var dirPerm []os.FileMode
	if config.FF.CopyChmodOnImplicitDirs {
		dirPerm = append(dirPerm, chmod.Apply(0o755))
	}
	if err := createParentDirectory(dest, &fifoOwner, dirPerm...); err != nil {
		return false, err
	}
	if FilepathExists(dest) {
		if err := os.RemoveAll(dest); err != nil {
			return false, err
		}
	}
	perm := fi.Mode()
	if !useDefaultChmod {
		perm = chmod.Apply(perm)
	}
	logrus.Tracef("Creating fifo %s", dest)
	if err := unix.Mkfifo(dest, uint32(perm.Perm())); err != nil {
		return false, fmt.Errorf("creating fifo %s: %w", dest, err)
	}
	// mkfifo applies the umask, chmod to get the mode we were actually asked for
	if err := os.Chmod(dest, perm.Perm()); err != nil {
		return false, err
	}
	return false, os.Lchown(dest, int(fifoOwner.UID), int(fifoOwner.GID))
}

type hardlinkKey struct {
	dev, ino uint64
}

func checkCopyHardlink(fi os.FileInfo, dest string, seen map[hardlinkKey]string) (string, bool) {
	stat := getSyscallStatT(fi)
	if stat == nil || stat.Nlink <= 1 {
		return "", false
	}
	key := hardlinkKey{dev: stat.Dev, ino: stat.Ino}
	if existing, ok := seen[key]; ok {
		return existing, true
	}
	seen[key] = dest
	return "", false
}

// CopyTree copies the file, symlink or directory at src to dest. Everything is
// copied in one pass, so hardlinks within the tree are preserved.
func CopyTree(src, dest string, context FileContext, skipIgnoreList bool) error {
	if config.FF.ConfineCopySource {
		err := CheckSource(src, context)
		if err != nil {
			return err
		}
	}
	files, err := RelativeFiles("", src)
	if err != nil {
		return err
	}
	_, err = copyDirInner(files, src, dest, context, nil, mode.Set{}, true, skipIgnoreList, false, false, fileTransferCopy)
	return err
}

func MoveDir(src, dest string) error {
	err := os.Rename(src, dest)
	if err == nil {
		return nil
	}

	if errors.Is(err, syscall.EXDEV) {
		// Cross-device move: copy + delete
		if config.FF.NativeCopy {
			err = CopyTree(src, dest, FileContext{AllowedPath: config.KanikoDir}, true)
		} else {
			opts := otiai10Cpy.Options{
				PreserveTimes:     true,
				PreserveOwner:     true,
				PermissionControl: otiai10Cpy.PerservePermission,
				FS:                FSys,
			}
			err = otiai10Cpy.Copy(src, dest, opts)
		}
		if err != nil {
			return err
		}

		err = os.RemoveAll(src)
		if err != nil {
			return err
		}
	} else {
		return err
	}

	return nil
}

// CopySymlink copies the symlink at src to dest. fi is the Lstat of src.
func CopySymlink(src, dest string, fi os.FileInfo, context FileContext, owner *Owner, skipIgnoreList bool) (bool, error) {
	if config.FF.ConfineCopySource {
		err := CheckSource(src, context)
		if err != nil {
			return false, err
		}
	}
	return copySymlink(src, dest, fi, context, owner, skipIgnoreList)
}

func copySymlink(src, dest string, fi os.FileInfo, context FileContext, owner *Owner, skipIgnoreList bool) (bool, error) {
	if context.ExcludesFile(src) {
		logrus.Debugf("%s found in .dockerignore, ignoring", src)
		return true, nil
	}
	if !skipIgnoreList && HasFilepathPrefix(dest, config.KanikoDir, false) {
		logrus.Warnf("Skipping copy targeting kaniko directory: %s", dest)
		logrus.Info("Writes to the kaniko directory are blocked to prevent overwriting the executor.")
		logrus.Info("To copy files there, relocate kaniko with KANIKO_DIR: https://github.com/osscontainertools/kaniko#bootstrapping-kaniko")
		return true, nil
	}
	if !config.FF.CopySymlinkOwner {
		owner = nil
	}
	if !skipIgnoreList && config.FF.ConfineCopyDest {
		if err := CheckDest(filepath.Dir(dest)); err != nil {
			return false, err
		}
	}
	if FilepathExists(dest) {
		if err := os.RemoveAll(dest); err != nil {
			return false, err
		}
	}
	if err := createParentDirectory(dest, owner); err != nil {
		return false, err
	}
	link, err := os.Readlink(src)
	if err != nil {
		logrus.Debugf("Could not read link for %s", src)
	}
	err = os.Symlink(link, dest)
	if err != nil {
		return false, err
	}
	if !config.FF.CopySymlinkOwner {
		return false, nil
	}
	linkOwner := DetermineTargetFileOwnership(fi, owner)
	return false, os.Lchown(dest, int(linkOwner.UID), int(linkOwner.GID))
}

// CopyFile copies the file at src to dest. fi is the Lstat of src, so a symlink
// handed here would be written with its own mode and times rather than its target's.
func CopyFile(src, dest string, fi os.FileInfo, context FileContext, owner *Owner, chmod mode.Set, useDefaultChmod bool, skipIgnoreList bool, intoDir bool) (bool, error) {
	if config.FF.ConfineCopySource {
		err := CheckSource(src, context)
		if err != nil {
			return false, err
		}
	}
	return transferFile(src, dest, fi, context, owner, chmod, useDefaultChmod, skipIgnoreList, intoDir, fileTransferCopy)
}

func MoveOrCopyFile(src, dest string, fi os.FileInfo, context FileContext, owner *Owner, chmod mode.Set, useDefaultChmod bool, skipIgnoreList bool, intoDir bool) (bool, error) {
	if config.FF.ConfineCopySource {
		err := CheckSource(src, context)
		if err != nil {
			return false, err
		}
	}
	return transferFile(src, dest, fi, context, owner, chmod, useDefaultChmod, skipIgnoreList, intoDir, fileTransferMove)
}

func transferFile(src, dest string, fi os.FileInfo, context FileContext, owner *Owner, chmod mode.Set, useDefaultChmod bool, skipIgnoreList bool, intoDir bool, transfer fileTransferMode) (bool, error) {
	if context.ExcludesFile(src) {
		logrus.Debugf("%s found in .dockerignore, ignoring", src)
		return true, nil
	}
	if !skipIgnoreList && HasFilepathPrefix(dest, config.KanikoDir, false) {
		logrus.Warnf("Skipping copy targeting kaniko directory: %s", dest)
		logrus.Info("Writes to the kaniko directory are blocked to prevent overwriting the executor.")
		logrus.Info("To copy files there, relocate kaniko with KANIKO_DIR: https://github.com/osscontainertools/kaniko#bootstrapping-kaniko")
		return true, nil
	}
	if src == dest {
		// This is a no-op. Move on, but don't list it as ignored.
		// We have to make sure we do this so we don't overwrite our own file.
		// See iusse #904 for an example.
		return false, nil
	}
	if !skipIgnoreList && config.FF.ConfineCopyDest {
		if err := ConfineDest(dest, intoDir); err != nil {
			return false, err
		}
	}
	fileOwner := DetermineTargetFileOwnership(fi, owner)
	perm := fi.Mode()
	if !useDefaultChmod {
		perm = chmod.Apply(fi.Mode())
	}
	var dirPerm []os.FileMode
	if config.FF.CopyChmodOnImplicitDirs {
		dirPerm = append(dirPerm, chmod.Apply(0o755))
	}

	switch transfer {
	case fileTransferHardlink:
		if owner == nil && useDefaultChmod && !CheckCleanedPathAgainstIgnoreList(filepath.Clean(src)) {
			done, err := tryLinkFile(src, dest, &fileOwner, dirPerm)
			if err != nil || done {
				return false, err
			}
		}
	case fileTransferMove:
		done, err := tryMoveFile(src, dest, fi, &fileOwner, perm, useDefaultChmod, dirPerm)
		if err != nil || done {
			return false, err
		}
	}

	logrus.Debugf("Copying file %s to %s", src, dest)
	srcFile, err := FSys.Open(src)
	if err != nil {
		return false, err
	}
	defer srcFile.Close()
	err = CreateFile(dest, srcFile, perm, &fileOwner, dirPerm...)
	if err != nil {
		return false, err
	}

	err = CopyTimestamps(fi, dest)
	if err != nil {
		return false, err
	}

	return false, CopyCapabilities(src, dest)
}

func tryLinkFile(src, dest string, fileOwner *Owner, dirPerm []os.FileMode) (bool, error) {
	dstFi, statErr := os.Lstat(dest)
	switch {
	case errors.Is(statErr, fs.ErrNotExist):
	case statErr != nil:
		return false, statErr
	case dstFi.IsDir():
		return false, nil
	default:
		err := os.Remove(dest)
		if err != nil {
			return false, nil
		}
	}
	err := createParentDirectory(dest, fileOwner, dirPerm...)
	if err != nil {
		return false, err
	}
	err = os.Link(src, dest)
	if err != nil {
		logrus.Debugf("Falling back from hardlink for %s to %s: %v", src, dest, err)
		return false, nil
	}
	logrus.Debugf("Linked file %s to %s", src, dest)
	return true, nil
}

func tryMoveFile(src, dest string, fi os.FileInfo, fileOwner *Owner, perm os.FileMode, useDefaultChmod bool, dirPerm []os.FileMode) (bool, error) {
	dstFi, statErr := os.Lstat(dest)
	switch {
	case errors.Is(statErr, fs.ErrNotExist):
	case statErr != nil:
		return false, statErr
	case dstFi.IsDir() || IsSymlink(dstFi):
		return false, nil
	}
	err := createParentDirectory(dest, fileOwner, dirPerm...)
	if err != nil {
		return false, err
	}
	err = os.Rename(src, dest)
	if err != nil {
		logrus.Debugf("Falling back from move for %s to %s: %v", src, dest, err)
		return false, nil
	}
	logrus.Debugf("Moved file %s to %s", src, dest)
	stat, ok := fi.Sys().(*syscall.Stat_t)
	chownNeeded := !ok || fileOwner.UID != stat.Uid || fileOwner.GID != stat.Gid
	chmodNeeded := !useDefaultChmod && perm != fi.Mode()
	if chownNeeded {
		caps, err := Lgetxattr(dest, securityCapabilityXattr)
		if err != nil {
			return false, fmt.Errorf("getting %q from %s: %w", securityCapabilityXattr, dest, err)
		}
		err = os.Chown(dest, int(fileOwner.UID), int(fileOwner.GID))
		if err != nil {
			return false, err
		}
		// chown clears setuid/setgid bits and file capabilities
		err = os.Chmod(dest, perm)
		if err != nil {
			return false, err
		}
		if caps != nil {
			err = Lsetxattr(dest, securityCapabilityXattr, caps, 0)
			if err != nil {
				return false, fmt.Errorf("setting %q on %s: %w", securityCapabilityXattr, dest, err)
			}
		}
	} else if chmodNeeded {
		err = os.Chmod(dest, perm)
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

func CopyFileInternal(src, dest string, _ FileContext) error {
	fi, err := os.Stat(src)
	if err != nil {
		return err
	}
	logrus.Debugf("Copying file %s to %s", src, dest)
	srcFile, err := FSys.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()
	stat := fi.Sys().(*syscall.Stat_t)
	mode := fi.Mode()

	err = CreateFile(dest, srcFile, mode, &Owner{UID: stat.Uid, GID: stat.Gid})
	if err != nil {
		return err
	}
	return nil
}

func NewFileContextFromDockerfile(dockerfilePath, buildcontext string) (FileContext, error) {
	fileContext := FileContext{Root: buildcontext}
	excludedFiles, err := getExcludedFiles(dockerfilePath, buildcontext)
	if err != nil {
		return fileContext, err
	}
	fileContext.ExcludedFiles = excludedFiles
	if config.FF.PrecompileDockerignore {
		matcher, err := patternmatcher.New(excludedFiles)
		if err != nil {
			return fileContext, err
		}
		fileContext.matcher = matcher
	}
	return fileContext, nil
}

func DockerignorePath(dockerfilePath, buildcontext string) string {
	path := dockerfilePath + ".dockerignore"
	if !FilepathExists(path) {
		path = filepath.Join(buildcontext, ".dockerignore")
	}
	if !FilepathExists(path) {
		return ""
	}
	return path
}

// getExcludedFiles returns a list of files to exclude from the .dockerignore
func getExcludedFiles(dockerfilePath, buildcontext string) ([]string, error) {
	path := DockerignorePath(dockerfilePath, buildcontext)
	if path == "" {
		return nil, nil
	}
	logrus.Infof("Using dockerignore file: %v", path)
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("parsing .dockerignore: %w", err)
	}
	reader := bytes.NewBuffer(contents)
	return ignorefile.ReadAll(reader)
}

// ExcludesFile returns true if the file context specified this file should be ignored.
// Usually this is specified via .dockerignore
func (c FileContext) ExcludesFile(path string) bool {
	if HasFilepathPrefix(path, c.Root, false) {
		var err error
		path, err = filepath.Rel(c.Root, path)
		if err != nil {
			logrus.Errorf("Unable to get relative path, including %s in build: %v", path, err)
			return false
		}
	} else if filepath.IsAbs(path) && config.FF.ScopedDockerignore {
		return false
	}
	if c.matcher != nil {
		// patternmatcher.Matches cleans the path and skips "."
		path = filepath.Clean(path)
		if path == "." {
			return false
		}
		// deprecated Matches kept intentionally to preserve current matching behaviour
		match, err := c.matcher.Matches(path) //nolint:staticcheck
		if err != nil {
			logrus.Errorf("Error matching, including %s in build: %v", path, err)
			return false
		}
		return match
	}
	match, err := patternmatcher.Matches(path, c.ExcludedFiles)
	if err != nil {
		logrus.Errorf("Error matching, including %s in build: %v", path, err)
		return false
	}
	return match
}

// HasFilepathPrefix checks if the given file path begins with prefix
func HasFilepathPrefix(path, prefix string, prefixMatchOnly bool) bool {
	return hasCleanedFilepathPrefix(filepath.Clean(path), filepath.Clean(prefix), prefixMatchOnly)
}

func hasCleanedFilepathPrefix(path, prefix string, prefixMatchOnly bool) bool {
	if config.FF.LiteralPathPrefix {
		switch {
		case path == prefix:
			return !prefixMatchOnly
		case prefix == "/":
			return strings.HasPrefix(path, "/")
		default:
			return len(path) > len(prefix) && path[len(prefix)] == '/' && strings.HasPrefix(path, prefix)
		}
	}
	prefixArray := strings.Split(prefix, "/")
	pathArray := strings.SplitN(path, "/", len(prefixArray)+1)
	if len(pathArray) < len(prefixArray) {
		return false
	}
	if prefixMatchOnly && len(pathArray) == len(prefixArray) {
		return false
	}

	for index := range prefixArray {
		m, err := filepath.Match(prefixArray[index], pathArray[index])
		if err != nil {
			return false
		}
		if !m {
			return false
		}
	}
	return true
}

func Volumes() []string {
	return volumes
}

func MkdirAllWithPermissions(path string, mode os.FileMode, owner Owner, keepOwner bool) error {
	return mkdirAllWithParentMode(path, mode, mode, owner, keepOwner)
}

func mkdirAllWithParentMode(path string, mode, parentMode os.FileMode, owner Owner, keepOwner bool) error {
	// Check if a file already exists on the path, if yes then delete it
	info, err := os.Lstat(path)
	if err == nil && !info.IsDir() {
		logrus.Tracef("Removing file because it needs to be a directory %s", path)
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("error removing %s to make way for new directory: %w", path, err)
		}
	}
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("error calling stat on %s: %w", path, err)
	}
	if keepOwner && err == nil && info.IsDir() {
		return nil
	}

	// Clean the path so a trailing slash does not make the leaf its own parent.
	cleanPath := filepath.Clean(path)
	var parents []string
	if config.FF.ChownOnImplicitDirs {
		for dir := filepath.Dir(cleanPath); dir != "/" && dir != "." && dir != ""; dir = filepath.Dir(dir) {
			_, serr := os.Lstat(dir)
			if serr == nil {
				break
			}
			if !os.IsNotExist(serr) {
				return fmt.Errorf("error calling stat on %s: %w", dir, serr)
			}
			parents = append(parents, dir)
		}
	}

	// mkdir respects the process' umask
	// so we can't copy the correct permissions from source
	// if umask is set to anything other than 0
	umask := syscall.Umask(0)
	dir := filepath.Dir(cleanPath)
	if parentMode != mode && dir != cleanPath {
		err = os.MkdirAll(dir, parentMode)
		if err != nil {
			syscall.Umask(umask)
			return err
		}
	}
	err = os.MkdirAll(path, mode)
	syscall.Umask(umask)
	if err != nil {
		return err
	}
	err = os.Chown(path, int(owner.UID), int(owner.GID))
	if err != nil {
		return err
	}
	for _, dir := range parents {
		err = os.Chown(dir, int(owner.UID), int(owner.GID))
		if err != nil {
			return err
		}
	}
	return nil
}

func setFilePermissions(path string, mode os.FileMode, owner Owner) error {
	if err := os.Chown(path, int(owner.UID), int(owner.GID)); err != nil {
		return err
	}
	// manually set permissions on file, since the default umask (022) will interfere
	// Must chmod after chown because chown resets the file mode.
	return os.Chmod(path, mode)
}

func setFileTimes(path string, aTime, mTime time.Time) error {
	// The zero value of time.Time is not a valid argument to os.Chtimes as it cannot be
	// converted into a valid argument to the syscall that os.Chtimes uses. If mTime or
	// aTime are zero we convert them to the zero value for Unix Epoch.
	if mTime.IsZero() {
		logrus.Tracef("Mod time for %s is zero, converting to zero for epoch", path)
		mTime = time.Unix(0, 0)
	}

	if aTime.IsZero() {
		logrus.Tracef("Access time for %s is zero, converting to zero for epoch", path)
		aTime = time.Unix(0, 0)
	}

	// We set AccessTime because its a required arg but we only care about
	// ModTime. The file will get accessed again so AccessTime will change.
	if err := os.Chtimes(path, aTime, mTime); err != nil {
		return fmt.Errorf(
			"couldn't modify times: atime %v mtime %v: %w",
			aTime,
			mTime,
			err,
		)
	}

	return nil
}

// CreateTargetTarfile creates target tar file for downloading the context file.
// Make directory if directory does not exist
func CreateTargetTarfile(tarpath string) (*os.File, error) {
	baseDir := filepath.Dir(tarpath)
	if _, err := os.Lstat(baseDir); os.IsNotExist(err) {
		logrus.Debugf("BaseDir %s for file %s does not exist. Creating.", baseDir, tarpath)
		if err := os.MkdirAll(baseDir, 0o755); err != nil {
			return nil, err
		}
	}
	return os.Create(tarpath)
}

// Returns true if a file is a symlink
func IsSymlink(fi os.FileInfo) bool {
	return fi.Mode()&os.ModeSymlink != 0
}

var ErrNotSymLink = errors.New("not a symlink")

func EvalSymLink(path string) (string, error) {
	if err := getSymlink(path); err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func getSymlink(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !IsSymlink(fi) {
		return ErrNotSymLink
	}
	return nil
}

// For cross stage dependencies kaniko must persist the referenced path so that it can be used in
// the dependent stage. For symlinks we copy the target path because copying the symlink would
// result in a dead link
func CopyFileOrSymlink(src string, destDir string, root string) error {
	destFile := filepath.Join(destDir, src)
	src = filepath.Join(root, src)
	if config.FF.ConfineCopySource {
		err := CheckSource(src, FileContext{AllowedPath: config.KanikoInterStageDepsDir})
		if err != nil {
			return err
		}
	}
	fi, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("getting file info: %w", err)
	}
	if IsSymlink(fi) {
		link, err := os.Readlink(src)
		if err != nil {
			return fmt.Errorf("copying file or symlink: %w", err)
		}
		if err := createParentDirectory(destFile, nil); err != nil {
			return err
		}
		if err := os.Symlink(link, destFile); err != nil {
			return err
		}
		if !config.FF.CopySymlinkOwner {
			return nil
		}
		stat := fi.Sys().(*syscall.Stat_t)
		return os.Lchown(destFile, int(stat.Uid), int(stat.Gid))
	}
	savingRoot := config.FF.StageSkipMounts && filepath.Clean(src) == filepath.Clean(root)
	opts := otiai10Cpy.Options{
		PreserveTimes: true,
		Skip: func(_ os.FileInfo, src, _ string) (bool, error) {
			if savingRoot {
				return checkMountIgnoreList(src), nil
			}
			return strings.HasSuffix(src, config.KanikoDir), nil
		},
		FS: FSys,
	}
	if err := otiai10Cpy.Copy(src, destFile, opts); err != nil {
		return fmt.Errorf("copying file: %w", err)
	}
	if err := CopyOwnership(src, destDir, root); err != nil {
		return fmt.Errorf("copying ownership: %w", err)
	}
	if err := os.Chmod(destFile, fi.Mode()); err != nil {
		return fmt.Errorf("copying file mode: %w", err)
	}
	if err := CopyTimestamps(fi, destFile); err != nil {
		return fmt.Errorf("copying file timestamps: %w", err)
	}

	return CopyCapabilities(src, destFile)
}

// DisjointPaths reports which paths resolve cleanly and neither alias nor nest
// under any other path in the slice. Empty entries mark paths that failed to resolve.
func DisjointPaths(realPaths []string) []bool {
	disjoint := make([]bool, len(realPaths))
	for i, a := range realPaths {
		if a == "" {
			continue
		}
		overlaps := false
		for j, b := range realPaths {
			if i != j && (b == "" || pathsOverlap(a, b)) {
				overlaps = true
				break
			}
		}
		disjoint[i] = !overlaps
	}
	return disjoint
}

func pathsOverlap(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if a == b {
		return true
	}
	return isPathUnder(a, b) || isPathUnder(b, a)
}

func isPathUnder(path, dir string) bool {
	if dir == "/" {
		return strings.HasPrefix(path, "/")
	}
	return len(path) > len(dir) && path[len(dir)] == '/' && strings.HasPrefix(path, dir)
}

func MoveOrCopyPaths(srcRoot, dstRoot string, paths []string) error {
	cleanedRoot := filepath.Clean(srcRoot)
	fullPaths := make([]string, len(paths))
	realPaths := make([]string, len(paths))
	for i, p := range paths {
		fullPath := filepath.Join(srcRoot, p)
		if config.FF.ConfineCopySource {
			err := CheckSource(fullPath, FileContext{AllowedPath: config.KanikoInterStageDepsDir})
			if err != nil {
				return err
			}
		}
		parent, err := filepath.EvalSymlinks(filepath.Dir(fullPath))
		if err != nil {
			return fmt.Errorf("copying %s: %w", p, err)
		}
		fullPaths[i] = fullPath
		realPaths[i] = filepath.Join(parent, filepath.Base(fullPath))
	}

	disjoint := DisjointPaths(realPaths)
	var remaining []string
	for i, p := range paths {
		cleanFull := filepath.Clean(fullPaths[i])
		cleanReal := filepath.Clean(realPaths[i])
		canRename := disjoint[i] &&
			cleanFull != cleanedRoot &&
			!CheckCleanedPathAgainstIgnoreList(cleanFull) &&
			!childDirInIgnoreList(cleanFull) &&
			!CheckCleanedPathAgainstIgnoreList(cleanReal) &&
			!childDirInIgnoreList(cleanReal)
		if !canRename {
			remaining = append(remaining, p)
			continue
		}
		parentRel := filepath.Dir(p)
		if parentRel != "." && parentRel != "/" {
			err := CopyParentDirs(srcRoot, dstRoot, parentRel, nil, mode.Set{})
			if err != nil {
				return fmt.Errorf("copying parent dirs of %s: %w", p, err)
			}
		}
		dstPath := filepath.Join(dstRoot, p)
		err := createParentDirectory(dstPath, nil)
		if err != nil {
			return fmt.Errorf("creating parent dir for %s: %w", p, err)
		}
		err = os.Rename(fullPaths[i], dstPath)
		if err != nil {
			logrus.Debugf("Falling back from move for %s to %s: %v", fullPaths[i], dstPath, err)
			remaining = append(remaining, p)
			continue
		}
		logrus.Debugf("Moved path %s to %s", fullPaths[i], dstPath)
	}

	if len(remaining) == 0 {
		return nil
	}
	return copyPathsWithTransfer(srcRoot, dstRoot, remaining, fileTransferHardlink)
}

// CopyPaths persists paths from srcRoot to dstRoot for cross-stage COPY --from.
// One pass over all paths, so hardlinks spanning them are linked, not duplicated.
func CopyPaths(srcRoot, dstRoot string, paths []string) error {
	return copyPathsWithTransfer(srcRoot, dstRoot, paths, fileTransferCopy)
}

func copyPathsWithTransfer(srcRoot, dstRoot string, paths []string, transfer fileTransferMode) error {
	cleanedRoot := filepath.Clean(srcRoot)
	var files []string
	for _, p := range paths {
		fullPath := filepath.Join(srcRoot, p)
		if config.FF.ConfineCopySource {
			err := CheckSource(fullPath, FileContext{AllowedPath: config.KanikoInterStageDepsDir})
			if err != nil {
				return err
			}
		}
		if config.FF.StageSkipMounts && filepath.Clean(fullPath) == cleanedRoot {
			var relative []string
			fi, err := fs.Lstat(FSys, fullPath)
			if err != nil {
				return fmt.Errorf("copying %s: %w", p, err)
			}
			if IsSymlink(fi) {
				relative = append(relative, p)
			} else {
				err = fs.WalkDir(FSys, fullPath, func(path string, d fs.DirEntry, err error) error {
					if err != nil {
						return err
					}
					if checkMountIgnoreList(path) {
						if d.IsDir() {
							return filepath.SkipDir
						}
						return nil
					}
					relPath, err := filepath.Rel(srcRoot, path)
					if err != nil {
						return err
					}
					relative = append(relative, relPath)
					return nil
				})
				if err != nil {
					return fmt.Errorf("copying %s: %w", p, err)
				}
			}
			if len(relative) == 0 {
				continue
			}
			err = CopyParentDirs(srcRoot, dstRoot, p, nil, mode.Set{})
			if err != nil {
				return fmt.Errorf("copying parent dirs of %s: %w", p, err)
			}
			files = append(files, relative...)
		} else {
			relative, err := RelativeFiles("", fullPath)
			if err != nil {
				return fmt.Errorf("copying %s: %w", p, err)
			}
			err = CopyParentDirs(srcRoot, dstRoot, p, nil, mode.Set{})
			if err != nil {
				return fmt.Errorf("copying parent dirs of %s: %w", p, err)
			}
			for _, f := range relative {
				file := filepath.Join(p, f)
				if !HasFilepathPrefix(filepath.Join(srcRoot, file), config.KanikoDir, false) {
					files = append(files, file)
				}
			}
		}
	}
	_, err := copyDirInner(files, srcRoot, dstRoot, FileContext{}, nil, mode.Set{}, true, true, false, false, transfer)
	return err
}

func CopyParentDirs(srcRoot, dstRoot, path string, owner *Owner, chmod mode.Set) error {
	var dirPerm []os.FileMode
	if config.FF.CopyChmodOnImplicitDirs {
		dirPerm = append(dirPerm, chmod.Apply(0o755))
	}
	err := createParentDirectory(filepath.Join(dstRoot, filepath.Base(path)), owner, dirPerm...)
	if err != nil {
		return err
	}
	dir := ""
	for name := range strings.SplitSeq(strings.Trim(path, "/"), "/") {
		dir = filepath.Join(dir, name)
		fi, err := os.Lstat(filepath.Join(srcRoot, dir))
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			return nil
		}
		dst := filepath.Join(dstRoot, dir)
		// a directory that already exists gets the source mode but keeps its owner
		err = os.Mkdir(dst, fi.Mode())
		switch {
		case err == nil:
			dirOwner := DetermineTargetFileOwnership(fi, owner)
			err = os.Chown(dst, int(dirOwner.UID), int(dirOwner.GID))
			if err != nil {
				return err
			}
		case !os.IsExist(err):
			return err
		}
		// mkdir applies the umask and ignores setgid
		err = os.Chmod(dst, chmod.Apply(fi.Mode()))
		if err != nil {
			return err
		}
	}
	return nil
}

// CopyOwnership copies the file or directory ownership recursively at src to dest
func CopyOwnership(src string, destDir string, root string) error {
	savingRoot := config.FF.StageSkipMounts && filepath.Clean(src) == filepath.Clean(root)
	return fs.WalkDir(FSys, src, func(path string, info fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if savingRoot && checkMountIgnoreList(path) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			logrus.Debugf("Not copying ownership for %s, as it's ignored", path)
			return nil
		}
		fileInfo, err := info.Info()
		if err != nil {
			return err
		}
		if IsSymlink(fileInfo) && !config.FF.CopySymlinkOwner {
			return nil
		}
		relPath, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		destPath := filepath.Join(destDir, relPath)

		if !savingRoot && CheckCleanedPathAgainstIgnoreList(src) && CheckCleanedPathAgainstIgnoreList(destPath) {
			if !isExist(destPath) {
				logrus.Debugf("Path %s ignored, but not exists", destPath)
				return nil
			}
			if info.IsDir() {
				return filepath.SkipDir
			}
			logrus.Debugf("Not copying ownership for %s, as it's ignored", destPath)
			return nil
		}
		if !savingRoot && CheckIgnoreList(destDir) && CheckCleanedPathAgainstIgnoreList(path) {
			if !isExist(path) {
				logrus.Debugf("Path %s ignored, but not exists", path)
				return nil
			}
			if info.IsDir() {
				return filepath.SkipDir
			}
			logrus.Debugf("Not copying ownership for %s, as it's ignored", path)
			return nil
		}

		stat := fileInfo.Sys().(*syscall.Stat_t)
		return os.Lchown(destPath, int(stat.Uid), int(stat.Gid))
	})
}

// CopyCapabilities copies the file capabilities from src to dest
func CopyCapabilities(src string, dest string) error {
	caps, err := Lgetxattr(src, securityCapabilityXattr)
	if err != nil {
		return fmt.Errorf("getting %q from src: %w", securityCapabilityXattr, err)
	}
	if caps != nil {
		err = Lsetxattr(dest, securityCapabilityXattr, caps, 0)
		if err != nil {
			return fmt.Errorf("setting %q on dest: %w", securityCapabilityXattr, err)
		}
	}
	return nil
}

// CopyTimestamps copies the file timestamps from src to dest, src being an Lstat
func CopyTimestamps(src os.FileInfo, dest string) error {
	stat, ok := src.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("failed to retrieve timestamps from: %s", src.Name())
	}
	atime := time.Time{}
	mtime := time.Unix(stat.Mtim.Unix())
	err := os.Chtimes(dest, atime, mtime)
	if err != nil {
		return fmt.Errorf("failed to copy timestamps: %w", err)
	}
	return nil
}

func createParentDirectory(path string, owner *Owner, dirPerm ...os.FileMode) error {
	perm := os.FileMode(0o755)
	if len(dirPerm) > 0 {
		perm = dirPerm[0]
	}
	baseDir := filepath.Dir(path)
	if info, err := os.Lstat(baseDir); os.IsNotExist(err) {
		logrus.Tracef("BaseDir %s for file %s does not exist. Creating.", baseDir, path)

		dir := baseDir
		dirs := []string{baseDir}
		for !(dir == "/" || dir == "." || dir == "") {
			dir = filepath.Dir(dir)
			dirs = append(dirs, dir)
		}

		for _, dir := range slices.Backward(dirs) {
			if _, err := os.Lstat(dir); os.IsNotExist(err) {
				err = os.Mkdir(dir, perm)
				if err != nil {
					return err
				}
				if owner != nil {
					err = os.Chown(dir, int(owner.UID), int(owner.GID))
					if err != nil {
						return err
					}
				}
				// mkdir applies the umask, chmod to get the mode we were actually asked for
				if len(dirPerm) > 0 {
					err = os.Chmod(dir, perm)
					if err != nil {
						return err
					}
				}
			} else if err != nil {
				return err
			}
		}
	} else if IsSymlink(info) {
		logrus.Infof("Destination cannot be a symlink %v", baseDir)
		return errors.New("destination cannot be a symlink")
	}
	return nil
}

func ResetVolumes() error {
	volumes = []string{}
	return InitIgnoreList()
}

// InitIgnoreList will initialize the ignore list using:
// - defaultIgnoreList
// - mounted paths via DetectFilesystemIgnoreList()
func InitIgnoreList() error {
	logrus.Trace("Initializing ignore list")
	ignorelist = append([]IgnoreListEntry{}, defaultIgnoreList...)

	if err := DetectFilesystemIgnoreList(config.MountInfoPath); err != nil {
		return fmt.Errorf("checking filesystem mount paths for ignore list: %w", err)
	}

	return nil
}

type walkFSResult struct {
	filesAdded    []string
	hashes        map[string]FileState
	existingPaths map[string]struct{}
	err           error
}

// WalkFS given a directory dir and list of existing files existingPaths,
// returns a list of changed files determined by `changeFunc`, the hashes of
// all walked files and a list of deleted files. Input existingPaths is changed
// inside this function and returned as deleted files map.
// It timesout after 90 mins which can be configured via setting an environment variable
// SNAPSHOT_TIMEOUT in the kaniko pod definition.
// With workers > 0 changeFunc runs on that many goroutines after the walk
// (FF_KANIKO_PARALLEL_HASH), and must be safe for concurrent use.
func WalkFS(
	dir string,
	existingPaths map[string]struct{},
	changeFunc func(string) (FileState, bool, error),
	workers int,
) ([]string, map[string]FileState, map[string]struct{}, error) {
	timeOutStr := os.Getenv(snapshotTimeout)
	if timeOutStr == "" {
		logrus.Tracef("Environment '%s' not set. Using default snapshot timeout '%s'", snapshotTimeout, defaultTimeout)
		timeOutStr = defaultTimeout
	}
	timeOut, err := time.ParseDuration(timeOutStr)
	if err != nil {
		logrus.Fatalf("Could not parse duration '%s'", timeOutStr)
	}
	timer := timing.Start("Walking filesystem with timeout")

	ch := make(chan walkFSResult, 1)

	go func() {
		filesAdded, hashes, existingPaths, err := gowalkDir(dir, existingPaths, changeFunc, workers)
		ch <- walkFSResult{filesAdded, hashes, existingPaths, err}
	}()

	// Listen on our channel AND a timeout channel - which ever happens first.
	select {
	case res := <-ch:
		timer.End()
		return res.filesAdded, res.hashes, res.existingPaths, res.err
	case <-time.After(timeOut):
		timer.End()
		logrus.Fatalf("Timed out snapshotting FS in %s", timeOutStr)
		return nil, nil, nil, fmt.Errorf("Timed out snapshotting FS in %s", timeOutStr)
	}
}

func gowalkDir(dir string, existingPaths map[string]struct{}, changeFunc func(string) (FileState, bool, error), workers int) ([]string, map[string]FileState, map[string]struct{}, error) {
	foundPaths := make([]string, 0)
	hashes := map[string]FileState{}
	deletedFiles := existingPaths // Make a reference.
	paths := make([]string, 0)

	callback := func(path string, info fs.DirEntry, err error) error {
		logrus.Tracef("Analyzing path '%s'", path)
		if err != nil {
			return err
		}

		if IsInIgnoreList(path) {
			if IsDestDir(path) && info.IsDir() {
				logrus.Tracef("Skipping paths under '%s', as it is an ignored directory", path)
				return filepath.SkipDir
			}
			return nil
		}
		timing.PathsWalked.Add(1)

		// File is existing on disk, remove it from deleted files.
		delete(deletedFiles, path)

		if workers > 0 {
			paths = append(paths, path)
		} else {
			hash, isChanged, err := changeFunc(path)
			if err != nil {
				return err
			}
			hashes[path] = hash
			if isChanged {
				foundPaths = append(foundPaths, path)
			}
		}

		return nil
	}

	err := fs.WalkDir(FSys, dir, callback)
	if err != nil {
		return nil, nil, nil, err
	}

	if workers > 0 {
		hashed, changed, err := runChangeFunc(paths, changeFunc, workers)
		if err != nil {
			return nil, nil, nil, err
		}
		hashes = make(map[string]FileState, len(paths))
		for i, path := range paths {
			hashes[path] = hashed[i]
			if changed[i] {
				foundPaths = append(foundPaths, path)
			}
		}
	}

	return foundPaths, hashes, deletedFiles, nil
}

// runChangeFunc calls changeFunc on every path with workers goroutines. It
// returns, per index, the hash and whether the path changed, or the first
// error any worker hit.
func runChangeFunc(paths []string, changeFunc func(string) (FileState, bool, error), workers int) ([]FileState, []bool, error) {
	hashed := make([]FileState, len(paths))
	changed := make([]bool, len(paths))
	var next atomic.Int64
	g, ctx := errgroup.WithContext(context.Background())
	for range min(workers, len(paths)) {
		g.Go(func() error {
			for ctx.Err() == nil {
				i := next.Add(1) - 1
				if i >= int64(len(paths)) {
					return nil
				}
				hash, isChanged, err := changeFunc(paths[i])
				if err != nil {
					return err
				}
				hashed[i] = hash
				changed[i] = isChanged
			}
			return nil
		})
	}
	err := g.Wait()
	return hashed, changed, err
}

// GetFSInfoMap given a directory gets a map of FileInfo for all files
func GetFSInfoMap(dir string, existing map[string]os.FileInfo, withDeleted bool) (map[string]os.FileInfo, []string, map[string]struct{}, error) {
	fileMap := map[string]os.FileInfo{}
	foundPaths := []string{}
	var deleted map[string]struct{}
	if withDeleted {
		deleted = make(map[string]struct{}, len(existing))
		for path := range existing {
			deleted[path] = struct{}{}
		}
	}
	timer := timing.Start("Walking filesystem with Stat")
	callback := func(path string, info fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if CheckCleanedPathAgainstIgnoreList(path) {
			if IsDestDir(path) && info.IsDir() {
				logrus.Tracef("Skipping paths under %s, as it is a ignored directory", path)
				return filepath.SkipDir
			}
			return nil
		}
		timing.PathsWalked.Add(1)
		if fi, err := os.Lstat(path); err == nil {
			if fiPrevious, ok := existing[path]; ok {
				// check if file changed
				if !isSame(fiPrevious, fi) {
					fileMap[path] = fi
					foundPaths = append(foundPaths, path)
				}
				delete(deleted, path)
			} else {
				// new path
				fileMap[path] = fi
				foundPaths = append(foundPaths, path)
			}
		}
		return nil
	}
	err := fs.WalkDir(FSys, dir, callback)
	if err != nil {
		return nil, nil, nil, err
	}
	timer.End()
	return fileMap, foundPaths, deleted, nil
}

func isSame(fi1, fi2 os.FileInfo) bool {
	return fi1.Mode() == fi2.Mode() &&
		// file modification time
		fi1.ModTime().Equal(fi2.ModTime()) &&
		// file size
		fi1.Size() == fi2.Size() &&
		// file user id
		uint64(fi1.Sys().(*syscall.Stat_t).Uid) == uint64(fi2.Sys().(*syscall.Stat_t).Uid) &&
		// file group id is
		uint64(fi1.Sys().(*syscall.Stat_t).Gid) == uint64(fi2.Sys().(*syscall.Stat_t).Gid)
}

type NoAtimeFS struct{}

func (NoAtimeFS) Open(name string) (fs.File, error) {
	return os.OpenFile(name, os.O_RDONLY|unix.O_NOATIME, 0)
}

// Without StatFS, fs.Stat opens the file to stat it, which blocks on a fifo.
func (NoAtimeFS) Stat(name string) (fs.FileInfo, error) {
	return os.Stat(name)
}

// Without ReadLinkFS, fs.Lstat degrades to fs.Stat and dereferences the link.
func (NoAtimeFS) Lstat(name string) (fs.FileInfo, error) {
	return os.Lstat(name)
}

// Without ReadLinkFS, fs.ReadLink refuses to read any link at all.
func (NoAtimeFS) ReadLink(name string) (string, error) {
	return os.Readlink(name)
}

type OSFS struct{}

func (OSFS) Open(name string) (fs.File, error) {
	return os.Open(name)
}

// Without StatFS, fs.Stat opens the file to stat it, which blocks on a fifo.
func (OSFS) Stat(name string) (fs.FileInfo, error) {
	return os.Stat(name)
}

// Without ReadLinkFS, fs.Lstat degrades to fs.Stat and dereferences the link.
func (OSFS) Lstat(name string) (fs.FileInfo, error) {
	return os.Lstat(name)
}

// Without ReadLinkFS, fs.ReadLink refuses to read any link at all.
func (OSFS) ReadLink(name string) (string, error) {
	return os.Readlink(name)
}
