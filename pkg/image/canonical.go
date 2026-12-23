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

package image

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/partial"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/klauspost/compress/zstd"
)

// The tarball.LayerOption set mutate.Canonical gets, as data: gzip.BestSpeed
// and DockerLayer when there are none.
type LayerFormat struct {
	MediaType types.MediaType
	Zstd      bool
	Level     int
}

// The blob also depends on the tar writer and the compressor. Bump
// canonical/vN when zeroTarTimes or newCompressor change what they write.
func (f LayerFormat) Key() string {
	return fmt.Sprintf("canonical/v1 %s zstd=%t level=%d %s", f.MediaType, f.Zstd, f.Level, compressorVersion())
}

var compressorVersion = sync.OnceValue(func() string {
	// archive/tar and compress/gzip come with the toolchain, zstd with klauspost/compress
	version := "unknown"
	info, ok := debug.ReadBuildInfo()
	if ok {
		for _, dep := range info.Deps {
			if dep.Path != "github.com/klauspost/compress" {
				continue
			}
			version = dep.Version
			if dep.Replace != nil {
				version = dep.Replace.Path + "@" + dep.Replace.Version
			}
		}
	}
	return runtime.Version() + " github.com/klauspost/compress@" + version
})

type LayerFunc func(v1.Layer) (v1.Layer, error)

func StreamLayers(dir string, f LayerFormat) LayerFunc {
	return func(layer v1.Layer) (_ v1.Layer, retErr error) {
		rc, err := layer.Uncompressed()
		if err != nil {
			return nil, fmt.Errorf("getting layer: %w", err)
		}
		defer assignIfNil(&retErr, rc.Close)
		return CanonicalTar(rc, dir, f)
	}
}

// Keep the blob byte for byte the one mutate.Canonical makes with the
// matching layer options.
func CanonicalTar(r io.Reader, dir string, f LayerFormat) (_ v1.Layer, retErr error) {
	err := os.MkdirAll(dir, 0o755)
	if err != nil {
		return nil, err
	}
	file, err := os.CreateTemp(dir, "canonical-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		if retErr == nil {
			return
		}
		// the file is already closed when a step after file.Close fails
		err := file.Close()
		if err != nil && !errors.Is(err, os.ErrClosed) {
			retErr = errors.Join(retErr, err)
		}
		err = os.Remove(file.Name())
		if err != nil {
			retErr = errors.Join(retErr, err)
		}
	}()

	buffered := bufio.NewWriterSize(file, 1<<20)
	digest := sha256.New()
	size := &countingWriter{}
	compressor, err := newCompressor(io.MultiWriter(buffered, digest, size), f)
	if err != nil {
		return nil, err
	}
	diffID := sha256.New()
	tw := tar.NewWriter(io.MultiWriter(compressor, diffID))
	err = zeroTarTimes(tar.NewReader(r), tw)
	if err != nil {
		return nil, errors.Join(err, compressor.Close())
	}
	// a verifying reader checks the digest only once it reaches io.EOF
	_, err = io.Copy(io.Discard, r)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("verifying layer: %w", err), compressor.Close())
	}
	err = tw.Close()
	if err != nil {
		return nil, errors.Join(err, compressor.Close())
	}
	err = compressor.Close()
	if err != nil {
		return nil, err
	}
	err = buffered.Flush()
	if err != nil {
		return nil, err
	}
	err = file.Close()
	if err != nil {
		return nil, err
	}
	return partial.CompressedToLayer(&blobLayer{
		path:      file.Name(),
		digest:    sha256Hash(digest),
		diffID:    sha256Hash(diffID),
		size:      size.n,
		mediaType: f.MediaType,
	})
}

// Keep in sync with materializeLayerTime in go-containerregistry's mutate package.
func zeroTarTimes(tr *tar.Reader, tw *tar.Writer) error {
	t := time.Time{}
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading layer: %w", err)
		}

		header.ModTime = t

		// PAX and GNU Format support additional timestamps in the header
		if header.Format == tar.FormatPAX || header.Format == tar.FormatGNU {
			header.AccessTime = t
			header.ChangeTime = t
		}

		err = tw.WriteHeader(header)
		if err != nil {
			return fmt.Errorf("writing tar header: %w", err)
		}

		if header.Typeflag == tar.TypeReg {
			_, err = io.CopyN(tw, tr, header.Size)
			if err != nil {
				return fmt.Errorf("writing layer file: %w", err)
			}
		}
	}
}

