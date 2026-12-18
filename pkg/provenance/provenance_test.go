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

package provenance

import (
	"encoding/json"
	"io"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/osscontainertools/kaniko/testutil"
)

func TestPURL(t *testing.T) {
	tests := []struct {
		ref      string
		platform string
		want     string
	}{
		{
			ref:      "alpine",
			platform: "linux/amd64",
			want:     "pkg:docker/alpine@latest?platform=linux%2Famd64",
		},
		{
			ref:      "alpine:3.20",
			platform: "linux/amd64",
			want:     "pkg:docker/alpine@3.20?platform=linux%2Famd64",
		},
		{
			ref:      "alpine@sha256:abc",
			platform: "linux/arm64",
			want:     "pkg:docker/alpine?digest=sha256:abc&platform=linux%2Farm64",
		},
		{
			ref:      "ghcr.io/org/image:tag@sha256:abc",
			platform: "linux/arm64",
			want:     "pkg:docker/ghcr.io/org/image@tag?digest=sha256:abc&platform=linux%2Farm64",
		},
	}
	for _, tt := range tests {
		t.Run(tt.ref, func(t *testing.T) {
			got, err := PURL(tt.ref, tt.platform)
			if err != nil {
				t.Fatal(err)
			}
			testutil.CheckDeepEqual(t, tt.want, got)
		})
	}
}

func TestSubjects(t *testing.T) {
	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := image.Digest()
	if err != nil {
		t.Fatal(err)
	}

	subjects, err := Subjects(image, nil, "linux/amd64")
	if err != nil {
		t.Fatal(err)
	}
	testutil.CheckDeepEqual(t, []ResourceDescriptor{{Digest: map[string]string{"sha256": digest.Hex}}}, subjects)

	subjects, err = Subjects(image, []string{"example.com/a:1", "example.com/b"}, "linux/amd64")
	if err != nil {
		t.Fatal(err)
	}
	want := []ResourceDescriptor{
		{Name: "pkg:docker/example.com/a@1?platform=linux%2Famd64", Digest: map[string]string{"sha256": digest.Hex}},
		{Name: "pkg:docker/example.com/b@latest?platform=linux%2Famd64", Digest: map[string]string{"sha256": digest.Hex}},
	}
	testutil.CheckDeepEqual(t, want, subjects)
}

func TestAttestationHoldsOneLayerPerStatement(t *testing.T) {
	statements := []Statement{
		{
			Type:          StatementType,
			PredicateType: PredicateType,
			Predicate:     Predicate{BuildDefinition: BuildDefinition{BuildType: BuildType}},
		},
		{
			Type:          StatementType,
			PredicateType: PredicateTypeSPDX,
			Predicate:     json.RawMessage(`{"spdxVersion":"SPDX-2.3"}`),
		},
	}
	image, err := Attestation(statements...)
	if err != nil {
		t.Fatal(err)
	}

	manifest, err := image.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Layers) != len(statements) {
		t.Fatalf("attestation has %d layers, want %d", len(manifest.Layers), len(statements))
	}
	for i, layer := range manifest.Layers {
		testutil.CheckDeepEqual(t, types.MediaType(inTotoMediaType), layer.MediaType)
		testutil.CheckDeepEqual(t, statements[i].PredicateType, layer.Annotations[annotationPredicateType])
	}

	config, err := image.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	testutil.CheckDeepEqual(t, "unknown", config.Architecture)
	testutil.CheckDeepEqual(t, "unknown", config.OS)
	testutil.CheckDeepEqual(t, len(statements), len(config.RootFS.DiffIDs))
	testutil.CheckDeepEqual(t, 0, len(config.History))
}

func TestAttestationDecodesStatements(t *testing.T) {
	statement := Statement{
		Type:          StatementType,
		PredicateType: PredicateTypeSPDX,
		Predicate:     json.RawMessage(`{"spdxVersion":"SPDX-2.3"}`),
	}
	image, err := Attestation(statement)
	if err != nil {
		t.Fatal(err)
	}
	layers, err := image.Layers()
	if err != nil {
		t.Fatal(err)
	}
	rc, err := layers[0].Uncompressed()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Statement
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	testutil.CheckDeepEqual(t, StatementType, decoded.Type)
	testutil.CheckDeepEqual(t, PredicateTypeSPDX, decoded.PredicateType)
	testutil.CheckDeepEqual(t, map[string]any{"spdxVersion": "SPDX-2.3"}, decoded.Predicate)
}

func TestAttestationNeedsAStatement(t *testing.T) {
	if _, err := Attestation(); err == nil {
		t.Fatal("expected an error")
	}
}

func TestIndexLinksTheAttestation(t *testing.T) {
	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := image.Digest()
	if err != nil {
		t.Fatal(err)
	}
	attestation, err := Attestation(Statement{
		Type:          StatementType,
		PredicateType: PredicateType,
		Predicate:     Predicate{},
	})
	if err != nil {
		t.Fatal(err)
	}

	index, err := Index(image, attestation, map[string]string{"org.opencontainers.image.revision": "abc"})
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := index.IndexManifest()
	if err != nil {
		t.Fatal(err)
	}
	testutil.CheckDeepEqual(t, types.OCIImageIndex, manifest.MediaType)
	testutil.CheckDeepEqual(t, "abc", manifest.Annotations["org.opencontainers.image.revision"])
	if len(manifest.Manifests) != 2 {
		t.Fatalf("index has %d manifests, want the image and its attestation", len(manifest.Manifests))
	}

	img, att := manifest.Manifests[0], manifest.Manifests[1]
	testutil.CheckDeepEqual(t, digest, img.Digest)
	testutil.CheckDeepEqual(t, "attestation-manifest", att.Annotations[annotationReferenceType])
	testutil.CheckDeepEqual(t, digest.String(), att.Annotations[annotationReferenceDigest])
	if att.Platform == nil {
		t.Fatal("attestation manifest has no platform")
	}
	testutil.CheckDeepEqual(t, "unknown", att.Platform.OS)
	testutil.CheckDeepEqual(t, "unknown", att.Platform.Architecture)
}
