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
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/partial"
	ggcrremote "github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/moby/buildkit/frontend/dockerfile/command"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/opencontainers/go-digest"
	"github.com/osscontainertools/kaniko/pkg/addcache"
	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/buildenv"
	"github.com/osscontainertools/kaniko/pkg/cache"
	"github.com/osscontainertools/kaniko/pkg/commands"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/hint"
	image_util "github.com/osscontainertools/kaniko/pkg/image"
	"github.com/osscontainertools/kaniko/pkg/image/remote"
	"github.com/osscontainertools/kaniko/pkg/mounts"
	"github.com/osscontainertools/kaniko/pkg/provenance"
	"github.com/osscontainertools/kaniko/pkg/snapshot"
	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/osscontainertools/kaniko/pkg/tracing"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
	"golang.org/x/sync/errgroup"
)

// for testing
var (
	initializeConfig             = initConfig
	getFSFromImage               = util.GetFSFromImage
	mkdirPermissions os.FileMode = 0o755
	pushCache                    = pushLayerToCache
	pushPointer                  = pushCachePointer
	NewLayerCache                = newLayerCacheImpl
)

var deferredCachePushes errgroup.Group

type snapShotter interface {
	Init() error
	TakeSnapshotFS() (string, []string, []string, error)
	TakeSnapshot([]string, bool) (string, []string, []string, error)
	TakeSnapshotDeleted([]string, map[string]struct{}) (string, []string, []string, error)
	Unchanged([]string) []string
	RemovedLater() map[string][]string
	MetadataRewritten([]string) map[string]snapshot.Rewritten
	TrackLayer([]string, []string) error
	Reset()
	Invalidate()
	Synced() bool
}

// stageBuilder contains all fields necessary to build one stage of a Dockerfile
type stageBuilder struct {
	index           int
	bakeTarget      int
	final           bool
	image           v1.Image
	mixedBase       bool
	cf              *v1.ConfigFile
	baseImageDigest string
	platformKey     string
	cmds            []commands.DockerCommand
	lines           []int // source line per command, aligned with cmds
	args            *dockerfile.BuildArgs
	span            trace.Span
	stageNames      map[int]string
	plannedUnpack   *bool
	layerActions    map[int]layerAction
	push            bool
	saveStage       bool
	test            bool
	unpackedByTest  bool
	dirtyFS         bool
	inheritFS       bool
	// zero unless the stage's layers are hinted for --reproducible
	reproducibleSince time.Time
}

type layerAction int

const (
	layerStore layerAction = iota + 1
	layerLoad
)

type stageCacheInfo struct {
	redirectKeys []string
	redirectHits []bool
	cacheKeys    []string
	cacheHits    []bool
}

// mz334: memoizedLayerCache pins retrieved layers in memory so the build pass resolves
// a key to the same layer precompute did, since elimination is irreversible and
// a stage dropped as cached cannot be rebuilt if a later lookup misses.
type memoizedLayerCache struct {
	inner  cache.LayerCache
	images map[string]v1.Image
}

func newMemoizedLayerCache(inner cache.LayerCache) *memoizedLayerCache {
	return &memoizedLayerCache{inner: inner, images: map[string]v1.Image{}}
}

func (m *memoizedLayerCache) RetrieveLayer(key string) (v1.Image, error) {
	img, err := m.probe(key)
	if err != nil {
		return nil, err
	}
	m.images[key] = img
	return img, nil
}

// probe leaves m.images untouched, a layer stored there counts as precomputed.
func (m *memoizedLayerCache) probe(key string) (v1.Image, error) {
	img, ok := m.images[key]
	if ok {
		return img, nil
	}
	t := timing.Start("Looking up cached layer")
	img, err := m.inner.RetrieveLayer(key)
	t.SetAttributes(attribute.Bool("kaniko.cache.hit", err == nil))
	t.End()
	if err != nil {
		return nil, err
	}
	return img, nil
}

func (m *memoizedLayerCache) has(key string) bool {
	_, ok := m.images[key]
	return ok
}

func mergeStageCacheInfo(base *stageCacheInfo, baseCmds []instructions.Command, child *stageCacheInfo) *stageCacheInfo {
	merged := &stageCacheInfo{}
	for j, c := range baseCmds {
		_, isOnbuild := c.(*instructions.OnbuildCommand)
		if !isOnbuild {
			merged.redirectKeys = append(merged.redirectKeys, base.redirectKeys[j])
			merged.redirectHits = append(merged.redirectHits, base.redirectHits[j])
			merged.cacheKeys = append(merged.cacheKeys, base.cacheKeys[j])
			merged.cacheHits = append(merged.cacheHits, base.cacheHits[j])
		}
	}
	merged.redirectKeys = append(merged.redirectKeys, child.redirectKeys...)
	merged.redirectHits = append(merged.redirectHits, child.redirectHits...)
	merged.cacheKeys = append(merged.cacheKeys, child.cacheKeys...)
	merged.cacheHits = append(merged.cacheHits, child.cacheHits...)
	return merged
}

func commandHash(stage int, cmd string) string {
	sum := sha256.Sum256([]byte(strconv.Itoa(stage) + "|" + cmd))
	return hex.EncodeToString(sum[:])
}

func commandLine(cmd instructions.Command) int {
	loc := cmd.Location()
	if len(loc) == 0 {
		return 0
	}
	return loc[0].Start.Line
}

func makeSnapshotter(opts *config.KanikoOptions) (*snapshot.Snapshotter, error) {
	hasher, err := getHasher(opts.SnapshotMode)
	if err != nil {
		return nil, err
	}
	l := snapshot.NewLayeredMap(hasher)
	return snapshot.NewSnapshotter(l, config.RootDir, opts.SnapshotHashWorkers), nil
}

// newStageBuilder returns a new type stageBuilder which contains all the information required to build the stage
func newStageBuilder(sourceImage v1.Image, args *dockerfile.BuildArgs, opts *config.KanikoOptions, stage config.KanikoStage, fileContext util.FileContext) (*stageBuilder, error) {
	_opts := *opts
	if !stage.Push {
		_opts.Labels = []string{}
	}
	sourceImage, err := applyImageFormat(sourceImage, opts.ImageFormat)
	if err != nil {
		return nil, err
	}
	outMediaType, err := sourceImage.MediaType()
	if err != nil {
		return nil, err
	}
	if extractMediaTypeVendor(outMediaType) != types.OCIVendorPrefix && opts.Compression == config.ZStd {
		logrus.Warn("ignoring --compression=zstd, the Docker schema2 output format has no zstd layer media type, use --image-format=oci for zstd layers")
	}
	imageConfig, err := initializeConfig(sourceImage, &_opts, stage.Reset)
	if err != nil {
		return nil, err
	}

	man, err := sourceImage.Manifest()
	if err != nil {
		return nil, err
	}

	cf, err := sourceImage.ConfigFile()
	if err != nil {
		return nil, err
	}
	cfg := *cf
	cfg.Created = v1.Time{}
	cfg.Config.Labels = map[string]string{}
	keyImage := sourceImage
	if config.FF.FormatIndependentCacheKey {
		// OCI, because docker schema2 cannot represent zstd layers
		keyImage, err = image_util.WithMediaType(sourceImage, types.OCIManifestSchema1)
		if err != nil {
			return nil, err
		}
	}
	sourceImageReproducible, err := mutate.ConfigFile(keyImage, &cfg)
	if err != nil {
		return nil, err
	}

	digest, err := sourceImageReproducible.Digest()
	if err != nil {
		return nil, err
	}
	platformKey := runtime.GOOS + "/" + runtime.GOARCH
	if stage.Platform != "" {
		parsed, err := v1.ParsePlatform(stage.Platform)
		if err != nil {
			return nil, fmt.Errorf("invalid platform %q: %w", stage.Platform, err)
		}
		platformKey = parsed.String()
	}
	s := &stageBuilder{
		index:           stage.Index,
		bakeTarget:      stage.BakeTarget,
		final:           stage.Final,
		image:           sourceImage,
		mixedBase:       image_util.MixesMediaTypes(man),
		cf:              imageConfig,
		baseImageDigest: digest.String(),
		platformKey:     platformKey,
		args:            args.Clone(),
		push:            stage.Push,
		saveStage:       stage.SaveStage,
		test:            stage.Test,
		unpackedByTest:  stage.UnpackedByTest,
	}

	addCacheDir := ""
	if opts.Cache {
		addCacheDir = opts.CacheDir
	}
	useNewRun := opts.RunV2 && layersRead(stage.SaveStage, stage.Final, stage.Push, stage.Test, stage.UnpackedByTest, opts)
	for _, cmd := range stage.Commands {
		command, err := commands.GetCommand(cmd, fileContext, opts.Secrets, useNewRun, opts.CacheCopyLayers, opts.CacheRunLayers, addCacheDir)
		if err != nil {
			return nil, err
		}
		s.cmds = append(s.cmds, command)
		s.lines = append(s.lines, commandLine(cmd))
	}
	s.args.AddMetaArgs(stage.MetaArgs)
	return s, nil
}

func newTestStageBuilder(sourceImage v1.Image, args *dockerfile.BuildArgs, opts *config.KanikoOptions, stage config.KanikoStage, fileContext util.FileContext) (*stageBuilder, error) {
	testOpts := testStageOptions(opts)
	testOpts.Labels = []string{}
	imageConfig, err := initializeConfig(sourceImage, testOpts, stage.Reset)
	if err != nil {
		return nil, err
	}
	s := &stageBuilder{
		index:      stage.Index,
		bakeTarget: stage.BakeTarget,
		final:      stage.Final,
		image:      sourceImage,
		cf:         imageConfig,
		args:       args.Clone(),
		test:       true,
	}
	for _, cmd := range stage.Commands {
		command, err := commands.GetCommand(cmd, fileContext, testOpts.Secrets, false, false, false, "")
		if err != nil {
			return nil, err
		}
		s.cmds = append(s.cmds, command)
		s.lines = append(s.lines, commandLine(cmd))
	}
	s.args.AddMetaArgs(stage.MetaArgs)
	return s, nil
}

func resetConfig(cfg *v1.Config, keys []string) {
	for _, key := range keys {
		switch key {
		case command.Cmd:
			cfg.Cmd = nil
		case command.Entrypoint:
			cfg.Entrypoint = nil
		case command.Env:
			cfg.Env = slices.Clone(constants.ScratchEnvVars)
		case command.Expose:
			cfg.ExposedPorts = nil
		case command.Healthcheck:
			cfg.Healthcheck = nil
		case command.Label:
			cfg.Labels = nil
		case command.Onbuild:
			cfg.OnBuild = nil
		case command.Shell:
			cfg.Shell = nil
		case command.StopSignal:
			cfg.StopSignal = ""
		case command.User:
			cfg.User = ""
		case command.Volume:
			cfg.Volumes = nil
		case command.Workdir:
			cfg.WorkingDir = ""
		default:
			assert.Unreachable("unknown FROM --reset key %q", key)
		}
	}
	if len(keys) > 0 && len(cfg.Cmd) == 0 && len(cfg.Entrypoint) == 0 {
		cfg.ArgsEscaped = false
	}
}

func resetArgs(stage config.KanikoStage, args *dockerfile.BuildArgs, env []string) *dockerfile.BuildArgs {
	if !stage.BaseImageStoredLocally || !slices.Contains(stage.Reset, command.Env) {
		return args
	}
	args = args.Clone()
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		args.RemoveArg(key)
	}
	return args
}

func initConfig(img partial.WithConfigFile, opts *config.KanikoOptions, reset []string) (*v1.ConfigFile, error) {
	imageConfig, err := img.ConfigFile()
	if err != nil {
		return nil, err
	}

	resetConfig(&imageConfig.Config, reset)
	if imageConfig.Config.Env == nil {
		imageConfig.Config.Env = slices.Clone(constants.ScratchEnvVars)
	}
	// Blank out the Onbuild command list for this image
	imageConfig.Config.OnBuild = nil

	if opts == nil {
		return imageConfig, nil
	}

	if l := len(opts.Labels); l > 0 {
		if imageConfig.Config.Labels == nil {
			imageConfig.Config.Labels = make(map[string]string)
		}
		for _, label := range opts.Labels {
			parts := strings.SplitN(label, "=", 2)
			if len(parts) != 2 {
				return nil, fmt.Errorf("labels must be of the form key=value, got %s", label)
			}

			imageConfig.Config.Labels[parts[0]] = parts[1]
		}
	}

	assert.Assert("executor.initconfig.env-nonnull", imageConfig.Config.Env != nil, "initConfig: Env must be non-nil on return")
	return imageConfig, nil
}

func newLayerCacheImpl(opts *config.KanikoOptions) cache.LayerCache {
	sources := make(cache.Sources, 0, len(opts.CacheFrom))
	for _, repo := range opts.CacheFrom {
		if isOCILayout(repo) {
			sources = append(sources, &cache.LayoutCache{Opts: opts, Repo: repo})
		} else {
			sources = append(sources, &cache.RegistryCache{Opts: opts, Repo: repo})
		}
	}
	return sources
}

func isOCILayout(path string) bool {
	return strings.HasPrefix(path, "oci:")
}

func crossStageCacheKey(command commands.DockerCommand, stageFinalCacheKeys map[int]string, externalImageDigests map[string]string) (string, bool) {
	copyCmd, ok := commands.CastAbstractCopyCommand(command)
	if !ok || copyCmd.From() == "" {
		return "", false
	}
	fromIdx, err := strconv.Atoi(copyCmd.From())
	if err != nil {
		digest, ok := externalImageDigests[copyCmd.From()]
		return digest, ok
	}
	cacheKey, ok := stageFinalCacheKeys[fromIdx]
	return cacheKey, ok
}

func mountCacheKeys(command commands.DockerCommand, stageFinalCacheKeys map[int]string, externalImageDigests map[string]string) ([]string, bool) {
	var keys []string
	for _, from := range commands.MountSources(command) {
		key, ok := externalImageDigests[from]
		fromIdx, err := strconv.Atoi(from)
		if err == nil {
			key, ok = stageFinalCacheKeys[fromIdx]
		}
		if !ok {
			return nil, false
		}
		keys = append(keys, key)
	}
	return keys, true
}

func populateCompositeKey(command commands.DockerCommand, files []string, compositeKey CompositeCache, args *dockerfile.BuildArgs, env []string, fileContext util.FileContext, stageFinalCacheKeys map[int]string, externalImageDigests map[string]string) (CompositeCache, error) {
	assert.Assert("executor.compositekey.mutual-exclusion", files == nil || stageFinalCacheKeys == nil, "populateCompositeKey: files and stageFinalCacheKeys are mutually exclusive")
	assert.Assert("executor.compositekey.command-nonnull", command != nil, "populateCompositeKey called with nil command")
	// First replace all the environment variables or args in the command
	replacementEnvs := args.ReplacementEnvs(env)
	// The sort order of `replacementEnvs` is basically undefined, sort it
	// so we can ensure a stable cache key.
	sort.Strings(replacementEnvs)
	// Use the special argument "|#" at the start of the args array. This will
	// avoid conflicts with any RUN command since commands can not
	// start with | (vertical bar). The "#" (number of build envs) is there to
	// help ensure proper cache matches.

	if command.IsArgsEnvsRequiredInCache() {
		if len(replacementEnvs) > 0 {
			compositeKey.AddKey(fmt.Sprintf("|%d", len(replacementEnvs)))
			compositeKey.AddKey(replacementEnvs...)
		}
	}

	// Add the next command to the cache key.
	keyString := command.String()
	resolver, ok := command.(commands.CacheKeyResolver)
	if ok && config.FF.ResolveCacheKey {
		resolved, err := resolver.CacheKey(replacementEnvs)
		if err != nil {
			return compositeKey, fmt.Errorf("resolving cache key: %w", err)
		}
		keyString = resolved
	}
	compositeKey.AddKey(keyString)

	if stageFinalCacheKeys != nil {
		// mz334: COPY --from shortcut — use the source stage's cache key or the external image digest instead of hashing files.
		cacheKey, ok := crossStageCacheKey(command, stageFinalCacheKeys, externalImageDigests)
		if ok {
			compositeKey.AddKey(cacheKey)
			return compositeKey, nil
		}
		return compositeKey, fmt.Errorf("shortcut key not found")
	} else if files != nil {
		if len(files) > 0 {
			t := timing.Start("Hashing context files")
			t.SetAttributes(attribute.Int("kaniko.files", len(files)))
			defer t.End()
		}
		hashContext := fileContext
		copyCmd, ok := commands.CastAbstractCopyCommand(command)
		if ok && copyCmd.From() != "" && config.FF.CopyFromSkipDockerignore {
			// mz762: the root stays, hashDir keys relative to it, so only keys where a pattern matched change
			hashContext = util.FileContext{Root: fileContext.Root}
		}
		for _, f := range files {
			if err := compositeKey.AddPath(f, hashContext); err != nil {
				return compositeKey, err
			}
		}
		return compositeKey, nil
	}

	assert.Unreachable("populateCompositeKey: both files and stageFinalCacheKeys are nil")
	return compositeKey, nil
}

// advanceChain moves the chain past a command. An ordinary key already is the
// extended chain, an independent one was built apart and is spliced in by hash.
func advanceChain(chain, layerKey CompositeCache, independent bool) (CompositeCache, string, error) {
	ck, err := layerKey.Hash()
	if err != nil {
		return chain, "", fmt.Errorf("failed to hash composite key: %w", err)
	}
	if independent {
		chain.AddKey(ck)
	} else {
		chain = layerKey
	}
	return chain, ck, nil
}

func redirectCacheKey(inferredKey CompositeCache, layerCache cache.LayerCache) (*CompositeCache, error) {
	inferredCk, err := inferredKey.Hash()
	if err != nil {
		return nil, err
	}
	ptrImg, err := layerCache.RetrieveLayer(inferredCk)
	if err != nil {
		logrus.Debugf("Failed to retrieve pointer: %s", err)
		logrus.Debugf("Key missing was: %s", inferredKey.Key())
		return nil, nil
	}
	rawKey, ok := resolveCachePointer(ptrImg)
	if !ok {
		return nil, fmt.Errorf("failed resolving cache pointer")
	}
	return ResumeCompositeCache(rawKey), nil
}

