/*
Copyright 2018 Google LLC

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
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/linter"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/testutil"
)

var dockerfile = `
	FROM gcr.io/distroless/base:latest as base
	COPY . .

	FROM scratch as second
	ENV foopath context/foo
	COPY --from=0 $foopath context/b* /foo/

	FROM base
	ARG file
	COPY --from=second /foo $file`

func Test_StandardImage(t *testing.T) {
	stages, err := parse(dockerfile)
	if err != nil {
		t.Error(err)
	}
	original := RetrieveRemoteImage
	defer func() {
		RetrieveRemoteImage = original
	}()
	mock := func(_ string, _ config.RegistryOptions, _ string) (v1.Image, error) {
		return nil, nil
	}
	RetrieveRemoteImage = mock
	s := stages[0]
	actual, err := RetrieveSourceImage(config.KanikoStage{
		Name:     s.Name,
		BaseName: s.BaseName,
		Commands: s.Commands,
	}, &config.KanikoOptions{})
	testutil.CheckErrorAndDeepEqual(t, false, err, nil, actual)
}

func Test_ScratchImage(t *testing.T) {
	stages, err := parse(dockerfile)
	if err != nil {
		t.Error(err)
	}
	s := stages[1]
	actual, err := RetrieveSourceImage(config.KanikoStage{
		Name:     s.Name,
		BaseName: s.BaseName,
		Commands: s.Commands,
	}, &config.KanikoOptions{})
	expected := empty.Image
	testutil.CheckErrorAndDeepEqual(t, false, err, expected, actual)
}

func Test_OciImage(t *testing.T) {
	stages, err := parse(dockerfile)
	if err != nil {
		t.Error(err)
	}
	original := retrieveOciImage
	defer func() {
		retrieveOciImage = original
	}()
	mock := func(_ int) (v1.Image, error) {
		return nil, nil
	}
	retrieveOciImage = mock
	s := stages[2]
	actual, err := RetrieveSourceImage(config.KanikoStage{
		Name:                   s.Name,
		BaseName:               s.BaseName,
		Commands:               s.Commands,
		BaseImageStoredLocally: true,
		BaseImageIndex:         0,
	}, &config.KanikoOptions{})
	testutil.CheckErrorAndDeepEqual(t, false, err, nil, actual)
}

func Test_ScratchImageFromMirror(t *testing.T) {
	stages, err := parse(dockerfile)
	if err != nil {
		t.Error(err)
	}
	s := stages[1]
	actual, err := RetrieveSourceImage(config.KanikoStage{
		Name:     s.Name,
		BaseName: s.BaseName,
		Commands: s.Commands,
	}, &config.KanikoOptions{
		RegistryOptions: config.RegistryOptions{
			RegistryMirrors: []string{"mirror.gcr.io"},
		},
	})
	expected := empty.Image
	testutil.CheckErrorAndDeepEqual(t, false, err, expected, actual)
}

func Test_WithImageConfigType(t *testing.T) {
	octetStream := types.MediaType("application/octet-stream")
	for _, tc := range []struct {
		name     string
		manifest types.MediaType
		layer    types.MediaType
		want     types.MediaType
	}{
		{"docker", types.DockerManifestSchema2, types.DockerLayer, types.DockerConfigJSON},
		{"oci", types.OCIManifestSchema1, types.OCILayer, types.OCIConfigJSON},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, err := mutate.AppendLayers(mutate.MediaType(empty.Image, tc.manifest), static.NewLayer([]byte("base"), tc.layer))
			testutil.CheckError(t, false, err)
			img, err := WithImageConfigType(mutate.ConfigMediaType(base, octetStream))
			testutil.CheckError(t, false, err)
			img, err = mutate.Append(img, mutate.Addendum{
				Layer:   static.NewLayer([]byte("added"), tc.layer),
				History: v1.History{CreatedBy: "RUN test"},
			})
			testutil.CheckError(t, false, err)

			man, err := img.Manifest()
			testutil.CheckError(t, false, err)
			testutil.CheckDeepEqual(t, tc.want, man.Config.MediaType)
			cfg, err := img.ConfigFile()
			testutil.CheckError(t, false, err)
			testutil.CheckDeepEqual(t, 2, len(man.Layers))
			testutil.CheckDeepEqual(t, 2, len(cfg.RootFS.DiffIDs))
			testutil.CheckDeepEqual(t, "RUN test", cfg.History[len(cfg.History)-1].CreatedBy)
		})
	}
	t.Run("standard type is unchanged", func(t *testing.T) {
		img, err := WithImageConfigType(empty.Image)
		testutil.CheckError(t, false, err)
		if img != empty.Image {
			t.Error("image was changed")
		}
	})
	t.Run("artifact is rejected", func(t *testing.T) {
		artifact, err := mutate.AppendLayers(mutate.ConfigMediaType(empty.Image, octetStream), static.NewLayer([]byte("chart"), types.OCILayer))
		testutil.CheckError(t, false, err)
		_, err = WithImageConfigType(artifact)
		testutil.CheckError(t, true, err)
	})
}

// parse parses the contents of a Dockerfile and returns a list of commands
func parse(s string) ([]instructions.Stage, error) {
	p, err := parser.Parse(bytes.NewReader([]byte(s)))
	if err != nil {
		return nil, err
	}
	stages, _, err := instructions.Parse(p.AST, &linter.Linter{})
	if err != nil {
		return nil, err
	}
	return stages, err
}
