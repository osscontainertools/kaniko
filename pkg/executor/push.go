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

package executor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/partial"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/cache"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	"github.com/osscontainertools/kaniko/pkg/creds"
	"github.com/osscontainertools/kaniko/pkg/mounts"
	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/osscontainertools/kaniko/pkg/version"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"
)

type withUserAgent struct {
	t http.RoundTripper
}

// for testing
var (
	newRetry          = transport.NewRetry
	DummyDestinations = []string{DummyDestination}
)

const (
	UpstreamClientUaKey = "UPSTREAM_CLIENT_TYPE"
	DummyDestination    = "docker.io/unset-repo/unset-image-name"
)

const minUploadWindow = 1 << 20

// known tag immutability errors
var errTagImmutable = []string{
	// https://cloud.google.com/artifact-registry/docs/docker/troubleshoot#push
	"The repository has enabled tag immutability",
	// https://docs.aws.amazon.com/AmazonECR/latest/userguide/image-tag-mutability.html
	"cannot be overwritten because the tag is immutable",
}

func (w *withUserAgent) RoundTrip(r *http.Request) (*http.Response, error) {
	ua := []string{"kaniko/" + version.Version()}
	if upstream := os.Getenv(UpstreamClientUaKey); upstream != "" {
		ua = append(ua, upstream)
	}
	r.Header.Set("User-Agent", strings.Join(ua, ","))
	return w.t.RoundTrip(r)
}

// for testing
var (
	checkRemotePushPermission = remote.CheckPushPermission
)

// CheckPushPermissions checks that the configured credentials can be used to
// push to every specified destination. It returns the registries that should be
// pushed to over HTTP/1.1, as they grant too small an HTTP/2 upload window.
func CheckPushPermissions(opts *config.KanikoOptions) ([]string, error) {
	targets := opts.Destinations
	// cache repositories only warn, unless they are also an image destination
	cacheTo := map[string]bool{}
	cacheFrom := map[string]bool{}
	if opts.SkipPushPermissionCheck {
		targets = []string{}
	} else if opts.NoPush {
		// When no push is set, we want to check permissions for the cache repos
		// instead of the destinations
		targets = []string{}
		for _, repo := range opts.CacheTo {
			// no need to check push permissions if we're just writing to disk
			if !isOCILayout(repo) {
				targets = append(targets, repo)
				if config.FF.ProbeCredentials {
					cacheTo[repo] = true
				}
			}
		}
	}

	if config.FF.ProbeCredentials && !opts.SkipPushPermissionCheck {
		targets = slices.Clip(targets)
		for _, repo := range opts.CacheTo {
			if !isOCILayout(repo) && !slices.Contains(targets, repo) {
				if opts.NoPush {
					// under --no-push the cache-to repositories are already targets from above
					assert.Unreachable("cache-to repository %s is not a target under --no-push", repo)
				}
				targets = append(targets, repo)
				cacheTo[repo] = true
			}
		}
		for _, repo := range opts.CacheFrom {
			if !isOCILayout(repo) && !slices.Contains(targets, repo) {
				targets = append(targets, repo)
				cacheFrom[repo] = true
			}
		}
	}

	checked := map[string]bool{}
	pending := []func() error{}
	for _, destination := range targets {
		destRef, err := name.NewTag(destination, name.WeakValidation)
		if err != nil {
			return nil, fmt.Errorf("getting tag for destination: %w", err)
		}
		if checked[destRef.Context().String()] {
			continue
		}

		registryName := destRef.Registry.Name()
		if opts.Insecure || opts.InsecureRegistries.Contains(registryName) {
			newReg, err := name.NewRegistry(registryName, name.WeakValidation, name.Insecure)
			if err != nil {
				return nil, fmt.Errorf("getting new insecure registry: %w", err)
			}
			destRef.Registry = newReg
		}
		rt, err := util.MakeTransport(opts.RegistryOptions, registryName)
		if err != nil {
			return nil, fmt.Errorf("making transport for registry %q: %w", registryName, err)
		}
		tr := newRetry(rt)
		check := func() error {
			switch {
			case cacheFrom[destination]:
				if !creds.PinPull(&opts.RegistryOptions, destRef.Context()) {
					logrus.Warnf("no credential can pull from cache %s", destRef.Context())
				}
			case config.FF.ProbeCredentials && creds.PinPush(&opts.RegistryOptions, destRef.Context()):
			case cacheTo[destination]:
				logrus.Warnf("no credential can push to cache %s", destRef.Context())
			default:
				err := checkRemotePushPermission(destRef, creds.GetKeychain(&opts.RegistryOptions), tr)
				if err != nil {
					return fmt.Errorf("checking push permission for %q: %w", destRef, err)
				}
			}
			return nil
		}
		// without scoped certificates MakeTransport, which probes call again, appends to a pool the checks read
		if config.FF.ParallelPushCheck && config.FF.ScopedRegistryCertificates {
			pending = append(pending, check)
		} else {
			err = check()
			if err != nil {
				return nil, err
			}
		}
		checked[destRef.Context().String()] = true
	}
	checks := errgroup.Group{}
	checks.SetLimit(8)
	for _, check := range pending {
		checks.Go(check)
	}
	err := checks.Wait()
	if err != nil {
		return nil, err
	}

	var http1Registries []string
	if config.FF.ProbeUploadWindow && !opts.SkipPushPermissionCheck {
		var pushed []string
		if !opts.NoPush {
			pushed = slices.Clone(opts.Destinations)
		}
		pushed = append(pushed, opts.CacheTo...)
		probed := map[string]bool{}
		for _, repo := range pushed {
			if isOCILayout(repo) {
				continue
			}
			ref, err := name.NewTag(repo, name.WeakValidation)
			if err != nil {
				logrus.Debugf("not probing the upload window of %q: %v", repo, err)
				continue
			}
			registryName := ref.Registry.Name()
			insecure := opts.Insecure || opts.InsecureRegistries.Contains(registryName)
			if insecure || probed[registryName] || opts.HTTP1Registries.Contains(registryName) {
				continue
			}
			probed[registryName] = true
			window, err := util.ProbeUploadWindow(opts.RegistryOptions, ref.Context())
			if err != nil {
				logrus.Debugf("upload window of %s is unknown: %v", registryName, err)
				continue
			}
			logrus.Debugf("%s grants %d bytes of HTTP/2 upload window", registryName, window)
			if window < minUploadWindow {
				logrus.Warnf("%s grants only %d KiB of HTTP/2 upload window, using HTTP/1.1. If it runs behind nginx, raise client_body_buffer_size.", registryName, window/1024)
				http1Registries = append(http1Registries, registryName)
			}
		}
	}
	return http1Registries, nil
}