func (s *stageBuilder) optimize(compositeKeyPtr *CompositeCache, cfg v1.Config, args *dockerfile.BuildArgs, opts *config.KanikoOptions, fileContext util.FileContext, layerCache cache.LayerCache, stageFinalCacheKeys map[int]string, externalImageDigests map[string]string, hasContext bool) (string, *stageCacheInfo, v1.Config, error) {
	keyValid := compositeKeyPtr != nil
	if hasContext {
		assert.Assert("executor.optimize.keyValid", keyValid, "optimize: key must be valid")
	}
	ci := &stageCacheInfo{
		redirectKeys: make([]string, len(s.cmds)),
		redirectHits: make([]bool, len(s.cmds)),
		cacheKeys:    make([]string, len(s.cmds)),
		cacheHits:    make([]bool, len(s.cmds)),
	}
	var compositeKey CompositeCache
	if keyValid {
		compositeKey = *compositeKeyPtr
	}

	type cacheLookup struct {
		index          int
		command        commands.DockerCommand
		layerKey       CompositeCache
		ck             string
		independentKey bool
		precomputed    bool
	}
	var lookups []cacheLookup
	finalCacheKey := ""
	if keyValid {
		hash, err := compositeKey.Hash()
		if err != nil {
			return "", ci, v1.Config{}, err
		}
		finalCacheKey = hash
	}
	cmdCountBeforeOptimize := len(s.cmds)
	// Possibly replace commands with their cached implementations.
	// We walk through all the commands, running any commands that only operate on metadata.
	// We throw the metadata away after, but we need it to properly track command dependencies
	// for things like COPY ${FOO} or RUN commands that use environment variables.
	for i, command := range s.cmds {
		if command == nil {
			continue
		}
		if workdirCmd, ok := command.(*commands.WorkdirCommand); ok {
			// only safe because the WORKDIR cache key does not read the working dir
			err := workdirCmd.ApplyMetadata(&cfg, args)
			if err != nil {
				return "", ci, v1.Config{}, err
			}
		}
		if opts.Cache && keyValid {
			// mz334: cross-stage copies key off the inferred pointer first, the
			// source files do not exist during precompute or after elimination.
			copyCmd, isCopy := commands.CastAbstractCopyCommand(command)
			crossStageCopy := isCopy && copyCmd.From() != ""
			independentKey := command.HasIndependentCacheKey()
			inferred := false
			precomputed := false
			var layerKey CompositeCache
			seed := compositeKey
			if independentKey {
				// WorkingDir and User pick the destination and the ownership
				seed = *NewCompositeCache(cfg.WorkingDir, cfg.User)
			}
			mountKeys, ok := mountCacheKeys(command, stageFinalCacheKeys, externalImageDigests)
			if !ok {
				// the source stage stopped caching in the precompute pass
				keyValid = false
				finalCacheKey = ""
				continue // RUN is never MetadataOnly, safe to skip
			}
			seed.AddKey(mountKeys...)
			if crossStageCopy && config.FF.InferCrossStageCacheKey && opts.CacheCopyLayers && opts.CacheRunLayers {
				inferredKey, err := populateCompositeKey(command, nil, seed.Clone(), args, cfg.Env, fileContext, stageFinalCacheKeys, externalImageDigests)
				if err == nil {
					inferredCK, err := inferredKey.Hash()
					if err != nil {
						return "", ci, v1.Config{}, err
					}
					ci.redirectKeys[i] = inferredCK
					if memo, ok := layerCache.(*memoizedLayerCache); ok {
						precomputed = memo.has(inferredCK)
					}
					contentKey, err := redirectCacheKey(inferredKey, layerCache)
					if err != nil {
						return "", ci, v1.Config{}, err
					}
					if contentKey != nil {
						// a fresh resolution means the source stage is alive, verify
						// the pointer against the content hash of its files. With
						// elimination off nothing is dropped, so verify the whole chain.
						if hasContext && (!precomputed || !config.FF.SkipCachedStages) {
							files, err := command.FilesUsedFromContext(&cfg, args)
							if err != nil {
								return "", ci, v1.Config{}, fmt.Errorf("failed to get files used from context on line %d: %w", s.lines[i], err)
							}
							hashedKey, err := populateCompositeKey(command, files, seed.Clone(), args, cfg.Env, fileContext, nil, nil)
							if err != nil {
								return "", ci, v1.Config{}, err
							}
							ick, err := contentKey.Hash()
							if err != nil {
								return "", ci, v1.Config{}, err
							}
							ck, err := hashedKey.Hash()
							if err != nil {
								return "", ci, v1.Config{}, err
							}
							assert.Assert("executor.compositekey.key-match", ick == ck, "pointer inferred content key %v does not match the computed content key %v", ick, ck)
						}
						layerKey = *contentKey
						inferred = true
						ci.redirectHits[i] = true
						// mz334: log when the inferred key produced the hit (integration test observability only).
						logrus.Infof("Cache hit via inferred cross-stage key for cmd: %s", command.String())
					}
				}
			}
			if !inferred {
				if crossStageCopy && !hasContext {
					// Can't hash COPY --from contents without the file context.
					keyValid = false
					finalCacheKey = ""
					continue // COPY is never MetadataOnly, safe to skip
				}
				files, err := command.FilesUsedFromContext(&cfg, args)
				if err != nil {
					return "", ci, v1.Config{}, fmt.Errorf("failed to get files used from context on line %d: %w", s.lines[i], err)
				}
				layerKey, err = populateCompositeKey(command, files, seed, args, cfg.Env, fileContext, nil, nil)
				if err != nil {
					return "", ci, v1.Config{}, err
				}
			}

			var err error
			var ck string
			compositeKey, ck, err = advanceChain(compositeKey, layerKey, independentKey)
			if err != nil {
				return "", ci, v1.Config{}, err
			}

			logrus.Debugf("Optimize: composite key for command %v %v", command.String(), compositeKey)
			finalCacheKey, err = compositeKey.Hash()
			if err != nil {
				return "", ci, v1.Config{}, fmt.Errorf("failed to hash composite key: %w", err)
			}

			logrus.Debugf("Optimize: cache key for command %v %v", command.String(), ck)
			ci.cacheKeys[i] = ck

			if len(mountKeys) > 0 {
				memo, ok := layerCache.(*memoizedLayerCache)
				precomputed = ok && memo.has(ck)
			}

			if command.ShouldCacheOutput() {
				lookups = append(lookups, cacheLookup{i, command, layerKey, ck, independentKey, precomputed})
			}
		}

		// Mutate the config for any commands that require it.
		if command.MetadataOnly() {
			if err := command.ExecuteCommand(&cfg, args); err != nil {
				return "", ci, v1.Config{}, err
			}
		}
	}

	memo, memoized := layerCache.(*memoizedLayerCache)
	retrieve := layerCache.RetrieveLayer
	if memoized {
		retrieve = memo.probe
	}
	images := make([]v1.Image, len(lookups))
	errs := make([]error, len(lookups))
	// without scoped certificates MakeTransport, which lookups call, appends to a pool other lookups read
	parallel := config.FF.ParallelCacheLookup && config.FF.ScopedRegistryCertificates
	if parallel {
		var group errgroup.Group
		group.SetLimit(8)
		for j, l := range lookups {
			group.Go(func() error {
				images[j], errs[j] = retrieve(l.ck)
				return nil
			})
		}
		// a failed lookup is a cache miss, reported through errs
		_ = group.Wait()
	}
	stopCache := false
	sawCacheMiss := false
	for j, l := range lookups {
		i, command, layerKey, ck := l.index, l.command, l.layerKey, l.ck
		// a precompute-resolved copy or mount must apply its cached layer even
		// after an earlier miss, its source may not be available. An independently
		// keyed layer holds nothing from below, so no earlier miss reaches it.
		if !stopCache || l.independentKey || (l.precomputed && config.FF.SkipCachedStages) {
			if !parallel {
				images[j], errs[j] = retrieve(ck)
			}
			img, err := images[j], errs[j]
			if err != nil {
				logrus.Debugf("Failed to retrieve layer: %s", err)
				logrus.Infof("No cached layer found for cmd %s", command.String())
				logrus.Debugf("Key missing was: %s", layerKey.Key())
				sawCacheMiss = true
				// FF_KANIKO_CACHE_PROBE_AFTER_MISS: when set, a regular cache miss no
				// longer disables lookups for the remaining layers in the stage. Cached
				// tar diffs apply cleanly on top of locally-rebuilt prior layers under
				// the same determinism assumption the cache scheme already requires.
				if !config.FF.CacheProbeAfterMiss {
					stopCache = true
				}
				continue
			}

			if memoized {
				memo.images[ck] = img
			}
			ci.cacheHits[i] = true
			if cacheCmd := command.CacheCommand(img); cacheCmd != nil {
				if sawCacheMiss {
					logrus.Debugf("Applying cached layer for cmd %s after an earlier miss in the same stage (FF_KANIKO_CACHE_PROBE_AFTER_MISS)", command.String())
				}
				logrus.Infof("Using caching version of cmd: %s", command.String())
				s.cmds[i] = cacheCmd
			}
		}
	}

	// Optimize only swaps commands for cached versions.
	assert.Assert("executor.optimize.command-count", len(s.cmds) == cmdCountBeforeOptimize, "optimize: command count must not change during optimization (before=%d, after=%d)", cmdCountBeforeOptimize, len(s.cmds))
	if hasContext {
		assert.Assert("executor.optimize.keyValid", keyValid, "optimize: key must be valid")
	}
	if hasContext || keyValid {
		assert.Assert("executor.optimize.finalcachekey", finalCacheKey != "", "optimize: finalCacheKey can't be empty")
	}
	return finalCacheKey, ci, cfg, nil
}