// Keep in sync with internal/gzip and internal/zstd in go-containerregistry.
func newCompressor(w io.Writer, f LayerFormat) (io.WriteCloser, error) {
	if f.Zstd {
		return zstd.NewWriter(w, zstd.WithEncoderLevel(zstd.EncoderLevelFromZstd(f.Level)))
	}
	return gzip.NewWriterLevel(w, f.Level)
}

// Keep in sync with mutate.Canonical in go-containerregistry.
func CanonicalStream(img v1.Image, canonical LayerFunc) (v1.Image, error) {
	img, err := zeroTime(img, canonical)
	if err != nil {
		return nil, err
	}

	cf, err := img.ConfigFile()
	if err != nil {
		return nil, err
	}

	// Get rid of host-dependent random config
	cfg := cf.DeepCopy()

	cfg.Container = ""
	cfg.Config.Hostname = ""
	cfg.DockerVersion = "" //nolint:staticcheck // the field mutate.Canonical clears

	return mutate.ConfigFile(img, cfg)
}

// Keep in sync with mutate.Time in go-containerregistry.
func zeroTime(img v1.Image, canonical LayerFunc) (v1.Image, error) {
	t := time.Time{}

	layers, err := img.Layers()
	if err != nil {
		return nil, fmt.Errorf("getting image layers: %w", err)
	}

	ocf, err := img.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("getting original config file: %w", err)
	}

	addendums := make([]mutate.Addendum, max(len(ocf.History), len(layers)))
	var historyIdx, addendumIdx int
	for layerIdx := 0; layerIdx < len(layers); addendumIdx, layerIdx = addendumIdx+1, layerIdx+1 {
		// try to search for the history entry that corresponds to this layer
		for ; historyIdx < len(ocf.History); historyIdx++ {
			addendums[addendumIdx].History = ocf.History[historyIdx]
			// if it's an EmptyLayer, do not set the Layer and have the Addendum with just the History
			// and move on to the next History entry
			if ocf.History[historyIdx].EmptyLayer {
				addendumIdx++
				continue
			}
			// otherwise, we can exit from the cycle
			historyIdx++
			break
		}
		if addendumIdx < len(addendums) {
			newLayer, err := canonical(layers[layerIdx])
			if err != nil {
				return nil, err
			}
			addendums[addendumIdx].Layer = newLayer
		}
	}

	// add all leftover History entries
	for ; historyIdx < len(ocf.History); historyIdx, addendumIdx = historyIdx+1, addendumIdx+1 {
		addendums[addendumIdx].History = ocf.History[historyIdx]
	}

	newImage, err := mutate.Append(empty.Image, addendums...)
	if err != nil {
		return nil, fmt.Errorf("appending layers: %w", err)
	}

	cf, err := newImage.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("setting config file: %w", err)
	}

	cfg := cf.DeepCopy()

	// Copy basic config over
	cfg.Architecture = ocf.Architecture
	cfg.OS = ocf.OS
	cfg.OSVersion = ocf.OSVersion
	cfg.Config = ocf.Config

	// Strip away timestamps from the config file
	cfg.Created = v1.Time{Time: t}

	for i, h := range cfg.History {
		h.Created = v1.Time{Time: t}
		h.CreatedBy = ocf.History[i].CreatedBy
		h.Comment = ocf.History[i].Comment
		h.EmptyLayer = ocf.History[i].EmptyLayer
		// Explicitly ignore Author field; which hinders reproducibility
		h.Author = ""
		cfg.History[i] = h
	}

	return mutate.ConfigFile(newImage, cfg)
}

type blobLayer struct {
	path      string
	digest    v1.Hash
	diffID    v1.Hash
	size      int64
	mediaType types.MediaType
}

func (l *blobLayer) Digest() (v1.Hash, error)            { return l.digest, nil }
func (l *blobLayer) DiffID() (v1.Hash, error)            { return l.diffID, nil }
func (l *blobLayer) Size() (int64, error)                { return l.size, nil }
func (l *blobLayer) MediaType() (types.MediaType, error) { return l.mediaType, nil }
func (l *blobLayer) Compressed() (io.ReadCloser, error)  { return os.Open(l.path) }

type countingWriter struct {
	n int64
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.n += int64(len(p))
	return len(p), nil
}

func sha256Hash(h hash.Hash) v1.Hash {
	return v1.Hash{Algorithm: "sha256", Hex: hex.EncodeToString(h.Sum(nil))}
}

func assignIfNil(dst *error, fn func() error) {
	err := fn()
	if err != nil && *dst == nil {
		*dst = err
	}
}
