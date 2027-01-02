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

// for use in tests
package executor

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"sync"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/osscontainertools/kaniko/pkg/commands"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/snapshot"
	"github.com/osscontainertools/kaniko/pkg/util"
)

var _ commands.Cached = MockCachedDockerCommand{}

type fakeSnapShotter struct {
	file        string
	tarPath     string
	initialized bool
}

func (f *fakeSnapShotter) Init(_ []util.IgnoreListEntry) error {
	f.initialized = true
	return nil
}

func (f *fakeSnapShotter) TakeSnapshotFS(_ []util.IgnoreListEntry) (string, []string, []string, error) {
	return f.tarPath, nil, nil, nil
}

func (f *fakeSnapShotter) TakeSnapshot(_ []string, _ []util.IgnoreListEntry, _ bool) (string, []string, []string, error) {
	return f.tarPath, nil, nil, nil
}

func (f *fakeSnapShotter) TakeSnapshotDeleted(_ []string, _ []util.IgnoreListEntry, _ map[string]struct{}) (string, []string, []string, error) {
	return f.tarPath, nil, nil, nil
}

func (f *fakeSnapShotter) Unchanged(_ []string) []string {
	return nil
}

func (f *fakeSnapShotter) RemovedLater() map[string][]string {
	return nil
}

func (f *fakeSnapShotter) MetadataRewritten(_ []string) map[string]snapshot.Rewritten {
	return nil
}

func (f *fakeSnapShotter) TrackLayer(_, _ []string, _ []util.IgnoreListEntry) error {
	return nil
}

func (f *fakeSnapShotter) Reset() {}

func (f *fakeSnapShotter) Invalidate() {}

func (f *fakeSnapShotter) Synced() bool {
	return false
}

type MockDockerCommand struct {
	command             string
	contextFiles        []string
	cacheCommand        commands.DockerCommand
	argToCompositeCache bool
}

func (m MockDockerCommand) ExecuteCommand(_ *v1.Config, _ *dockerfile.BuildArgs) error { return nil }

func (m MockDockerCommand) String() string {
	return m.command
}

func (m MockDockerCommand) FilesToSnapshot() []string {
	return []string{"meow-snapshot-no-cache"}
}

func (m MockDockerCommand) ProvidesFilesToSnapshot() bool {
	return true
}

func (m MockDockerCommand) CacheCommand(_ v1.Image) commands.DockerCommand {
	c, ok := m.cacheCommand.(MockCachedDockerCommand)
	if !ok {
		return m.cacheCommand
	}
	// a real caching command keys identically to the one it replaces
	c.command = m.command
	c.contextFiles = m.contextFiles
	c.argToCompositeCache = m.argToCompositeCache
	return c
}

func (m MockDockerCommand) FilesUsedFromContext(_ *v1.Config, _ *dockerfile.BuildArgs) ([]string, error) {
	return m.contextFiles, nil
}

func (m MockDockerCommand) MetadataOnly() bool {
	return false
}

func (m MockDockerCommand) RequiresUnpackedFS() bool {
	return true
}

func (m MockDockerCommand) ShouldCacheOutput() bool {
	return true
}

func (m MockDockerCommand) ShouldDetectDeletedFiles() bool {
	return false
}

func (m MockDockerCommand) IsArgsEnvsRequiredInCache() bool {
	return m.argToCompositeCache
}

func (m MockDockerCommand) HasIndependentCacheKey() bool {
	return false
}

type MockCachedDockerCommand struct {
	command             string
	contextFiles        []string
	argToCompositeCache bool
}

func (m MockCachedDockerCommand) ExecuteCommand(_ *v1.Config, _ *dockerfile.BuildArgs) error {
	return nil
}

func (m MockCachedDockerCommand) String() string {
	return m.command
}

func (m MockCachedDockerCommand) FilesToSnapshot() []string {
	return []string{"meow-snapshot"}
}

func (m MockCachedDockerCommand) ProvidesFilesToSnapshot() bool {
	return true
}

func (m MockCachedDockerCommand) CacheCommand(_ v1.Image) commands.DockerCommand {
	return nil
}

func (m MockCachedDockerCommand) ShouldDetectDeletedFiles() bool {
	return false
}

