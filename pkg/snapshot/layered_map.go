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
	"maps"
	"path/filepath"

	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/osscontainertools/kaniko/pkg/util"
)

type LayeredMap struct {
	adds    []map[string]util.FileState // All layers with added files.
	deletes []map[string]struct{}       // All layers with deleted files.
	tars    []string                    // The tarball of each layer, empty for the initial scan.
	base    int                         // Layer index of the initial base-image scan, or -1 before Init.

	currentImage        map[string]util.FileState // All files and hashes in the current image (up to the last layer).
	isCurrentImageValid bool                      // If the currentImage is not out-of-date.

	hasher func(string) (util.FileState, error)
}

// NewLayeredMap creates a new layered map which keeps track of adds and deletes.
func NewLayeredMap(h func(string) (util.FileState, error)) *LayeredMap {
	l := LayeredMap{
		base:   -1,
		hasher: h,
	}

	l.currentImage = map[string]util.FileState{}
	return &l
}

// Snapshot creates a new layer.
func (l *LayeredMap) Snapshot(tar string) {
	// Save current state of image
	l.updateCurrentImage()

	l.adds = append(l.adds, map[string]util.FileState{})
	l.deletes = append(l.deletes, map[string]struct{}{})
	l.tars = append(l.tars, tar)
}

// RemovedLater groups the files the current layer deletes by the tarball of the layer that added them.
func (l *LayeredMap) RemovedLater() map[string][]string {
	assert.Assert("layeredmap.removedlater-after-snapshot", len(l.deletes) > 0, "LayeredMap.RemovedLater called before Snapshot()")
	current := len(l.deletes) - 1
	return l.addedBy(maps.Clone(l.deletes[current]), current)
}

// Consumes open.
func (l *LayeredMap) addedBy(open map[string]struct{}, current int) map[string][]string {
	added := map[string][]string{}
	for i := current - 1; i >= 0 && len(open) > 0; i-- {
		if len(l.adds[i]) < len(open) {
			for f := range l.adds[i] {
				_, ok := open[f]
				if ok {
					added[l.tars[i]] = append(added[l.tars[i]], f)
					delete(open, f)
				}
			}
		} else {
			for f := range open {
				_, ok := l.adds[i][f]
				if ok {
					added[l.tars[i]] = append(added[l.tars[i]], f)
					delete(open, f)
				}
			}
		}
	}
	return added
}

// getCurrentImage returns the current image by merging the latest
// adds and deletes on to the current image (if its not yet valid.)
func (l *LayeredMap) getCurrentImage() map[string]util.FileState {
	if l.isCurrentImageValid || len(l.adds) == 0 {
		// No layers yet or current image is valid.
		return l.currentImage
	}

	current := map[string]util.FileState{}

	// Copy current image paths/hashes.
	maps.Copy(current, l.currentImage)

	// Add the last layer on top.
	assert.Assert("layeredmap.slices-sync", len(l.adds) == len(l.deletes), "LayeredMap adds/deletes slices are out of sync (adds=%d, deletes=%d)", len(l.adds), len(l.deletes))
	addedFiles := l.adds[len(l.adds)-1]
	deletedFiles := l.deletes[len(l.deletes)-1]

	maps.Copy(current, addedFiles)

	for del := range deletedFiles {
		delete(current, del)
	}

	return current
}

// updateCurrentImage update the internal current image by merging the
// top adds and deletes onto the current image.
func (l *LayeredMap) updateCurrentImage() {
	if l.isCurrentImageValid {
		return
	}

	l.currentImage = l.getCurrentImage()
	l.isCurrentImageValid = true
}

// get returns the current hash in the current image `l.currentImage`.
func (l *LayeredMap) get(s string) (util.FileState, bool) {
	h, ok := l.currentImage[s]
	return h, ok
}

// GetCurrentPaths returns all existing paths in the actual current image
// cached by FlattenLayers.
func (l *LayeredMap) GetCurrentPaths() map[string]struct{} {
	current := l.getCurrentImage()

	paths := map[string]struct{}{}
	for f := range current {
		paths[f] = struct{}{}
	}
	return paths
}

// currentImage holds the hashes from before the current layer until the next Snapshot().
func (l *LayeredMap) Unchanged(files []string) []string {
	assert.Assert("layeredmap.unchanged-after-snapshot", len(l.adds) > 0, "LayeredMap.Unchanged called before Snapshot()")
	added := l.adds[len(l.adds)-1]
	var unchanged []string
	for _, f := range files {
		oldV, ok := l.currentImage[f]
		if ok && oldV == added[f] {
			unchanged = append(unchanged, f)
		}
	}
	return unchanged
}