type Output struct {
	Image v1.Image
	Index v1.ImageIndex
	// BakeTarget is the position of the image's options in the BuildImages call
	BakeTarget int
}

func getDigest(image v1.Image) ([]byte, error) {
	digest, err := image.Digest()
	if err != nil {
		return nil, err
	}
	return []byte(digest.String()), nil
}

func writeDigestFile(path string, digestByteArray []byte) error {
	if strings.HasPrefix(path, "https://") {
		// Do a HTTP PUT to the URL; this could be a pre-signed URL to S3 or GCS or Azure
		req, err := http.NewRequest(http.MethodPut, path, bytes.NewReader(digestByteArray)) //nolint:noctx
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "text/plain")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("request failed: %s", resp.Status)
		}
		return nil
	}

	parentDir := filepath.Dir(path)
	if _, err := os.Stat(parentDir); os.IsNotExist(err) {
		if err := os.MkdirAll(parentDir, 0o700); err != nil {
			logrus.Debugf("Error creating %s, %s", parentDir, err)
			return err
		}
		logrus.Tracef("Created directory %v", parentDir)
	}
	return os.WriteFile(path, digestByteArray, 0o644)
}

// DoPush is responsible for pushing image to the destinations specified in opts.
// A dummy destination would be set when --no-push is set to true and --tar-path
// is not empty with empty --destinations.
func DoPush(out *Output, opts *config.KanikoOptions, parent trace.Span) error {
	image := out.Image
	assert.Assert("executor.push.image-nonnull", image != nil, "DoPush called with nil image")

	var digestByteArray []byte
	var builder strings.Builder

	if !opts.NoPush && len(opts.Destinations) == 0 {
		return errors.New("must provide at least one destination to push")
	}

	if opts.DigestFile != "" || opts.ImageNameDigestFile != "" || opts.ImageNameTagDigestFile != "" {
		t := timing.StartChild(parent, "Computing image digest")
		var err error
		digestByteArray, err = getDigest(image)
		t.End()
		if err != nil {
			return fmt.Errorf("error fetching digest: %w", err)
		}
	}

	if opts.DigestFile != "" {
		err := writeDigestFile(opts.DigestFile, digestByteArray)
		if err != nil {
			return fmt.Errorf("writing digest to file failed: %w", err)
		}
	}

	if opts.IndexFile != "" && out.Index != nil {
		raw, err := out.Index.RawManifest()
		if err != nil {
			return fmt.Errorf("serializing index: %w", err)
		}
		err = writeDigestFile(opts.IndexFile, raw)
		if err != nil {
			return fmt.Errorf("writing index to file failed: %w", err)
		}
	}

	if opts.OCILayoutPath != "" {
		err := writeOCILayout(image, out.Index, opts.OCILayoutPath, parent)
		if err != nil {
			return err
		}
	}

	if opts.NoPush && len(opts.Destinations) == 0 {
		if opts.TarPath != "" {
			setDummyDestinations(opts)
		}
	}

	destRefs := []name.Tag{}
	for _, destination := range opts.Destinations {
		destRef, err := name.NewTag(destination, name.WeakValidation)
		if err != nil {
			return fmt.Errorf("getting tag for destination: %w", err)
		}
		if opts.ImageNameDigestFile != "" || opts.ImageNameTagDigestFile != "" {
			tag := ""
			if opts.ImageNameTagDigestFile != "" && destRef.TagStr() != "" {
				tag = ":" + destRef.TagStr()
			}
			imageName := []byte(destRef.Repository.Name() + tag + "@")
			builder.Write(append(imageName, digestByteArray...))
			builder.WriteString("\n")
		}
		destRefs = append(destRefs, destRef)
	}

	if opts.ImageNameDigestFile != "" {
		err := writeDigestFile(opts.ImageNameDigestFile, []byte(builder.String()))
		if err != nil {
			return fmt.Errorf("writing image name with digest to file failed: %w", err)
		}
	}

	if opts.ImageNameTagDigestFile != "" {
		err := writeDigestFile(opts.ImageNameTagDigestFile, []byte(builder.String()))
		if err != nil {
			return fmt.Errorf("writing image name with image tag and digest to file failed: %w", err)
		}
	}

	if opts.TarPath != "" {
		tagToImage := map[name.Tag]v1.Image{}

		for _, destRef := range destRefs {
			tagToImage[destRef] = image
		}
		t := timing.StartChild(parent, "Writing image tarball")
		err := tarball.MultiWriteToFile(opts.TarPath, tagToImage)
		t.End()
		if err != nil {
			return fmt.Errorf("writing tarball to file failed: %w", err)
		}
	}

	if opts.NoPush {
		logrus.Info("Skipping push to container registry due to --no-push flag")
		return nil
	}

	err := pushToRegistries(image, out.Index, destRefs, opts, parent)
	if err != nil {
		return err
	}
	return writeImageOutputs(image, destRefs)
}

