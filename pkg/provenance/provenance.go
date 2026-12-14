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
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

const (
	StatementType    = "https://in-toto.io/Statement/v1"
	PredicateType    = "https://slsa.dev/provenance/v1"
	BuildType        = "https://github.com/osscontainertools/kaniko/blob/main/docs/provenance.md"
	DefaultBuilderID = "https://github.com/osscontainertools/kaniko"

	// PredicateTypeSPDX and PredicateTypeCycloneDX are the predicate types
	// docker buildx and Docker Scout read for SBOM attestations.
	PredicateTypeSPDX      = "https://spdx.dev/Document"
	PredicateTypeCycloneDX = "https://cyclonedx.org/bom"

	// the layout docker buildx imagetools and Docker Scout read
	inTotoMediaType           = "application/vnd.in-toto+json"
	annotationPredicateType   = "in-toto.io/predicate-type"
	annotationReferenceType   = "vnd.docker.reference.type"
	annotationReferenceDigest = "vnd.docker.reference.digest"
	referenceTypeAttestation  = "attestation-manifest"
)

type Statement struct {
	Type          string               `json:"_type"`
	Subject       []ResourceDescriptor `json:"subject"`
	PredicateType string               `json:"predicateType"`
	// Predicate holds either a Predicate or, for SBOM attestations, the raw
	// scanner document. A statement decoded from JSON carries a map.
	Predicate any `json:"predicate"`
}

// ProvenancePredicate decodes Predicate as the SLSA v1 predicate.
func (s Statement) ProvenancePredicate() (Predicate, error) {
	var p Predicate
	switch v := s.Predicate.(type) {
	case nil:
		return p, nil
	case Predicate:
		return v, nil
	case *Predicate:
		if v == nil {
			return p, nil
		}
		return *v, nil
	default:
		data, err := json.Marshal(v)
		if err != nil {
			return p, err
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return p, err
		}
		return p, nil
	}
}

type ResourceDescriptor struct {
	URI    string            `json:"uri,omitempty"`
	Name   string            `json:"name,omitempty"`
	Digest map[string]string `json:"digest,omitempty"`
}

type Predicate struct {
	BuildDefinition BuildDefinition `json:"buildDefinition"`
	RunDetails      RunDetails      `json:"runDetails"`
}

type BuildDefinition struct {
	BuildType            string               `json:"buildType"`
	ExternalParameters   ExternalParameters   `json:"externalParameters"`
	InternalParameters   InternalParameters   `json:"internalParameters"`
	ResolvedDependencies []ResourceDescriptor `json:"resolvedDependencies,omitempty"`
}

type ExternalParameters struct {
	Context    string   `json:"context,omitempty"`
	Dockerfile string   `json:"dockerfile"`
	Target     []string `json:"target,omitempty"`
	Platform   string   `json:"platform"`
}

type InternalParameters struct {
	KanikoVersion string            `json:"kanikoVersion"`
	FeatureFlags  map[string]string `json:"featureFlags,omitempty"`
}

type RunDetails struct {
	Builder  Builder   `json:"builder"`
	Metadata *Metadata `json:"metadata,omitempty"`
}

type Builder struct {
	ID string `json:"id"`
}

type Metadata struct {
	InvocationID string     `json:"invocationId,omitempty"`
	StartedOn    *time.Time `json:"startedOn,omitempty"`
	FinishedOn   *time.Time `json:"finishedOn,omitempty"`
}

// PURL names an image in the form Docker Scout reads for base image detection:
// pkg:docker/alpine@3.20?digest=sha256:...&platform=linux%2Famd64
// It parses the reference itself, go-containerregistry drops the tag of a pinned one.
func PURL(ref, platform string) (string, error) {
	base, pinned, isPinned := strings.Cut(ref, "@")
	tag, err := name.NewTag(base, name.WeakValidation)
	if err != nil {
		return "", err
	}
	path := tag.RepositoryStr()
	if tag.RegistryStr() == name.DefaultRegistry {
		path = strings.TrimPrefix(path, "library/")
	} else {
		path = tag.RegistryStr() + "/" + path
	}
	purl := "pkg:docker/" + path
	// an untagged reference means latest, unless it is pinned by digest
	tagged := strings.Contains(base[strings.LastIndex(base, "/")+1:], ":")
	if tagged || !isPinned {
		purl += "@" + url.PathEscape(tag.TagStr())
	}
	qualifiers := "platform=" + url.PathEscape(platform)
	if isPinned {
		qualifiers = "digest=" + url.PathEscape(pinned) + "&" + qualifiers
	}
	return purl + "?" + qualifiers, nil
}

