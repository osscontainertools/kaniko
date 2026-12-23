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
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/osscontainertools/kaniko/pkg/cache"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	image_util "github.com/osscontainertools/kaniko/pkg/image"
	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/trace"
)

const reproducibleSourceLabel = "kaniko.cache.reproducible-source"

var errBuildFailed = errors.New("build failed")

func streamReproducible() bool {
	return config.FF.ReproducibleStream || config.FF.ReproducibleCache || config.FF.ReproducibleInline
}

// The format mutate.Canonical writes without layer options.
var defaultCanonicalFormat = image_util.LayerFormat{MediaType: types.DockerLayer, Level: gzip.BestSpeed}

// Keep in sync with getLayerOptionsForImage, the format has to give the blob
// mutate.Canonical makes with those options.
func canonicalLayerFormat(outMediaType types.MediaType, opts *config.KanikoOptions) image_util.LayerFormat {
	f := defaultCanonicalFormat
	if opts.CompressionLevelSet {
		f.Level = opts.CompressionLevel
	}
	if extractMediaTypeVendor(outMediaType) == types.OCIVendorPrefix {
		if opts.Compression == config.ZStd {
			f.MediaType, f.Zstd = types.OCILayerZStd, true
		} else {
			f.MediaType = types.OCILayer
		}
	}
	return f
}

type reproducibleLayers struct {
	cache    bool
	inline   bool
	inPushed map[int]bool
	// one rewrite at a time, so the build keeps the other cores
	slot      chan struct{}
	abandoned atomic.Bool

	mu    sync.Mutex
	keys  map[v1.Hash]string
	twins map[v1.Hash]*canonicalTwin
}

// layer and err are set before done is closed
type canonicalTwin struct {
	format image_util.LayerFormat
	done   chan struct{}
	layer  v1.Layer
	err    error
}

func newReproducibleLayers(opts *config.KanikoOptions, stages []config.KanikoStage) *reproducibleLayers {
	return &reproducibleLayers{
		cache:    opts.Cache && config.FF.ReproducibleCache,
		inline:   config.FF.ReproducibleInline,
		inPushed: stagesInPushedImages(stages),
		slot:     make(chan struct{}, 1),
		keys:     map[v1.Hash]string{},
		twins:    map[v1.Hash]*canonicalTwin{},
	}
}

func stagesInPushedImages(stages []config.KanikoStage) map[int]bool {
	in := map[int]bool{}
	for _, stage := range slices.Backward(stages) {
		if !stage.Push && !in[stage.Index] {
			continue
		}
		in[stage.Index] = true
		if stage.BaseImageStoredLocally {
			in[stage.BaseImageIndex] = true
		}
	}
	return in
}

func (r *reproducibleLayers) recordKey(layer v1.Layer, ck string) error {
	diffID, err := layer.DiffID()
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys[diffID] = ck
	return nil
}

func (r *reproducibleLayers) cacheKey(diffID v1.Hash) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ck, ok := r.keys[diffID]
	return ck, ok
}

func (r *reproducibleLayers) abandon() {
	r.abandoned.Store(true)
}

// The rewrite pushes the entry under key, unless key is empty.
func (r *reproducibleLayers) rewriteSnapshot(layer v1.Layer, tarPath, dir string, f image_util.LayerFormat, key string, opts *config.KanikoOptions, parent trace.Span) error {
	diffID, err := layer.DiffID()
	if err != nil {
		return err
	}
	twin := &canonicalTwin{format: f, done: make(chan struct{})}
	r.mu.Lock()
	_, started := r.twins[diffID]
	if !started {
		r.twins[diffID] = twin
	}
	r.mu.Unlock()
	if started {
		return nil
	}
	deferredCachePushes.Go(func() error {
		r.slot <- struct{}{}
		abandoned := r.abandoned.Load()
		if abandoned {
			twin.err = errBuildFailed
		} else {
			twin.layer, twin.err = canonicalSnapshot(tarPath, dir, f)
		}
		<-r.slot
		close(twin.done)
		switch {
		case abandoned:
			return nil
		case twin.err != nil:
			// the end of the build rewrites the layer itself
			logrus.Warnf("Rewriting %s for --reproducible: %v", tarPath, twin.err)
			return nil
		case key == "":
			return nil
		default:
			return pushCanonicalLayer(opts, key, diffID, twin.layer, parent)
		}
	})
	return nil
}

func canonicalSnapshot(tarPath, dir string, f image_util.LayerFormat) (_ v1.Layer, retErr error) {
	file, err := os.Open(tarPath)
	if err != nil {
		return nil, err
	}
	defer assignIfNil(&retErr, file.Close)
	return image_util.CanonicalTar(file, dir, f)
}

func (r *reproducibleLayers) rewritten(diffID v1.Hash, f image_util.LayerFormat) (v1.Layer, bool) {
	r.mu.Lock()
	twin, ok := r.twins[diffID]
	r.mu.Unlock()
	if !ok || twin.format != f {
		return nil, false
	}
	<-twin.done
	return twin.layer, twin.err == nil
}

