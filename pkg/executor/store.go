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

package executor

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/partial"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
	"golang.org/x/sync/errgroup"
)

const parallelLayerDownloads = 4

// baseDownloads maps a store entry path to its *baseDownload while that runs.
var baseDownloads sync.Map

type baseDownload struct {
	source v1.Image
	path   layout.Path
	layers map[v1.Hash]*layerDownload
}

type layerDownload struct {
	desc v1.Descriptor
	done chan struct{}
	err  error
}

// startBaseDownload adds img to the shared store in the background and returns
// an image whose layers can be opened as soon as their own blob is stored.
func startBaseDownload(digest string, img v1.Image, fallback bool) (v1.Image, error) {
	manifest, err := img.Manifest()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(config.KanikoBaseStagesDir, digest)
	d := &baseDownload{source: img, path: layout.Path(dir), layers: map[v1.Hash]*layerDownload{}}
	var pending []*layerDownload
	for _, desc := range manifest.Layers {
		_, ok := d.layers[desc.Digest]
		if !ok {
			d.layers[desc.Digest] = &layerDownload{desc: desc, done: make(chan struct{})}
			pending = append(pending, d.layers[desc.Digest])
		}
	}
	stored, err := d.image(fallback)
	if err != nil {
		return nil, err
	}
	baseDownloads.Store(dir, d)
	t := timing.Start("Downloading base image")
	go func() {
		var g errgroup.Group
		g.SetLimit(parallelLayerDownloads)
		for _, l := range pending {
			g.Go(func() error {
				defer close(l.done)
				l.err = d.fetch(l.desc)
				return l.err
			})
		}
		err := g.Wait()
		if err == nil {
			// the index makes the entry loadable, so it is written after all layers
			var complete v1.Image
			complete, err = d.image(false)
			if err == nil {
				err = writeImageLayout(dir, complete, digest)
			}
		}
		t.End()
		if err != nil {
			logrus.Warnf("shared-base: failed to store %s: %v", digest, err)
		} else {
			logrus.Infof("shared-base: stored %s", digest)
		}
		baseDownloads.Delete(dir)
	}()
	return stored, nil
}

// image returns the image being downloaded. With fallback a layer that failed to
// download is read from the source, otherwise it is downloaded again.
func (d *baseDownload) image(fallback bool) (v1.Image, error) {
	img, err := partial.CompressedToImage(&downloadingImage{Image: d.source, download: d, fallback: fallback})
	if err != nil {
		return nil, err
	}
	if config.FF.ParallelGunzip {
		img = util.WithGzipReader(img, util.NewParallelGzipReader)
	}
	return img, nil
}

func (d *baseDownload) blobPath(h v1.Hash) string {
	return filepath.Join(string(d.path), "blobs", h.Algorithm, h.Hex)
}

// fetch stores a blob, which appears at its final path only once it is complete and verified.
func (d *baseDownload) fetch(desc v1.Descriptor) (err error) {
	file := d.blobPath(desc.Digest)
	info, err := os.Stat(file)
	if err == nil && info.Size() == desc.Size {
		return nil
	}
	layer, err := d.source.LayerByDigest(desc.Digest)
	if err != nil {
		return err
	}
	hasher, err := v1.Hasher(desc.Digest.Algorithm)
	if err != nil {
		return err
	}
	err = os.MkdirAll(filepath.Dir(file), 0o750)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), desc.Digest.Hex)
	if err != nil {
		return err
	}
	defer func() {
		removeErr := os.Remove(tmp.Name())
		if !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	defer func() {
		closeErr := tmp.Close()
		if !errors.Is(closeErr, os.ErrClosed) {
			err = errors.Join(err, closeErr)
		}
	}()
	rc, err := layer.Compressed()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rc.Close()) }()
	_, err = io.Copy(io.MultiWriter(tmp, hasher), rc)
	err = errors.Join(err, tmp.Close())
	if err != nil {
		return err
	}
	got := fmt.Sprintf("%x", hasher.Sum(nil))
	if got != desc.Digest.Hex {
		return fmt.Errorf("layer %s has digest %s:%s", desc.Digest, desc.Digest.Algorithm, got)
	}
	return os.Rename(tmp.Name(), file)
}

type downloadingImage struct {
	v1.Image
	download *baseDownload
	fallback bool
}

// Descriptor keeps the platform of the source descriptor in the store's index.
func (i *downloadingImage) Descriptor() (*v1.Descriptor, error) {
	return partial.Descriptor(i.Image)
}

func (i *downloadingImage) LayerByDigest(h v1.Hash) (partial.CompressedLayer, error) {
	l, ok := i.download.layers[h]
	if !ok {
		return nil, fmt.Errorf("could not find layer in image: %s", h)
	}
	return &downloadingLayer{layer: l, download: i.download, fallback: i.fallback}, nil
}

type downloadingLayer struct {
	layer    *layerDownload
	download *baseDownload
	fallback bool
}

func (l *downloadingLayer) Digest() (v1.Hash, error) { return l.layer.desc.Digest, nil }

func (l *downloadingLayer) Size() (int64, error) { return l.layer.desc.Size, nil }

func (l *downloadingLayer) MediaType() (types.MediaType, error) { return l.layer.desc.MediaType, nil }

// Descriptor keeps the URLs and annotations of the manifest descriptor.
func (l *downloadingLayer) Descriptor() (*v1.Descriptor, error) { return &l.layer.desc, nil }

func (l *downloadingLayer) Compressed() (io.ReadCloser, error) {
	<-l.layer.done
	if l.layer.err != nil {
		if l.fallback {
			logrus.Warnf("shared-base: failed to store layer %s, using registry: %v", l.layer.desc.Digest, l.layer.err)
			source, err := l.download.source.LayerByDigest(l.layer.desc.Digest)
			if err != nil {
				return nil, err
			}
			return source.Compressed()
		}
		err := l.download.fetch(l.layer.desc)
		if err != nil {
			return nil, err
		}
	}
	return os.Open(l.download.blobPath(l.layer.desc.Digest))
}