func (s *stageBuilder) build(compositeKey CompositeCache, opts *config.KanikoOptions, fileContext util.FileContext, snapshotter snapShotter, crossStageDeps bool, copySources map[*instructions.CopyCommand][]string, stageFinalCacheKeys map[int]string, externalImageDigests map[string]string, layerCache cache.LayerCache, ci *stageCacheInfo, copied snapshot.PathRefs) (_ bool, retErr error) {
	assert.Assert("executor.stagebuilder.config-nonnull", s.cf != nil, "stageBuilder (index %d) has nil config file", s.index)
	// Unpack file system to root if we need to.
	shouldUnpack := false
	for _, cmd := range s.cmds {
		if cmd == nil {
			continue
		}
		if cmd.RequiresUnpackedFS() {
			logrus.Infof("Unpacking rootfs as cmd %s requires it.", cmd.String())
			shouldUnpack = true
			break
		}
	}
	if crossStageDeps {
		shouldUnpack = true
	}
	if s.final && opts.Materialize {
		shouldUnpack = true
	}
	if s.index == 0 && opts.InitialFSUnpacked {
		shouldUnpack = false
	}
	if s.plannedUnpack != nil && !*s.plannedUnpack {
		// the shared-base store counts a stage's base read from the planned decision.
		// A planned miss can still hit at build time, a planned hit is pinned and cannot miss.
		assert.Assert("executor.build.planned-unpack", !shouldUnpack, "stage %d unpacks but was planned not to", s.index)
	}
	unpacked := shouldUnpack || (s.index == 0 && opts.InitialFSUnpacked)
	needsRootFS := unpacked

	// VOLUME changes what a later cleanup keeps, so the held filesystem has to go before it runs.
	if s.dirtyFS && (shouldUnpack && !s.inheritFS || !shouldUnpack && !config.FF.SnapshotVolumes && slices.ContainsFunc(s.cmds, func(c commands.DockerCommand) bool {
		_, ok := c.(*commands.VolumeCommand)
		return ok
	})) {
		err := util.DeleteFilesystem()
		if err != nil {
			return false, fmt.Errorf("deleting file system before stage %d: %w", s.index, err)
		}
		snapshotter.Reset()
		s.dirtyFS = false
	}
	reuseFS := shouldUnpack && s.inheritFS
	untrackedCache := (!config.FF.SnapshotTrackCachedLayers || opts.SingleSnapshot) && slices.ContainsFunc(s.cmds, func(c commands.DockerCommand) bool {
		_, ok := c.(commands.Cached)
		return ok
	})
	if s.dirtyFS && (!snapshotter.Synced() || reuseFS && untrackedCache) {
		snapshotter.Reset()
	}

	if reuseFS {
		logrus.Info("Reusing the filesystem of the base stage.")
	} else if shouldUnpack {
		t := timing.StartCounted("FS Unpacking")

		retryFunc := func() error {
			_, err := getFSFromImage(config.RootDir, s.image, util.ExtractFile)
			return err
		}

		err := util.Retry(retryFunc, opts.ImageFSExtractRetry, 1000)
		t.End()
		if err != nil {
			return false, fmt.Errorf("failed to get filesystem from image: %w", err)
		}
		snapshotter.Reset()
		assert.Assert("executor.getfs.volumes-reset", len(util.Volumes()) == 0, "stageBuilder.build: getFSFromImage must reset volumes for stage %d", s.index)
	} else {
		logrus.Info("Skipping unpacking as no commands require it.")
	}

	skipSnapshots := !layersRead(s.saveStage, s.final, s.push, s.test, s.unpackedByTest, opts)
	initSnapshotTaken := reuseFS && snapshotter.Synced()
	origins := map[string]snapshot.LayerOrigin{}
	if opts.SingleSnapshot && !skipSnapshots && !initSnapshotTaken {
		t := timing.StartCounted("Initial FS snapshot")
		err := snapshotter.Init()
		t.End()
		if err != nil {
			return false, err
		}
		initSnapshotTaken = true
	}

	// mz991: s.cmds keeps a nil for every MAINTAINER so its positions stay aligned
	// with stage.Commands, so the last entry is not always the last command to run.
	lastRunnableIdx := -1
	for i, cmd := range slices.Backward(s.cmds) {
		if cmd != nil {
			lastRunnableIdx = i
			break
		}
	}

	untrackedLayer := false
	cacheGroup := &errgroup.Group{}
	if config.FF.DeferCachePush {
		cacheGroup = &deferredCachePushes
	}
	endCmd := func(error) {}
	// stop on the way out too: an unended span is never exported
	defer func() { endCmd(retErr) }()
	for index, command := range s.cmds {
		endCmd(nil)
		if command == nil {
			continue
		}

		copyCmd, isCopy := commands.CastAbstractCopyCommand(command)
		if isCopy && copyCmd.From() != "" {
			resolved, err := util.ResolveEnvironmentReplacementList(copyCmd.Instruction().SourcePaths, s.args.ReplacementEnvs(s.cf.Config.Env), true)
			if err != nil {
				return false, err
			}
			planned := copySources[copyCmd.Instruction()]
			assert.Assert("executor.dependencies.pass-match", slices.Equal(planned, resolved), "dependency prepass sources %v do not match build %v for command %q", planned, resolved, command.String())
		}

		isCacheCommand := func() bool {
			switch command.(type) {
			case commands.Cached:
				return true
			default:
				return false
			}
		}()

		if s.layerActions[index] == layerLoad {
			assert.Assert("executor.build.shared-layer-load", isCacheCommand, "planned load of %q must be a cache hit", command.String())
		}

		marker, isMarker := command.(*commands.RunMarkerCommand)
		ownDeletes := isMarker && config.FF.NewRunDeletes
		if !skipSnapshots && !initSnapshotTaken && !isCacheCommand && (!command.ProvidesFilesToSnapshot() || (command.ShouldDetectDeletedFiles() && !ownDeletes)) {
			// Take initial snapshot if command does not expect to return
			// a list of files.
			t := timing.StartCounted("Initial FS snapshot")
			err := snapshotter.Init()
			t.End()
			if err != nil {
				return false, err
			}
			initSnapshotTaken = true
		}

		cmdTimer, closeCmd := timing.Scope("Command")
		endCmd = func(err error) {
			if err != nil {
				cmdTimer.SetStatus(codes.Error, err.Error())
			}
			closeCmd()
		}

		logrus.Info(command.String())

		if config.FF.LayerHints && !s.test && (!opts.SingleSnapshot || index == lastRunnableIdx) {
			switch command.(type) {
			case *commands.RunCommand, *commands.RunMarkerCommand, *commands.CachingRunCommand:
				if hint.ContainsToken(command.String()) {
					hint.Report(hint.RunSecret, "RUN contains a token that can be stored in the image history, use RUN --mount=type=secret")
				}
			}
		}

		if timing.TracingEnabled() {
			commandText := command.String()
			if config.EnvBool(tracing.OmitDockerfileEnv) {
				commandText = tracing.RedactCommand(commandText)
			}
			cmdTimer.SetAttributes(
				attribute.String("kaniko.command", commandText),
				attribute.String("kaniko.command.hash", commandHash(s.index, command.String())),
				attribute.Int("kaniko.instruction.index", index),
				attribute.Int("kaniko.instruction.line", s.lines[index]),
				attribute.Int("kaniko.stage", s.index),
			)
		}

		independentKey := command.HasIndependentCacheKey()
		// mz334: cross-stage copies key off the inferred pointer first, their
		// source stage may be eliminated and its files never materialize. The
		// inferred key also serves to push a pointer below.
		inferred := false
		var inferredCacheKey string
		var layerKey CompositeCache
		seed := compositeKey
		if independentKey {
			// WorkingDir and User pick the destination and the ownership
			seed = *NewCompositeCache(s.cf.Config.WorkingDir, s.cf.Config.User)
		}
		if opts.Cache && config.FF.InferCrossStageCacheKey && opts.CacheCopyLayers && opts.CacheRunLayers {
			copyCmd, isCopy := commands.CastAbstractCopyCommand(command)
			if isCopy && copyCmd.From() != "" {
				inferredKey, err := populateCompositeKey(command, nil, seed.Clone(), s.args, s.cf.Config.Env, fileContext, stageFinalCacheKeys, externalImageDigests)
				if err == nil {
					inferredCacheKey, err = inferredKey.Hash()
					if err != nil {
						return false, err
					}
					contentKey, err := redirectCacheKey(inferredKey, layerCache)
					if err != nil {
						return false, err
					}
					if contentKey != nil {
						layerKey = *contentKey
						inferred = true
					}
				}
			}
		}
		// If the command uses files from the context, add them.
		var files []string
		var ck string
		if !inferred {
			var err error
			files, err = command.FilesUsedFromContext(&s.cf.Config, s.args)
			if err != nil {
				return false, fmt.Errorf("failed to get files used from context: %w", err)
			}
			if opts.Cache {
				mountKeys, ok := mountCacheKeys(command, stageFinalCacheKeys, externalImageDigests)
				if !ok {
					return false, fmt.Errorf("no cache key for the mount sources of %s", command.String())
				}
				seed.AddKey(mountKeys...)
				layerKey, err = populateCompositeKey(command, files, seed, s.args, s.cf.Config.Env, fileContext, nil, nil)
				if err != nil {
					return false, err
				}
			}
		}
		if opts.Cache {
			var err error
			compositeKey, ck, err = advanceChain(compositeKey, layerKey, independentKey)
			if err != nil {
				return false, err
			}
			// optimize looked the layer up under its key and this pushes under ck,
			// so a drift between the passes is a cache that silently never hits
			if ci.cacheKeys[index] != "" {
				assert.Assert("executor.compositekey.pass-match", ci.cacheKeys[index] == ck, "optimize cache key %v does not match build %v for command %q", ci.cacheKeys[index], ck, command.String())
			}
		}

		if timing.TracingEnabled() && opts.Cache {
			// a replayed command is a caching variant, and those inherit BaseCommand's
			// false ShouldCacheOutput, so isCacheCommand is what proves them eligible
			attrs := []attribute.KeyValue{
				attribute.Bool("kaniko.cache.hit", isCacheCommand),
				attribute.Bool("kaniko.cache.eligible", isCacheCommand || command.ShouldCacheOutput()),
			}
			if ck, herr := compositeKey.Hash(); herr == nil {
				attrs = append(attrs, attribute.String("kaniko.cache.key", ck))
			}
			cmdTimer.SetAttributes(attrs...)
		}

		runText := ""
		// a single snapshot puts an earlier RUN's refresh in the same layer as this install
		if config.FF.LayerHints && !opts.SingleSnapshot {
			runText = commands.RunText(command)
		}
		pkgRefreshTimes := snapshot.PkgRefreshTimes{}
		if runText != "" {
			pkgRefreshTimes = snapshot.StatPkgRefreshDirs()
		}

		execTimer := timing.Start("Execute")
		switch command.(type) {
		case *commands.RunCommand, *commands.RunMarkerCommand:
			execTimer.SetAttributes(attribute.String("kaniko.phase", "build"))
		}
		err := command.ExecuteCommand(&s.cf.Config, s.args)
		execTimer.End()
		if err != nil {
			return false, fmt.Errorf("failed to execute command: %w", err)
		}
		if maintainerCmd, ok := command.(*commands.MaintainerCommand); ok {
			s.cf.Author = maintainerCmd.Maintainer()
		}
		var layer v1.Layer
		var extracted []string
		if isCacheCommand {
			logrus.Infof("Found cached layer")
			layer, err = command.(commands.Cached).CachedLayer()
			if err != nil {
				return false, fmt.Errorf("%s: %w", command.String(), err)
			}
			if s.layerActions[index] == layerLoad && layer != nil {
				_, err := os.Stat(storedLayerPath(s.bakeTarget, ci.cacheKeys[index]))
				if err != nil {
					return false, fmt.Errorf("loading stored layer of %q: %w", command.String(), err)
				}
			}
			memo, ok := layerCache.(*memoizedLayerCache)
			if s.layerActions[index] == layerStore && layer != nil && ok {
				stored, err := storeCachedLayer(layer, storedLayerPath(s.bakeTarget, ci.cacheKeys[index]))
				if err != nil {
					return false, fmt.Errorf("storing layer: %w", err)
				}
				img, err := mutate.AppendLayers(empty.Image, stored)
				if err != nil {
					return false, err
				}
				if config.FF.ParallelGunzip {
					img = util.WithGzipReader(img, util.NewParallelGzipReader)
				}
				memo.images[ci.cacheKeys[index]] = img
				layers, err := img.Layers()
				if err != nil {
					return false, err
				}
				layer = layers[0]
			}
			if layer != nil && (!config.FF.ImageStages || unpacked) {
				// a loaded layer may come from a snapshot, which is read from its uncompressed tar
				if config.FF.ParallelGunzip && s.layerActions[index] != layerLoad {
					inner := layer
					ml, ok := layer.(*ggcrremote.MountableLayer)
					if ok {
						inner = ml.Layer
					}
					_, ok = inner.(*util.GzipReaderLayer)
					assert.Assert("executor.build.parallel-gunzip", ok, "cached layer of %q lost its gzip reader", command.String())
				}
				logrus.Infof("Extracting cached layer to filesystem")
				t := timing.StartCounted("Extracting cached layer")
				var whitedOut []string
				extracted, whitedOut, err = util.GetFSFromLayers(config.RootDir, []v1.Layer{layer}, util.ExtractFunc(util.ExtractFile), util.IncludeWhiteout())
				t.End()
				if err != nil {
					return false, fmt.Errorf("extracting fs from image: %w", err)
				}
				if config.FF.SnapshotTrackCachedLayers && !opts.SingleSnapshot && !skipSnapshots {
					err := snapshotter.TrackLayer(extracted, whitedOut)
					if err != nil {
						return false, fmt.Errorf("tracking cached layer: %w", err)
					}
				} else {
					untrackedLayer = true
				}
			}
		}
		files = command.FilesToSnapshot()

		if config.FF.LayerHints && !s.test && isCopy && copyCmd.From() != "" {
			maps.Copy(copied, snapshot.OutwardPathRefs(slices.Concat(files, extracted), copyCmd.Instruction().DestPath, s.cf.Config.WorkingDir, s.args.ReplacementEnvs(s.cf.Config.Env)))
		}

		isLastCommand := index == lastRunnableIdx
		if skipSnapshots || !shouldTakeSnapshot(command.MetadataOnly(), isLastCommand, opts) {
			logrus.Debugf("Build: skipping snapshot for [%v]", command.String())
			continue
		}
		if isCacheCommand {
			if config.FF.DeprecateLayerlessCacheEntries {
				assert.Assert("executor.build.cache-layer", layer != nil, "cached command %q carries no layer", command.String())
			}
			if layer == nil {
				// a cache image without a layer indicates that no files were changed, ie. by 'WORKDIR /' prior to v1.25.0
				// We continue to handle this case here as users might still have cache entries lying around
				logrus.Info("No files were changed, appending empty layer to config. No layer added to image.")
			} else {
				var appended v1.Layer
				// output mediatype might be different from cache layer
				s.image, appended, err = saveLayerToImage(s.image, layer, command.String(), opts)
				if err != nil {
					return false, fmt.Errorf("failed to save layer: %w", err)
				}
				if timing.TracingEnabled() {
					size, serr := appended.Size()
					if serr == nil {
						cmdTimer.SetAttributes(attribute.Int64("kaniko.layer.size", size))
					}
					digest, derr := appended.Digest()
					if derr == nil {
						cmdTimer.SetAttributes(attribute.String("kaniko.layer.digest", digest.String()))
					}
				}
			}
		} else {
			var deleted map[string]struct{}
			if ownDeletes {
				deleted = marker.Deleted
			}
			tarPath, added, whiteouts, err := takeSnapshot(files, command.ShouldDetectDeletedFiles(), deleted, opts, snapshotter)
			if err != nil {
				return false, fmt.Errorf("failed to take snapshot: %w", err)
			}
			source, from := hintSource(command, opts, s.stageNames)
			snapshot.ReportHints(added, source, from, s.args.ReplacementEnvs(s.cf.Config.Env), s.cf.Config.WorkingDir)
			// removing a package rewrites the package database too
			if runText != "" && len(whiteouts) == 0 {
				snapshot.ReportStalePkgIndex(added, runText, pkgRefreshTimes)
			}
			if !s.reproducibleSince.IsZero() && source == snapshot.SourceRun {
				snapshot.ReportNonReproducible(added, s.reproducibleSince)
			}
			if config.FF.LayerHints && opts.SnapshotMode == constants.SnapshotModeFull && (source == snapshot.SourceContext || source == snapshot.SourceStage || source == snapshot.SourceImage || source == snapshot.SourceRemoteAdd) {
				snapshot.ReportUnchanged(snapshotter.Unchanged(added), source, from)
			}
			if config.FF.LayerHints && config.FF.SnapshotFileState && opts.SnapshotMode == constants.SnapshotModeFull && source == snapshot.SourceRun {
				snapshot.ReportMetadataRewrite(snapshotter.MetadataRewritten(added), origins)
			}
			if config.FF.LayerHints {
				snapshot.ReportRemovedLater(snapshotter.RemovedLater(), origins)
				origins[tarPath] = snapshot.LayerOrigin{Source: source, From: from, Line: s.lines[index]}
			}
			snapshotted := len(added) + len(whiteouts)

			if !unpacked {
				// Caching commands go through the isCacheCommand branch above
				// So the only case where we don't need a filesystem is if all commands are MetadataOnly.
				assert.Assert("executor.build.metadata-only", command.MetadataOnly(), "build: non-MetadataOnly command %q ran without unpacked filesystem in stage %d", command.String(), s.index)
			}
			if command.MetadataOnly() && !opts.SingleSnapshot {
				// MetadataOnly commands must not change or even need the filesystem.
				assert.Assert("executor.build.without-fs", snapshotted == 0, "build: MetadataOnly command %q snapshotted %d file(s)", command.String(), snapshotted)
			}

			imageMediaType, err := s.image.MediaType()
			if err != nil {
				return false, err
			}
			var appended, snapshot v1.Layer
			reread := false
			switch {
			case !config.FF.SkipUnreadLayerCache:
				reread = true
			case s.saveStage && !s.final, s.unpackedByTest:
				reread = true
			case s.push && (!opts.NoPush || opts.Reproducible || opts.TarPath != "" || opts.OCILayoutPath != ""):
				reread = true
			case config.FF.ReuseSnapshotLayer && opts.Cache && command.ShouldCacheOutput() && len(opts.CacheTo) > 0:
				// matches the compression check in cacheLayerImage
				reread = opts.Compression != config.ZStd || extractMediaTypeVendor(imageMediaType) == types.OCIVendorPrefix
			}
			if config.FF.ReuseSnapshotLayer {
				snapshot, err = saveSnapshotToLayer(tarPath, imageMediaType, opts, reread)
				if err != nil {
					return false, fmt.Errorf("failed to save snapshot to layer: %w", err)
				}
				// saveLayerToImage may substitute an existing image layer with the same DiffID, the cache keeps the snapshot
				if snapshot != nil {
					s.image, appended, err = saveLayerToImage(s.image, snapshot, command.String(), opts)
					if err != nil {
						return false, fmt.Errorf("failed to save snapshot to image: %w", err)
					}
				}
			}
			if opts.Cache {
				logrus.Debugf("Build: composite key for command %v %v", command.String(), compositeKey)
				logrus.Debugf("Build: cache key for command %v %v", command.String(), ck)

				// Push layer to cache (in parallel) now along with new config file
				if command.ShouldCacheOutput() && len(opts.CacheTo) > 0 {
					memo, ok := layerCache.(*memoizedLayerCache)
					if s.layerActions[index] == layerStore && ok {
						stored := storedLayerPath(s.bakeTarget, ck)
						err := os.Link(tarPath, stored)
						if err != nil {
							return false, fmt.Errorf("storing layer: %w", err)
						}
						img, err := cacheLayerImage(opts, stored, snapshot, command.String())
						if err != nil {
							return false, err
						}
						memo.images[ck] = img
					}
					cacheGroup.Go(func() error {
						return pushCache(opts, ck, tarPath, snapshot, command.String(), s.span)
					})
					// mz334: also push a pointer under the inferred key so that a
					// subsequent optimize pass can find the content key and continue
					// the cache chain without unpacking the source stage.
					if inferredCacheKey != "" && inferredCacheKey != ck {
						rawKey := layerKey.State()
						h, err := ResumeCompositeCache(rawKey).Hash()
						if err != nil {
							return false, err
						}
						assert.Assert("executor.build.key-hash", h == ck, "rawCompositeKey hash %v does not match ck %v", h, ck)
						cacheGroup.Go(func() error {
							return pushPointer(opts, inferredCacheKey, rawKey, s.span)
						})
					}
				}
			}
			if !config.FF.ReuseSnapshotLayer {
				s.image, appended, err = saveSnapshotToImage(s.image, command.String(), tarPath, opts, reread)
				if err != nil {
					return false, fmt.Errorf("failed to save snapshot to image: %w", err)
				}
			}
			if appended != nil && timing.TracingEnabled() {
				size, serr := appended.Size()
				if serr == nil {
					cmdTimer.SetAttributes(attribute.Int64("kaniko.layer.size", size))
				}
				digest, derr := appended.Digest()
				if derr == nil {
					cmdTimer.SetAttributes(attribute.String("kaniko.layer.digest", digest.String()))
				}
			}
		}
	}
	endCmd(nil)
	if untrackedLayer {
		snapshotter.Invalidate()
	}
	if config.FF.LayerHints && s.push && unpacked && !skipSnapshots {
		platform, err := v1.ParsePlatform(s.platformKey)
		if err != nil {
			return false, fmt.Errorf("invalid platform %q: %w", s.platformKey, err)
		}
		if platform.OS == "linux" {
			snapshot.ReportProgramHints(s.cf.Config, platform.Architecture)
			snapshot.ReportBrokenPaths(copied)
		}
	}

	if !config.FF.DeferCachePush {
		err := cacheGroup.Wait()
		if err != nil {
			logrus.Warnf("Error uploading layer to cache: %s", err)
		}
	}

	return needsRootFS, nil
}

func WaitCachePushes() {
	err := deferredCachePushes.Wait()
	if err != nil {
		logrus.Warnf("Error uploading layer to cache: %s", err)
	}
	deferredCachePushes = errgroup.Group{}
}

func takeSnapshot(files []string, shdDelete bool, deleted map[string]struct{}, opts *config.KanikoOptions, snapshotter snapShotter) (string, []string, []string, error) {
	var snapshot string
	var added, whiteouts []string
	var err error

	t := timing.StartCounted("Snapshotting FS")
	if files == nil || opts.SingleSnapshot {
		snapshot, added, whiteouts, err = snapshotter.TakeSnapshotFS()
	} else if deleted != nil {
		snapshot, added, whiteouts, err = snapshotter.TakeSnapshotDeleted(files, deleted)
	} else {
		snapshot, added, whiteouts, err = snapshotter.TakeSnapshot(files, shdDelete)
	}
	if err == nil && t.IsRecording() {
		t.SetAttributes(
			attribute.Int("kaniko.snapshot.files_added", len(added)),
			attribute.Int("kaniko.snapshot.whiteouts", len(whiteouts)),
		)
		fi, serr := os.Stat(snapshot)
		if serr == nil {
			t.SetAttributes(attribute.Int64("kaniko.snapshot.tar_bytes", fi.Size()))
		}
	}
	t.End()
	return snapshot, added, whiteouts, err
}

func hintSource(command commands.DockerCommand, opts *config.KanikoOptions, stageNames map[int]string) (snapshot.HintSource, string) {
	if opts.SingleSnapshot {
		return snapshot.SourceUnknown, ""
	}
	switch c := command.(type) {
	case *commands.RunCommand, *commands.RunMarkerCommand:
		return snapshot.SourceRun, ""
	case *commands.CopyCommand:
		idx, err := strconv.Atoi(c.From())
		switch {
		case c.From() == "":
			return snapshot.SourceContext, ""
		case err != nil:
			return snapshot.SourceImage, c.From()
		case stageNames[idx] != "":
			return snapshot.SourceStage, stageNames[idx]
		default:
			return snapshot.SourceStage, c.From()
		}
	case *commands.AddCommand:
		if c.OnlyRemoteSources() {
			return snapshot.SourceRemoteAdd, ""
		}
		return snapshot.SourceContext, ""
	default:
		return snapshot.SourceUnknown, ""
	}
}

func layersRead(saveStage, final, push, test, unpackedByTest bool, opts *config.KanikoOptions) bool {
	switch {
	case test:
		return false
	case !config.FF.SkipUnreadSnapshots, saveStage && !final, unpackedByTest, len(opts.CacheTo) > 0:
		return true
	case push:
		// sync with the outputs written by DoPush
		return !opts.NoPush || opts.TarPath != "" || opts.OCILayoutPath != "" || opts.IndexFile != "" ||
			opts.DigestFile != "" || opts.ImageNameDigestFile != "" || opts.ImageNameTagDigestFile != ""
	}
	return false
}

func testStageOptions(opts *config.KanikoOptions) *config.KanikoOptions {
	testOpts := *opts
	testOpts.Cache = false
	testOpts.CacheFrom = nil
	testOpts.CacheTo = nil
	return &testOpts
}

func targetStageName(stages []config.KanikoStage) string {
	for _, s := range slices.Backward(stages) {
		if !s.TestOnly {
			return s.Name
		}
	}
	return stages[len(stages)-1].Name
}

func filterNonTestDigests(stages []config.KanikoStage, digests map[string]string) map[string]string {
	used := map[string]bool{}
	for _, s := range stages {
		if s.TestOnly {
			continue
		}
		for _, c := range s.Commands {
			switch cmd := c.(type) {
			case *instructions.CopyCommand:
				if cmd.From != "" {
					used[cmd.From] = true
				}
			case *instructions.RunCommand:
				if config.FF.RunCrossStageBindMount {
					for _, m := range dockerfile.CrossStageMounts(cmd) {
						used[m.From] = true
					}
				}
			}
		}
	}
	filtered := make(map[string]string, len(digests))
	for img, dig := range digests {
		if used[img] {
			filtered[img] = dig
		}
	}
	return filtered
}

func shouldTakeSnapshot(isMetadataCmd bool, isLastCommand bool, opts *config.KanikoOptions) bool {
	// We only snapshot the very end with single snapshot mode on.
	if opts.SingleSnapshot {
		return isLastCommand
	}

	// Always take snapshots if we're using the cache.
	if opts.Cache {
		return true
	}

	// if command is a metadata command, do not snapshot.
	return !isMetadataCmd
}

