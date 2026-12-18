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

// Package sbom generates software bills of materials with the Syft scanner
// bundled in the executor:alpine-ci image.
package sbom

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/osscontainertools/kaniko/pkg/config"
)

// Format is a Syft output format.
type Format string

const (
	SPDXJSON      Format = "spdx-json"
	CycloneDXJSON Format = "cyclonedx-json"

	// DefaultFormat is attached unless --sbom-format says otherwise.
	DefaultFormat = SPDXJSON
)

// ErrUnavailable reports that this image does not bundle the scanner.
var ErrUnavailable = errors.New("--sbom is only supported in the executor:alpine-ci image, which bundles the Syft scanner")

// BinaryPath resolves the Syft scanner inside a Kaniko directory.
// Tests override it.
var BinaryPath = func(kanikoDir string) string {
	return filepath.Join(kanikoDir, "syft")
}

// Available reports whether the Kaniko directory bundles Syft.
func Available(kanikoDir string) bool {
	fi, err := os.Stat(BinaryPath(kanikoDir))
	return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
}

// ParseFormat validates a --sbom-format value, mapping the empty string to the
// default so the flag has no misleading default in --help.
func ParseFormat(value string) (Format, error) {
	if value == "" {
		return DefaultFormat, nil
	}
	switch Format(value) {
	case SPDXJSON, CycloneDXJSON:
		return Format(value), nil
	default:
		return "", fmt.Errorf("unsupported --sbom-format %q, use %q or %q", value, SPDXJSON, CycloneDXJSON)
	}
}

// PredicateType is the in-toto predicate type buildx and Docker Scout expect.
func (f Format) PredicateType() string {
	switch f {
	case CycloneDXJSON:
		return "https://cyclonedx.org/bom"
	default:
		return "https://spdx.dev/Document"
	}
}

// Generate scans the final image and returns the SBOM document. The image is
// written to a temporary OCI layout so Syft sees the real layers and can tag
// every file with the layer it comes from, as BuildKit does.
func Generate(image v1.Image, format Format) ([]byte, error) {
	binary := BinaryPath(config.KanikoDir)
	if !Available(config.KanikoDir) {
		return nil, ErrUnavailable
	}

	tmp, err := os.MkdirTemp("", "kaniko-sbom-")
	if err != nil {
		return nil, fmt.Errorf("creating SBOM workspace: %w", err)
	}
	defer os.RemoveAll(tmp)

	layoutPath := filepath.Join(tmp, "image")
	path, err := layout.Write(layoutPath, empty.Index)
	if err != nil {
		return nil, fmt.Errorf("writing SBOM image layout: %w", err)
	}
	if err := path.AppendImage(image); err != nil {
		return nil, fmt.Errorf("writing SBOM image layout: %w", err)
	}

	digest, err := image.Digest()
	if err != nil {
		return nil, fmt.Errorf("computing image digest: %w", err)
	}
	output := filepath.Join(tmp, "sbom.json")
	var stderr bytes.Buffer
	// Syft names the source after the temporary layout path unless --source-name is given.
	// #nosec G204 -- binary and format come from the executor, not user input.
	cmd := exec.Command(binary, "oci-dir:"+layoutPath, "--quiet", "--output", string(format)+"="+output, "--source-name", digest.String())
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("running syft: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	document, err := os.ReadFile(output)
	if err != nil {
		return nil, fmt.Errorf("reading syft output: %w", err)
	}
	if len(document) == 0 {
		return nil, errors.New("syft produced an empty SBOM")
	}
	return document, nil
}

// Normalize strips the fields that change between identical builds so
// --reproducible produces byte-identical SBOMs. It is only applied when the
// build is reproducible; otherwise the scanner output is attached unchanged.
func Normalize(document []byte, format Format, imageDigest string) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(document, &doc); err != nil {
		return nil, fmt.Errorf("parsing SBOM: %w", err)
	}
	switch format {
	case CycloneDXJSON:
		doc["serialNumber"] = "urn:uuid:" + uuidFromDigest(imageDigest)
		if metadata, ok := doc["metadata"].(map[string]any); ok {
			metadata["timestamp"] = reproducibleTimestamp
		}
	default:
		doc["documentNamespace"] = "https://github.com/osscontainertools/kaniko/sbom/" + strings.ReplaceAll(imageDigest, ":", "/")
		if creation, ok := doc["creationInfo"].(map[string]any); ok {
			creation["created"] = reproducibleTimestamp
		}
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("normalizing SBOM: %w", err)
	}
	return out, nil
}

const reproducibleTimestamp = "1970-01-01T00:00:00Z"

// uuidFromDigest derives a stable UUID from the image digest.
func uuidFromDigest(digest string) string {
	sum := sha256.Sum256([]byte(digest))
	h := hex.EncodeToString(sum[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}
