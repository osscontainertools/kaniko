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
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/osscontainertools/kaniko/testutil"
)

// imageWithOctetStreamConfig builds a normal Docker image config whose manifest
// mislabels the config blob as application/octet-stream, as in issue mz1713.
func imageWithOctetStreamConfig(t *testing.T, manifestMediaType types.MediaType) v1.Image {
	t.Helper()
	img := empty.Image
	if manifestMediaType == types.OCIManifestSchema1 {
		var err error
		img, err = WithMediaType(img, manifestMediaType)
		testutil.CheckError(t, false, err)
	}
	layer := static.NewLayer([]byte("base layer"), types.DockerLayer)
	if manifestMediaType == types.OCIManifestSchema1 {
		layer = static.NewLayer([]byte("base layer"), types.OCILayer)
	}
	var err error
	img, err = mutate.AppendLayers(img, layer)
	testutil.CheckError(t, false, err)
	img = mutate.ConfigMediaType(img, types.MediaType("application/octet-stream"))
	return img
}

func TestNormalizeConfigMediaType(t *testing.T) {
	for _, tc := range []struct {
		name         string
		manifestMT   types.MediaType
		expectedType types.MediaType
	}{
		{name: "docker", manifestMT: types.DockerManifestSchema2, expectedType: types.DockerConfigJSON},
		{name: "oci", manifestMT: types.OCIManifestSchema1, expectedType: types.OCIConfigJSON},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := imageWithOctetStreamConfig(t, tc.manifestMT)
			before, err := img.Manifest()
			testutil.CheckError(t, false, err)
			if before.Config.MediaType != types.MediaType("application/octet-stream") {
				t.Fatalf("expected octet-stream config fixture, got %q", before.Config.MediaType)
			}

			normalized, err := NormalizeConfigMediaType(img)
			testutil.CheckError(t, false, err)
			man, err := normalized.Manifest()
			testutil.CheckError(t, false, err)
			if man.Config.MediaType != tc.expectedType {
				t.Errorf("expected config media type %q, got %q", tc.expectedType, man.Config.MediaType)
			}
			if man.Config.Digest != before.Config.Digest || man.Config.Size != before.Config.Size {
				t.Errorf("normalization must not change the config blob: %+v -> %+v", before.Config, man.Config)
			}
			origLayers, err := img.Layers()
			testutil.CheckError(t, false, err)
			newLayers, err := normalized.Layers()
			testutil.CheckError(t, false, err)
			testutil.CheckDeepEqual(t, len(origLayers), len(newLayers))

			// The regression: appending a layer to a mislabeled config must update
			// rootfs.diff_ids and history. It does not before normalization.
			added := static.NewLayer([]byte("new layer"), types.DockerLayer)
			if tc.manifestMT == types.OCIManifestSchema1 {
				added = static.NewLayer([]byte("new layer"), types.OCILayer)
			}
			addendum := mutate.Addendum{Layer: added, History: v1.History{CreatedBy: "RUN echo hi"}}
			broken, err := mutate.Append(img, addendum)
			testutil.CheckError(t, false, err)
			brokenConfig, err := broken.ConfigFile()
			testutil.CheckError(t, false, err)
			if len(brokenConfig.RootFS.DiffIDs) != len(origLayers) {
				t.Fatalf("fixture unexpectedly updated the mislabeled config: %v", brokenConfig.RootFS.DiffIDs)
			}

			mutated, err := mutate.Append(normalized, addendum)
			testutil.CheckError(t, false, err)
			cfg, err := mutated.ConfigFile()
			testutil.CheckError(t, false, err)
			if len(cfg.RootFS.DiffIDs) != len(origLayers)+1 {
				t.Errorf("expected %d diff_ids after append, got %d", len(origLayers)+1, len(cfg.RootFS.DiffIDs))
			}
			if len(cfg.History) == 0 || cfg.History[len(cfg.History)-1].CreatedBy != "RUN echo hi" {
				t.Errorf("appended history missing: %+v", cfg.History)
			}
			raw, err := mutated.RawConfigFile()
			testutil.CheckError(t, false, err)
			if strings.Contains(string(raw), "application/octet-stream") {
				t.Errorf("mutated config must be a normal image config: %s", raw)
			}
		})
	}
}

func TestNormalizeConfigMediaTypeLeavesArtifactConfigAlone(t *testing.T) {
	img := empty.Image
	artifactConfig := struct {
		Artifact string `json:"artifactType"`
	}{Artifact: "example.com/test"}
	raw, err := json.Marshal(artifactConfig)
	testutil.CheckError(t, false, err)
	img, err = mutate.ConfigFile(img, mustConfigFile(t, raw))
	testutil.CheckError(t, false, err)
	img = mutate.ConfigMediaType(img, types.MediaType("application/vnd.example.test.config.v1+json"))

	normalized, err := NormalizeConfigMediaType(img)
	testutil.CheckError(t, false, err)
	man, err := normalized.Manifest()
	testutil.CheckError(t, false, err)
	if man.Config.MediaType != types.MediaType("application/vnd.example.test.config.v1+json") {
		t.Errorf("artifact config media type was rewritten to %q", man.Config.MediaType)
	}
	if normalized != img {
		t.Error("artifact config image should be returned unchanged")
	}
}

func mustConfigFile(t *testing.T, raw []byte) *v1.ConfigFile {
	t.Helper()
	cfg, err := v1.ParseConfigFile(bytes.NewReader(raw))
	testutil.CheckError(t, false, err)
	return cfg
}