func saveSnapshotToImage(image v1.Image, createdBy string, tarPath string, opts *config.KanikoOptions, reread bool) (v1.Image, v1.Layer, error) {
	imageMediaType, err := image.MediaType()
	if err != nil {
		return nil, nil, err
	}

	layer, err := saveSnapshotToLayer(tarPath, imageMediaType, opts, reread)
	if err != nil {
		return nil, nil, err
	}

	if layer == nil {
		return image, nil, nil
	}

	return saveLayerToImage(image, layer, createdBy, opts)
}

// storedLayer serves a blob copied to disk byte for byte, under the descriptor of the layer it was copied from
type storedLayer struct {
	path      string
	digest    v1.Hash
	diffID    v1.Hash
	size      int64
	mediaType types.MediaType
}

func (l *storedLayer) Digest() (v1.Hash, error)            { return l.digest, nil }
func (l *storedLayer) DiffID() (v1.Hash, error)            { return l.diffID, nil }
func (l *storedLayer) Size() (int64, error)                { return l.size, nil }
func (l *storedLayer) MediaType() (types.MediaType, error) { return l.mediaType, nil }
func (l *storedLayer) Compressed() (io.ReadCloser, error)  { return os.Open(l.path) }

func storedLayerPath(bakeTarget int, cacheKey string) string {
	if bakeTarget > 0 {
		cacheKey = strconv.Itoa(bakeTarget) + "-" + cacheKey
	}
	return filepath.Join(config.KanikoLayersDir, cacheKey)
}

// storeCachedLayer keeps the blob as the cache serves it, so the stored layer keeps its digest and media type
func storeCachedLayer(layer v1.Layer, path string) (v1.Layer, error) {
	mediaType, err := layer.MediaType()
	if err != nil {
		return nil, err
	}
	digest, err := layer.Digest()
	if err != nil {
		return nil, err
	}
	diffID, err := layer.DiffID()
	if err != nil {
		return nil, err
	}
	err = os.MkdirAll(filepath.Dir(path), 0o755)
	if err != nil {
		return nil, err
	}
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	rc, err := layer.Compressed()
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	size, err := io.Copy(f, rc)
	err = errors.Join(err, rc.Close(), f.Close())
	if err != nil {
		return nil, err
	}
	stored, err := partial.CompressedToLayer(&storedLayer{path: path, digest: digest, diffID: diffID, size: size, mediaType: mediaType})
	if err != nil {
		return nil, err
	}
	ml, ok := layer.(*ggcrremote.MountableLayer)
	if ok {
		return &ggcrremote.MountableLayer{Layer: stored, Reference: ml.Reference}, nil
	}
	return stored, nil
}

func saveSnapshotToLayer(tarPath string, imageMediaType types.MediaType, opts *config.KanikoOptions, reread bool) (v1.Layer, error) {
	if tarPath == "" {
		return nil, nil
	}

	layerOpts := *opts
	layerOpts.CompressedCaching = opts.CompressedCaching && reread
	built := false
	opener := func() (io.ReadCloser, error) {
		if !reread {
			assert.Assert("executor.snapshot.no-reread", !built, "snapshot layer read again, its stage was planned not to read it")
		}
		return os.Open(tarPath)
	}
	t := timing.Start("Compressing layer")
	layer, err := tarball.LayerFromOpener(opener, getLayerOptionsForImage(imageMediaType, &layerOpts)...)
	t.End()
	built = true
	return layer, err
}

func getLayerOptionsForImage(imageMediaType types.MediaType, opts *config.KanikoOptions) []tarball.LayerOption {
	layerOpts := getLayerOptionFromOpts(opts)

	// Only appending MediaType for OCI images as the default is docker
	if extractMediaTypeVendor(imageMediaType) == types.OCIVendorPrefix {
		if opts.Compression == config.ZStd {
			layerOpts = append(layerOpts, tarball.WithCompression("zstd"), tarball.WithMediaType(types.OCILayerZStd))
		} else {
			layerOpts = append(layerOpts, tarball.WithMediaType(types.OCILayer))
		}
	}
	return layerOpts
}

// Keep in sync with the defaults of tarball.LayerFromOpener in go-containerregistry.
var defaultCanonicalFormat = image_util.LayerFormat{MediaType: types.DockerLayer, Level: gzip.BestSpeed}

// Keep in sync with getLayerOptionsForImage.
func canonicalLayerFormat(outMediaType types.MediaType, opts *config.KanikoOptions) image_util.LayerFormat {
	f := defaultCanonicalFormat
	if opts.CompressionLevelSet {
		f.Level = opts.CompressionLevel
	}
	if extractMediaTypeVendor(outMediaType) == types.OCIVendorPrefix {
		if opts.Compression == config.ZStd {
			f.MediaType, f.Zstd = types.OCILayerZStd, true
		} else {
			f.MediaType = types.OCILayer
		}
	}
	return f
}

func getLayerOptionFromOpts(opts *config.KanikoOptions) []tarball.LayerOption {
	var layerOpts []tarball.LayerOption

	if opts.CompressedCaching {
		layerOpts = append(layerOpts, tarball.WithCompressedCaching)
	}

	if opts.CompressionLevelSet {
		layerOpts = append(layerOpts, tarball.WithCompressionLevel(opts.CompressionLevel))
	}
	return layerOpts
}

func extractMediaTypeVendor(mt types.MediaType) string {
	if strings.Contains(string(mt), types.OCIVendorPrefix) {
		return types.OCIVendorPrefix
	}
	return types.DockerVendorPrefix
}

func applyImageFormat(image v1.Image, format config.ImageFormat) (v1.Image, error) {
	switch format {
	case config.ImageFormatOCI:
		return image_util.WithMediaType(image, types.OCIManifestSchema1)
	case config.ImageFormatDocker:
		return image_util.WithMediaType(image, types.DockerManifestSchema2)
	default:
		return image, nil
	}
}

// https://github.com/opencontainers/image-spec/blob/main/media-types.md#compatibility-matrix
func convertMediaType(mt types.MediaType) types.MediaType {
	switch mt {
	case types.DockerManifestSchema1, types.DockerManifestSchema2:
		return types.OCIManifestSchema1
	case types.DockerManifestList:
		return types.OCIImageIndex
	case types.DockerLayer:
		return types.OCILayer
	case types.DockerConfigJSON:
		return types.OCIConfigJSON
	case types.DockerForeignLayer:
		return types.OCIUncompressedRestrictedLayer
	case types.DockerUncompressedLayer:
		return types.OCIUncompressedLayer
	case types.OCIImageIndex:
		return types.DockerManifestList
	case types.OCIManifestSchema1:
		return types.DockerManifestSchema2
	case types.OCIConfigJSON:
		return types.DockerConfigJSON
	case types.OCILayer, types.OCILayerZStd:
		return types.DockerLayer
	case types.OCIRestrictedLayer:
		return types.DockerForeignLayer
	case types.OCIUncompressedLayer:
		return types.DockerUncompressedLayer
	case types.OCIContentDescriptor, types.OCIUncompressedRestrictedLayer, types.DockerManifestSchema1Signed, types.DockerPluginConfig:
		return ""
	default:
		return ""
	}
}

func layerCompression(mt types.MediaType) config.Compression {
	switch {
	case strings.HasSuffix(string(mt), "zstd"):
		return config.ZStd
	case strings.HasSuffix(string(mt), "gzip"):
		return config.GZip
	default:
		return ""
	}
}

func layerConversion(layerMediaType, imageMediaType types.MediaType, opts *config.KanikoOptions) (targetMediaType types.MediaType, recompress bool) {
	if extractMediaTypeVendor(layerMediaType) == extractMediaTypeVendor(imageMediaType) {
		return layerMediaType, false
	}
	targetMediaType = convertMediaType(layerMediaType)
	if extractMediaTypeVendor(imageMediaType) == types.OCIVendorPrefix {
		if opts.Compression == config.ZStd {
			targetMediaType = types.OCILayerZStd
		}
	}
	srcCompression := layerCompression(layerMediaType)
	dstCompression := layerCompression(targetMediaType)
	relabel := config.FF.SkipRelabelRecompress && srcCompression != "" && srcCompression == dstCompression
	return targetMediaType, !relabel
}

func convertLayerMediaType(layer v1.Layer, image v1.Image, opts *config.KanikoOptions) (v1.Layer, error) {
	layerMediaType, err := layer.MediaType()
	if err != nil {
		return nil, err
	}
	imageMediaType, err := image.MediaType()
	if err != nil {
		return nil, err
	}
	targetMediaType, recompress := layerConversion(layerMediaType, imageMediaType, opts)
	if targetMediaType != layerMediaType {
		t := timing.Start("Converting layer media type")
		defer t.End()
		t.SetAttributes(
			attribute.String("kaniko.layer.media_type.from", string(layerMediaType)),
			attribute.String("kaniko.layer.media_type.to", string(targetMediaType)),
			attribute.Bool("kaniko.layer.recompress", recompress))
		layerOpts := getLayerOptionFromOpts(opts)
		if targetMediaType == types.OCILayerZStd {
			layerOpts = append(layerOpts, tarball.WithCompression("zstd"))
		}

		layerOpts = append(layerOpts, tarball.WithMediaType(targetMediaType))

		if targetMediaType != "" {
			if !recompress {
				var relabeled v1.Layer = relabeledLayer{Layer: layer, mediaType: targetMediaType}
				ml, ok := layer.(*ggcrremote.MountableLayer)
				if ok {
					return &ggcrremote.MountableLayer{Layer: relabeled, Reference: ml.Reference}, nil
				}
				return relabeled, nil
			}
			return tarball.LayerFromOpener(layer.Uncompressed, layerOpts...)
		}
		return nil, fmt.Errorf(
			"layer with media type %v cannot be converted to a media type that matches %v",
			layerMediaType,
			imageMediaType,
		)
	}
	return layer, nil
}

type relabeledLayer struct {
	v1.Layer
	mediaType types.MediaType
}

func (l relabeledLayer) MediaType() (types.MediaType, error) {
	return l.mediaType, nil
}

// inheritCompression is shared by DoBuild and RenderStages so the plan names the blobs the build pushes.
func inheritCompression(opts *config.KanikoOptions, outMediaType types.MediaType, baseHasZstd bool) *config.KanikoOptions {
	// zstd only when consumers of the base already need zstd support
	if !config.FF.InheritCompression || opts.Compression != "" || opts.TarPath != "" || !baseHasZstd || extractMediaTypeVendor(outMediaType) != types.OCIVendorPrefix {
		return opts
	}
	inherited := *opts
	inherited.Compression = config.ZStd
	return &inherited
}

func hasZstdLayers(img v1.Image) (bool, error) {
	manifest, err := img.Manifest()
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(manifest.Layers, func(l v1.Descriptor) bool {
		return layerCompression(l.MediaType) == config.ZStd
	}), nil
}

// planLayerMediaType returns a zero key when the conversion rewrites the blob, and an origin only
// when go-containerregistry would mount the layer on its own.
func planLayerMediaType(layer v1.Layer, imageMediaType types.MediaType, opts *config.KanikoOptions) (key v1.Hash, origin *name.Repository, err error) {
	layerMediaType, err := layer.MediaType()
	if err != nil {
		return v1.Hash{}, nil, err
	}
	_, recompress := layerConversion(layerMediaType, imageMediaType, opts)
	if !recompress {
		key, err = layer.Digest()
		if err != nil {
			return v1.Hash{}, nil, err
		}
	}
	ml, ok := layer.(*ggcrremote.MountableLayer)
	if ok && !recompress {
		repo := ml.Reference.Context()
		origin = &repo
	}
	return key, origin, nil
}

func saveLayerToImage(image v1.Image, layer v1.Layer, createdBy string, opts *config.KanikoOptions) (v1.Image, v1.Layer, error) {
	assert.Assert("executor.savelayer.layer-nonnull", layer != nil, "saveLayerToImage called with nil layer")
	layer, err := convertLayerMediaType(layer, image, opts)
	if err != nil {
		return nil, nil, err
	}

	// Images in google/go-containerregistry don't support adding unique layers
	// with duplicate diff IDs. For example, if the source image has an empty
	// layer which has been compressed with Gzip level 3, and the layer we're
	// adding is also an empty layer compressed with Gzip level 1, the diff IDs
	// would match but the layer blobs would be different. This would cause an
	// error when trying to upload the image to a registry as the manifest is
	// referencing a blob that has been "overwritten".
	diffID, err := layer.DiffID()
	if err != nil {
		return nil, nil, fmt.Errorf("checking layer diffID failed: %w", err)
	}
	if el, err := image.LayerByDiffID(diffID); err == nil {
		logrus.Debugf("Layer already exists in image, using existing layer: %s", diffID)
		layer = el
	}

	image, err = mutate.Append(image,
		mutate.Addendum{
			Layer: layer,
			History: v1.History{
				Author:    constants.Author,
				CreatedBy: createdBy,
			},
		},
	)
	return image, layer, err
}

// CalculateDependencies returns per stage the COPY --from source patterns and the bind
// mount source paths that later stages read from it. In warmer mode it also returns the
// remote ADD sources.
func CalculateDependencies(stages []config.KanikoStage, opts *config.KanikoOptions, fileContext util.FileContext, cacheInfo []*stageCacheInfo) (map[int][]string, map[int][]string, map[*instructions.CopyCommand][]string, []addcache.Source, error) {
	images := make(map[int]v1.Image)
	stageArgs := make(map[int]*dockerfile.BuildArgs)
	depGraph := map[int][]string{}
	mountDeps := map[int][]string{}
	copySources := map[*instructions.CopyCommand][]string{}
	var addSources []addcache.Source
	baseArgs := dockerfile.NewBuildArgs(opts.BuildArgs)
	err := baseArgs.InitPredefinedArgs(opts.CustomPlatform, targetStageName(stages))
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for _, s := range stages {
		ba := baseArgs.Clone()
		if s.BaseImageStoredLocally {
			ba = stageArgs[s.BaseImageIndex].Clone()
		}
		ba.AddMetaArgs(s.MetaArgs)
		var image v1.Image
		var err error
		if s.BaseImageStoredLocally {
			image = images[s.BaseImageIndex]
			assert.Assert("executor.build.local-stage-built", image != nil, "stage %d references local stage %d which has not been built yet", s.Index, s.BaseImageIndex)
		} else if s.Name == constants.NoBaseImage {
			image = image_util.EmptyBaseImage
		} else {
			image, err = image_util.RetrieveSourceImage(s, opts)
			if err != nil && opts.WarmerMode {
				logrus.Warnf("Ignoring config of %s: %v", s.BaseName, err)
				image = image_util.EmptyBaseImage
			} else if err != nil {
				return nil, nil, nil, nil, err
			} else if s.BaseImageDigest != "" {
				baseConfig, err := image.ConfigFile()
				if err != nil {
					return nil, nil, nil, nil, err
				}
				// MakeKanikoStages read the same config for ONBUILD, the dependency walk is moving to BaseEnv.
				assert.Assert("executor.build.base-env-match", slices.Equal(baseConfig.Config.Env, s.BaseEnv), "stage %d base env %v equals the planned base env %v", s.Index, baseConfig.Config.Env, s.BaseEnv)
			}
		}
		baseConfig, err := image.ConfigFile()
		if err != nil {
			return nil, nil, nil, nil, err
		}
		ba = resetArgs(s, ba, baseConfig.Config.Env)
		cfg, err := initializeConfig(image, opts, s.Reset)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if len(s.Reset) > 0 {
			image, err = mutate.Config(image, cfg.Config)
			if err != nil {
				return nil, nil, nil, nil, err
			}
		}

		cmds := s.Commands

		for jdx, c := range cmds {
			cached := cacheInfo != nil && cacheInfo[s.Index].cacheHits[jdx]
			switch cmd := c.(type) {
			case *instructions.AddCommand:
				if opts.RequireAddChecksum {
					err := commands.RequireAddChecksum(cmd, fileContext, ba.ReplacementEnvs(cfg.Config.Env))
					if err != nil {
						return nil, nil, nil, nil, err
					}
				}
				if opts.WarmerMode {
					replacementEnvs := ba.ReplacementEnvs(cfg.Config.Env)
					srcs, err := util.ResolveEnvironmentReplacementList(cmd.SourcePaths, replacementEnvs, true)
					if err != nil {
						return nil, nil, nil, nil, err
					}
					var checksum digest.Digest
					if cmd.Checksum != "" {
						checksum, err = commands.ResolveChecksum(cmd.Checksum, srcs, replacementEnvs)
						if err != nil {
							return nil, nil, nil, nil, err
						}
					}
					for _, src := range srcs {
						if util.IsSrcRemoteFileURL(src) {
							addSources = append(addSources, addcache.Source{URL: src, Checksum: checksum})
						}
					}
				}
			case *instructions.CopyCommand:
				if cmd.From != "" {
					resolved, err := util.ResolveEnvironmentReplacementList(cmd.SourcePaths, ba.ReplacementEnvs(cfg.Config.Env), true)
					if err != nil {
						return nil, nil, nil, nil, err
					}
					copySources[cmd] = resolved
					if cached {
						continue
					}
					i, err := strconv.Atoi(cmd.From)
					if err != nil {
						continue
					}
					deps := resolved
					if config.FF.CopyParents && cmd.Parents {
						// filesToSave resolves sources holding "/./" like COPY --parents does, cleaned plain COPY sources never hold one
						deps = nil
						for _, src := range cmd.SourcePaths {
							dep, err := util.ResolveEnvironmentReplacement(src, ba.ReplacementEnvs(cfg.Config.Env), false)
							if err != nil {
								return nil, nil, nil, nil, err
							}
							if !strings.Contains(dep, "/./") {
								dep = "/./" + strings.TrimPrefix(dep, "/")
							}
							deps = append(deps, dep)
						}
					}
					depGraph[i] = append(depGraph[i], deps...)
				}
			case *instructions.RunCommand:
				if config.FF.RunCrossStageBindMount {
					replacementEnvs := ba.ReplacementEnvs(cfg.Config.Env)
					err := commands.ExpandRunCommand(cmd, func(word string) (string, error) {
						return util.ResolveEnvironmentReplacement(word, replacementEnvs, false)
					})
					if err != nil {
						return nil, nil, nil, nil, err
					}
					if cached {
						continue
					}
					for _, m := range dockerfile.CrossStageMounts(cmd) {
						i, err := strconv.Atoi(m.From)
						if err == nil {
							if config.FF.GlobCharPaths {
								mountDeps[i] = append(mountDeps[i], m.Source)
							} else {
								depGraph[i] = append(depGraph[i], m.Source)
							}
						}
					}
				}
			case *instructions.EnvCommand:
				keys, err := util.UpdateConfigEnv(cmd.Env, &cfg.Config, ba.ReplacementEnvs(cfg.Config.Env), cmd.Unset)
				if err != nil {
					return nil, nil, nil, nil, err
				}
				// Match EnvCommand: later ENV values override arguments of the same name.
				if cmd.Unset || config.FF.EnvOverrideArg {
					for _, key := range keys {
						ba.RemoveArg(key)
					}
				} else {
					for _, keyVal := range cmd.Env {
						ba.RemoveArg(keyVal.Key)
					}
				}
				image, err = mutate.Config(image, cfg.Config)
				if err != nil {
					return nil, nil, nil, nil, err
				}
			case *instructions.ArgCommand:
				for _, arg := range cmd.Args {
					k, v, err := commands.ParseArg(arg.Key, arg.Value, cfg.Config.Env, ba)
					if err != nil {
						return nil, nil, nil, nil, err
					}
					ba.AddArg(k, v)
				}
			}
		}
		images[s.Index] = image
		stageArgs[s.Index] = ba
	}
	for i := range depGraph {
		slices.Sort(depGraph[i])
		depGraph[i] = slices.Compact(depGraph[i])
	}
	for i := range mountDeps {
		slices.Sort(mountDeps[i])
		mountDeps[i] = slices.Compact(mountDeps[i])
	}
	return depGraph, mountDeps, copySources, addSources, nil
}

