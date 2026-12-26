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

package snapshot

import (
	"archive/tar"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"syscall"
	"time"

	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/filesystem"
	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
)

// For testing
var snapshotPathPrefix = ""

// Snapshotter holds the root directory from which to take snapshots, and a list of snapshots taken
type Snapshotter struct {
	l           *LayeredMap
	directory   string
	ignorelist  []util.IgnoreListEntry
	synced      bool
	hashWorkers int
}

// NewSnapshotter creates a new snapshotter rooted at d
func NewSnapshotter(l *LayeredMap, d string, hashWorkers int) *Snapshotter {
	return &Snapshotter{l: l, directory: d, ignorelist: util.IgnoreList(), hashWorkers: hashWorkers}
}

func (s *Snapshotter) Reset() {
	s.l = NewLayeredMap(s.l.hasher)
	s.synced = false
}

// TrackLayer records a layer that was extracted onto the filesystem without a snapshot.
func (s *Snapshotter) TrackLayer(added, whitedOut []string) error {
	err := s.trackRemoved(added, whitedOut)
	if err != nil {
		return err
	}
	return s.trackAdded(added)
}

func (s *Snapshotter) trackRemoved(added, whitedOut []string) error {
	s.l.Snapshot("")
	removed, err := s.replacedByNonDirectories(added)
	if err != nil {
		return err
	}
	for _, p := range whitedOut {
		removed[p] = struct{}{}
		if err := s.l.AddDelete(p); err != nil {
			return fmt.Errorf("unable to whiteout file %s in layered map: %w", p, err)
		}
	}
	if len(removed) > 0 {
		if err := s.l.AddDeleteBelow(removed); err != nil {
			return err
		}
	}
	return nil
}

func (s *Snapshotter) trackAdded(added []string) error {
	if !s.synced {
		// Init picks up the added files
		return nil
	}
	files, err := filesystem.ResolvePaths(added, s.ignorelist)
	if err != nil {
		return err
	}
	for _, file := range files {
		hash, err := s.l.hasher(file)
		if err != nil {
			return fmt.Errorf("unable to add file %s to layered map: %w", file, err)
		}
		s.l.Add(file, hash)
	}
	return nil
}

// TrackLayerEntries records a layer like TrackLayer, for the mtime hasher.
// Regular files and hardlinks to them are hashed from their tar headers, directories with one
// openat2 and fstat each. Entries below a symlinked directory go through TrackLayer's path.
func (s *Snapshotter) TrackLayerEntries(entries []util.ExtractedEntry, whitedOut []string) error {
	added := make([]string, len(entries))
	last := make(map[string]int, len(entries))
	for i, e := range entries {
		added[i] = e.Path
		last[e.Path] = i
	}
	err := s.trackRemoved(added, whitedOut)
	if err != nil {
		return err
	}
	if !s.synced {
		return s.trackAdded(added)
	}

	// a directory maps to false when a symlink lies on its way or it is gone
	dirs := map[string]bool{}
	var fallback []string
	for i, e := range entries {
		switch {
		case last[e.Path] != i || util.CheckIgnoreList(e.Path):
		case !s.trackDir(filepath.Dir(e.Path), dirs):
			fallback = append(fallback, e.Path)
		case e.Typeflag == tar.TypeDir:
			if !s.trackDir(e.Path, dirs) {
				fallback = append(fallback, e.Path)
			}
		default:
			var hash util.FileState
			var err error
			switch e.Typeflag {
			case tar.TypeReg:
				hash = util.MtimeHash(extractedMtime(e.ModTime))
			case tar.TypeLink:
				target, ok := last[filepath.Join(config.RootDir, filepath.Clean(e.Linkname))]
				if ok && entries[target].Typeflag == tar.TypeReg {
					hash = util.MtimeHash(extractedMtime(entries[target].ModTime))
				} else {
					hash, err = s.l.hasher(e.Path)
				}
			default:
				hash, err = s.l.hasher(e.Path)
			}
			if err != nil {
				return fmt.Errorf("unable to add file %s to layered map: %w", e.Path, err)
			}
			onDisk, diskErr := s.l.hasher(e.Path)
			assert.Assert("snapshot.track-layer-entries.matches-hasher", diskErr == nil && onDisk == hash, "TrackLayerEntries hashes %s as %v from its header, the hasher gives %v (%v)", e.Path, hash, onDisk, diskErr)
			s.l.Add(e.Path, hash)
		}
	}
	return s.trackAdded(fallback)
}

