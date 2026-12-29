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

package remote

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/creds"
	"github.com/osscontainertools/kaniko/pkg/mounts"
	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

type resolvedImage struct {
	image v1.Image
	index []byte
}

type manifestKey struct {
	image    string
	platform string
}

type manifestCall struct {
	done chan struct{}
	img  resolvedImage
	err  error
}

var (
	manifestMu       sync.Mutex
	manifestCache    = make(map[manifestKey]resolvedImage)
	manifestInFlight = make(map[manifestKey]*manifestCall)
	GetImage         = getImage
)

// ResetManifestCache forgets every resolved image, so the next lookup records
// its mount source again after a mounts.Reset.
func ResetManifestCache() {
	manifestMu.Lock()
	defer manifestMu.Unlock()
	manifestCache = make(map[manifestKey]resolvedImage)
	manifestInFlight = make(map[manifestKey]*manifestCall)
}

func getImage(ref name.Reference, options ...remote.Option) (v1.Image, []byte, error) {
	desc, err := remote.Get(ref, options...)
	if err != nil {
		return nil, nil, err
	}
	img, err := desc.Image()
	if err != nil {
		return nil, nil, err
	}
	if config.FF.ParallelGunzip {
		img = util.WithGzipReader(img, util.NewParallelGzipReader)
	}
	if desc.MediaType.IsIndex() {
		return img, desc.Manifest, nil
	}
	return img, nil, nil
}

// RetrieveRemoteImage retrieves the manifest for the specified image from the specified registry
func RetrieveRemoteImage(image string, opts config.RegistryOptions, customPlatform string) (v1.Image, error) {
	img, _, err := RetrieveRemoteImageAndIndex(image, opts, customPlatform)
	return img, err
}

func RetrieveRemoteImageAndIndex(image string, opts config.RegistryOptions, customPlatform string) (v1.Image, []byte, error) {
	logrus.Infof("Retrieving image manifest %s", image)

	key := manifestKey{image, customPlatform}
	manifestMu.Lock()
	cached, ok := manifestCache[key]
	inFlight, waiting := manifestInFlight[key]
	switch {
	case ok:
		manifestMu.Unlock()
		logrus.Infof("Returning cached image manifest")
		return cached.image, cached.index, nil
	case waiting:
		manifestMu.Unlock()
		<-inFlight.done
		return inFlight.img.image, inFlight.img.index, inFlight.err
	}
	call := &manifestCall{done: make(chan struct{})}
	manifestInFlight[key] = call
	manifestMu.Unlock()

	var remoteImage resolvedImage
	var err error
	defer func() {
		manifestMu.Lock()
		if remoteImage.image != nil {
			manifestCache[key] = remoteImage
		}
		call.img = remoteImage
		call.err = err
		delete(manifestInFlight, key)
		close(call.done)
		manifestMu.Unlock()
	}()

	remoteImage, err = retrieveRemoteImageUncached(image, opts, customPlatform)
	return remoteImage.image, remoteImage.index, err
}

func retrieveRemoteImageUncached(image string, opts config.RegistryOptions, customPlatform string) (resolvedImage, error) {
	t := timing.Start("Retrieving Source Image")
	defer t.End()

	ref, err := name.ParseReference(image, name.WeakValidation)
	if err != nil {
		return resolvedImage{}, err
	}

	if newRegURLs, found := opts.RegistryMaps[ref.Context().RegistryStr()]; found {
		for _, registryMapping := range newRegURLs {
			regToMapTo, repositoryPrefix := parseRegistryMapping(registryMapping)

			insecurePull := opts.InsecurePull || opts.InsecureRegistries.Contains(regToMapTo)

			remappedRepository, err := remapRepository(ref.Context(), regToMapTo, repositoryPrefix, insecurePull)
			if err != nil {
				return resolvedImage{}, err
			}

			remappedRef := setNewRepository(ref, remappedRepository)

			logrus.Infof("Retrieving image %s from mapped registry %s", remappedRef, regToMapTo)
			// outside retryFunc, otherwise every retry starts from an empty connection pool
			tr, remoteOpts := remoteOptions(regToMapTo, opts, customPlatform)
			retryFunc := func() (resolvedImage, error) {
				image, index, err := GetImage(remappedRef, remoteOpts...)
				if err != nil && (!config.FF.PoolRegistryConnections || util.DropPooledOnAuth(tr, err)) {
					tr, remoteOpts = remoteOptions(regToMapTo, opts, customPlatform)
				}
				return resolvedImage{image: image, index: index}, err
			}

			var remoteImage resolvedImage
			if remoteImage, err = util.RetryWithResult(retryFunc, opts.ImageDownloadRetry, 1000); err != nil {
				logrus.Warnf("Failed to retrieve image %s from remapped registry %s: %s. Will try with the next registry, or fallback to the original registry.", remappedRef, regToMapTo, err)
				continue
			}

			if config.FF.CrossRepoMount {
				// a registry-map implies that the original also holds the image,
				// and we might push there, so record it as a possible mount reference too.
				mounts.RecordImage(remoteImage.image, remappedRef.Context())
				mounts.RecordGuess(remoteImage.image, ref.Context())
			}

			return remoteImage, nil
		}

		if len(newRegURLs) > 0 && opts.SkipDefaultRegistryFallback {
			return resolvedImage{}, fmt.Errorf("image not found on any configured mapped registries for %s", ref)
		}
	}

	registryName := ref.Context().RegistryStr()
	if opts.InsecurePull || opts.InsecureRegistries.Contains(registryName) {
		newReg, err := name.NewRegistry(registryName, name.WeakValidation, name.Insecure)
		if err != nil {
			return resolvedImage{}, err
		}
		ref = setNewRegistry(ref, newReg)
	}

	logrus.Infof("Retrieving image %s from registry %s", ref, registryName)

	tr, remoteOpts := remoteOptions(registryName, opts, customPlatform)
	retryFunc := func() (resolvedImage, error) {
		image, index, err := GetImage(ref, remoteOpts...)
		if err != nil && (!config.FF.PoolRegistryConnections || util.DropPooledOnAuth(tr, err)) {
			tr, remoteOpts = remoteOptions(registryName, opts, customPlatform)
		}
		return resolvedImage{image: image, index: index}, err
	}

	var remoteImage resolvedImage
	if remoteImage, err = util.RetryWithResult(retryFunc, opts.ImageDownloadRetry, 1000); remoteImage.image != nil {
		if config.FF.CrossRepoMount {
			mounts.RecordImage(remoteImage.image, ref.Context())
		}
	}

	return remoteImage, err
}