// for testing
var (
	Out io.Writer = os.Stdout
)

type pushedLayer struct {
	name   string
	key    v1.Hash
	origin *name.Repository
}

func RenderStages(w io.Writer, stages []config.KanikoStage, cacheInfo []*stageCacheInfo, bakeTargets []*config.KanikoOptions, fileContexts []util.FileContext, crossStageDependencies map[int][]string, mountDependencies map[int][]string, layerCaches []*memoizedLayerCache, externalImageDigests map[string]string, sharedRemote map[string]bool, layerActions map[int]map[int]layerAction) (retErr error) {
	printf := func(format string, args ...any) {
		if retErr == nil {
			_, retErr = fmt.Fprintf(w, format, args...)
		}
	}

	opts := bakeTargets[0]
	if opts.PreserveContext {
		printf("SAVE CONTEXT\n")
	}
	if opts.PreCleanup {
		printf("CLEAN\n")
	}
	// a bake or a build with --test-target pushes only once all stages finish, see cmd/executor/cmd/root.go
	var pushes bytes.Buffer
	pushf := printf
	if len(bakeTargets) > 1 || opts.TestTarget != "" {
		pushf = func(format string, args ...any) {
			fmt.Fprintf(&pushes, format, args...)
		}
	}
	sources := mounts.Snapshot()
	stageLayers := map[int][]pushedLayer{}
	stageMediaTypes := map[int]types.MediaType{}
	stageHasZstd := map[int]bool{}
	savedStage := map[int]bool{}
	for _, ref := range slices.Sorted(maps.Keys(externalImageDigests)) {
		if sharedRemote[externalImageDigests[ref]] {
			printf("FETCH %s\n", ref)
			printf("UNPACK %s %s%s\n", ref, config.KanikoInterStageDepsDir, ref)
		} else {
			printf("STREAM %s %s%s\n", ref, config.KanikoInterStageDepsDir, ref)
		}
	}
	for i, s := range stages {
		opts, fileContext, layerCache := bakeTargets[s.BakeTarget], fileContexts[s.BakeTarget], layerCaches[s.BakeTarget]
		resetFlag := ""
		if len(s.Reset) > 0 {
			resetFlag = "--reset=" + strings.Join(s.Reset, ",") + " "
		}
		if s.Name != "" {
			printf("FROM %s%s AS %s\n", resetFlag, s.BaseName, s.Name)
		} else {
			printf("FROM %s%s\n", resetFlag, s.BaseName)
		}
		var layers []pushedLayer
		var mediaType types.MediaType
		if s.BaseImageStoredLocally {
			if s.Test && !savedStage[s.BaseImageIndex] {
				if s.Unpack && !s.InheritFS {
					printf("  UNPACK %s\n", s.BaseName)
				}
			} else if !s.InheritFS {
				printf("  UNPACK %s%d\n", config.KanikoIntermediateStagesDir, s.BaseImageIndex)
			}
			// The stored stage is read back from its layout, which does not know where a layer came from.
			for _, l := range stageLayers[s.BaseImageIndex] {
				layers = append(layers, pushedLayer{name: l.name, key: l.key})
			}
			mediaType = stageMediaTypes[s.BaseImageIndex]
			stageHasZstd[s.Index] = stageHasZstd[s.BaseImageIndex]
		} else {
			if sharedRemote[s.BaseImageDigest] {
				printf("  FETCH %s\n", s.BaseName)
				printf("  UNPACK %s\n", s.BaseName)
			} else if s.BaseName != constants.NoBaseImage {
				printf("  STREAM %s\n", s.BaseName)
			}
			base := image_util.EmptyBaseImage
			if s.BaseImageDigest != "" {
				var err error
				base, err = image_util.RetrieveSourceImage(s, opts)
				if err != nil {
					return err
				}
			}
			base, err := applyImageFormat(base, opts.ImageFormat)
			if err != nil {
				return err
			}
			baseLayers, err := base.Layers()
			if err != nil {
				return err
			}
			for _, l := range baseLayers {
				digest, err := l.Digest()
				if err != nil {
					return err
				}
				layer := pushedLayer{name: digest.String(), key: digest}
				// a stored base comes back from its layout without a source
				ml, ok := l.(*ggcrremote.MountableLayer)
				if ok && !sharedRemote[s.BaseImageDigest] {
					repo := ml.Reference.Context()
					layer.origin = &repo
				}
				layers = append(layers, layer)
			}
			mediaType, err = base.MediaType()
			if err != nil {
				return err
			}
			stageHasZstd[s.Index], err = hasZstdLayers(base)
			if err != nil {
				return err
			}
		}
		stageMediaTypes[s.Index] = mediaType
		if !layersRead(s.SaveStage, s.Final, s.Push, s.Test, s.UnpackedByTest, opts) {
			printf("  SKIP SNAPSHOTS\n")
		}
		stageOpts := inheritCompression(opts, mediaType, stageHasZstd[s.Index])
		addCacheDir := ""
		if opts.Cache {
			addCacheDir = opts.CacheDir
		}
		for jdx, c := range s.Commands {
			command, err := commands.GetCommand(c, fileContext, opts.Secrets, opts.RunV2, opts.CacheCopyLayers, opts.CacheRunLayers, addCacheDir)
			if err != nil {
				return err
			}
			if command == nil {
				continue
			}
			printf("%s\n", command)
			action := layerActions[s.Index][jdx]
			snapshots := shouldTakeSnapshot(command.MetadataOnly(), jdx == len(s.Commands)-1, opts)
			var key v1.Hash
			var origin *name.Repository
			if opts.Cache && opts.CacheCopyLayers && config.FF.InferCrossStageCacheKey && config.FF.CacheLookahead {
				if copyCmd, ok := c.(*instructions.CopyCommand); ok && copyCmd.From != "" {
					ci := cacheInfo[s.Index]
					if ck := ci.redirectKeys[jdx]; ck != "" {
						if ci.redirectHits[jdx] {
							printf("  CACHE REDIRECT HIT: %s\n", ck)
						} else {
							printf("  CACHE REDIRECT MISS: %s\n", ck)
						}
					}
				}
			}
			if opts.Cache && config.FF.CacheLookahead {
				ci := cacheInfo[s.Index]
				if ck := ci.cacheKeys[jdx]; ck != "" {
					stored := storedLayerPath(s.BakeTarget, ck)
					if ci.cacheHits[jdx] {
						if action == layerLoad {
							printf("  LOAD %s\n", stored)
						} else {
							printf("  CACHE HIT: %s\n", ck)
						}
						cached, err := layerCache.RetrieveLayer(ck)
						if err == nil {
							cachedLayers, err := cached.Layers()
							if err == nil && len(cachedLayers) == 1 && snapshots {
								key, origin, err = planLayerMediaType(cachedLayers[0], mediaType, stageOpts)
								if err != nil {
									return err
								}
							}
						}
					} else if action == layerLoad {
						printf("  LOAD %s\n", stored)
						if snapshots {
							key = mounts.PlannedDigest(ck)
						}
					} else {
						printf("  CACHE MISS: %s\n", ck)
						if snapshots && command.ShouldCacheOutput() && len(opts.CacheTo) > 0 {
							key = mounts.PlannedDigest(ck)
							var repos []name.Repository
							for _, repo := range opts.CacheTo {
								cacheRef := cache.Ref(repo, ck)
								printf("  UPLOAD %s\n", cacheRef)
								tag, err := name.NewTag(cacheRef, name.WeakValidation)
								if err != nil {
									return err
								}
								repos = append(repos, tag.Context())
							}
							sources[key] = repos
						}
					}
					if action == layerStore {
						printf("  STORE %s\n", stored)
					}
				}
			}
			if snapshots {
				layers = append(layers, pushedLayer{name: command.String(), key: key, origin: origin})
			}
		}
		stageLayers[s.Index] = layers
		if s.Push && !opts.NoPush {
			pushf("PUSH %v\n", opts.Destinations)
			var registries []string
			for _, destination := range opts.Destinations {
				dest, err := name.NewTag(destination, name.WeakValidation)
				if err != nil {
					return err
				}
				registries = append(registries, dest.RegistryStr())
			}
			for _, l := range layers {
				var source name.Repository
				serves := len(registries) > 0
				for _, registry := range registries {
					i, ok := mounts.Mountable(sources[l.key], registry)
					switch {
					case config.FF.CrossRepoMount && ok:
						source = sources[l.key][i]
					case l.origin != nil && l.origin.RegistryStr() == registry:
						source = *l.origin
					default:
						serves = false
					}
				}
				if serves {
					pushf("  MOUNT %s FROM %s\n", l.name, source)
				} else {
					pushf("  UPLOAD %s\n", l.name)
				}
			}
		}
		if s.Final {
			if opts.Cleanup {
				printf("CLEAN\n")
			}
			printf("%s", pushes.String())
			return retErr
		}
		if s.SaveStage {
			savedStage[s.Index] = true
			printf("SAVE STAGE %s%d\n", config.KanikoIntermediateStagesDir, s.Index)
		}
		filesToSave := slices.Concat(crossStageDependencies[s.Index], mountDependencies[s.Index])
		if len(filesToSave) > 0 {
			printf("SAVE FILES %v %s%d\n", filesToSave, config.KanikoInterStageDepsDir, s.Index)
		}
		endsBakeTarget := i+1 < len(stages) && stages[i+1].BakeTarget != s.BakeTarget
		if !config.FF.ImageStages || (s.Unpack || (s.Index == 0 && opts.InitialFSUnpacked)) && !s.KeepFS || endsBakeTarget {
			printf("CLEAN\n")
		}
		printf("\n")
	}
	assert.Unreachable("we should always have a final stage")
	return retErr
}

func stagesOfBakeTarget(stages []config.KanikoStage, bakeTarget int) []config.KanikoStage {
	var own []config.KanikoStage
	for _, s := range stages {
		if s.BakeTarget == bakeTarget {
			own = append(own, s)
		}
	}
	return own
}

// DoBuild is kept for code that imports kaniko.
func DoBuild(opts *config.KanikoOptions) (*Output, error) {
	outputs := make(chan *Output, 1)
	err := BuildImages([]*config.KanikoOptions{opts}, outputs)
	if err != nil {
		return nil, err
	}
	close(outputs)
	return <-outputs, nil
}

func sourceDateEpoch(metaArgs []instructions.ArgCommand, buildArgs []string) (time.Time, error) {
	var value string
	for _, cmd := range metaArgs {
		for _, arg := range cmd.Args {
			if arg.Key == "SOURCE_DATE_EPOCH" && arg.Value != nil {
				value = *arg.Value
			}
		}
	}
	for _, arg := range buildArgs {
		key, v, _ := strings.Cut(arg, "=")
		if key == "SOURCE_DATE_EPOCH" {
			value = v
		}
	}
	if value == "" {
		return time.Time{}, nil
	}
	seconds, err := strconv.ParseInt(value, 10, 64)
	if err != nil || seconds < 0 {
		return time.Time{}, fmt.Errorf("invalid SOURCE_DATE_EPOCH %q, want a non-negative integer", value)
	}
	return time.Unix(seconds, 0).UTC(), nil
}