func pushToRegistries(image v1.Image, index v1.ImageIndex, destRefs []name.Tag, opts *config.KanikoOptions, parent trace.Span) error {
	endPush := func() {}
	defer func() { endPush() }()
	// continue pushing unless an error occurs
	for _, destRef := range destRefs {
		endPush()
		pushSpan := timing.StartChild(parent, "Pushing image")
		pushSpan.SetAttributes(attribute.String("kaniko.push.destination", destRef.String()))
		endPush = func() { pushSpan.End() }
		registryName := destRef.Registry.Name()
		if opts.Insecure || opts.InsecureRegistries.Contains(registryName) {
			newReg, err := name.NewRegistry(registryName, name.WeakValidation, name.Insecure)
			if err != nil {
				return fmt.Errorf("getting new insecure registry: %w", err)
			}
			destRef.Registry = newReg
		}

		keychain := creds.GetKeychain(&opts.RegistryOptions)

		localRt, err := util.MakeTransport(opts.RegistryOptions, registryName)
		if err != nil {
			return fmt.Errorf("making transport for registry %q: %w", registryName, err)
		}
		tr := newRetry(localRt)
		rt := &withUserAgent{t: tr}

		writeOptions := func() ([]remote.Option, error) {
			pushAuth, err := keychain.Resolve(destRef.Context())
			if err != nil {
				return nil, fmt.Errorf("resolving pushAuth: %w", err)
			}
			out := []remote.Option{remote.WithAuth(pushAuth), remote.WithTransport(rt)}
			if !config.FF.PoolRegistryConnections {
				return out, nil
			}

			// the pooled pusher takes the keychain, not pushAuth: remote.Push writes
			// every repository with the options the pusher was built from
			reuse, err := util.ReusePusher(localRt, remote.WithAuthFromKeychain(keychain), remote.WithTransport(rt))
			if err != nil {
				return nil, fmt.Errorf("making pusher for registry %q: %w", registryName, err)
			}
			return append(out, reuse...), nil
		}

		writeOpts, err := writeOptions()
		if err != nil {
			return err
		}

		logrus.Infof("Pushing image to %s", destRef.String())
		target := remote.Taggable(image)
		if index != nil {
			target = index
		}
		pushTarget := target
		switch {
		case config.FF.CrossRepoMount && index != nil:
			pushTarget = mounts.MountableIndex(index, destRef.RegistryStr())
		case config.FF.CrossRepoMount:
			pushTarget = mounts.MountableImage(image, destRef.RegistryStr())
		}

		retryFunc := func() error {
			dig, err := partial.Digest(target)
			if err != nil {
				return err
			}
			digest := destRef.Context().Digest(dig.String())
			err = remote.Push(destRef, pushTarget, writeOpts...)
			if err != nil && config.FF.CrossRepoMount {
				logrus.Debugf("Cross-repository mount failed; retrying plain blob upload: %v", err)
				err = remote.Push(destRef, target, writeOpts...)
			}
			if err != nil && (!config.FF.PoolRegistryConnections || util.DropPooledOnAuth(localRt, err)) {
				rebuilt, rerr := writeOptions()
				if rerr == nil {
					writeOpts = rebuilt
				}
			}
			if err != nil {
				if !opts.PushIgnoreImmutableTagErrors {
					return err
				}

				// check for known "tag immutable" errors
				errStr := err.Error()
				for _, candidate := range errTagImmutable {
					if strings.Contains(errStr, candidate) {
						logrus.Infof("Immutable tag error ignored for %s", digest)
						return nil
					}
				}
				return err
			}
			logrus.Infof("Pushed %s", digest)
			// pushLayerToCache funnels through here, so cache entries land here too.
			if config.FF.CrossRepoMount {
				mounts.RecordImage(image, destRef.Context())
			}
			return nil
		}

		if err := util.Retry(retryFunc, opts.PushRetry, 1000); err != nil {
			return fmt.Errorf("failed to push to destination %s: %w", destRef, err)
		}
	}
	endPush()
	return nil
}