type Rewritten struct {
	Files      []string
	AllOfLayer bool
}

func (l *LayeredMap) MetadataRewritten(files []string) map[string]Rewritten {
	assert.Assert("layeredmap.metadata-rewritten-after-snapshot", len(l.adds) > 0, "LayeredMap.MetadataRewritten called before Snapshot()")
	current := len(l.adds) - 1
	open := map[string]struct{}{}
	for _, f := range files {
		oldV, ok := l.currentImage[f]
		newV := l.adds[current][f]
		if ok && oldV.Content == newV.Content && oldV.Mode.Type() == newV.Mode.Type() && (oldV.Mode != newV.Mode || oldV.UID != newV.UID || oldV.GID != newV.GID) {
			open[f] = struct{}{}
		}
	}
	added := l.addedBy(open, current)
	rewritten := map[string]Rewritten{}
	for i := range current {
		fs, ok := added[l.tars[i]]
		if ok {
			rewritten[l.tars[i]] = Rewritten{Files: fs, AllOfLayer: len(fs) == len(l.adds[i])}
		}
	}
	return rewritten
}

func (l *LayeredMap) BaseRewritten(files []string) []string {
	assert.Assert("layeredmap.base-rewritten-after-snapshot", len(l.adds) > 0, "LayeredMap.BaseRewritten called before Snapshot()")
	current := len(l.adds) - 1
	if l.base < 0 || l.base >= current {
		return nil
	}
	base := l.adds[l.base]
	var rewritten []string
	for _, f := range files {
		oldV, ok := l.currentImage[f]
		newV := l.adds[current][f]
		if !ok || !oldV.Mode.IsRegular() || !newV.Mode.IsRegular() || oldV.Content == newV.Content {
			continue
		}
		_, inBase := base[f]
		if !inBase {
			continue
		}
		overwritten := false
		for i := l.base + 1; i < current; i++ {
			_, ok := l.adds[i][f]
			if ok {
				overwritten = true
				break
			}
		}
		if !overwritten {
			rewritten = append(rewritten, f)
		}
	}
	return rewritten
}

// AddDelete will delete the specific files in the current layer.
func (l *LayeredMap) AddDelete(s string) error {
	// A layer must exist before files can be deleted.
	assert.Assert("layeredmap.delete-before-snapshot", len(l.deletes) > 0, "LayeredMap.AddDelete called before Snapshot()")
	l.isCurrentImageValid = false

	l.deletes[len(l.deletes)-1][s] = struct{}{}
	return nil
}

// AddDeleteBelow deletes every path of the image before the current layer that lies below one of roots.
func (l *LayeredMap) AddDeleteBelow(roots map[string]struct{}) error {
	for p := range l.currentImage {
		for a := filepath.Dir(p); ; a = filepath.Dir(a) {
			if _, ok := roots[a]; ok {
				if err := l.AddDelete(p); err != nil {
					return err
				}
				break
			}
			if a == filepath.Dir(a) {
				break
			}
		}
	}
	return nil
}

// Add will add the specified file s with its hash to the current layer.
func (l *LayeredMap) Add(s string, hash util.FileState) {
	// A layer must exist before files can be added.
	assert.Assert("layeredmap.add-before-snapshot", len(l.adds) > 0, "LayeredMap.Add called before Snapshot()")
	l.isCurrentImageValid = false

	l.adds[len(l.adds)-1][s] = hash
}

// CheckFileChange checks whether a given file (needs to exist) changed
// from the current layered map by its hashing function.
// If the file does not exist, an error is returned.
// Returns true if the file is changed.
func (l *LayeredMap) CheckFileChange(s string) (util.FileState, bool, error) {
	t := timing.Start("Hashing files")
	defer t.End()

	newV, err := l.hasher(s)
	if err != nil {
		return newV, false, err
	}

	// currentImage is only read during a walk: Snapshot() brought it up to
	// date before, Add and AddDelete change the layers after.
	oldV, ok := l.get(s)
	if ok && newV == oldV {
		// File hash did not change => Unchanged.
		return newV, false, nil
	}

	// File does not exist in current image,
	// or it did change => Changed.
	return newV, true, nil
}
