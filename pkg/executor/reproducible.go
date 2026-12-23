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

	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/osscontainertools/kaniko/pkg/config"
	image_util "github.com/osscontainertools/kaniko/pkg/image"
)

func streamReproducible() bool {
	return config.FF.ReproducibleStream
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
