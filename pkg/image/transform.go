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
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/partial"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/sirupsen/logrus"
)

// ReplaceBase returns img with its first len(base.Layers()) layers and first
// len(base.ConfigFile().History) history entries replaced by base's. img's
// full top-level ConfigFile (Architecture/OS, Created, Container, the inner
// Config.Cmd/Env/Entrypoint/Labels/…) is carried through unchanged.
//
// Unlike mutate.Rebase, this has no digest-prefix verifier and no os/arch
// swap — it's a pure layer/history splice that trusts the caller's invariant
// that img.Layers()[:len(base.Layers())] are the recipient of base.
//
// outMediaType is a compatibility probe only. Base layers are spliced in with
// the media type they were pushed with, and WithMediaType relabels them to
// outMediaType afterwards, so a base layer that has no counterpart under
// outMediaType makes this return img unchanged.
func ReplaceBase(img, base v1.Image, outMediaType types.MediaType) (v1.Image, error) {
	outVendor := mediaTypeVendor(outMediaType)
	imgCfg, err := img.ConfigFile()
	if err != nil {
		return nil, err
	}
	imgLayers, err := img.Layers()
	if err != nil {
		return nil, err
	}
	baseCfg, err := base.ConfigFile()
	if err != nil {
		return nil, err
	}
	baseLayers, err := base.Layers()
	if err != nil {
		return nil, err
	}

	// img must have at least as many layers as base; otherwise base can't be a prefix of img.
	assert.Assert("image.replacebase.base-layer-fit", len(baseLayers) <= len(imgLayers),
		"base has %d layers, img has %d", len(baseLayers), len(imgLayers))
	// Same invariant in history terms — base's history must fit within img's prefix.
	assert.Assert("image.replacebase.base-history-fit", len(baseCfg.History) <= len(imgCfg.History),
		"base has %d history entries, img has %d", len(baseCfg.History), len(imgCfg.History))
	// EmptyLayer flags must agree across the base prefix; if they diverge, the splice would
	// either attach a layer to an EmptyLayer history entry or leave a non-empty entry without
	// a layer, producing a corrupt manifest.
	for i := range baseCfg.History {
		assert.Assert("image.replacebase.base-history-alignment",
			imgCfg.History[i].EmptyLayer == baseCfg.History[i].EmptyLayer,
			"history[%d] EmptyLayer differs: img=%v base=%v",
			i, imgCfg.History[i].EmptyLayer, baseCfg.History[i].EmptyLayer)
	}

	addendums := make([]mutate.Addendum, 0, len(imgCfg.History))
	li := 0
	for i, h := range imgCfg.History {
		a := mutate.Addendum{History: h}
		if i < len(baseCfg.History) {
			a.History = baseCfg.History[i]
		}
		if !h.EmptyLayer {
			if li < len(baseLayers) {
				mt, err := baseLayers[li].MediaType()
				if err != nil {
					return nil, err
				}
				_, err = relabelLayerMediaType(mt, outVendor)
				if err != nil {
					logrus.Warnf("not preserving base layers: base image has %s layers, incompatible with a reproducible %s image", mt, outMediaType)
					return img, nil
				}
				a.Layer = baseLayers[li]
			} else {
				a.Layer = imgLayers[li]
			}
			li++
		}
		addendums = append(addendums, a)
	}

	return stackOn(empty.Image, imgCfg, addendums)
}

// AlignHistory pads missing history entries with empty ones and marks surplus entries as
// empty_layer, both at the end, so the entry appended next describes the layer appended next.
func AlignHistory(img v1.Image) (v1.Image, error) {
	cfg, err := img.ConfigFile()
	if err != nil {
		return nil, err
	}
	described := 0
	for _, h := range cfg.History {
		if !h.EmptyLayer {
			described++
		}
	}
	layers := len(cfg.RootFS.DiffIDs)
	if described == layers {
		return img, nil
	}
	cfg = cfg.DeepCopy()
	if described < layers {
		cfg.History = append(cfg.History, make([]v1.History, layers-described)...)
	} else {
		surplus := described - layers
		for i := len(cfg.History) - 1; surplus > 0; i-- {
			if !cfg.History[i].EmptyLayer {
				cfg.History[i].EmptyLayer = true
				surplus--
			}
		}
	}
	return mutate.ConfigFile(img, cfg)
}