func (r *reproducibleLayers) canonicalLayers(dir string, f image_util.LayerFormat, opts *config.KanikoOptions, layerCache cache.LayerCache, parent trace.Span) image_util.LayerFunc {
	stream := image_util.StreamLayers(dir, f)
	return func(layer v1.Layer) (v1.Layer, error) {
		diffID, err := layer.DiffID()
		if err != nil {
			return nil, err
		}
		twin, rewritten := r.rewritten(diffID, f)
		ck, cached := r.cacheKey(diffID)
		key := reproducibleCacheKey(ck, f)
		var entry v1.Layer
		hit := false
		if cached && !rewritten {
			entry, hit = lookupCanonicalLayer(layerCache, key, diffID, f)
		}
		switch {
		case rewritten:
			return twin, nil
		case hit:
			logrus.Infof("Using the reproducible layer cached under %s", key)
			return entry, nil
		case cached:
			return streamAndCache(stream, layer, diffID, key, opts, parent)
		default:
			return stream(layer)
		}
	}
}

func streamAndCache(stream image_util.LayerFunc, layer v1.Layer, diffID v1.Hash, key string, opts *config.KanikoOptions, parent trace.Span) (v1.Layer, error) {
	canonical, err := stream(layer)
	if err != nil {
		return nil, err
	}
	if len(opts.CacheTo) > 0 {
		// cache pushes finish before the image push, which then mounts the layer
		deferredCachePushes.Go(func() error {
			return pushCanonicalLayer(opts, key, diffID, canonical, parent)
		})
	}
	return canonical, nil
}

// The same shape as any other cache key, so cache cleanup and --cache-ttl
// treat the entry like the one of the layer it was made from.
func reproducibleCacheKey(ck string, f image_util.LayerFormat) string {
	sum := sha256.Sum256([]byte(ck + "reproducible" + f.Key()))
	return hex.EncodeToString(sum[:])
}

func lookupCanonicalLayer(layerCache cache.LayerCache, key string, source v1.Hash, f image_util.LayerFormat) (v1.Layer, bool) {
	img, err := layerCache.RetrieveLayer(key)
	if err != nil {
		logrus.Debugf("No reproducible layer cached under %s: %v", key, err)
		return nil, false
	}
	cf, err := img.ConfigFile()
	if err != nil {
		logrus.Warnf("Ignoring the reproducible layer cached under %s: %v", key, err)
		return nil, false
	}
	// the entry outlives a layer that was rebuilt under the same key with other content
	from := cf.Config.Labels[reproducibleSourceLabel]
	if from != source.String() {
		logrus.Infof("Ignoring the reproducible layer cached under %s: it was made from %q, not %s", key, from, source)
		return nil, false
	}
	layers, err := img.Layers()
	if err != nil {
		logrus.Warnf("Ignoring the reproducible layer cached under %s: %v", key, err)
		return nil, false
	}
	if len(layers) != 1 {
		logrus.Warnf("Ignoring the reproducible layer cached under %s: it has %d layers", key, len(layers))
		return nil, false
	}
	mt, err := layers[0].MediaType()
	if err != nil {
		logrus.Warnf("Ignoring the reproducible layer cached under %s: %v", key, err)
		return nil, false
	}
	if mt != f.MediaType {
		logrus.Infof("Ignoring the reproducible layer cached under %s: media type %s, want %s", key, mt, f.MediaType)
		return nil, false
	}
	return layers[0], true
}

func pushCanonicalLayer(opts *config.KanikoOptions, key string, source v1.Hash, canonical v1.Layer, parent trace.Span) error {
	t := timing.StartChild(parent, "Pushing reproducible layer")
	defer t.End()
	img, err := canonicalCacheImage(canonical, source)
	if err != nil {
		return err
	}
	var errs []error
	for _, repo := range opts.CacheTo {
		dest := cache.Ref(repo, key)
		logrus.Infof("Pushing reproducible layer %s to cache now", dest)
		errs = append(errs, pushCacheImage(img, dest, opts, t))
	}
	return errors.Join(errs...)
}

func canonicalCacheImage(canonical v1.Layer, source v1.Hash) (v1.Image, error) {
	img, err := mutate.Append(empty.Image, mutate.Addendum{
		Layer: canonical,
		History: v1.History{
			Author:    constants.Author,
			CreatedBy: "--reproducible",
		},
	})
	if err != nil {
		return nil, err
	}
	cf, err := img.ConfigFile()
	if err != nil {
		return nil, err
	}
	cf = cf.DeepCopy()
	cf.Created = v1.Time{Time: time.Now()}
	cf.Config.Labels = map[string]string{reproducibleSourceLabel: source.String()}
	img, err = mutate.ConfigFile(img, cf)
	if err != nil {
		return nil, err
	}
	mt, err := canonical.MediaType()
	if err != nil {
		return nil, err
	}
	if strings.Contains(string(mt), types.OCIVendorPrefix) {
		return image_util.WithMediaType(img, types.OCIManifestSchema1)
	}
	return img, nil
}