func writeOCILayout(image v1.Image, index v1.ImageIndex, layoutPath string, parent trace.Span) error {
	t := timing.StartChild(parent, "Writing OCI layout")
	defer t.End()
	path, err := layout.Write(layoutPath, empty.Index)
	if err != nil {
		return fmt.Errorf("writing empty layout: %w", err)
	}
	if index != nil {
		err = path.AppendIndex(index)
	} else {
		err = path.AppendImage(image)
	}
	if err != nil {
		return fmt.Errorf("appending image: %w", err)
	}
	return nil
}

func pushCacheImage(image v1.Image, dest string, opts *config.KanikoOptions, parent trace.Span) error {
	if isOCILayout(dest) {
		return writeOCILayout(image, nil, strings.TrimPrefix(dest, "oci:"), parent)
	}
	destRef, err := name.NewTag(dest, name.WeakValidation)
	if err != nil {
		return fmt.Errorf("getting tag for destination: %w", err)
	}
	return pushToRegistries(image, nil, []name.Tag{destRef}, opts, parent)
}

func writeImageOutputs(image v1.Image, destRefs []name.Tag) error {
	dir := os.Getenv("BUILDER_OUTPUT")
	if dir == "" {
		return nil
	}
	f, err := os.Create(filepath.Join(dir, "images"))
	if err != nil {
		return err
	}
	defer f.Close()

	d, err := image.Digest()
	if err != nil {
		return err
	}

	type imageOutput struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
	}
	for _, r := range destRefs {
		if err := json.NewEncoder(f).Encode(imageOutput{
			Name:   r.String(),
			Digest: d.String(),
		}); err != nil {
			return err
		}
	}
	return nil
}

// pushLayerToCache pushes layer (tagged with cacheKey) to every cache in opts.CacheTo
func pushLayerToCache(opts *config.KanikoOptions, cacheKey string, tarPath string, snapshot v1.Layer, createdBy string, parent trace.Span) error {
	t := timing.StartChild(parent, "Pushing cached layer")
	defer t.End()
	empty, err := cacheLayerImage(opts, tarPath, snapshot, createdBy)
	if err != nil {
		return err
	}
	var errs []error
	for _, repo := range opts.CacheTo {
		cache := cache.Ref(repo, cacheKey)
		logrus.Infof("Pushing layer %s to cache now", cache)
		if config.FF.IsolateCachePush {
			errs = append(errs, pushCacheImage(empty, cache, opts, t))
		} else {
			cacheOpts := *opts
			cacheOpts.TarPath = "" // tarPath doesn't make sense for Docker layers
			cacheOpts.NoPush = false
			cacheOpts.Destinations = []string{cache}
			cacheOpts.InsecureRegistries = opts.InsecureRegistries
			cacheOpts.SkipTLSVerifyRegistries = opts.SkipTLSVerifyRegistries
			if isOCILayout(cache) {
				cacheOpts.OCILayoutPath = strings.TrimPrefix(cache, "oci:")
				cacheOpts.NoPush = true
			}
			errs = append(errs, DoPush(&Output{Image: empty}, &cacheOpts, t))
		}
	}
	return errors.Join(errs...)
}