// bake targets share one build context and either all or none use the cache, see sharesBuild
func BuildImages(bakeTargets []*config.KanikoOptions, outputs chan<- *Output) (retErr error) {
	opts := bakeTargets[0]
	started := time.Now()
	stageFinalCacheKeys := make(map[int]string)

	_, endPlanning := timing.Scope("Planning")
	defer endPlanning()

	var predefinedArgs []string
	var err error
	if config.FF.FromPredefinedArgs {
		predefinedArgs, err = dockerfile.PredefinedArgs(opts.CustomPlatform)
		if err != nil {
			return err
		}
	}

	bakeTargets = slices.Clone(bakeTargets)
	var kanikoStages []config.KanikoStage
	externalImages := make([][]string, len(bakeTargets))
	offset := 0
	for i, bakeTarget := range bakeTargets {
		// external images are keyed by ref alone, so it must resolve to one platform
		if bakeTarget.CustomPlatform != opts.CustomPlatform {
			return fmt.Errorf("bake targets must share one platform, got %q and %q", opts.CustomPlatform, bakeTarget.CustomPlatform)
		}
		useSourceDateEpoch := bakeTarget.Reproducible && config.FF.SourceDateEpoch
		if env, ok := os.LookupEnv("SOURCE_DATE_EPOCH"); ok && useSourceDateEpoch {
			// first, so that an explicit --build-arg wins
			local := *bakeTarget
			local.BuildArgs = append([]string{"SOURCE_DATE_EPOCH=" + env}, bakeTarget.BuildArgs...)
			bakeTarget = &local
			bakeTargets[i] = bakeTarget
		}
		t := timing.Start("Parsing Dockerfile")
		stages, metaArgs, err := dockerfile.ParseStages(bakeTarget.DockerfilePath, predefinedArgs, bakeTarget.BuildArgs)
		t.End()
		if err != nil {
			return err
		}
		if useSourceDateEpoch {
			bakeTarget.SourceDateEpoch, err = sourceDateEpoch(metaArgs, bakeTarget.BuildArgs)
			if err != nil {
				return err
			}
		}
		own, external, err := dockerfile.MakeKanikoStages(bakeTarget, stages, metaArgs)
		if err != nil {
			return err
		}

		externalImages[i] = external
		shift := func(from string) string {
			index, err := strconv.Atoi(from)
			if err != nil {
				return from
			}
			return strconv.Itoa(index + offset)
		}
		for _, s := range own {
			s.BakeTarget = i
			s.Index += offset
			if s.BaseImageStoredLocally {
				s.BaseImageIndex += offset
			}
			for _, cmd := range s.Commands {
				switch c := cmd.(type) {
				case *instructions.CopyCommand:
					c.From = shift(c.From)
				case *instructions.RunCommand:
					for _, m := range dockerfile.CrossStageMounts(c) {
						m.From = shift(m.From)
					}
				}
			}
			kanikoStages = append(kanikoStages, s)
		}
		offset = kanikoStages[len(kanikoStages)-1].Index + 1
		if i < len(bakeTargets)-1 {
			last := &kanikoStages[len(kanikoStages)-1]
			last.Final = false
			// MakeKanikoStages sets SaveStage on every push stage and relies on Final to skip it
			last.SaveStage = false
		}
	}
	opts = bakeTargets[0]
	stageNames := map[int]string{}
	targetOf := map[int]int{}
	for _, s := range kanikoStages {
		stageNames[s.Index] = s.Name
		targetOf[s.Index] = s.BakeTarget

		var froms []string
		if s.BaseImageStoredLocally {
			froms = append(froms, strconv.Itoa(s.BaseImageIndex))
		}
		for _, cmd := range s.Commands {
			switch c := cmd.(type) {
			case *instructions.CopyCommand:
				froms = append(froms, c.From)
			case *instructions.RunCommand:
				if config.FF.RunCrossStageBindMount {
					for _, m := range dockerfile.CrossStageMounts(c) {
						froms = append(froms, m.From)
					}
				}
			}
		}
		for _, from := range froms {
			index, err := strconv.Atoi(from)
			if err != nil {
				continue
			}
			target, ok := targetOf[index]
			assert.Assert("executor.build.ref-same-target", ok && target == s.BakeTarget, "stage %d of bake target %d refers to stage %d, which is not one of its own", s.Index, s.BakeTarget, index)
		}
	}

	fileContexts := make([]util.FileContext, len(bakeTargets))
	for i, bakeTarget := range bakeTargets {
		fileContexts[i], err = util.NewFileContextFromDockerfile(bakeTarget.DockerfilePath, bakeTarget.SrcContext)
		if err != nil {
			return err
		}
	}

	crossStageDependencies := map[int][]string{}
	mountDependencies := map[int][]string{}
	copySources := map[*instructions.CopyCommand][]string{}
	for i, bakeTarget := range bakeTargets {
		crossStage, mount, sources, _, err := CalculateDependencies(stagesOfBakeTarget(kanikoStages, i), bakeTarget, fileContexts[i], nil)
		if err != nil {
			return err
		}
		maps.Copy(crossStageDependencies, crossStage)
		maps.Copy(mountDependencies, mount)
		maps.Copy(copySources, sources)
	}
	logrus.Infof("Built cross stage deps: %v", crossStageDependencies)

	assert.Assert("executor.build.stages-nonempty", len(kanikoStages) > 0, "no stages to build")

	// Some stages may refer to other random images, not previous stages
	externalImageDigests := map[string]string{}
	extraStageImages := map[string]v1.Image{}
	bakeTargetImageDigests := make([]map[string]string, len(bakeTargets))
	baseArgs := make([]*dockerfile.BuildArgs, len(bakeTargets))
	for i, bakeTarget := range bakeTargets {
		own := stagesOfBakeTarget(kanikoStages, i)
		digests, images, err := resolveExtraStageDigests(own, externalImages[i], bakeTarget)
		if err != nil {
			return err
		}
		bakeTargetImageDigests[i] = digests
		if bakeTarget.TestTarget != "" {
			bakeTargetImageDigests[i] = filterNonTestDigests(own, digests)
		}
		maps.Copy(externalImageDigests, digests)
		maps.Copy(extraStageImages, images)
		baseArgs[i] = dockerfile.NewBuildArgs(bakeTarget.BuildArgs)
		err = baseArgs[i].InitPredefinedArgs(bakeTarget.CustomPlatform, targetStageName(own))
		if err != nil {
			return err
		}
	}
	lastStage := kanikoStages[len(kanikoStages)-1]
	assert.Assert("executor.build.last-stage-final", lastStage.Final, "last stage (index %d, name %q) must be the final stage", lastStage.Index, lastStage.Name)

	stageArgs := make([]*dockerfile.BuildArgs, lastStage.Index+1)
	cacheInfo := make([]*stageCacheInfo, lastStage.Index+1)
	stageBuilders := make([]*stageBuilder, lastStage.Index+1)
	layerCaches := make([]*memoizedLayerCache, len(bakeTargets))
	for i, bakeTarget := range bakeTargets {
		layerCaches[i] = newMemoizedLayerCache(NewLayerCache(bakeTarget))
	}
	if opts.Cache && config.FF.CacheLookahead {
		images := make([]v1.Image, lastStage.Index+1)
		stageConfigs := make([]v1.Config, lastStage.Index+1)
		for _, stage := range kanikoStages {
			opts, fileContext, layerCache := bakeTargets[stage.BakeTarget], fileContexts[stage.BakeTarget], layerCaches[stage.BakeTarget]
			var baseImage v1.Image
			if stage.BaseImageStoredLocally {
				baseImage = images[stage.BaseImageIndex]
			} else {
				baseImage, err = image_util.RetrieveSourceImage(stage, opts)
				if err != nil {
					return fmt.Errorf("precompute: failed to get baseImage: %w", err)
				}
			}
			args := baseArgs[stage.BakeTarget]
			if stage.BaseImageStoredLocally {
				args = resetArgs(stage, stageArgs[stage.BaseImageIndex], stageConfigs[stage.BaseImageIndex].Env)
			}
			assert.Assert("executor.build.stage-order", args != nil, "stages must be processed in order: base stage %d not yet in stageArgs", stage.BaseImageIndex)
			if stage.Test {
				sb, err := newTestStageBuilder(baseImage, args, opts, stage, fileContext)
				if err != nil {
					return err
				}
				sb.stageNames = stageNames
				n := len(sb.cmds)
				cacheInfo[stage.Index] = &stageCacheInfo{
					redirectKeys: make([]string, n),
					redirectHits: make([]bool, n),
					cacheKeys:    make([]string, n),
					cacheHits:    make([]bool, n),
				}
				stageArgs[stage.Index] = sb.args
				stageConfigs[stage.Index] = sb.cf.Config
				images[stage.Index] = baseImage
				stageBuilders[stage.Index] = sb
				continue
			}
			baseImage, err = image_util.WithImageConfigType(image_util.WithoutAnnotations(baseImage))
			if err != nil {
				return fmt.Errorf("precompute: %w", err)
			}
			if config.FF.StripLayerAnnotations {
				baseImage, err = image_util.WithoutLayerAnnotations(baseImage)
				if err != nil {
					return fmt.Errorf("precompute: %w", err)
				}
			}
			// CanonicalStream needs aligned history
			if config.FF.AlignHistory || !opts.SourceDateEpoch.IsZero() {
				baseImage, err = image_util.AlignHistory(baseImage)
				if err != nil {
					return fmt.Errorf("precompute: %w", err)
				}
			}

			sb, err := newStageBuilder(baseImage, args, opts, stage, fileContext)
			if err != nil {
				return err
			}
			sb.stageNames = stageNames

			var compositeKey *CompositeCache
			if stage.BaseImageStoredLocally {
				if cacheKey, ok := stageFinalCacheKeys[stage.BaseImageIndex]; ok {
					compositeKey = ResumeCompositeCache(cacheKey)
				}
			} else if config.FF.PlatformCacheKey {
				compositeKey = NewCompositeCache(sb.baseImageDigest, sb.platformKey)
			} else {
				compositeKey = NewCompositeCache(sb.baseImageDigest)
			}
			if len(stage.Reset) > 0 && compositeKey != nil {
				compositeKey.AddKey("--reset=" + strings.Join(stage.Reset, ","))
			}

			cfg := sb.cf.Config
			if stage.BaseImageStoredLocally {
				cfg = stageConfigs[stage.BaseImageIndex]
				resetConfig(&cfg, stage.Reset)
			}
			finalCacheKey, ci, resultCfg, err := sb.optimize(compositeKey, cfg, sb.args, opts, fileContext, layerCache, stageFinalCacheKeys, externalImageDigests, false)
			if err != nil {
				return fmt.Errorf("precompute: failed to optimize stage %d: %w", stage.Index, err)
			}
			cacheInfo[stage.Index] = ci
			if finalCacheKey != "" {
				stageFinalCacheKeys[stage.Index] = finalCacheKey
			}
			stageArgs[stage.Index] = sb.args
			stageConfigs[stage.Index] = resultCfg
			images[stage.Index] = baseImage
			stageBuilders[stage.Index] = sb
		}
	}

	fetchedImageDigests := externalImageDigests
	// rolling cache keys are required, only resumable states keep the keys of
	// squashed and unsquashed chains identical
	if opts.Cache && opts.CacheCopyLayers && config.FF.SkipCachedStages && config.FF.CacheLookahead && config.FF.InferCrossStageCacheKey && config.FF.RollingCacheKey {
		buildTargets := make(map[int]bool)
		position := make(map[int]int)
		stagesDependencies := make(map[int]int)
		savedStageDeps := make(map[int]int)
		copyDependencies := make(map[int]int)
		readImageDigests := make(map[string]string)
		for i, s := range kanikoStages {
			isTarget := slices.ContainsFunc(bakeTargets[s.BakeTarget].Target, func(t string) bool { return strings.EqualFold(t, s.Name) })
			if s.Push || s.Final || s.Test || isTarget {
				buildTargets[s.Index] = true
			}
			position[s.Index] = i
		}
		for _, s := range slices.Backward(kanikoStages) {
			if !buildTargets[s.Index] && stagesDependencies[s.Index] == 0 && copyDependencies[s.Index] == 0 {
				// counts only grow from later stages, liveness is final here
				logrus.Infof("Eliminating stage '%v' [idx: '%v'], all consumers are served from cache", s.BaseName, s.Index)
				continue
			}
			if s.BaseImageStoredLocally {
				stagesDependencies[s.BaseImageIndex]++
				if !s.Test {
					savedStageDeps[s.BaseImageIndex]++
				}
			}
			for _, c := range stageBuilders[s.Index].cmds {
				switch cmd := c.(type) {
				case *commands.CopyCommand:
					if copyFromIndex, err := strconv.Atoi(cmd.From()); err == nil {
						copyDependencies[copyFromIndex]++
					} else if cmd.From() != "" {
						readImageDigests[cmd.From()] = externalImageDigests[cmd.From()]
					}
				case *commands.RunCommand, *commands.RunMarkerCommand:
					for _, from := range commands.MountSources(cmd) {
						fromIndex, err := strconv.Atoi(from)
						if err == nil {
							copyDependencies[fromIndex]++
						} else {
							readImageDigests[from] = externalImageDigests[from]
						}
					}
				}
			}
		}
	squash:
		for i, s := range kanikoStages {
			if buildTargets[s.Index] || stagesDependencies[s.Index] > 0 || copyDependencies[s.Index] > 0 {
				if s.BaseImageStoredLocally && !kanikoStages[position[s.BaseImageIndex]].Push && kanikoStages[position[s.BaseImageIndex]].TestOnly == s.TestOnly && stagesDependencies[s.BaseImageIndex] == 1 && copyDependencies[s.BaseImageIndex] == 0 && len(s.Reset) == 0 {
					sb := kanikoStages[position[s.BaseImageIndex]]
					for _, c := range sb.Commands {
						_, isOnbuild := c.(*instructions.OnbuildCommand)
						if isOnbuild {
							// mz960: squashing drops the base stage's ONBUILD declarations, so the
							// merged chain hashes fewer commands than the lookahead did and every
							// key after the ONBUILD diverges
							continue squash
						}
					}
					// squash stages[i] into stages[i].BaseName
					logrus.Infof("Squashing stages: %s into %s", s.Name, sb.Name)
					// We squash the base stage into the current stage because,
					// no one else depends on the base stage so it can be freely moved,
					// the current stage might depend on other stages so it is not safe to move it.
					cacheInfo[s.Index] = mergeStageCacheInfo(cacheInfo[sb.Index], sb.Commands, cacheInfo[s.Index])
					kanikoStages[i] = dockerfile.Squash(sb, s)
					stagesDependencies[s.BaseImageIndex] = 0
					savedStageDeps[s.BaseImageIndex] = 0
				}
			}
		}
		var onlyUsedStages []config.KanikoStage
		for i, s := range kanikoStages {
			if buildTargets[s.Index] || stagesDependencies[s.Index] > 0 || copyDependencies[s.Index] > 0 {
				endsBakeTarget := i+1 < len(kanikoStages) && kanikoStages[i+1].BakeTarget != s.BakeTarget
				s.SaveStage = savedStageDeps[s.Index] > 0 && !endsBakeTarget
				onlyUsedStages = append(onlyUsedStages, s)
			}
		}
		kanikoStages = onlyUsedStages

		if config.FF.SkipCachedSources {
			fetchedImageDigests = readImageDigests
			crossStageDependencies, mountDependencies = map[int][]string{}, map[int][]string{}
			for i, bakeTarget := range bakeTargets {
				crossStage, mount, _, _, err := CalculateDependencies(stagesOfBakeTarget(kanikoStages, i), bakeTarget, fileContexts[i], cacheInfo)
				if err != nil {
					return err
				}
				maps.Copy(crossStageDependencies, crossStage)
				maps.Copy(mountDependencies, mount)
			}
		}
	}

	var layerActions map[int]map[int]layerAction
	if opts.Cache && config.FF.CacheLookahead && config.FF.SharedLayerCache {
		layerActions = map[int]map[int]layerAction{}
		for i, bakeTarget := range bakeTargets {
			actions, err := sharedLayers(stagesOfBakeTarget(kanikoStages, i), cacheInfo, crossStageDependencies, mountDependencies, bakeTarget, fileContexts[i])
			if err != nil {
				return err
			}
			maps.Copy(layerActions, actions)
		}
	}

	unpacks := map[int]bool{}
	for i, bakeTarget := range bakeTargets {
		targetUnpacks, err := needsUnpack(stagesOfBakeTarget(kanikoStages, i), cacheInfo, crossStageDependencies, mountDependencies, layerActions, bakeTarget, fileContexts[i])
		if err != nil {
			return err
		}
		maps.Copy(unpacks, targetUnpacks)
	}
	for i := range kanikoStages {
		kanikoStages[i].Unpack = unpacks[kanikoStages[i].Index]
	}
	if config.FF.SkipInterstageCleanup && config.FF.ImageStages {
		kanikoStages = planStageReuse(kanikoStages, opts)
	}
	stagePos := make(map[int]int, len(kanikoStages))
	for i, s := range kanikoStages {
		stagePos[s.Index] = i
	}
	for _, s := range kanikoStages {
		if s.Test && s.Unpack && !s.InheritFS {
			kanikoStages[stagePos[s.BaseImageIndex]].UnpackedByTest = true
		}
	}

	var sharedRemote map[string]bool
	if config.FF.SharedBaseCache {
		sharedRemote, err = sharedRemoteImages(kanikoStages, fetchedImageDigests, bakeTargets)
		if err != nil {
			return err
		}
	}

	tracePlan := os.Getenv(tracing.EndpointEnv) != "" && !config.EnvBool(tracing.OmitDockerfileEnv)
	printPlan := opts.Dryrun || config.EnvBool("KANIKO_PRINT_PLAN")
	if printPlan || tracePlan {
		var plan bytes.Buffer
		err := RenderStages(&plan, kanikoStages, cacheInfo, bakeTargets, fileContexts, crossStageDependencies, mountDependencies, layerCaches, fetchedImageDigests, sharedRemote, layerActions)
		redacted := hint.RedactTokens(plan.String())
		if printPlan {
			if _, werr := io.WriteString(Out, redacted); err == nil {
				err = werr
			}
		}
		if err != nil {
			return err
		}
		if tracePlan {
			tracing.SetPlan(redacted)
		}
		if opts.Dryrun {
			return nil
		}
	}

	if err := downloadExtraStages(extraStageImages, fetchedImageDigests, sharedRemote); err != nil {
		return err
	}

	var tarball string
	err = util.InitIgnoreList()
	if err != nil {
		return fmt.Errorf("failed to initialize ignore list: %w", err)
	}
	snapshotter, err := makeSnapshotter(opts)
	if err != nil {
		return err
	}
	if opts.PreserveContext {
		if len(kanikoStages) > 1 || opts.PreCleanup || opts.Cleanup {
			logrus.Info("Creating snapshot of build context")
			t := timing.StartCounted("Snapshotting context")
			var added []string
			tarball, added, _, err = snapshotter.TakeSnapshotFS()
			if err == nil && t.IsRecording() {
				t.SetAttributes(attribute.Int("kaniko.snapshot.files_added", len(added)))
				fi, serr := os.Stat(tarball)
				if serr == nil {
					t.SetAttributes(attribute.Int64("kaniko.snapshot.tar_bytes", fi.Size()))
				}
			}
			t.End()
			if err != nil {
				return err
			}
		} else {
			logrus.Info("Skipping context snapshot as no-one requires it")
		}
	}
	if opts.PreCleanup {
		if err = util.DeleteFilesystem(); err != nil {
			return err
		}
		snapshotter.Reset()
	}

	// Deferred before the cleanup below so LIFO order closes the final stage
	// only after the filesystem cleanup has run inside its span.
	endStage := func() {}
	defer func() { endStage() }()

	if opts.Cleanup {
		defer assignIfNil(&retErr, func() error {
			if err = util.DeleteFilesystem(); err != nil {
				return err
			}
			if opts.PreserveContext {
				if tarball == "" {
					return errors.New("context snapshot is missing")
				}
				t := timing.Start("Restoring context")
				_, err := util.UnpackLocalTarArchive(tarball, config.RootDir, nil, nil)
				t.End()
				if err != nil {
					return fmt.Errorf("failed to unpack context snapshot: %w", err)
				}
				logrus.Info("Context restored")
			}
			return nil
		})
	}

	endPlanning()
	copied := map[int]snapshot.PathRefs{}
	// the stage whose remote base sits at the bottom of each stage's chain of local bases
	remoteBase := make([]config.KanikoStage, lastStage.Index+1)
	remoteBaseImage := make([]v1.Image, lastStage.Index+1)
	// the layers of these stages are part of the pushed image
	inImage := map[int]bool{}
	for _, stage := range slices.Backward(kanikoStages) {
		if stage.Push {
			inImage[stage.Index] = true
		}
		if inImage[stage.Index] && stage.BaseImageStoredLocally {
			inImage[stage.BaseImageIndex] = true
		}
	}
	inMemoryStages := map[int]v1.Image{}
	heldStage := -1
	for i, stage := range kanikoStages {
		opts, fileContext, layerCache := bakeTargets[stage.BakeTarget], fileContexts[stage.BakeTarget], layerCaches[stage.BakeTarget]
		remoteBase[stage.Index] = stage
		if stage.BaseImageStoredLocally {
			remoteBase[stage.Index] = remoteBase[stage.BaseImageIndex]
		}
		// a bake target builds as if nothing had run before it
		if i > 0 && kanikoStages[i-1].BakeTarget != stage.BakeTarget {
			WaitCachePushes()
			err = util.ResetVolumes()
			if err != nil {
				return fmt.Errorf("failed to initialize ignore list: %w", err)
			}
			err = util.DeleteFilesystem()
			if err != nil {
				return fmt.Errorf("deleting file system before stage %d: %w", stage.Index, err)
			}
			heldStage = -1
			snapshotter, err = makeSnapshotter(opts)
			if err != nil {
				return err
			}
			started = time.Now()
		}
		endStage()
		stageSpan, closeStage := timing.Scope("Stage")
		stageSpan.SetAttributes(
			attribute.Int("kaniko.stage", stage.Index),
			attribute.String("kaniko.stage.name", stage.Name),
		)
		endStage = closeStage

		if stage.Test {
			baseImage := inMemoryStages[stage.BaseImageIndex]
			assert.Assert("executor.build.test-base-built", baseImage != nil, "test stage %d references stage %d which has not been built yet", stage.Index, stage.BaseImageIndex)
			baseConfig, err := baseImage.ConfigFile()
			if err != nil {
				return err
			}
			args := resetArgs(stage, stageArgs[stage.BaseImageIndex], baseConfig.Config.Env)
			assert.Assert("executor.build.stage-order", args != nil, "stages must be processed in order: base stage %d not yet in stageArgs", stage.BaseImageIndex)
			sb, err := newTestStageBuilder(baseImage, args, opts, stage, fileContext)
			if err != nil {
				return err
			}
			sb.span = stageSpan
			sb.stageNames = stageNames
			if config.FF.SharedBaseCache {
				sb.plannedUnpack = &stage.Unpack
			}
			sb.dirtyFS = heldStage >= 0
			sb.inheritFS = stage.InheritFS && heldStage == stage.BaseImageIndex
			logrus.Infof("Building stage '%v' [idx: '%v', base-idx: '%v']",
				stage.BaseName, stage.Index, stage.BaseImageIndex)
			needsRootFS, err := sb.build(CompositeCache{}, testStageOptions(opts), fileContext, snapshotter, false, copySources, stageFinalCacheKeys, externalImageDigests, layerCache, nil, nil)
			if err != nil {
				return fmt.Errorf("error building stage: %w", err)
			}
			delete(inMemoryStages, stage.BaseImageIndex)
			if needsRootFS {
				heldStage = stage.Index
			} else if !sb.dirtyFS {
				heldStage = -1
			}
			if stage.Final {
				if sb.dirtyFS && !needsRootFS {
					err := util.DeleteFilesystem()
					if err != nil {
						return fmt.Errorf("deleting file system after stage %d: %w", stage.Index, err)
					}
				}
				return nil
			}
			sameBakeTarget := i+1 < len(kanikoStages) && kanikoStages[i+1].BakeTarget == stage.BakeTarget
			if sameBakeTarget && (!config.FF.ImageStages || heldStage >= 0 && !stage.KeepFS) {
				err := util.DeleteFilesystem()
				if err != nil {
					return fmt.Errorf("deleting file system after stage %d: %w", stage.Index, err)
				}
				snapshotter.Reset()
				heldStage = -1
			}
			continue
		}

		baseImage, err := retrieveBaseImage(stage, opts, sharedRemote[stage.BaseImageDigest])
		if err != nil {
			return fmt.Errorf("failed to get baseImage: %w", err)
		}
		baseImage, err = image_util.WithImageConfigType(image_util.WithoutAnnotations(baseImage))
		if err != nil {
			return err
		}
		if config.FF.StripLayerAnnotations {
			baseImage, err = image_util.WithoutLayerAnnotations(baseImage)
			if err != nil {
				return err
			}
		}
		if config.FF.AlignHistory || !opts.SourceDateEpoch.IsZero() {
			baseImage, err = image_util.AlignHistory(baseImage)
			if err != nil {
				return err
			}
		}
		remoteBaseImage[stage.Index] = baseImage

		args := baseArgs[stage.BakeTarget]
		if stage.BaseImageStoredLocally {
			remoteBaseImage[stage.Index] = remoteBaseImage[stage.BaseImageIndex]
			baseConfig, err := baseImage.ConfigFile()
			if err != nil {
				return err
			}
			args = resetArgs(stage, stageArgs[stage.BaseImageIndex], baseConfig.Config.Env)
		}
		assert.Assert("executor.build.stage-order", args != nil, "stages must be processed in order: base stage %d not yet in stageArgs", stage.BaseImageIndex)
		// args is a pointer but is cloned inside newStageBuilder, so sharing it is safe.
		sb, err := newStageBuilder(
			baseImage, args, opts, stage,
			fileContext)
		if err != nil {
			return err
		}
		sb.span = stageSpan
		sb.stageNames = stageNames
		if config.FF.LayerHints && opts.Reproducible && inImage[stage.Index] {
			sb.reproducibleSince = started
		}
		if config.FF.SharedBaseCache {
			sb.plannedUnpack = &stage.Unpack
		}
		sb.layerActions = layerActions[stage.Index]
		sb.dirtyFS = heldStage >= 0
		// a planned cache hit can leave a stage off the filesystem, then nothing is inherited from it
		sb.inheritFS = stage.InheritFS && heldStage == stage.BaseImageIndex
		logrus.Infof("Building stage '%v' [idx: '%v', base-idx: '%v']",
			stage.BaseName, stage.Index, stage.BaseImageIndex)

		// Set the initial cache key to be the base image digest
		var compositeKey *CompositeCache
		if stage.BaseImageStoredLocally {
			if cacheKey, ok := stageFinalCacheKeys[stage.BaseImageIndex]; ok {
				compositeKey = ResumeCompositeCache(cacheKey)
			}
		}
		if compositeKey == nil {
			if config.FF.PlatformCacheKey {
				compositeKey = NewCompositeCache(sb.baseImageDigest, sb.platformKey)
			} else {
				compositeKey = NewCompositeCache(sb.baseImageDigest)
			}
		}
		if len(stage.Reset) > 0 {
			compositeKey.AddKey("--reset=" + strings.Join(stage.Reset, ","))
		}

		// Apply optimizations to the instructions.
		precomputedKey := stageFinalCacheKeys[stage.Index]
		finalCacheKey, buildCi, _, err := sb.optimize(compositeKey, sb.cf.Config, sb.args.Clone(), opts, fileContext, layerCache, stageFinalCacheKeys, externalImageDigests, true)
		if err != nil {
			return fmt.Errorf("failed to optimize instructions: %w", err)
		}
		if opts.Cache && precomputedKey != "" {
			assert.Assert("executor.build.cache-lookahead", precomputedKey == finalCacheKey, "precomputed finalCacheKey %q != built finalCacheKey %q for stage %d", precomputedKey, finalCacheKey, stage.Index)
		}
		if opts.Cache && cacheInfo[stage.Index] != nil {
			precompute := cacheInfo[stage.Index]
			assert.Assert("executor.build.cache-lookahead.length", len(precompute.cacheKeys) == len(buildCi.cacheKeys), "stage %d: precompute cacheKeys length %d != build %d", stage.Index, len(precompute.cacheKeys), len(buildCi.cacheKeys))
			for i := range precompute.cacheKeys {
				if precompute.cacheKeys[i] != "" {
					assert.Assert("executor.build.cache-lookahead.cache-key", precompute.cacheKeys[i] == buildCi.cacheKeys[i], "stage %d cmd %d: precompute cacheKey %q != build %q", stage.Index, i, precompute.cacheKeys[i], buildCi.cacheKeys[i])
				}
				if precompute.redirectKeys[i] != "" {
					assert.Assert("executor.build.cache-lookahead.redirect-key", precompute.redirectKeys[i] == buildCi.redirectKeys[i], "stage %d cmd %d: precompute redirectKey %q != build %q", stage.Index, i, precompute.redirectKeys[i], buildCi.redirectKeys[i])
				}
			}
		}

		stageOutMediaType, err := sb.image.MediaType()
		if err != nil {
			return err
		}
		baseHasZstd, err := hasZstdLayers(baseImage)
		if err != nil {
			return err
		}
		stageOpts := inheritCompression(opts, stageOutMediaType, baseHasZstd)
		if stageOpts != opts {
			logrus.Infof("Compressing layers of stage %d with zstd like its base image", stage.Index)
		}

		stageArgs[stage.Index] = sb.args
		crossStageDeps := len(crossStageDependencies[stage.Index]) > 0 || len(mountDependencies[stage.Index]) > 0
		copied[stage.Index] = snapshot.PathRefs{}
		if stage.BaseImageStoredLocally {
			maps.Copy(copied[stage.Index], copied[stage.BaseImageIndex])
		}
		needsRootFS, err := sb.build(*compositeKey, stageOpts, fileContext, snapshotter, crossStageDeps, copySources, stageFinalCacheKeys, externalImageDigests, layerCache, buildCi, copied[stage.Index])
		if err != nil {
			return fmt.Errorf("error building stage: %w", err)
		}
		if needsRootFS {
			heldStage = stage.Index
		} else if !sb.dirtyFS {
			heldStage = -1
		}

		reviewConfig(stage, &sb.cf.Config)

		sourceImage, err := mutate.Config(sb.image, sb.cf.Config)
		if err != nil {
			return err
		}

		configFile, err := sourceImage.ConfigFile()
		if err != nil {
			return err
		}
		// mutate.Config above only carries the container config, so reapply the
		// image-level Author that MAINTAINER may have set on s.cf.
		configFile.Author = sb.cf.Author
		if stage.Platform == "" {
			configFile.OS = runtime.GOOS
			configFile.Architecture = runtime.GOARCH
		} else {
			platform, err := v1.ParsePlatform(stage.Platform)
			if err != nil {
				return fmt.Errorf("invalid platform %q: %w", stage.Platform, err)
			}
			configFile.OS = platform.OS
			configFile.Architecture = platform.Architecture
			configFile.Variant = platform.Variant
			configFile.OSVersion = platform.OSVersion
		}
		sourceImage, err = mutate.ConfigFile(sourceImage, configFile)
		if err != nil {
			return err
		}

		stageFinalCacheKeys[stage.Index] = finalCacheKey
		logrus.Debugf("Mapping stage idx %v to cachekey %v", stage.Index, finalCacheKey)

		if stage.Push {
			if config.FF.LayerHints && needsRootFS {
				reportAccountHints(config.RootDir, sb.cf.Config.User)
			}
			created := time.Now()
			sourceImage, err = mutate.CreatedAt(sourceImage, v1.Time{Time: created})
			if err != nil {
				return err
			}
			read := layersRead(stage.SaveStage, stage.Final, stage.Push, stage.Test, stage.UnpackedByTest, opts)
			if opts.Reproducible && read {
				reproducibleTimer := timing.Start("Making image reproducible")
				outMediaType := types.DockerManifestSchema2
				if config.FF.ReproduciblePreserveFormat {
					outMediaType, err = sourceImage.MediaType()
					if err != nil {
						reproducibleTimer.End()
						return err
					}
				}
				skipBaseRewrite := false
				// sync with pushStageRereadsBase
				if (config.FF.AlignHistory || !opts.SourceDateEpoch.IsZero()) && config.FF.ReproduciblePreserveBaseLayers && config.FF.ReproducibleSkipBaseRewrite {
					skippable, err := image_util.BaseRewriteSkippable(remoteBaseImage[stage.Index], outMediaType)
					if err != nil {
						reproducibleTimer.End()
						return err
					}
					skipBaseRewrite = skippable
				}
				switch {
				// mutate.Canonical can only zero timestamps
				case !opts.SourceDateEpoch.IsZero() || (config.FF.AlignHistory && config.FF.ReproducibleStream):
					format := defaultCanonicalFormat
					if config.FF.ReproduciblePreserveFormat {
						format = canonicalLayerFormat(outMediaType, stageOpts)
					}
					baseHistory := 0
					if skipBaseRewrite {
						baseCfg, err := remoteBaseImage[stage.Index].ConfigFile()
						if err != nil {
							reproducibleTimer.End()
							return err
						}
						baseHistory = len(baseCfg.History)
					}
					sourceImage, err = image_util.CanonicalStream(sourceImage, baseHistory, image_util.StreamLayers(config.KanikoLayersDir, format, opts.SourceDateEpoch), opts.SourceDateEpoch)
				case skipBaseRewrite && config.FF.ReproduciblePreserveFormat:
					sourceImage, err = image_util.CanonicalAboveBase(sourceImage, remoteBaseImage[stage.Index], getLayerOptionsForImage(outMediaType, stageOpts)...)
				case skipBaseRewrite:
					sourceImage, err = image_util.CanonicalAboveBase(sourceImage, remoteBaseImage[stage.Index])
				case config.FF.ReproduciblePreserveFormat:
					sourceImage, err = mutate.Canonical(sourceImage, getLayerOptionsForImage(outMediaType, stageOpts)...)
				default:
					sourceImage, err = mutate.Canonical(sourceImage)
				}
				if err != nil {
					reproducibleTimer.End()
					return err
				}
				if config.FF.ReproduciblePreserveBaseLayers {
					sourceImage, err = image_util.ReplaceBase(sourceImage, remoteBaseImage[stage.Index], outMediaType)
					if err != nil {
						reproducibleTimer.End()
						return err
					}
				}
				// ggcr workaround: mutate.Canonical and mutate.Append stack the layers onto empty.Image, so the manifest and config come back dockerv2 even when the layer options wrote OCI layers.
				sourceImage, err = image_util.WithMediaType(sourceImage, outMediaType)
				reproducibleTimer.SetAttributes(attribute.String("kaniko.image.media_type", string(outMediaType)))
				reproducibleTimer.End()
				if err != nil {
					return err
				}
			}
			if !sb.mixedBase {
				err = image_util.AssertConsistentMediaType(sourceImage)
				if err != nil {
					return err
				}
			}
			pushImage := sourceImage
			var pushIndex v1.ImageIndex
			annotations := map[string]string{}
			if opts.PredefinedAnnotations {
				if !opts.Reproducible {
					maps.Copy(annotations, buildenv.Annotations(opts.ContextSource))
					annotations[buildenv.AnnotationCreated] = created.UTC().Format(time.RFC3339)
				}
				if !opts.SourceDateEpoch.IsZero() {
					annotations[buildenv.AnnotationCreated] = opts.SourceDateEpoch.UTC().Format(time.RFC3339)
				}
				base := remoteBase[stage.Index]
				if base.BaseName != constants.NoBaseImage {
					annotations[buildenv.AnnotationBaseImageName] = buildenv.QualifiedReference(base.BaseName)
					annotations[buildenv.AnnotationBaseImageDigest] = base.BaseImageDigest
				}
			}
			maps.Copy(annotations, opts.Annotations)
			if len(annotations) > 0 {
				pushImage = mutate.Annotations(sourceImage, annotations).(v1.Image)
			}
			if opts.Provenance && read {
				statement, err := provenanceStatement(pushImage, opts, stagesOfBakeTarget(kanikoStages, stage.BakeTarget), bakeTargetImageDigests[stage.BakeTarget], started, created)
				if err != nil {
					return fmt.Errorf("creating provenance: %w", err)
				}
				attestation, err := provenance.Attestation(statement)
				if err != nil {
					return fmt.Errorf("creating attestation: %w", err)
				}
				indexAnnotations := map[string]string{}
				if opts.PredefinedAnnotations {
					maps.Copy(indexAnnotations, buildenv.Annotations(opts.ContextSource))
					if !opts.Reproducible {
						indexAnnotations[buildenv.AnnotationCreated] = created.UTC().Format(time.RFC3339)
					}
					if !opts.SourceDateEpoch.IsZero() {
						indexAnnotations[buildenv.AnnotationCreated] = opts.SourceDateEpoch.UTC().Format(time.RFC3339)
					}
				}
				maps.Copy(indexAnnotations, opts.Annotations)
				pushIndex, err = provenance.Index(pushImage, attestation, indexAnnotations)
				if err != nil {
					return fmt.Errorf("creating index: %w", err)
				}
			}
			outputs <- &Output{Image: pushImage, Index: pushIndex, BakeTarget: stage.BakeTarget}
			if opts.TestTarget != "" {
				inMemoryStages[stage.Index] = sourceImage
			}
		}
		if stage.Final {
			if sb.dirtyFS && !needsRootFS {
				err := util.DeleteFilesystem()
				if err != nil {
					return fmt.Errorf("deleting file system after stage %d: %w", stage.Index, err)
				}
			}
			return nil
		}
		if stage.SaveStage {
			if err := saveStage(strconv.Itoa(stage.Index), sourceImage); err != nil {
				return err
			}
		}

		files, err := filesToSave(crossStageDependencies[stage.Index], mountDependencies[stage.Index])
		if err != nil {
			return err
		}
		dstDir := filepath.Join(config.KanikoInterStageDepsDir, strconv.Itoa(stage.Index))
		_ = os.RemoveAll(dstDir)
		if err := os.MkdirAll(dstDir, mkdirPermissions); err != nil {
			return fmt.Errorf("to create workspace for stage %d: %w",
				stage.Index, err)
		}
		saveTimer := timing.Start("Saving files for later stages")
		saveTimer.SetAttributes(attribute.Int("kaniko.files", len(files)))
		if config.FF.NativeCopy {
			logrus.Infof("Saving files for later use: %v", files)
			if err := util.CopyPaths(config.RootDir, dstDir, files); err != nil {
				saveTimer.End()
				return fmt.Errorf("could not save files: %w", err)
			}
		} else {
			for _, p := range files {
				logrus.Infof("Saving file %s for later use", p)
				if err := util.CopyFileOrSymlink(p, dstDir, config.RootDir); err != nil {
					saveTimer.End()
					return fmt.Errorf("could not save file: %w", err)
				}
			}
		}
		saveTimer.End()

		// Delete the filesystem
		if !config.FF.ImageStages || heldStage >= 0 && !stage.KeepFS {
			if err := util.DeleteFilesystem(); err != nil {
				return fmt.Errorf("deleting file system after stage %d: %w", stage.Index, err)
			}
			snapshotter.Reset()
			heldStage = -1
		}
	}

	assert.Unreachable("we should always have a final stage")
	return nil
}