func Digest(digest string) map[string]string {
	algorithm, hex, found := strings.Cut(digest, ":")
	if !found {
		return nil
	}
	return map[string]string{algorithm: hex}
}

// Subjects names the image once per destination the way buildx does, with a
// pkg:docker purl, or falls back to the bare digest when nothing is pushed.
func Subjects(image v1.Image, destinations []string, platform string) ([]ResourceDescriptor, error) {
	digest, err := image.Digest()
	if err != nil {
		return nil, err
	}
	subject := make([]ResourceDescriptor, 0, len(destinations))
	for _, destination := range destinations {
		purl, err := PURL(destination, platform)
		if err != nil {
			return nil, err
		}
		subject = append(subject, ResourceDescriptor{Name: purl, Digest: Digest(digest.String())})
	}
	if len(subject) == 0 {
		subject = append(subject, ResourceDescriptor{Digest: Digest(digest.String())})
	}
	return subject, nil
}

// Attestation builds one OCI manifest holding a layer per statement, the layout
// buildx and Docker Scout read. Each layer carries its own predicate type.
func Attestation(statements ...Statement) (v1.Image, error) {
	if len(statements) == 0 {
		return nil, errors.New("no attestation statements")
	}
	addendums := make([]mutate.Addendum, 0, len(statements))
	diffIDs := make([]v1.Hash, 0, len(statements))
	for _, statement := range statements {
		data, err := json.Marshal(statement)
		if err != nil {
			return nil, err
		}
		layer := static.NewLayer(data, inTotoMediaType)
		diffID, err := layer.DiffID()
		if err != nil {
			return nil, err
		}
		diffIDs = append(diffIDs, diffID)
		addendums = append(addendums, mutate.Addendum{
			Layer:       layer,
			Annotations: map[string]string{annotationPredicateType: statement.PredicateType},
		})
	}
	img := mutate.MediaType(empty.Image, types.OCIManifestSchema1)
	img = mutate.ConfigMediaType(img, types.OCIConfigJSON)
	img, err := mutate.Append(img, addendums...)
	if err != nil {
		return nil, err
	}
	// replaces the config Append wrote, which carries an empty history entry
	return mutate.ConfigFile(img, &v1.ConfigFile{
		Architecture: "unknown",
		OS:           "unknown",
		RootFS:       v1.RootFS{Type: "layers", DiffIDs: diffIDs},
	})
}

// Index is always OCI, a Docker manifest list has no descriptor annotations to
// link the attestation to its image.
func Index(image, attestation v1.Image, annotations map[string]string) (v1.ImageIndex, error) {
	cf, err := image.ConfigFile()
	if err != nil {
		return nil, err
	}
	digest, err := image.Digest()
	if err != nil {
		return nil, err
	}
	idx := mutate.IndexMediaType(empty.Index, types.OCIImageIndex)
	idx = mutate.AppendManifests(idx,
		mutate.IndexAddendum{
			Add:        image,
			Descriptor: v1.Descriptor{Platform: cf.Platform()},
		},
		mutate.IndexAddendum{
			Add: attestation,
			Descriptor: v1.Descriptor{
				Platform: &v1.Platform{OS: "unknown", Architecture: "unknown"},
				Annotations: map[string]string{
					annotationReferenceType:   referenceTypeAttestation,
					annotationReferenceDigest: digest.String(),
				},
			},
		},
	)
	if len(annotations) > 0 {
		idx = mutate.Annotations(idx, annotations).(v1.ImageIndex)
	}
	return idx, nil
}
