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
	"errors"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/osscontainertools/kaniko/pkg/cache"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	"github.com/osscontainertools/kaniko/pkg/image/remote"
	"github.com/osscontainertools/kaniko/pkg/policy"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

var (
	// RetrieveRemoteImage downloads an image from a remote location
	RetrieveRemoteImage          = remote.RetrieveRemoteImage
	retrieveOciImage             = ociImage
	EmptyBaseImage      v1.Image = func() v1.Image {
		image := empty.Image
		if config.FF.OCIScratchBase {
			image = mutate.ConfigMediaType(
				mutate.MediaType(image, types.OCIManifestSchema1),
				types.OCIConfigJSON,
			)
		}
		return image
	}()
)

// RetrieveSourceImage returns the base image of the stage at index
func RetrieveSourceImage(stage config.KanikoStage, opts *config.KanikoOptions) (v1.Image, error) {
	return RetrieveSourceImageInternal(stage.BaseName, stage.Platform, stage.BaseImageStoredLocally, stage.BaseImageIndex, stage.MetaArgs, opts)
}

func RelexBaseName(baseName string, metaArgs []instructions.ArgCommand, opts *config.KanikoOptions) (string, error) {
	var buildArgs []string

	for _, marg := range metaArgs {
		for _, arg := range marg.Args {
			buildArgs = append(buildArgs, fmt.Sprintf("%s=%s", arg.Key, arg.ValueString()))
		}
	}
	buildArgs = append(buildArgs, opts.BuildArgs...)
	return util.ResolveEnvironmentReplacement(baseName, buildArgs, false)
}

func RetrieveSourceImageInternal(baseName, platform string, baseImageStoredLocally bool, baseImageIndex int, metaArgs []instructions.ArgCommand, opts *config.KanikoOptions) (v1.Image, error) {
	currentBaseName := baseName
	if !config.FF.FromLexOnce {
		relexed, err := RelexBaseName(baseName, metaArgs, opts)
		if err != nil {
			return nil, err
		}
		currentBaseName = relexed
	}
	// First, check if the base image is a scratch image
	if currentBaseName == constants.NoBaseImage {
		logrus.Info("No base image, nothing to extract")
		return EmptyBaseImage, nil
	}
	// Next, check if the base image of the current stage is built from a previous stage
	// If so, retrieve the image from the stored OCI layout
	if baseImageStoredLocally {
		return retrieveOciImage(baseImageIndex)
	}

	// Finally, check if local caching is enabled
	// If so, look in the local cache before trying the remote registry
	if opts.Cache && opts.CacheDir != "" {
		cachedImage, err := cachedImage(opts, currentBaseName, platform)
		if err != nil {
			switch {
			case cache.IsNotFound(err):
				logrus.Debugf("Image %v not found in cache", currentBaseName)
			case cache.IsExpired(err):
				logrus.Debugf("Image %v found in cache but was expired", currentBaseName)
			default:
				logrus.Errorf("Error while retrieving image from cache: %v %v", currentBaseName, err)
			}
		} else if cachedImage != nil {
			return validateImageInput(currentBaseName, platform, cachedImage, opts)
		}
	}

	// Otherwise, initialize image as usual
	img, err := RetrieveRemoteImage(currentBaseName, opts.RegistryOptions, platform)
	if err != nil {
		return nil, err
	}
	return validateImageInput(currentBaseName, platform, img, opts)
}

func validateImageInput(ref, platform string, img v1.Image, opts *config.KanikoOptions) (v1.Image, error) {
	if opts == nil || opts.InputPolicy == nil {
		return img, nil
	}
	parsedRef, err := name.ParseReference(ref, name.WeakValidation)
	if err != nil {
		return nil, fmt.Errorf("parsing resolved image reference %q for policy: %w", ref, err)
	}
	digest, err := img.Digest()
	if err != nil {
		return nil, fmt.Errorf("resolving image digest for policy: %w", err)
	}
	imageConfig, err := img.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("reading image configuration for policy: %w", err)
	}

	host := parsedRef.Context().RegistryStr()
	if host == name.DefaultRegistry {
		host = "docker.io"
	}
	repo := parsedRef.Context().RepositoryStr()
	input := policy.ImageInput{
		Ref:           ref,
		ResolvedRef:   host + "/" + repo + "@" + digest.String(),
		Digest:        digest.String(),
		Checksum:      digest.String(),
		Host:          host,
		Repo:          repo,
		FullRepo:      host + "/" + repo,
		Platform:      platform,
		OS:            imageConfig.OS,
		Arch:          imageConfig.Architecture,
		HasProvenance: false,
		Attestations:  []any{},
		Signatures:    []any{},
	}
	switch reference := parsedRef.(type) {
	case name.Digest:
		input.IsCanonical = true
	case name.Tag:
		input.Tag = reference.TagStr()
	}
	if err := opts.InputPolicy.Evaluate(policy.Input{Image: &input}); err != nil {
		return nil, fmt.Errorf("validating base image input: %w", err)
	}
	return img, nil
}

func ociImage(index int) (v1.Image, error) {
	tarPath := filepath.Join(config.KanikoIntermediateStagesDir, strconv.Itoa(index))
	logrus.Infof("Base image from previous stage %d found, using saved tar at path %s", index, tarPath)
	p, err := layout.FromPath(tarPath)
	if err != nil {
		return nil, err
	}
	idx, err := p.ImageIndex()
	if err != nil {
		return nil, err
	}
	idxManifest, err := idx.IndexManifest()
	if err != nil {
		return nil, err
	}

	if len(idxManifest.Manifests) == 0 {
		return nil, errors.New("no images found in OCI layout")
	}
	if len(idxManifest.Manifests) > 1 {
		return nil, fmt.Errorf("expected one image, found %d", len(idxManifest.Manifests))
	}

	hash := idxManifest.Manifests[0].Digest
	img, err := p.Image(hash)
	if err != nil {
		return nil, err
	}
	if config.FF.ParallelGunzip {
		img = util.WithGzipReader(img, util.NewParallelGzipReader)
	}
	return img, nil
}

func cachedImage(opts *config.KanikoOptions, image, platform string) (v1.Image, error) {
	ref, err := name.ParseReference(image, name.WeakValidation)
	if err != nil {
		return nil, err
	}

	// mz320: If we have a digest reference, we can try a cache lookup directly.
	var oldKey string
	var oldErr error
	if d, ok := ref.(name.Digest); ok {
		cacheKey := d.DigestStr()
		img, err := cache.LocalSource(&opts.CacheOptions, cacheKey, platform)
		if err == nil {
			return img, nil
		} else if cache.IsNotFound(err) {
			// mz320: But in case it is a cache miss, not all hope is lost.
			// It could have also been the digest for an image index.
			// The thin wrapper that only points to the image-manifests for different archs.
			// Unless the index itself is cached, we can't tell a priori.
			// Therefore we don't return and instead try a remote lookup again.
			oldKey = cacheKey
			oldErr = err
		} else {
			return nil, err
		}
	}
	img, err := remote.RetrieveRemoteImage(image, opts.RegistryOptions, platform)
	if err != nil {
		return nil, err
	}

	d, err := img.Digest()
	if err != nil {
		return nil, err
	}
	cacheKey := d.String()
	if oldKey != "" && cacheKey == oldKey {
		// mz320: But if the cacheKey didn't change, we indeed were looking
		// at an image manifest, we already confirmed it is not in cache,
		// so we can short-circuit with the previous error here.
		return nil, oldErr
	}
	return cache.LocalSource(&opts.CacheOptions, cacheKey, platform)
}