func assignIfNil(dst *error, fn func() error) {
	if err := fn(); err != nil && *dst == nil {
		*dst = err
	}
}

// filesToSave returns the files matching the patterns in deps and the existing paths in mountDeps.
// If a file is a symlink, it also returns the target file.
func filesToSave(deps []string, mountDeps []string) ([]string, error) {
	var matches []string
	for _, src := range deps {
		if strings.Contains(src, "/./") {
			srcs, _, err := commands.ParentsSources([]string{src}, config.RootDir)
			if err != nil {
				return nil, err
			}
			for _, s := range srcs {
				path := filepath.Join(config.RootDir, s)
				_, err := os.Lstat(path)
				if err != nil {
					// a missing source is reported by the COPY that reads it
					if !os.IsNotExist(err) {
						return nil, fmt.Errorf("checking copy source %s: %w", s, err)
					}
				} else {
					matches = append(matches, path)
				}
			}
		} else {
			srcs, err := filepath.Glob(filepath.Join(config.RootDir, src))
			if err != nil {
				return nil, err
			}
			matches = append(matches, srcs...)
		}
	}
	for _, src := range mountDeps {
		path := filepath.Join(config.RootDir, src)
		_, err := os.Lstat(path)
		if err != nil {
			// a missing source is reported by the RUN that mounts it
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("checking bind mount source %s: %w", src, err)
			}
		} else {
			matches = append(matches, path)
		}
	}
	srcFiles := []string{}
	for _, f := range matches {
		rel, err := filepath.Rel(config.RootDir, f)
		if err != nil {
			return nil, fmt.Errorf("could not find relative path to %s: %w", config.RootDir, err)
		}
		srcFiles = append(srcFiles, rel)
		link, err := util.EvalSymLink(f)
		if err != nil {
			continue
		}
		// a mount or the kaniko dir is not part of the stage, so the link stays dangling
		if util.CheckIgnoreList(link) {
			continue
		}
		link, err = filepath.Rel(config.RootDir, link)
		if err != nil {
			return nil, fmt.Errorf("could not find relative path to %s: %w", config.RootDir, err)
		}
		srcFiles = append(srcFiles, link)
		if config.FF.CopyFollowSymlink {
			seen := map[string]bool{}
			for p := f; !seen[p]; {
				seen[p] = true
				target, err := os.Readlink(p)
				if err != nil {
					break
				}
				if !filepath.IsAbs(target) {
					target = filepath.Join(filepath.Dir(p), target)
				}
				p = target
				if util.CheckIgnoreList(p) {
					break
				}
				rel, err := filepath.Rel(config.RootDir, p)
				if err != nil {
					return nil, fmt.Errorf("could not find relative path to %s: %w", config.RootDir, err)
				}
				srcFiles = append(srcFiles, rel)
			}
		}
	}
	// remove duplicates
	deduped := deduplicatePaths(srcFiles)

	return deduped, nil
}

