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

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/partial"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/sirupsen/logrus"
)

// NormalizeConfigMediaType returns img with a standard image-config media type
// when the manifest mislabels a container image config (for example as
// application/octet-stream). go-containerregistry treats non-standard config
// media types as non-image artifacts and therefore refuses to update the
// config when layers or env are appended, which produces an image whose
// manifest and config disagree.
//
// Non-image artifacts are left untouched so their config blob keeps the digest
// it was pushed with.
func NormalizeConfigMediaType(img v1.Image) (v1.Image, error) {
	man, err := img.Manifest()
	if err != nil {
		return nil, err
	}
	if isImageConfigMediaType(man.Config.MediaType) {
		return img, nil
	}

	cfg, err := img.ConfigFile()
	if err != nil {
		// A non-image artifact can have arbitrary config bytes. Leave it alone.
		return img, nil
	}
	if !looksLikeImageConfig(cfg) {
		return img, nil
	}

	configMediaType := types.DockerConfigJSON
	if mediaTypeVendor(man.MediaType) == types.OCIVendorPrefix {
		configMediaType = types.OCIConfigJSON
	}
	logrus.Infof("base image config media type %q is not a standard image config type; treating the config as %q", man.Config.MediaType, configMediaType)
	return &configMediaTypeImage{Image: img, manifest: rewrittenConfigMediaType(man, configMediaType)}, nil
}

func isImageConfigMediaType(mt types.MediaType) bool {
	switch mt {
	case types.DockerConfigJSON, types.OCIConfigJSON:
		return true
	default:
		return false
	}
}

// looksLikeImageConfig reports whether the config blob has the shape of a
// container image config. Real OCI artifacts (Helm charts, WASM modules, etc.)
// carry arbitrary JSON under their config descriptor and must not be rewritten.
func looksLikeImageConfig(cfg *v1.ConfigFile) bool {
	return cfg != nil && cfg.RootFS.Type == "layers" && (len(cfg.RootFS.DiffIDs) > 0 || len(cfg.History) > 0)
}

func rewrittenConfigMediaType(man *v1.Manifest, mt types.MediaType) *v1.Manifest {
	rewritten := man.DeepCopy()
	rewritten.Config.MediaType = mt
	return rewritten
}

// configMediaTypeImage changes only the config descriptor media type. The
// config blob and layer list are delegated to the wrapped image so the original
// config digest and blob bytes stay intact until a mutation rewrites them.
type configMediaTypeImage struct {
	v1.Image
	manifest *v1.Manifest
}

func (i *configMediaTypeImage) Manifest() (*v1.Manifest, error) {
	return i.manifest.DeepCopy(), nil
}

func (i *configMediaTypeImage) RawManifest() ([]byte, error) {
	return json.Marshal(i.manifest)
}

func (i *configMediaTypeImage) MediaType() (types.MediaType, error) {
	return i.manifest.MediaType, nil
}

func (i *configMediaTypeImage) Size() (int64, error) {
	raw, err := i.RawManifest()
	if err != nil {
		return 0, err
	}
	return int64(len(raw)), nil
}

func (i *configMediaTypeImage) Digest() (v1.Hash, error) {
	return partial.Digest(i)
}