// trackDir adds dir and its parents to the layered map and reports whether no symlink lies on its way.
func (s *Snapshotter) trackDir(dir string, dirs map[string]bool) bool {
	tracked, ok := dirs[dir]
	if ok {
		return tracked
	}
	if util.CheckIgnoreList(dir) {
		dirs[dir] = false
		return false
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, dir, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		dirs[dir] = false
		return false
	}
	var st unix.Stat_t
	err = unix.Fstat(fd, &st)
	unix.Close(fd)
	if err != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR {
		dirs[dir] = false
		return false
	}
	hash := util.MtimeHash(time.Unix(st.Mtim.Unix()))
	onDisk, err := s.l.hasher(dir)
	assert.Assert("snapshot.track-layer-entries.dir-matches-hasher", err == nil && onDisk == hash, "TrackLayerEntries hashes directory %s as %v, the hasher gives %v (%v)", dir, hash, onDisk, err)
	dirs[dir] = true
	s.l.Add(dir, hash)
	if dir != config.RootDir {
		s.trackDir(filepath.Dir(dir), dirs)
	}
	return true
}

// extractedMtime is the mtime extraction gives a regular file written from a header with mtime.
func extractedMtime(mtime time.Time) time.Time {
	if mtime.IsZero() {
		return time.Unix(0, 0)
	}
	return mtime
}

// replacedByNonDirectories returns the tracked paths among files that are no longer directories.
func (s *Snapshotter) replacedByNonDirectories(files []string) (map[string]struct{}, error) {
	replaced := map[string]struct{}{}
	for _, f := range files {
		_, tracked := s.l.get(f)
		if tracked {
			fi, err := os.Lstat(f)
			switch {
			case errors.Is(err, fs.ErrNotExist):
				// a later entry of the same layer removed it again
			case err != nil:
				return nil, err
			case !fi.IsDir():
				replaced[f] = struct{}{}
			}
		}
	}
	return replaced, nil
}

// Init initializes a new snapshotter
func (s *Snapshotter) Init() error {
	assert.Assert("snapshot.init.layeredmap-set", s.l != nil, "Snapshotter.Init: layered map must be set")
	assert.Assert("snapshot.init.directory-set", s.directory != "", "Snapshotter.Init: directory must be non-empty")
	logrus.Info("Initializing snapshotter ...")
	_, deleted, err := s.scanFullFilesystem("")
	if err != nil {
		return err
	}
	assert.Assert("snapshot.init.no-deletes", len(deleted) == 0, "Snapshotter.Init: layered map must not track paths missing from the filesystem, found %v", deleted)
	s.synced = true
	return nil
}

// TakeSnapshot takes a snapshot of the specified files, avoiding directories in the ignorelist, and creates
// a tarball of the changed files. Returns the tarball path and the number of files snapshotted.
func (s *Snapshotter) TakeSnapshot(files []string, shdCheckDelete bool) (string, []string, []string, error) {
	return s.takeSnapshot(files, shdCheckDelete, nil)
}

// TakeSnapshotDeleted is TakeSnapshot with the files deleted since the last snapshot already known.
func (s *Snapshotter) TakeSnapshotDeleted(files []string, deleted map[string]struct{}) (string, []string, []string, error) {
	for path := range deleted {
		_, statErr := os.Lstat(path)
		gone := errors.Is(statErr, fs.ErrNotExist)
		if !gone {
			replaced, err := parentPathIncludesNonDirectory(path)
			if err != nil {
				return "", nil, nil, err
			} else {
				gone = replaced
			}
		}
		assert.Assert("snapshot.takesnapshot.deleted-gone", gone, "Snapshotter.TakeSnapshotDeleted: deleted %s no longer exists (lstat: %v)", path, statErr)
	}
	return s.takeSnapshot(files, true, deleted)
}