// BaseRewriteSkippable reports whether ReplaceBase keeps every base layer as is, so the base
// layers never need to be canonicalized.
func BaseRewriteSkippable(base v1.Image, outMediaType types.MediaType) (bool, error) {
	baseLayers, err := base.Layers()
	if err != nil {
		return false, err
	}
	// sync with the compatibility check in ReplaceBase
	outVendor := mediaTypeVendor(outMediaType)
	for _, l := range baseLayers {
		mt, err := l.MediaType()
		if err != nil {
			return false, err
		}
		_, err = relabelLayerMediaType(mt, outVendor)
		if err != nil {
			return false, nil
		}
	}
	return true, nil
}

// CanonicalAboveBase is mutate.Canonical applied only to the layers img adds to base. The
// base layers are never read. Callers align base with AlignHistory and check
// BaseRewriteSkippable first.
func CanonicalAboveBase(img, base v1.Image, opts ...tarball.LayerOption) (v1.Image, error) {
	imgCfg, err := img.ConfigFile()
	if err != nil {
		return nil, err
	}
	imgLayers, err := img.Layers()
	if err != nil {
		return nil, err
	}
	baseCfg, err := base.ConfigFile()
	if err != nil {
		return nil, err
	}
	baseLayers, err := base.Layers()
	if err != nil {
		return nil, err
	}

	assert.Assert("image.canonicalabovebase.base-layer-fit", len(baseLayers) <= len(imgLayers),
		"base has %d layers, img has %d", len(baseLayers), len(imgLayers))
	assert.Assert("image.canonicalabovebase.base-history-fit", len(baseCfg.History) <= len(imgCfg.History),
		"base has %d history entries, img has %d", len(baseCfg.History), len(imgCfg.History))

	described := 0
	for _, h := range baseCfg.History {
		if !h.EmptyLayer {
			described++
		}
	}
	assert.Assert("image.canonicalabovebase.base-history-aligned", described == len(baseLayers),
		"base history describes %d of %d layers", described, len(baseLayers))

	top, err := stackOn(empty.Image, imgCfg, historyAddendums(imgCfg.History[len(baseCfg.History):], imgLayers[len(baseLayers):]))
	if err != nil {
		return nil, err
	}
	canonical, err := mutate.Canonical(top, opts...)
	if err != nil {
		return nil, err
	}
	canonicalCfg, err := canonical.ConfigFile()
	if err != nil {
		return nil, err
	}
	canonicalLayers, err := canonical.Layers()
	if err != nil {
		return nil, err
	}
	return stackOn(base, canonicalCfg, historyAddendums(canonicalCfg.History, canonicalLayers))
}

func stackOn(onto v1.Image, cfg *v1.ConfigFile, addendums []mutate.Addendum) (v1.Image, error) {
	stacked, err := mutate.Append(onto, addendums...)
	if err != nil {
		return nil, err
	}
	stackedCfg, err := stacked.ConfigFile()
	if err != nil {
		return nil, err
	}
	finalCfg := cfg.DeepCopy()
	finalCfg.RootFS = stackedCfg.RootFS
	finalCfg.History = stackedCfg.History
	return mutate.ConfigFile(stacked, finalCfg)
}

func historyAddendums(history []v1.History, layers []v1.Layer) []mutate.Addendum {
	addendums := make([]mutate.Addendum, 0, len(history))
	li := 0
	for _, h := range history {
		a := mutate.Addendum{History: h}
		if !h.EmptyLayer {
			assert.Assert("image.historyaddendums.layer-for-entry", li < len(layers),
				"history has more non-empty entries than the %d layers", len(layers))
			a.Layer = layers[li]
			li++
		}
		addendums = append(addendums, a)
	}
	assert.Assert("image.historyaddendums.entry-for-layer", li == len(layers),
		"history describes %d of %d layers", li, len(layers))
	return addendums
}

type mediaTypeLayer struct {
	v1.Layer
	mediaType types.MediaType
}

func (l *mediaTypeLayer) MediaType() (types.MediaType, error) {
	return l.mediaType, nil
}

func MixesMediaTypes(man *v1.Manifest) bool {
	oci := strings.Contains(string(man.MediaType), types.OCIVendorPrefix)
	docker := strings.Contains(string(man.MediaType), types.DockerVendorPrefix)
	for _, l := range append([]v1.Descriptor{man.Config}, man.Layers...) {
		oci = oci || strings.Contains(string(l.MediaType), types.OCIVendorPrefix)
		docker = docker || strings.Contains(string(l.MediaType), types.DockerVendorPrefix)
	}
	return oci && docker
}

func AssertConsistentMediaType(img v1.Image) error {
	man, err := img.Manifest()
	if err != nil {
		return err
	}
	assert.Assert("image.consistent-media-type", !MixesMediaTypes(man), "manifest mixes OCI and docker media types")
	return nil
}