func cacheLayerImage(opts *config.KanikoOptions, tarPath string, snapshot v1.Layer, createdBy string) (v1.Image, error) {
	mediaType := types.DockerLayer
	var layerOpts []tarball.LayerOption
	if opts.CompressedCaching {
		layerOpts = append(layerOpts, tarball.WithCompressedCaching)
	}

	if opts.CompressionLevelSet {
		layerOpts = append(layerOpts, tarball.WithCompressionLevel(opts.CompressionLevel))
	}

	switch opts.Compression {
	case config.ZStd:
		mediaType = types.OCILayerZStd
		layerOpts = append(layerOpts, tarball.WithCompression("zstd"), tarball.WithMediaType(mediaType))

	case config.GZip:
		// layer already gzipped by default
	}

	var layer v1.Layer
	var err error
	if config.FF.ReuseSnapshotLayer && snapshot != nil {
		snapshotMediaType, err := snapshot.MediaType()
		if err != nil {
			return nil, err
		}
		if (snapshotMediaType == types.OCILayerZStd) == (mediaType == types.OCILayerZStd) {
			layer = relabeledLayer{Layer: snapshot, mediaType: mediaType}
		}
	}
	if layer == nil {
		layer, err = tarball.LayerFromFile(tarPath, layerOpts...)
		if err != nil {
			return nil, err
		}
	}

	empty := empty.Image
	empty, err = mutate.CreatedAt(empty, v1.Time{Time: time.Now()})
	if err != nil {
		return nil, fmt.Errorf("setting empty image created time: %w", err)
	}

	empty, err = mutate.Append(empty,
		mutate.Addendum{
			Layer: layer,
			History: v1.History{
				Author:    constants.Author,
				CreatedBy: createdBy,
			},
		},
	)
	if err != nil {
		return nil, fmt.Errorf("appending layer onto empty image: %w", err)
	}
	return empty, nil
}

const cachePointerLabel = "kaniko.cache.pointer-target"

// pushCachePointer pushes a lightweight pointer entry under inferredKey that records
// the content-addressed contentKey. On a subsequent build, resolving the pointer via
// resolveCachePointer gives the contentKey so the cache chain can be continued correctly.
func pushCachePointer(opts *config.KanikoOptions, inferredKey, contentKey string, parent trace.Span) error {
	t := timing.StartChild(parent, "Pushing cache pointer")
	defer t.End()
	cf := &v1.ConfigFile{}
	cf.Created = v1.Time{Time: time.Now()}
	cf.Config.Labels = map[string]string{cachePointerLabel: contentKey}
	img, err := mutate.ConfigFile(empty.Image, cf)
	if err != nil {
		return fmt.Errorf("building pointer image: %w", err)
	}

	var errs []error
	for _, repo := range opts.CacheTo {
		dest := cache.Ref(repo, inferredKey)
		logrus.Infof("Pushing cache pointer %v -> %v", dest, contentKey)
		if config.FF.IsolateCachePush {
			errs = append(errs, pushCacheImage(img, dest, opts, t))
		} else {
			cacheOpts := *opts
			cacheOpts.TarPath = ""
			cacheOpts.NoPush = false
			cacheOpts.Destinations = []string{dest}
			cacheOpts.InsecureRegistries = opts.InsecureRegistries
			cacheOpts.SkipTLSVerifyRegistries = opts.SkipTLSVerifyRegistries
			if isOCILayout(dest) {
				cacheOpts.OCILayoutPath = strings.TrimPrefix(dest, "oci:")
				cacheOpts.NoPush = true
			}
			errs = append(errs, DoPush(&Output{Image: img}, &cacheOpts, t))
		}
	}
	return errors.Join(errs...)
}

// resolveCachePointer checks whether img is a pointer entry pushed by pushCachePointer
// and returns the target content key. Returns ("", false) for regular layer images.
func resolveCachePointer(img v1.Image) (string, bool) {
	cf, err := img.ConfigFile()
	if err != nil || cf.Config.Labels == nil {
		return "", false
	}
	target, ok := cf.Config.Labels[cachePointerLabel]
	return target, ok
}

// setDummyDestinations sets the dummy destinations required to generate new
// tag names for tarPath in DoPush.
func setDummyDestinations(opts *config.KanikoOptions) {
	opts.Destinations = DummyDestinations
}
