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
	"encoding/json"
	"fmt"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/provenance"
	"github.com/osscontainertools/kaniko/pkg/sbom"
)

// sbomStatement generates the SBOM from the final image and wraps it in the
// in-toto statement buildx and Docker Scout read.
func sbomStatement(image v1.Image, opts *config.KanikoOptions, stages []config.KanikoStage) (provenance.Statement, error) {
	format, err := sbom.ParseFormat(opts.SBOMFormat)
	if err != nil {
		return provenance.Statement{}, err
	}
	document, err := sbom.Generate(image, format)
	if err != nil {
		return provenance.Statement{}, fmt.Errorf("generating SBOM: %w", err)
	}
	if opts.Reproducible {
		digest, err := image.Digest()
		if err != nil {
			return provenance.Statement{}, err
		}
		document, err = sbom.Normalize(document, format, digest.String())
		if err != nil {
			return provenance.Statement{}, err
		}
	}
	if opts.SBOMFile != "" {
		if err := writeDigestFile(opts.SBOMFile, document); err != nil {
			return provenance.Statement{}, fmt.Errorf("writing SBOM to file failed: %w", err)
		}
	}
	subject, err := provenance.Subjects(image, opts.Destinations, pushPlatform(opts, stages))
	if err != nil {
		return provenance.Statement{}, err
	}
	return provenance.Statement{
		Type:          provenance.StatementType,
		Subject:       subject,
		PredicateType: format.PredicateType(),
		Predicate:     json.RawMessage(document),
	}, nil
}