// WithoutAnnotations returns an image whose manifest has no annotations.
// mutate.Annotations only merges into existing annotations and cannot delete
// keys, so we wrap the image to intercept Manifest and RawManifest instead.
func WithoutAnnotations(img v1.Image) v1.Image {
	return &noAnnotationsImage{Image: img}
}

type noAnnotationsImage struct {
	v1.Image
}

func (n *noAnnotationsImage) Manifest() (*v1.Manifest, error) {
	m, err := n.Image.Manifest()
	if err != nil {
		return nil, err
	}
	stripped := *m
	stripped.Annotations = nil
	return &stripped, nil
}

func (n *noAnnotationsImage) RawManifest() ([]byte, error) {
	m, err := n.Manifest()
	if err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

func (n *noAnnotationsImage) Digest() (v1.Hash, error) {
	return partial.Digest(n)
}

// WithoutLayerAnnotations returns an image whose config and layer descriptors keep
// only the annotations needed to pull or decrypt a blob. The layers are wrapped as
// well, because appending a layer copies the annotations of its own descriptor.
func WithoutLayerAnnotations(img v1.Image) v1.Image {
	return &noLayerAnnotationsImage{Image: img}
}

func dropLayerAnnotations(annotations map[string]string) {
	maps.DeleteFunc(annotations, func(k, _ string) bool {
		return !strings.HasPrefix(k, "containerd.io/snapshot/") &&
			!strings.HasPrefix(k, "org.opencontainers.image.enc.") &&
			k != "io.containers.estargz.uncompressed-size"
	})
}

type noLayerAnnotationsImage struct {
	v1.Image
}

func (n *noLayerAnnotationsImage) Manifest() (*v1.Manifest, error) {
	m, err := n.Image.Manifest()
	if err != nil {
		return nil, err
	}
	stripped := m.DeepCopy()
	stripped.Config.Annotations = nil
	for _, l := range stripped.Layers {
		dropLayerAnnotations(l.Annotations)
	}
	return stripped, nil
}

func (n *noLayerAnnotationsImage) RawManifest() ([]byte, error) {
	m, err := n.Manifest()
	if err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

func (n *noLayerAnnotationsImage) Digest() (v1.Hash, error) {
	return partial.Digest(n)
}

func (n *noLayerAnnotationsImage) Size() (int64, error) {
	return partial.Size(n)
}

func (n *noLayerAnnotationsImage) Layers() ([]v1.Layer, error) {
	layers, err := n.Image.Layers()
	if err != nil {
		return nil, err
	}
	stripped := make([]v1.Layer, len(layers))
	for i, l := range layers {
		stripped[i] = withoutDescriptorAnnotations(l)
	}
	return stripped, nil
}

func (n *noLayerAnnotationsImage) LayerByDigest(h v1.Hash) (v1.Layer, error) {
	l, err := n.Image.LayerByDigest(h)
	if err != nil {
		return nil, err
	}
	return withoutDescriptorAnnotations(l), nil
}

func (n *noLayerAnnotationsImage) LayerByDiffID(h v1.Hash) (v1.Layer, error) {
	l, err := n.Image.LayerByDiffID(h)
	if err != nil {
		return nil, err
	}
	return withoutDescriptorAnnotations(l), nil
}

// The MountableLayer stays outermost, push needs it to mount the blob across repositories.
func withoutDescriptorAnnotations(l v1.Layer) v1.Layer {
	ml, ok := l.(*remote.MountableLayer)
	if ok {
		return &remote.MountableLayer{Layer: &noAnnotationsLayer{Layer: ml.Layer}, Reference: ml.Reference}
	}
	return &noAnnotationsLayer{Layer: l}
}

type noAnnotationsLayer struct {
	v1.Layer
}

func (l *noAnnotationsLayer) Descriptor() (*v1.Descriptor, error) {
	desc, err := partial.Descriptor(l.Layer)
	if err != nil {
		return nil, err
	}
	stripped := desc.DeepCopy()
	dropLayerAnnotations(stripped.Annotations)
	return stripped, nil
}

func (l *noAnnotationsLayer) Exists() (bool, error) {
	return partial.Exists(l.Layer)
}

// ggcr drops diff IDs, history and config changes when the config descriptor is not labelled as an image config.
func WithImageConfigType(img v1.Image) (v1.Image, error) {
	man, err := img.Manifest()
	if err != nil {
		return nil, err
	}
	mt := man.Config.MediaType
	if mt == types.DockerConfigJSON || mt == types.OCIConfigJSON {
		return img, nil
	}
	cfg, err := img.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("reading base image config with media type %q: %w", mt, err)
	}
	if len(cfg.RootFS.DiffIDs) != len(man.Layers) {
		return nil, fmt.Errorf("base image config with media type %q is not an image config: it lists %d layers, the manifest %d", mt, len(cfg.RootFS.DiffIDs), len(man.Layers))
	}
	configMT := configMediaType(mediaTypeVendor(man.MediaType))
	logrus.Warnf("Base image config has media type %q, treating it as %q", mt, configMT)
	return mutate.ConfigMediaType(img, configMT), nil
}

func configMediaType(vendor string) types.MediaType {
	if vendor == types.OCIVendorPrefix {
		return types.OCIConfigJSON
	}
	return types.DockerConfigJSON
}

func WithMediaType(img v1.Image, manifestMT types.MediaType) (v1.Image, error) {
	vendor := mediaTypeVendor(manifestMT)
	relabeled, err := relabelLayers(img, vendor)
	if err != nil {
		return nil, err
	}
	return mutate.ConfigMediaType(mutate.MediaType(relabeled, manifestMT), configMediaType(vendor)), nil
}

func relabelLayers(img v1.Image, vendor string) (v1.Image, error) {
	man, err := img.Manifest()
	if err != nil {
		return nil, err
	}
	relabeled := man.DeepCopy()
	for i := range relabeled.Layers {
		mt, err := relabelLayerMediaType(relabeled.Layers[i].MediaType, vendor)
		if err != nil {
			return nil, err
		}
		relabeled.Layers[i].MediaType = mt
	}
	return &layerRelabeledImage{Image: img, manifest: relabeled, vendor: vendor}, nil
}

type layerRelabeledImage struct {
	v1.Image
	manifest *v1.Manifest
	vendor   string
}

func (i *layerRelabeledImage) Manifest() (*v1.Manifest, error) {
	return i.manifest.DeepCopy(), nil
}

func (i *layerRelabeledImage) RawManifest() ([]byte, error) {
	return json.Marshal(i.manifest)
}

func (i *layerRelabeledImage) relabel(l v1.Layer) (v1.Layer, error) {
	mt, err := l.MediaType()
	if err != nil {
		return nil, err
	}
	relabeled, err := relabelLayerMediaType(mt, i.vendor)
	if err != nil {
		return nil, err
	}
	ml, ok := l.(*remote.MountableLayer)
	if ok {
		return &remote.MountableLayer{Layer: &mediaTypeLayer{Layer: ml.Layer, mediaType: relabeled}, Reference: ml.Reference}, nil
	}
	return &mediaTypeLayer{Layer: l, mediaType: relabeled}, nil
}

func (i *layerRelabeledImage) Layers() ([]v1.Layer, error) {
	layers, err := i.Image.Layers()
	if err != nil {
		return nil, err
	}
	out := make([]v1.Layer, len(layers))
	for j, l := range layers {
		if out[j], err = i.relabel(l); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (i *layerRelabeledImage) LayerByDigest(h v1.Hash) (v1.Layer, error) {
	l, err := i.Image.LayerByDigest(h)
	if err != nil {
		return nil, err
	}
	return i.relabel(l)
}

func (i *layerRelabeledImage) LayerByDiffID(h v1.Hash) (v1.Layer, error) {
	l, err := i.Image.LayerByDiffID(h)
	if err != nil {
		return nil, err
	}
	return i.relabel(l)
}

func mediaTypeVendor(mt types.MediaType) string {
	if strings.Contains(string(mt), types.OCIVendorPrefix) {
		return types.OCIVendorPrefix
	}
	return types.DockerVendorPrefix
}

func relabelLayerMediaType(mt types.MediaType, vendor string) (types.MediaType, error) {
	if mediaTypeVendor(mt) == vendor {
		return mt, nil
	}
	switch vendor {
	case types.OCIVendorPrefix:
		switch mt {
		case types.DockerLayer:
			return types.OCILayer, nil
		case types.DockerUncompressedLayer:
			return types.OCIUncompressedLayer, nil
		case types.DockerForeignLayer:
			return types.OCIRestrictedLayer, nil
		}
	case types.DockerVendorPrefix:
		switch mt {
		case types.OCILayer:
			return types.DockerLayer, nil
		case types.OCIUncompressedLayer:
			return types.DockerUncompressedLayer, nil
		case types.OCIRestrictedLayer:
			return types.DockerForeignLayer, nil
		case types.OCILayerZStd:
			return "", fmt.Errorf("cannot relabel zstd layer %q to docker schema2, which has no zstd media type, use --image-format=oci", mt)
		}
	}
	return "", fmt.Errorf("cannot relabel layer media type %q to %s", mt, vendor)
}