// remapRepository adds the {repositoryPrefix}/ to the original repo, and normalizes with an additional library/ if necessary
func remapRepository(repo name.Repository, regToMapTo string, repositoryPrefix string, insecurePull bool) (name.Repository, error) {
	opts := []name.Option{name.WeakValidation}
	if insecurePull {
		opts = append(opts, name.Insecure)
	}
	if config.FF.RegistryMapPathPrefix {
		reg, err := name.NewRegistry(regToMapTo, opts...)
		if err != nil {
			return name.Repository{}, err
		}
		remapped := reg.Repo(repositoryPrefix, repo.RepositoryStr())
		_, err = name.NewRepository(remapped.RepositoryStr(), name.WeakValidation)
		if err != nil {
			return name.Repository{}, err
		}
		return remapped, nil
	} else {
		return name.NewRepository(repositoryPrefix+repo.RepositoryStr(), append(opts, name.WithDefaultRegistry(regToMapTo))...)
	}
}

func setNewRepository(ref name.Reference, newRepo name.Repository) name.Reference {
	switch r := ref.(type) {
	case name.Tag:
		r.Repository = newRepo
		return r
	case name.Digest:
		r.Repository = newRepo
		return r
	default:
		return ref
	}
}

func setNewRegistry(ref name.Reference, newReg name.Registry) name.Reference {
	switch r := ref.(type) {
	case name.Tag:
		r.Registry = newReg
		return r
	case name.Digest:
		r.Registry = newReg
		return r
	default:
		return ref
	}
}

func remoteOptions(registryName string, opts config.RegistryOptions, customPlatform string) (http.RoundTripper, []remote.Option) {
	tr, err := util.MakeTransport(opts, registryName)
	// The MakeTransport function will only return errors if there was a problem
	// with registry certificates (Verification or mTLS)
	if err != nil {
		logrus.Fatalf("Unable to setup transport for registry %q: %v", customPlatform, err)
	}

	// The platform value has previously been validated.
	platform, err := v1.ParsePlatform(customPlatform)
	if err != nil {
		logrus.Fatalf("Invalid platform %q: %v", customPlatform, err)
	}

	remoteOpts := []remote.Option{remote.WithTransport(tr), remote.WithAuthFromKeychain(creds.GetKeychain(&opts)), remote.WithPlatform(*platform)}

	if config.FF.PoolRegistryConnections {
		reuse, err := util.ReusePuller(tr, remoteOpts...)
		if err != nil {
			logrus.Fatalf("Unable to setup puller for registry %q: %v", registryName, err)
		}
		remoteOpts = append(remoteOpts, reuse...)
	}
	return tr, remoteOpts
}

// Parse the registry mapping
// example: regMapping = "registry.example.com/subdir1/subdir2" will return registry.example.com and subdir1/subdir2/
func parseRegistryMapping(regMapping string) (string, string) {
	// Split the registry mapping by first slash
	regURL, repositoryPrefix, _ := strings.Cut(regMapping, "/")

	// Normalize with a trailing slash if not empty
	if repositoryPrefix != "" && !strings.HasSuffix(repositoryPrefix, "/") {
		repositoryPrefix = repositoryPrefix + "/"
	}

	return regURL, repositoryPrefix
}