func (m MockCachedDockerCommand) FilesUsedFromContext(_ *v1.Config, _ *dockerfile.BuildArgs) ([]string, error) {
	return m.contextFiles, nil
}

func (m MockCachedDockerCommand) MetadataOnly() bool {
	return false
}

func (m MockCachedDockerCommand) RequiresUnpackedFS() bool {
	return false
}

func (m MockCachedDockerCommand) ShouldCacheOutput() bool {
	return false
}

func (m MockCachedDockerCommand) IsArgsEnvsRequiredInCache() bool {
	return m.argToCompositeCache
}

func (m MockCachedDockerCommand) HasIndependentCacheKey() bool {
	return false
}

func (m MockCachedDockerCommand) CachedLayer() (v1.Layer, error) {
	return fakeLayer{}, nil
}

type fakeLayerCache struct {
	mu           sync.Mutex
	retrieve     bool
	receivedKeys []string
	img          v1.Image
	keySequence  []string
}

func (f *fakeLayerCache) RetrieveLayer(key string) (v1.Image, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.receivedKeys = append(f.receivedKeys, key)
	img := f.img
	if img != nil && config.FF.ParallelGunzip {
		img = util.WithGzipReader(img, util.NewParallelGzipReader)
	}

	if len(f.keySequence) > 0 {
		if f.keySequence[0] == key {
			f.keySequence = f.keySequence[1:]
			return img, nil
		}
		return img, errors.New("could not find layer")
	}

	if !f.retrieve {
		return nil, errors.New("could not find layer")
	}
	return img, nil
}

type fakeLayer struct {
	TarContent []byte
	mediaType  types.MediaType
}

func (f fakeLayer) Digest() (v1.Hash, error) {
	rc, err := f.Compressed()
	if err != nil {
		return v1.Hash{}, err
	}
	defer rc.Close()
	h, _, err := v1.SHA256(rc)
	return h, err
}

func (f fakeLayer) DiffID() (v1.Hash, error) {
	return v1.Hash{}, nil
}

func (f fakeLayer) Compressed() (io.ReadCloser, error) {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	_, err := zw.Write(f.TarContent)
	if err != nil {
		return nil, err
	}
	err = zw.Close()
	if err != nil {
		return nil, err
	}
	return io.NopCloser(&buf), nil
}

func (f fakeLayer) Uncompressed() (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(f.TarContent)), nil
}

func (f fakeLayer) Size() (int64, error) {
	return 0, nil
}

func (f fakeLayer) MediaType() (types.MediaType, error) {
	return f.mediaType, nil
}

type fakeImage struct {
	ImageLayers []v1.Layer
}

func (f fakeImage) Layers() ([]v1.Layer, error) {
	return f.ImageLayers, nil
}

func (f fakeImage) MediaType() (types.MediaType, error) {
	return "", nil
}

func (f fakeImage) Size() (int64, error) {
	return 0, nil
}

func (f fakeImage) ConfigName() (v1.Hash, error) {
	return v1.Hash{}, nil
}

func (f fakeImage) ConfigFile() (*v1.ConfigFile, error) {
	return &v1.ConfigFile{}, nil
}

func (f fakeImage) RawConfigFile() ([]byte, error) {
	return []byte{}, nil
}

func (f fakeImage) Digest() (v1.Hash, error) {
	return v1.Hash{}, nil
}

func (f fakeImage) Manifest() (*v1.Manifest, error) {
	return &v1.Manifest{}, nil
}

func (f fakeImage) RawManifest() ([]byte, error) {
	return []byte{}, nil
}

func (f fakeImage) LayerByDigest(v1.Hash) (v1.Layer, error) {
	return fakeLayer{}, nil
}

func (f fakeImage) LayerByDiffID(v1.Hash) (v1.Layer, error) {
	return fakeLayer{}, nil
}

type ociFakeImage struct {
	*fakeImage
}

func (f ociFakeImage) MediaType() (types.MediaType, error) {
	return types.OCIManifestSchema1, nil
}

type dockerFakeImage struct {
	*fakeImage
}

func (f dockerFakeImage) MediaType() (types.MediaType, error) {
	return types.DockerManifestSchema2, nil
}