// deduplicatePaths returns a deduplicated slice of shortest paths
// For example {"usr/lib", "usr/lib/ssl"} will return only {"usr/lib"}
func deduplicatePaths(paths []string) []string {
	if config.FF.StageSkipMounts && slices.Contains(paths, ".") {
		return []string{"."}
	}
	type node struct {
		children map[string]*node
		value    bool
	}

	root := &node{children: make(map[string]*node)}

	// Create a tree marking all present paths
	for _, f := range paths {
		parts := strings.Split(f, "/")
		current := root
		for i := 0; i < len(parts)-1; i++ {
			part := parts[i]
			if _, ok := current.children[part]; !ok {
				current.children[part] = &node{children: make(map[string]*node)}
			}
			current = current.children[part]
		}
		current.children[parts[len(parts)-1]] = &node{children: make(map[string]*node), value: true}
	}

	// Collect all paths
	deduped := []string{}
	var traverse func(*node, string)
	traverse = func(n *node, path string) {
		if n.value {
			deduped = append(deduped, strings.TrimPrefix(path, "/"))
			return
		}
		for k, v := range n.children {
			traverse(v, path+"/"+k)
		}
	}

	traverse(root, "")

	// Deduplication can only compress.
	assert.Assert("executor.dedup.size", len(deduped) <= len(paths), "deduplicatePaths: result must not exceed input size (got %d from %d)", len(deduped), len(paths))
	return deduped
}

func resolveExtraStageDigests(stages []config.KanikoStage, externalImages []string, opts *config.KanikoOptions) (map[string]string, map[string]v1.Image, error) {
	_, endResolve := timing.Scope("Resolving Extra Stage Digests")
	defer endResolve()

	externalImageDigests := make(map[string]string)
	images := make(map[string]v1.Image)
	for _, s := range stages {
		for _, cmd := range s.Commands {
			var froms []string
			switch c := cmd.(type) {
			case *instructions.CopyCommand:
				if c.From != "" {
					froms = append(froms, c.From)
				}
			case *instructions.RunCommand:
				if config.FF.RunCrossStageBindMount {
					for _, m := range dockerfile.CrossStageMounts(c) {
						froms = append(froms, m.From)
					}
				}
			}

			for _, from := range froms {
				// FROMs at this point are guaranteed to be either an integer referring to a previous stage,
				// or a name of a remote image.

				if fromIndex, err := strconv.Atoi(from); err == nil {
					// If it is an integer stage index, validate that it is actually a previous index
					if s.Index <= fromIndex || fromIndex < 0 {
						return nil, nil, fmt.Errorf("%s refers to invalid stage: %d", cmd, fromIndex)
					}
					continue
				}

				if _, ok := images[from]; ok {
					continue
				}

				// This must be an image name, fetch its manifest.
				logrus.Debugf("Found extra base image stage %s", from)
				var sourceImage v1.Image
				var err error
				if config.FF.CacheCopyFrom {
					sourceImage, err = image_util.RetrieveSourceImageInternal(from, opts.CustomPlatform, false, 0, nil, opts)
				} else {
					sourceImage, err = remote.RetrieveRemoteImage(from, opts.RegistryOptions, opts.CustomPlatform)
				}
				if err != nil {
					return nil, nil, err
				}
				digest, err := sourceImage.Digest()
				if err != nil {
					return nil, nil, err
				}
				externalImageDigests[from] = digest.String()
				images[from] = sourceImage
			}
		}
	}
	// MakeKanikoStages collects the same images in its own walk over the stages.
	assert.Assert("executor.external-images.match", slices.Equal(slices.Sorted(maps.Keys(images)), slices.Sorted(slices.Values(externalImages))), "external images %v differ from %v", slices.Sorted(maps.Keys(images)), externalImages)
	return externalImageDigests, images, nil
}

func downloadExtraStages(images map[string]v1.Image, externalImageDigests map[string]string, sharedRemote map[string]bool) error {
	_, endFetch := timing.Scope("Fetching Extra Stages")
	defer endFetch()

	for name, digest := range externalImageDigests {
		sourceImage := images[name]
		if !config.FF.SharedBaseCache {
			err := saveStage(name, sourceImage)
			if err != nil {
				return err
			}
		} else if sharedRemote[digest] {
			stored, err := loadSharedBase(digest)
			if err == nil {
				logrus.Infof("shared-base: loading %s from local store", digest)
				sourceImage = stored
			} else {
				stored, err = storeImage(digest, sourceImage)
				if err != nil {
					logrus.Warnf("shared-base: failed to store %s, using registry image: %v", digest, err)
				} else {
					sourceImage = stored
				}
			}
		}
		if err := extractImageToDependencyDir(name, sourceImage); err != nil {
			return err
		}
	}
	return nil
}

func extractImageToDependencyDir(name string, image v1.Image) error {
	t := timing.Start("Extracting Image to Dependency Dir")
	defer t.End()
	dependencyDir := filepath.Join(config.KanikoInterStageDepsDir, name)
	if err := os.MkdirAll(dependencyDir, 0o755); err != nil {
		return err
	}
	logrus.Debugf("Trying to extract to %s", dependencyDir)
	_, err := util.GetFSFromImage(dependencyDir, image, util.ExtractFile)
	return err
}

func saveStage(path string, image v1.Image) error {
	t := timing.Start("Saving stage")
	defer t.End()
	destRef, err := name.NewTag("temp/tag", name.WeakValidation)
	if err != nil {
		return err
	}
	tarPath := filepath.Join(config.KanikoIntermediateStagesDir, path)
	logrus.Infof("Storing source image from stage %s at path %s", path, tarPath)
	return writeImageLayout(tarPath, image, destRef.Name())
}

func writeImageLayout(dir string, image v1.Image, ref string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o750); err != nil {
		return err
	}
	p, err := layout.Write(dir, empty.Index)
	if err != nil {
		return err
	}
	return p.AppendImage(image, layout.WithAnnotations(map[string]string{
		"org.opencontainers.image.ref.name": ref,
	}))
}

func loadSharedBase(digest string) (v1.Image, error) {
	path := filepath.Join(config.KanikoBaseStagesDir, digest)
	out, err := loadFromOCILayout(path)
	if err != nil {
		return nil, err
	}
	img := out.Image
	d, err := img.Digest()
	if err != nil {
		return nil, err
	}
	if d.String() != digest {
		return nil, fmt.Errorf("store entry holds %s", d)
	}
	return img, nil
}

// sharedRemoteImages returns the digests of remote images that are read more than once,
// by several unpacking stages, by a COPY --from, or by a re-read on push or save.
func sharedRemoteImages(stages []config.KanikoStage, externalImageDigests map[string]string, bakeTargets []*config.KanikoOptions) (map[string]bool, error) {
	opts := bakeTargets[0]
	shared := map[string]bool{}
	reads := map[string]int{}
	retried := config.FF.VerifyLayerDigest && opts.ImageFSExtractRetry > 0
	for _, s := range stages {
		if s.BaseImageDigest == "" {
			continue
		}
		if s.Unpack {
			reads[s.BaseImageDigest]++
			// a streamed layer is verified only after its files are written, so a retried extraction
			// must read the base from the store, where layers are verified before they are kept
			if retried {
				shared[s.BaseImageDigest] = true
			}
		}
		pushRereads := false
		if s.Push {
			rereads, err := pushStageRereadsBase(s, bakeTargets[s.BakeTarget])
			if err != nil {
				return nil, err
			}
			pushRereads = rereads
		}
		if (s.SaveStage && !s.Final) || pushRereads {
			reads[s.BaseImageDigest]++
		}
		if s.UnpackedByTest {
			reads[s.BaseImageDigest]++
		}
	}
	for _, digest := range externalImageDigests {
		reads[digest]++
	}
	for digest, n := range reads {
		if n > 1 {
			shared[digest] = true
		}
	}
	return shared, nil
}

// sync with the filesystem reuse in stageBuilder.build and BuildImages
func planStageReuse(stages []config.KanikoStage, opts *config.KanikoOptions) []config.KanikoStage {
	planned := slices.Clone(stages)
	held := -1
	// writes below an ignored volume survive cleanups and never reach the image, so a later filesystem can't be trusted
	ignoredVolume := false
	for i, s := range planned {
		if i > 0 && planned[i-1].BakeTarget != s.BakeTarget {
			held = -1
			ignoredVolume = false
		}
		if s.Unpack || (s.Index == 0 && opts.InitialFSUnpacked) {
			if !ignoredVolume && held >= 0 && s.BaseImageStoredLocally && s.BaseImageIndex == planned[held].Index && len(s.Reset) == 0 {
				planned[i].InheritFS = true
				for j := held; j < i; j++ {
					planned[j].KeepFS = true
				}
			}
			held = i
		}
		ignoredVolume = ignoredVolume || !config.FF.SnapshotVolumes && slices.ContainsFunc(s.Commands, func(c instructions.Command) bool {
			_, ok := c.(*instructions.VolumeCommand)
			return ok
		})
	}
	return planned
}

func needsUnpack(stages []config.KanikoStage, cacheInfo []*stageCacheInfo, crossStageDependencies map[int][]string, mountDependencies map[int][]string, layerActions map[int]map[int]layerAction, opts *config.KanikoOptions, fileContext util.FileContext) (map[int]bool, error) {
	unpacks := map[int]bool{}
	for _, s := range stages {
		switch {
		case s.Index == 0 && opts.InitialFSUnpacked:
			unpacks[s.Index] = false
		case len(crossStageDependencies[s.Index]) > 0 || len(mountDependencies[s.Index]) > 0 || (s.Final && opts.Materialize):
			unpacks[s.Index] = true
		default:
			unpack := false
			for jdx, c := range s.Commands {
				command, err := commands.GetCommand(c, fileContext, opts.Secrets, opts.RunV2, opts.CacheCopyLayers, opts.CacheRunLayers, "")
				if err != nil {
					return nil, err
				}
				cached := opts.Cache && config.FF.CacheLookahead && cacheInfo[s.Index].cacheHits[jdx]
				if command != nil && !cached && layerActions[s.Index][jdx] != layerLoad && command.RequiresUnpackedFS() {
					unpack = true
				}
			}
			unpacks[s.Index] = unpack
		}
	}
	return unpacks, nil
}

func sharedLayers(stages []config.KanikoStage, cacheInfo []*stageCacheInfo, crossStageDependencies map[int][]string, mountDependencies map[int][]string, opts *config.KanikoOptions, fileContext util.FileContext) (map[int]map[int]layerAction, error) {
	type use struct {
		key      string
		stage    int
		cmd      int
		hit      bool
		consumer bool
	}
	uses := map[string][]use{}
	for _, s := range stages {
		ci := cacheInfo[s.Index]
		// sync with shouldUnpack and unpacked in stageBuilder.build
		unpack := len(crossStageDependencies[s.Index]) > 0 || len(mountDependencies[s.Index]) > 0 || (s.Final && opts.Materialize) || (s.Index == 0 && opts.InitialFSUnpacked)
		// sync with stopCache in stageBuilder.optimize
		stopCache := false
		var stageUses []use
		for jdx, c := range s.Commands {
			command, err := commands.GetCommand(c, fileContext, opts.Secrets, opts.RunV2, opts.CacheCopyLayers, opts.CacheRunLayers, "")
			if err != nil {
				return nil, err
			}
			if command == nil {
				continue
			}
			ck := ci.cacheKeys[jdx]
			eligible := ck != "" && command.ShouldCacheOutput()
			hit := ci.cacheHits[jdx]
			load := eligible && !hit && len(uses[ck]) > 0 && (!stopCache || command.HasIndependentCacheKey())
			if !hit && !load && command.RequiresUnpackedFS() {
				unpack = true
			}
			switch {
			case hit || load:
				stageUses = append(stageUses, use{key: ck, stage: s.Index, cmd: jdx, hit: hit, consumer: true})
			case eligible:
				if !config.FF.CacheProbeAfterMiss {
					stopCache = true
				}
				if shouldTakeSnapshot(command.MetadataOnly(), jdx == len(s.Commands)-1, opts) && len(opts.CacheTo) > 0 {
					stageUses = append(stageUses, use{key: ck, stage: s.Index, cmd: jdx})
				}
			}
		}
		// the build pass looks up a whole stage before running it, so a layer serves later stages only
		for _, u := range stageUses {
			// sync with the extraction of cached layers in stageBuilder.build
			if (!u.hit || !config.FF.ImageStages || unpack) && (u.consumer || len(uses[u.key]) == 0) {
				uses[u.key] = append(uses[u.key], u)
			}
		}
	}
	actions := map[int]map[int]layerAction{}
	for _, us := range uses {
		if len(us) > 1 {
			for i, u := range us {
				if actions[u.stage] == nil {
					actions[u.stage] = map[int]layerAction{}
				}
				if i == 0 {
					actions[u.stage][u.cmd] = layerStore
				} else {
					actions[u.stage][u.cmd] = layerLoad
				}
			}
		}
	}
	return actions, nil
}

func pushStageRereadsBase(stage config.KanikoStage, opts *config.KanikoOptions) (bool, error) {
	baseName := stage.BaseName
	if opts.TarPath != "" || opts.OCILayoutPath != "" {
		return true, nil
	}
	// --reproducible reads the base layers even when it preserves them, unless the base rewrite is skipped
	if opts.Reproducible && layersRead(stage.SaveStage, stage.Final, stage.Push, stage.Test, stage.UnpackedByTest, opts) {
		skipBaseRewrite := false
		// sync with the skipBaseRewrite decision in DoBuild
		if (config.FF.AlignHistory || !opts.SourceDateEpoch.IsZero()) && config.FF.ReproduciblePreserveBaseLayers && config.FF.ReproducibleSkipBaseRewrite {
			base, err := image_util.RetrieveSourceImage(stage, opts)
			if err != nil {
				return false, err
			}
			outMediaType := types.DockerManifestSchema2
			if config.FF.ReproduciblePreserveFormat {
				formatted, err := applyImageFormat(base, opts.ImageFormat)
				if err != nil {
					return false, err
				}
				mt, err := formatted.MediaType()
				if err != nil {
					return false, err
				}
				outMediaType = mt
			}
			skippable, err := image_util.BaseRewriteSkippable(base, outMediaType)
			if err != nil {
				return false, err
			}
			skipBaseRewrite = skippable
		}
		if !skipBaseRewrite {
			return true, nil
		}
	}
	if opts.NoPush || len(opts.Destinations) == 0 {
		return false, nil
	}
	if !config.FF.FromLexOnce {
		relexed, err := image_util.RelexBaseName(baseName, stage.MetaArgs, opts)
		if err != nil {
			return false, err
		}
		baseName = relexed
	}
	base, err := name.ParseReference(baseName, name.WeakValidation)
	if err != nil {
		return false, fmt.Errorf("parsing base %q: %w", baseName, err)
	}
	registry := base.Context().RegistryStr()
	// a mapped base may be served by a mirror, whose layers carry the mirror as their source
	if _, mapped := opts.RegistryMaps[registry]; mapped {
		return true, nil
	}
	// a push to the base's registry mounts the base layers
	for _, d := range opts.Destinations {
		dest, err := name.NewTag(d, name.WeakValidation)
		if err != nil {
			return false, fmt.Errorf("parsing destination %q: %w", d, err)
		}
		if dest.Context().RegistryStr() != registry {
			return true, nil
		}
	}
	return false, nil
}

func retrieveBaseImage(stage config.KanikoStage, opts *config.KanikoOptions, shared bool) (v1.Image, error) {
	retries := 0
	if config.FF.VerifyLayerDigest {
		retries = opts.ImageFSExtractRetry
	}
	if shared {
		stored, err := loadSharedBase(stage.BaseImageDigest)
		if err == nil {
			logrus.Infof("shared-base: loading %s from local store", stage.BaseImageDigest)
			return stored, nil
		}
	}
	img, err := image_util.RetrieveSourceImage(stage, opts)
	if err != nil {
		return nil, err
	}
	if !shared {
		return img, nil
	}
	stored, err := util.RetryWithResult(func() (v1.Image, error) {
		return storeImage(stage.BaseImageDigest, img)
	}, retries, 1000)
	if err != nil {
		if retries == 0 {
			logrus.Warnf("shared-base: failed to store %s, using registry image: %v", stage.BaseImageDigest, err)
			return img, nil
		}
		return nil, err
	}
	return stored, nil
}

// storeImage adds an image to the shared store and returns the stored copy.
func storeImage(digest string, img v1.Image) (v1.Image, error) {
	path := filepath.Join(config.KanikoBaseStagesDir, digest)
	t := timing.Start("Downloading base image")
	err := writeImageLayout(path, img, digest)
	t.End()
	if err != nil {
		return nil, fmt.Errorf("writing: %w", err)
	}
	stored, err := loadSharedBase(digest)
	if err != nil {
		return nil, fmt.Errorf("reloading: %w", err)
	}
	logrus.Infof("shared-base: stored %s", digest)
	return stored, nil
}

func getHasher(snapshotMode string) (func(string) (util.FileState, error), error) {
	switch snapshotMode {
	case constants.SnapshotModeTime:
		logrus.Info("Only file modification time will be considered when snapshotting")
		return util.MtimeHasher(), nil
	case constants.SnapshotModeFull:
		return util.Hasher(), nil
	case constants.SnapshotModeRedo:
		return util.RedoHasher(), nil
	default:
		return nil, fmt.Errorf("%s is not a valid snapshot mode", snapshotMode)
	}
}

// reviewConfig makes sure the value of CMD is correct after building the stage
// If ENTRYPOINT was set in this stage but CMD wasn't, then CMD should be cleared out
// See Issue #346 for more info
func reviewConfig(stage config.KanikoStage, config *v1.Config) {
	entrypoint := false
	cmd := false

	for _, c := range stage.Commands {
		if c.Name() == constants.Cmd {
			cmd = true
		}
		if c.Name() == constants.Entrypoint {
			entrypoint = true
		}
	}
	if entrypoint && !cmd {
		config.Cmd = nil
	}
}