func (s *Snapshotter) takeSnapshot(files []string, shdCheckDelete bool, deletedFiles map[string]struct{}) (string, []string, []string, error) {
	assert.Assert("snapshot.takesnapshot.layeredmap-set", s.l != nil, "Snapshotter.TakeSnapshot: layered map must be set")
	assert.Assert("snapshot.takesnapshot.directory-set", s.directory != "", "Snapshotter.TakeSnapshot: directory must be non-empty")
	err := os.MkdirAll(config.KanikoLayersDir, 0o755)
	if err != nil {
		return "", nil, nil, err
	}
	f, err := os.CreateTemp(config.KanikoLayersDir, "")
	if err != nil {
		return "", nil, nil, err
	}
	defer f.Close()

	s.l.Snapshot(f.Name())

	filesToAdd, err := filesystem.ResolvePaths(files, s.ignorelist)
	if err != nil {
		return "", nil, nil, err
	}

	logrus.Info("Taking snapshot of files...")

	sort.Strings(filesToAdd)
	logrus.Debugf("Adding to layer: %v", filesToAdd)

	// Add files to current layer.
	for _, file := range filesToAdd {
		hash, err := s.l.hasher(file)
		if err != nil {
			return "", nil, nil, fmt.Errorf("unable to add file %s to layered map: %w", file, err)
		}
		s.l.Add(file, hash)
	}
	replaced, err := s.replacedByNonDirectories(filesToAdd)
	if err != nil {
		return "", nil, nil, err
	}
	if len(replaced) > 0 {
		if err := s.l.AddDeleteBelow(replaced); err != nil {
			return "", nil, nil, err
		}
	}

	// Get whiteout paths
	var filesToWhiteout []string
	if shdCheckDelete && deletedFiles == nil {
		assert.Assert("snapshot.takesnapshot.synced", s.synced, "Snapshotter.TakeSnapshot: layered map must be synced with the filesystem before detecting deletes")
		_, _, deletedFiles, err = util.WalkFS(s.directory, s.l.GetCurrentPaths(), func(_ string) (util.FileState, bool, error) {
			return util.FileState{}, true, nil
		}, 0)
		if err != nil {
			return "", nil, nil, err
		}
	}
	if shdCheckDelete {
		logrus.Debugf("Deleting in layer: %v", deletedFiles)
		// Whiteout files in current layer.
		for file := range deletedFiles {
			if err := s.l.AddDelete(file); err != nil {
				return "", nil, nil, fmt.Errorf("unable to whiteout file %s in layered map: %w", file, err)
			}
		}

		filesToWhiteout = removeObsoleteWhiteouts(deletedFiles)
		sort.Strings(filesToWhiteout)
	}

	t := util.NewTar(f)
	defer t.Close()
	if err := writeToTar(t, filesToAdd, filesToWhiteout); err != nil {
		return "", nil, nil, err
	}
	return f.Name(), filesToAdd, filesToWhiteout, nil
}

func (s *Snapshotter) Unchanged(files []string) []string {
	return s.l.Unchanged(files)
}

func (s *Snapshotter) RemovedLater() map[string][]string {
	return s.l.RemovedLater()
}

func (s *Snapshotter) MetadataRewritten(files []string) map[string]Rewritten {
	return s.l.MetadataRewritten(files)
}

// TakeSnapshotFS takes a snapshot of the filesystem, avoiding directories in the ignorelist, and creates
// a tarball of the changed files. Returns the tarball path and the files added and whited out.
func (s *Snapshotter) TakeSnapshotFS() (string, []string, []string, error) {
	assert.Assert("snapshot.takesnapshotfs.layeredmap-set", s.l != nil, "Snapshotter.TakeSnapshotFS: layered map must be set")
	assert.Assert("snapshot.takesnapshotfs.directory-set", s.directory != "", "Snapshotter.TakeSnapshotFS: directory must be non-empty")
	err := os.MkdirAll(config.KanikoLayersDir, 0o755)
	if err != nil {
		return "", nil, nil, err
	}

	f, err := os.CreateTemp(s.getSnashotPathPrefix(), "")
	if err != nil {
		return "", nil, nil, err
	}
	defer f.Close()
	t := util.NewTar(f)
	defer t.Close()

	filesToAdd, filesToWhiteOut, err := s.scanFullFilesystem(f.Name())
	if err != nil {
		return "", nil, nil, err
	}
	s.synced = true

	if err := writeToTar(t, filesToAdd, filesToWhiteOut); err != nil {
		return "", nil, nil, err
	}
	return f.Name(), filesToAdd, filesToWhiteOut, nil
}

func (s *Snapshotter) getSnashotPathPrefix() string {
	if snapshotPathPrefix == "" {
		return config.KanikoLayersDir
	}
	return snapshotPathPrefix
}

