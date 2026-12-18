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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/provenance"
	"github.com/osscontainertools/kaniko/pkg/sbom"
	"github.com/osscontainertools/kaniko/testutil"
)

func fakeSBOMScanner(t *testing.T, document string) {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "syft")
	script := "#!/bin/sh\ncat > \"${4#*=}\" <<'EOF'\n" + document + "\nEOF\n"
	if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	restore := sbom.BinaryPath
	t.Cleanup(func() { sbom.BinaryPath = restore })
	sbom.BinaryPath = func(string) string { return binary }
}

func TestSBOMStatement(t *testing.T) {
	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	fakeSBOMScanner(t, `{"spdxVersion":"SPDX-2.3","creationInfo":{"created":"2026-12-13T12:00:00Z"},"documentNamespace":"https://anchore.com/syft/image/old"}`)

	file := filepath.Join(t.TempDir(), "sbom.json")
	opts := &config.KanikoOptions{
		Destinations: []string{"example.com/repo:tag"},
		SBOM:         true,
		SBOMFile:     file,
	}
	statement, err := sbomStatement(image, opts, []config.KanikoStage{{Push: true, Platform: "linux/amd64"}})
	if err != nil {
		t.Fatal(err)
	}
	testutil.CheckDeepEqual(t, provenance.StatementType, statement.Type)
	testutil.CheckDeepEqual(t, provenance.PredicateTypeSPDX, statement.PredicateType)
	if len(statement.Subject) != 1 || statement.Subject[0].Name != "pkg:docker/example.com/repo@tag?platform=linux%2Famd64" {
		t.Errorf("subject = %+v", statement.Subject)
	}

	document, ok := statement.Predicate.(json.RawMessage)
	if !ok {
		t.Fatalf("predicate is %T, want raw JSON", statement.Predicate)
	}
	var decoded map[string]any
	if err := json.Unmarshal(document, &decoded); err != nil {
		t.Fatal(err)
	}
	testutil.CheckDeepEqual(t, "SPDX-2.3", decoded["spdxVersion"])

	saved, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var fromFile any
	if err := json.Unmarshal(saved, &fromFile); err != nil {
		t.Fatal(err)
	}
	testutil.CheckDeepEqual(t, decoded, fromFile)
}

func TestSBOMStatementReproducible(t *testing.T) {
	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	fakeSBOMScanner(t, `{"spdxVersion":"SPDX-2.3","creationInfo":{"created":"2026-12-13T12:00:00Z"},"documentNamespace":"https://anchore.com/syft/image/old"}`)

	opts := &config.KanikoOptions{SBOM: true, Reproducible: true}
	statement, err := sbomStatement(image, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	document, ok := statement.Predicate.(json.RawMessage)
	if !ok {
		t.Fatalf("predicate is %T, want raw JSON", statement.Predicate)
	}
	var decoded map[string]any
	if err := json.Unmarshal(document, &decoded); err != nil {
		t.Fatal(err)
	}
	creation := decoded["creationInfo"].(map[string]any)
	testutil.CheckDeepEqual(t, "1970-01-01T00:00:00Z", creation["created"])
	digest, err := image.Digest()
	if err != nil {
		t.Fatal(err)
	}
	namespace, _ := decoded["documentNamespace"].(string)
	if !strings.Contains(namespace, strings.ReplaceAll(digest.String(), ":", "/")) {
		t.Errorf("documentNamespace = %q, want the image digest %s", namespace, digest)
	}
}

func TestSBOMStatementCycloneDX(t *testing.T) {
	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	fakeSBOMScanner(t, `{"bomFormat":"CycloneDX","serialNumber":"urn:uuid:old","metadata":{"timestamp":"2026-12-13T12:00:00Z"}}`)

	opts := &config.KanikoOptions{SBOM: true, SBOMFormat: "cyclonedx-json", Reproducible: true}
	statement, err := sbomStatement(image, opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	testutil.CheckDeepEqual(t, provenance.PredicateTypeCycloneDX, statement.PredicateType)
}

func TestSBOMStatementRejectsUnknownFormat(t *testing.T) {
	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sbomStatement(image, &config.KanikoOptions{SBOM: true, SBOMFormat: "rpm"}, nil)
	if err == nil || !strings.Contains(err.Error(), "unsupported --sbom-format") {
		t.Fatalf("error = %v", err)
	}
}

func TestSBOMStatementRequiresScanner(t *testing.T) {
	image, err := random.Image(1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	restore := sbom.BinaryPath
	t.Cleanup(func() { sbom.BinaryPath = restore })
	sbom.BinaryPath = func(string) string { return filepath.Join(t.TempDir(), "missing") }

	_, err = sbomStatement(image, &config.KanikoOptions{SBOM: true}, nil)
	if err == nil || !strings.Contains(err.Error(), "executor:alpine-ci") {
		t.Fatalf("error = %v, want the unsupported image message", err)
	}
}

func TestPushPlatform(t *testing.T) {
	stages := []config.KanikoStage{
		{Platform: "linux/amd64"},
		{Push: true, Platform: "linux/arm64"},
		{Platform: "linux/s390x"},
	}
	testutil.CheckDeepEqual(t, "linux/arm64", pushPlatform(&config.KanikoOptions{CustomPlatform: "linux/ppc64le"}, stages))
	testutil.CheckDeepEqual(t, "linux/ppc64le", pushPlatform(&config.KanikoOptions{CustomPlatform: "linux/ppc64le"}, nil))
}