func (s *Snapshotter) scanFullFilesystem(tar string) ([]string, []string, error) {
	logrus.Info("Taking snapshot of full filesystem...")

	// Some of the operations that follow (e.g. hashing) depend on the file system being synced,
	// for example the hashing function that determines if files are equal uses the mtime of the files,
	// which can lag if sync is not called. Unfortunately there can still be lag if too much data needs
	// to be flushed or the disk does its own caching/buffering.
	if runtime.GOOS == "linux" {
		dir, err := util.FSys.Open(s.directory)
		if err != nil {
			return nil, nil, err
		}
		defer dir.Close()

		f, ok := dir.(*os.File)
		if !ok {
			return nil, nil, fmt.Errorf("unexpected file type: %T", dir)
		}

		t := timing.Start("Syncing filesystem")
		_, _, errno := syscall.Syscall(unix.SYS_SYNCFS, f.Fd(), 0, 0)
		t.End()
		if errno != 0 {
			return nil, nil, errno
		}
	} else {
		// fallback to full page cache sync
		syscall.Sync()
	}

	s.l.Snapshot(tar)

	logrus.Debugf("Current image filesystem: %v", s.l.currentImage)

	workers := 0
	if config.FF.ParallelHash {
		workers = s.hashWorkers
	}
	changedPaths, hashes, deletedPaths, err := util.WalkFS(s.directory, s.l.GetCurrentPaths(), s.l.CheckFileChange, workers)
	if err != nil {
		return nil, nil, err
	}
	timer := timing.Start("Resolving Paths")

	var paths []string
	if config.FF.SnapshotSkipLinkTargets {
		paths = slices.DeleteFunc(changedPaths, func(path string) bool {
			return util.IsInProvidedIgnoreList(path, s.ignorelist)
		})
	} else {
		paths, err = filesystem.ResolvePaths(changedPaths, s.ignorelist)
		if err != nil {
			return nil, nil, err
		}
	}
	filesToAdd := []string{}
	for _, path := range paths {
		if util.CheckIgnoreList(path) {
			logrus.Debugf("Not adding %s to layer, as it's ignored", path)
			continue
		}
		filesToAdd = append(filesToAdd, path)
	}
	// Ignore-list filtering can only reduce the file set.
	assert.Assert("snapshot.scan.files-count", len(filesToAdd) <= len(paths), "scanFullFilesystem: filesToAdd (%d) exceeds paths (%d)", len(paths), len(filesToAdd))

	logrus.Debugf("Adding to layer: %v", filesToAdd)
	logrus.Debugf("Deleting in layer: %v", deletedPaths)

	// Add files to the layered map
	for _, file := range filesToAdd {
		hash, ok := hashes[file]
		if !ok {
			var err error
			hash, err = s.l.hasher(file)
			if err != nil {
				return nil, nil, fmt.Errorf("unable to add file %s to layered map: %w", file, err)
			}
		}
		s.l.Add(file, hash)
	}
	for file := range deletedPaths {
		if err := s.l.AddDelete(file); err != nil {
			return nil, nil, fmt.Errorf("unable to whiteout file %s in layered map: %w", file, err)
		}
	}

	filesToWhiteout := removeObsoleteWhiteouts(deletedPaths)
	timer.End()

	sort.Strings(filesToAdd)
	sort.Strings(filesToWhiteout)

	return filesToAdd, filesToWhiteout, nil
}

// removeObsoleteWhiteouts filters deleted files according to their parents delete status.
func removeObsoleteWhiteouts(deletedFiles map[string]struct{}) (filesToWhiteout []string) {
	for path := range deletedFiles {
		// Only add the whiteout if the directory for the file still exists.
		dir := filepath.Dir(path)
		if _, ok := deletedFiles[dir]; !ok {
			logrus.Tracef("Adding whiteout for %s", path)
			filesToWhiteout = append(filesToWhiteout, path)
		}
	}

	// Whiteouts are a subset of deleted files filtered by parent presence.
	assert.Assert("snapshot.whiteouts.count", len(filesToWhiteout) <= len(deletedFiles), "removeObsoleteWhiteouts: result (%d) exceeds input (%d)", len(filesToWhiteout), len(deletedFiles))
	return filesToWhiteout
}

func writeToTar(t util.Tar, files, whiteouts []string) error {
	timer := timing.Start("Writing tar file")
	defer timer.End()

	// Now create the tar.
	addedPaths := make(map[string]bool)
	addedPaths[config.RootDir] = true

	for _, path := range whiteouts {
		skipWhiteout, err := parentPathIncludesNonDirectory(path)
		if err != nil {
			return err
		}
		if skipWhiteout {
			continue
		}

		if err := addParentDirectories(t, addedPaths, path); err != nil {
			return err
		}
		if err := t.Whiteout(path); err != nil {
			return err
		}
	}

	for _, path := range files {
		if err := addParentDirectories(t, addedPaths, path); err != nil {
			return err
		}
		if _, pathAdded := addedPaths[path]; pathAdded {
			continue
		}
		if err := t.AddFileToTar(path); err != nil {
			return err
		}
		addedPaths[path] = true
	}
	return nil
}

// Returns true if a parent of the given path has been replaced with anything other than a directory
func parentPathIncludesNonDirectory(path string) (bool, error) {
	for _, parentPath := range util.ParentDirectories(path) {
		lstat, err := os.Lstat(parentPath)
		if err != nil {
			return false, err
		}

		if !lstat.IsDir() {
			return true, nil
		}
	}
	return false, nil
}

func addParentDirectories(t util.Tar, addedPaths map[string]bool, path string) error {
	for _, parentPath := range util.ParentDirectories(path) {
		if parentPath == config.RootDir {
			continue
		}
		if _, pathAdded := addedPaths[parentPath]; pathAdded {
			continue
		}
		if err := t.AddFileToTar(parentPath); err != nil {
			return err
		}
		addedPaths[parentPath] = true
	}
	return nil
}
