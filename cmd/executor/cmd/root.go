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

package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/containerd/platforms"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/bake"
	"github.com/osscontainertools/kaniko/pkg/buildcontext"
	"github.com/osscontainertools/kaniko/pkg/buildenv"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	"github.com/osscontainertools/kaniko/pkg/creds"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/executor"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/logging"
	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/osscontainertools/kaniko/pkg/tracing"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/osscontainertools/kaniko/pkg/util/proc"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"
)

var (
	opts         = &config.KanikoOptions{}
	force        bool
	logLevel     string
	logFormat    string
	logTimestamp bool
)

func init() {
	RootCmd.Flags().StringVarP(&logLevel, "verbosity", "v", logging.DefaultLevel, "Log level (trace, debug, info, warn, error, fatal, panic)")
	RootCmd.Flags().StringVar(&logFormat, "log-format", logging.FormatColor, "Log format (text, color, json)")
	RootCmd.Flags().BoolVar(&logTimestamp, "log-timestamp", logging.DefaultLogTimestamp, "Timestamp in log output")
	RootCmd.Flags().BoolVarP(&force, "force", "", false, "Force building outside of a container")

	AddKanikoOptionsFlags(RootCmd, opts)
	addHiddenFlags(RootCmd)
	RootCmd.Flags().BoolVarP(&opts.IgnoreVarRun, "whitelist-var-run", "", true, "Ignore /var/run directory when taking image snapshot. Set it to false to preserve /var/run/ in destination image.")
	err := RootCmd.Flags().MarkDeprecated("whitelist-var-run", "Please use ignore-var-run instead.")
	if err != nil {
		panic(err)
	}
}

func ValidateFlags(opts *config.KanikoOptions) {
	checkNoDeprecatedFlags()

	// Allow setting --registry-mirror using an environment variable.
	if val, ok := os.LookupEnv("KANIKO_REGISTRY_MIRROR"); ok {
		err := opts.RegistryMirrors.Set(val)
		if err != nil {
			logrus.Fatalf("failed to set registry mirror %s", val)
		}
	}

	// Allow setting --registry-maps using an environment variable.
	err := config.ApplyRegistryMapEnv(&opts.RegistryOptions)
	if err != nil {
		logrus.Fatalf("failed to set registry map: %v", err)
	}
	err = config.ApplyRegistryMirrors(&opts.RegistryOptions)
	if err != nil {
		logrus.Fatalf("failed to set registry mirror: %v", err)
	}
	config.LogRegistryMaps(&opts.RegistryOptions)

	// Default the custom platform flag to our current platform, and validate it.
	if opts.CustomPlatform == "" {
		opts.CustomPlatform = platforms.Format(platforms.Normalize(platforms.DefaultSpec()))
	}
	if _, err := v1.ParsePlatform(opts.CustomPlatform); err != nil {
		logrus.Fatalf("Invalid platform %q: %v", opts.CustomPlatform, err)
	}
}

func setupBuild() error {
	ValidateFlags(opts)

	// mz661: resolveSecrets must run before moveKanikoDir so that secret src=
	// paths pointing into the original kaniko dir are still valid when copied.
	if err := resolveSecrets(); err != nil {
		return fmt.Errorf("error resolving secrets: %w", err)
	}

	// Command line flag takes precedence over the KANIKO_DIR environment variable.
	dir := config.KanikoDir
	if opts.KanikoDir != "" {
		dir = opts.KanikoDir
	}

	if dir != config.KanikoExeDir {
		err := moveKanikoDir(config.KanikoExeDir, dir)
		if err != nil {
			return err
		}
	}

	opts.BuildArgs = dockerfile.ResolveEnvironmentBuildArgs(opts.BuildArgs)
	// Update ignored paths
	if opts.IgnoreVarRun {
		// /var/run is a special case. It's common to mount in /var/run/docker.sock
		// or something similar which leads to a special mount on the /var/run/docker.sock
		// file itself, but the directory to exist in the image with no way to tell if it came
		// from the base image or not.
		logrus.Trace("Adding /var/run to default ignore list")
		util.AddToDefaultIgnoreList(util.IgnoreListEntry{
			Path:            "/var/run",
			PrefixMatchOnly: false,
		})
	}
	for _, p := range opts.IgnorePaths {
		util.AddToDefaultIgnoreList(util.IgnoreListEntry{
			Path:            p,
			PrefixMatchOnly: false,
		})
	}
	return nil
}

// validateOutputFlags rejects the flag combinations that describe an image kaniko
// cannot write. Every command that builds has to run it.
func validateOutputFlags(opts *config.KanikoOptions) error {
	if opts.ImageFormat == config.ImageFormatDocker && opts.Compression == config.ZStd {
		return errors.New("--compression=zstd cannot be used with --image-format=docker, the Docker schema2 format has no zstd layer media type, use --image-format=oci")
	}
	if opts.TarPath != "" && opts.ImageFormat == config.ImageFormatOCI {
		return errors.New("--tar-path writes a Docker schema2 tarball and cannot be used with --image-format=oci, use --oci-layout-path to write an OCI image")
	}
	if opts.TarPath != "" && opts.Compression == config.ZStd {
		return errors.New("--compression=zstd cannot be used with --tar-path, the Docker schema2 tarball has no zstd layer media type, use --oci-layout-path for zstd layers")
	}
	if opts.IndexFile != "" && !opts.Provenance {
		return errors.New("--index-file requires --provenance, a build without it creates no index")
	}
	if opts.Provenance && opts.TarPath != "" && opts.IndexFile == "" {
		return errors.New("--tar-path with --provenance requires --index-file, a Docker tarball cannot hold the attestation")
	}
	if opts.Provenance && opts.NoPush && opts.OCILayoutPath == "" && (opts.TarPath != "" || opts.IndexFile != "") {
		return errors.New("--provenance with --no-push stores the attestation only in --oci-layout-path, a Docker tarball cannot hold it and --index-file would point at a manifest stored nowhere")
	}
	return nil
}

// RootCmd is the kaniko command that is run
var RootCmd = &cobra.Command{
	Use: "executor",
	PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
		if cmd.Use == "executor" {
			if err := logging.Configure(logLevel, logFormat, logTimestamp); err != nil {
				return err
			}
			config.LogFeatureFlags()

			if !opts.NoPush && len(opts.Destinations) == 0 {
				return errors.New("you must provide --destination, or use --no-push")
			}
			if err := validateOutputFlags(opts); err != nil {
				return err
			}
			opts.CompressionLevelSet = cmd.Flags().Changed("compression-level")
			if opts.CompressionLevelSet {
				err := validateCompressionLevel(opts.Compression, opts.CompressionLevel)
				if err != nil {
					return err
				}
			}
			if opts.SnapshotHashWorkers < 1 {
				return fmt.Errorf("--snapshot-hash-workers=%d must be at least 1", opts.SnapshotHashWorkers)
			}
			if cmd.Flags().Changed("snapshot-hash-workers") && !config.FF.ParallelHash {
				logrus.Warn("--snapshot-hash-workers has no effect without FF_KANIKO_PARALLEL_HASH")
			}
			if len(opts.Destinations) == 0 && opts.ImageNameDigestFile != "" {
				return errors.New("you must provide --destination if setting ImageNameDigestFile")
			}
			if len(opts.Destinations) == 0 && opts.ImageNameTagDigestFile != "" {
				return errors.New("you must provide --destination if setting ImageNameTagDigestFile")
			}
		}
		return nil
	},
	Run: func(_ *cobra.Command, _ []string) {
		if err := runBuild(opts); err != nil {
			exit(err)
		}
	},
}

func runBuild(opts *config.KanikoOptions) error {
	targets := []bake.ResolvedTarget{{Destination: opts.Destinations, CacheFrom: opts.CacheFrom, CacheTo: opts.CacheTo}}
	if err := prepareBuild(opts, targets); err != nil {
		return err
	}
	if err := resolveContext(opts); err != nil {
		return err
	}
	if err := resolveDockerfilePath(opts); err != nil {
		return fmt.Errorf("error resolving dockerfile path: %w", err)
	}
	return runBuildTargets(opts, targets, nil)
}

// ApplyTarget points opts at a single target. A target with no stage keeps whatever
// --target was given.
func ApplyTarget(opts *config.KanikoOptions, target bake.ResolvedTarget) error {
	if target.Stage != "" {
		opts.Target = []string{target.Stage}
	}
	opts.Destinations = target.Destination
	if target.Context != "" {
		opts.SrcContext = target.Context
		opts.Bucket = ""
	}
	if target.ContextSubPath != "" {
		opts.ContextSubPath = target.ContextSubPath
	}
	if target.Dockerfile != "" {
		opts.DockerfilePath = target.Dockerfile
	}
	if len(target.BuildArg) > 0 {
		opts.BuildArgs = target.BuildArgs()
	}
	opts.CacheFrom = target.CacheFrom
	opts.CacheTo = target.CacheTo
	if opts.NoPushCache {
		assert.Assert("cmd.applytarget.no-push-cache-alone", len(opts.CacheTo) == 0, "ApplyTarget: --no-push-cache with --cache-to")
	}
	if opts.CacheRepo != "" {
		assert.Assert("cmd.applytarget.cache-repo-alone", len(opts.CacheFrom) == 0 && len(opts.CacheTo) == 0, "ApplyTarget: --cache-repo with --cache-from or --cache-to")
	}
	switch {
	case len(opts.CacheFrom) > 0 || len(opts.CacheTo) > 0:
		opts.Cache = true
	case opts.Cache || opts.CacheRepo != "":
		repo := opts.CacheRepo
		if repo == "" && len(opts.Destinations) > 0 {
			destRef, err := name.NewTag(opts.Destinations[0], name.WeakValidation)
			if err != nil {
				return fmt.Errorf("getting tag for destination: %w", err)
			}
			repo = fmt.Sprintf("%s/cache", destRef.Context())
		}
		if repo != "" {
			opts.CacheFrom = []string{repo}
			if !opts.NoPushCache {
				opts.CacheTo = []string{repo}
			}
		}
	}
	if opts.Cache && len(opts.CacheTo) == 0 {
		logrus.Info("Skipping push to cache, no cache to push to")
	}
	return nil
}

func prepareBuild(opts *config.KanikoOptions, targets []bake.ResolvedTarget) error {
	// a retried extraction reads its base from the shared-base store, without it the retry would extract over unverified files
	if opts.ImageFSExtractRetry > 0 && config.FF.VerifyLayerDigest && !config.FF.SharedBaseCache {
		logrus.Warn("--image-fs-extract-retry has no effect without FF_KANIKO_SHARED_BASE_CACHE")
		opts.ImageFSExtractRetry = 0
	}
	for _, target := range targets {
		err := cacheFlagsValid(opts, target)
		if err != nil {
			return fmt.Errorf("cache flags invalid: %w", err)
		}
	}
	tracing.Init(context.Background(), opts)
	_, endSetup := timing.Scope("Setting up build")
	err := setupBuild()
	endSetup()
	return err
}

func runBuildTargets(opts *config.KanikoOptions, targets []bake.ResolvedTarget, inputs []targetInputs) error {
	if !checkContained() {
		if !force {
			return errors.New("kaniko should only be run inside of a container, run with the --force flag if you are sure you want to continue")
		}
		logrus.Warn("Kaniko is being run outside of a container. This can have dangerous effects on your system")
	}
	if err := resolveRelativePaths(); err != nil {
		return fmt.Errorf("error resolving relative paths to absolute paths: %w", err)
	}
	// mz992: a dryrun only renders the plan, it never pushes a layer or a cache entry.
	checks := errgroup.Group{}
	if !opts.Dryrun {
		var pushing []*config.KanikoOptions
		probed := map[string]bool{}
		for _, target := range targets {
			topts := *opts
			if err := ApplyTarget(&topts, target); err != nil {
				return err
			}
			if !topts.NoPush || len(topts.CacheTo) > 0 {
				pushing = append(pushing, &topts)
			}
		}
		checkPush := func() error {
			for _, topts := range pushing {
				check := timing.Start("Checking push permissions")
				http1Registries, err := executor.CheckPushPermissions(topts, probed)
				check.End()
				if err != nil {
					logrus.Warnf("make sure you entered the correct tag name, that you are authenticated correctly, and try again.")
					// mz280: remind users that DOCKER_AUTH_CONFIG gets prioritized by docker-cli
					// https://github.com/docker/cli/pull/6171
					dockerAuthConfig := os.Getenv("DOCKER_AUTH_CONFIG")
					if dockerAuthConfig != "" {
						authErr := creds.CheckDockerAuthConfig(dockerAuthConfig)
						if authErr != nil {
							logrus.Debugf("DOCKER_AUTH_CONFIG is ignored, so it does not shadow the configfile: %v", authErr)
						} else {
							logrus.Warnf("note that your DOCKER_AUTH_CONFIG env variable can shadow credentials from configfile")
							logrus.Warnf("see https://github.com/osscontainertools/kaniko/issues/280#issuecomment-3498449955")
						}
					}
					return fmt.Errorf("error checking push permissions: %w", err)
				}
				opts.HTTP1Registries = append(opts.HTTP1Registries, http1Registries...)
			}
			return nil
		}
		// without scoped certificates MakeTransport, which the build calls too, appends to a pool the checks read,
		// and --pre-cleanup can delete a certificate file before a check has loaded it.
		// A probe of the upload window fills in opts.HTTP1Registries, which the build reads.
		checks.Go(checkPush)
		if !config.FF.BackgroundPushCheck || !config.FF.ScopedRegistryCertificates || opts.PreCleanup || opts.ResolveHTTPVersion() == config.HTTPVersionAuto {
			err := checks.Wait()
			if err != nil {
				return err
			}
		}
	}
	if config.FF.IgnoreCacheDir {
		info, err := os.Stat(opts.CacheDir)
		switch {
		case err == nil && info.IsDir():
			var resolved string
			resolved, err = filepath.EvalSymlinks(opts.CacheDir)
			if err != nil {
				return fmt.Errorf("resolving cache dir %s: %w", opts.CacheDir, err)
			}
			util.AddToDefaultIgnoreList(util.IgnoreListEntry{
				Path:            opts.CacheDir,
				PrefixMatchOnly: false,
			})
			if resolved != opts.CacheDir {
				util.AddToDefaultIgnoreList(util.IgnoreListEntry{
					Path:            resolved,
					PrefixMatchOnly: false,
				})
			}
		case err != nil && !errors.Is(err, os.ErrNotExist):
			return fmt.Errorf("checking cache dir %s: %w", opts.CacheDir, err)
		}
	}
	if err := os.Chdir("/"); err != nil {
		return fmt.Errorf("error changing to root dir: %w", err)
	}
	if opts.Cleanup {
		defer func() {
			if err := config.Cleanup(); err != nil {
				logrus.Warnf("error cleaning kaniko dir: %v", err)
			}
		}()
	}
	defer executor.WaitCachePushes()
	tracing.Export(context.Background())
	batchSize := 1
	if config.FF.BakeSinglePass && len(targets) > 1 {
		if sharesBuild(opts, targets, inputs) {
			batchSize = len(targets)
		} else {
			logrus.Info("Targets differ in build context or caching, building them one by one")
		}
	}
	var bakeTargets []*config.KanikoOptions
	for i, target := range targets {
		if i > 0 && len(bakeTargets) == 0 {
			// Saved stages are keyed by stage index, so without this the next target
			// can read the previous target's stage instead of building its own.
			if !opts.Dryrun {
				if config.FF.BakeResetVolumes {
					err := util.ResetVolumes()
					if err != nil {
						return fmt.Errorf("resetting volumes before target %q: %w", target.ID, err)
					}
				}
				if err := util.DeleteFilesystem(); err != nil {
					return fmt.Errorf("deleting filesystem before target %q: %w", target.ID, err)
				}
			}
			if err := config.CleanupBuild(); err != nil {
				return fmt.Errorf("cleaning kaniko dir before target %q: %w", target.ID, err)
			}
		}
		// Copy, so nothing a build writes back into its options reaches the next target.
		topts := *opts
		if err := ApplyTarget(&topts, target); err != nil {
			return err
		}
		if inputs != nil {
			in := inputs[i]
			if in.stored != "" && len(bakeTargets) == 0 {
				if err := config.CleanupBuildContext(); err != nil {
					return fmt.Errorf("cleaning build context before target %q: %w", target.ID, err)
				}
				if err := util.CopyTree(in.stored, config.BuildContextDir, util.FileContext{AllowedPath: config.KanikoDir}, true); err != nil {
					return fmt.Errorf("copying build context for target %q: %w", target.ID, err)
				}
			}
			topts.SrcContext, topts.DockerfilePath, topts.ContextSource, topts.CI = in.srcContext, in.dockerfile, in.source, in.ci
		}
		switch {
		case target.ID == "":
		case target.Stage == "":
			logrus.Infof("Building target %q", target.ID)
		default:
			logrus.Infof("Building target %q [stage: %q]", target.ID, target.Stage)
		}
		bakeTargets = append(bakeTargets, &topts)
		if len(bakeTargets) < batchSize {
			continue
		}
		_, endBuild := timing.Scope("Total Build Time")
		outputs := make(chan *executor.Output, len(bakeTargets))
		err := executor.BuildImages(bakeTargets, outputs, checks.Wait)
		endBuild()
		checkErr := checks.Wait()
		if checkErr != nil {
			return checkErr
		}
		if err != nil {
			return fmt.Errorf("error building image: %w", err)
		}
		if config.FF.DeferCachePush {
			waitTimer := timing.Start("Awaiting cache uploads")
			executor.WaitCachePushes()
			waitTimer.End()
		} else {
			executor.WaitCachePushes()
		}
		close(outputs)
		for out := range outputs {
			pushTimer := timing.Start("Total Push Time")
			err := executor.DoPush(out, bakeTargets[out.BakeTarget], pushTimer)
			pushTimer.End()
			if err != nil {
				return fmt.Errorf("error pushing image: %w", err)
			}
		}
		bakeTargets = nil
	}
	util.LogRegistryConnections()
	tracing.Shutdown(nil)
	return nil
}

func sharesBuild(opts *config.KanikoOptions, targets []bake.ResolvedTarget, inputs []targetInputs) bool {
	cached := func(t bake.ResolvedTarget) bool {
		return opts.Cache || len(t.CacheFrom) > 0 || len(t.CacheTo) > 0
	}
	for i, t := range targets {
		if cached(t) != cached(targets[0]) {
			return false
		}
		if inputs != nil {
			if inputs[i].stored != inputs[0].stored || inputs[i].srcContext != inputs[0].srcContext {
				return false
			}
		} else if t.Context != targets[0].Context || t.ContextSubPath != targets[0].ContextSubPath {
			return false
		}
	}
	return true
}

func resolveContext(opts *config.KanikoOptions) error {
	srcContext := opts.SrcContext
	if err := resolveSourceContext(opts); err != nil {
		return fmt.Errorf("error resolving source context: %w", err)
	}
	if opts.PredefinedAnnotations || opts.Provenance {
		dir, cloneURL := opts.SrcContext, ""
		gitContext, isGit := strings.CutPrefix(srcContext, constants.GitBuildContextPrefix)
		if isGit {
			dir, cloneURL = config.BuildContextDir, buildcontext.GitURL(gitContext)
		}
		opts.CI = buildenv.DetectCI()
		opts.ContextSource = buildenv.ResolveSource(opts.CI, buildenv.GitSource(dir, cloneURL))
	}
	return nil
}

// addKanikoOptionsFlags configures opts
func AddKanikoOptionsFlags(cmd *cobra.Command, opts *config.KanikoOptions) {
	AddSharedBuildFlags(cmd, opts)
	cmd.Flags().VarP(&opts.Destinations, "destination", "d", "Registry the final image should be pushed to. Set it repeatedly for multiple destinations.")
	cmd.Flags().VarP(&opts.BuildArgs, "build-arg", "", "This flag allows you to pass in ARG values at build time. Set it repeatedly for multiple values.")
	cmd.Flags().StringSliceVarP(&opts.Target, "target", "", []string{}, "Set the target stages to build, the first in the list denotes the stage to be pushed")
	cmd.Flags().StringArrayVar(&opts.CacheFrom, "cache-from", nil, "Read the layer cache from this repository, or from an OCI layout when prefixed with 'oci:'. Set it repeatedly to read from several caches in order.")
	cmd.Flags().StringArrayVar(&opts.CacheTo, "cache-to", nil, "Write the layer cache to this repository, or to an OCI layout when prefixed with 'oci:'. Set it repeatedly to write to several caches.")
}

func AddSharedBuildFlags(cmd *cobra.Command, opts *config.KanikoOptions) {
	cmd.Flags().StringVarP(&opts.DockerfilePath, "dockerfile", "f", "Dockerfile", "Path to the dockerfile to be built.")
	cmd.Flags().StringVarP(&opts.SrcContext, "context", "c", "/workspace/", "Path to the dockerfile build context.")
	cmd.Flags().StringVarP(&opts.ContextSubPath, "context-sub-path", "", "", "Sub path within the given context.")
	cmd.Flags().StringVarP(&opts.Bucket, "bucket", "b", "", "Name of the GCS bucket from which to access build context as tarball.")
	cmd.Flags().StringVarP(&opts.SnapshotMode, "snapshot-mode", "", "full", "Change the file attributes inspected during snapshotting")
	cmd.Flags().IntVar(&opts.SnapshotHashWorkers, "snapshot-hash-workers", min(runtime.GOMAXPROCS(0), 8), "Number of goroutines hashing files during a snapshot. Defaults to GOMAXPROCS, at most 8.")
	cmd.Flags().StringVarP(&opts.CustomPlatform, "custom-platform", "", "", "Specify the build platform if different from the current host")
	cmd.Flags().IntVar(&opts.ImageFSExtractRetry, "image-fs-extract-retry", 0, "Number of retries for image FS extraction")
	if !config.FF.DeprecateKanikoDir {
		cmd.Flags().StringVarP(&opts.KanikoDir, "kaniko-dir", "", "", "This flag is deprecated. Please use the KANIKO_DIR environment variable.")
	}
	cmd.Flags().StringVarP(&opts.TarPath, "tar-path", "", "", "Path to save the image in as a tarball instead of pushing")
	cmd.Flags().BoolVarP(&opts.SingleSnapshot, "single-snapshot", "", false, "Take a single snapshot at the end of the build.")
	cmd.Flags().BoolVarP(&opts.Reproducible, "reproducible", "", false, "Strip timestamps out of the image to make it reproducible")
	cmd.Flags().BoolVarP(&opts.NoPush, "no-push", "", config.EnvBool("KANIKO_NO_PUSH"), "Do not push the image to the registry")
	cmd.Flags().BoolVarP(&opts.NoPushCache, "no-push-cache", "", false, "Do not push the cache layers to the registry")
	cmd.Flags().StringVarP(&opts.CacheRepo, "cache-repo", "", "", "Specify a repository to use as a cache, otherwise one will be inferred from the destination provided; when prefixed with 'oci:' the repository will be written in OCI image layout format at the path provided")
	cmd.Flags().StringVarP(&opts.CacheDir, "cache-dir", "", "/cache", "Specify a local directory to use as a cache.")
	cmd.Flags().StringVarP(&opts.DigestFile, "digest-file", "", "", "Specify a file to save the digest of the built image to.")
	cmd.Flags().StringVarP(&opts.ImageNameDigestFile, "image-name-with-digest-file", "", "", "Specify a file to save the image name w/ digest of the built image to.")
	cmd.Flags().StringVarP(&opts.ImageNameTagDigestFile, "image-name-tag-with-digest-file", "", "", "Specify a file to save the image name w/ image tag w/ digest of the built image to.")
	cmd.Flags().StringVarP(&opts.IndexFile, "index-file", "", "", "Specify a file to save the OCI index of the built image to.")
	cmd.Flags().StringVarP(&opts.OCILayoutPath, "oci-layout-path", "", "", "Path to save the OCI image layout of the built image.")
	cmd.Flags().VarP(&opts.Compression, "compression", "", "Compression algorithm (gzip, zstd)")
	cmd.Flags().VarP(&opts.ImageFormat, "image-format", "", "Output image media type (docker, oci). Defaults to inheriting the format of the base image.")
	cmd.Flags().IntVarP(&opts.CompressionLevel, "compression-level", "", 0, "Compression level, gzip -2 to 9, zstd 1 to 22. Defaults to the fastest level.")
	cmd.Flags().BoolVarP(&opts.Cache, "cache", "", false, "Use cache when building image")
	cmd.Flags().BoolVarP(&opts.CompressedCaching, "compressed-caching", "", true, "Compress the cached layers. Decreases build time, but increases memory usage.")
	cmd.Flags().BoolVarP(&opts.PreCleanup, "pre-cleanup", "", config.EnvBool("KANIKO_PRE_CLEANUP"), "Clean the filesystem before the build")
	cmd.Flags().BoolVarP(&opts.Cleanup, "cleanup", "", config.EnvBool("KANIKO_CLEANUP"), "Clean the filesystem at the end")
	cmd.Flags().DurationVarP(&opts.CacheTTL, "cache-ttl", "", time.Hour*336, "Cache timeout, requires value and unit of duration -> ex: 6h. Defaults to two weeks.")
	cmd.Flags().BoolVarP(&opts.IgnoreVarRun, "ignore-var-run", "", true, "Ignore /var/run directory when taking image snapshot. Set it to false to preserve /var/run/ in destination image.")
	cmd.Flags().VarP(&opts.Labels, "label", "", "Set metadata for an image. Set it repeatedly for multiple labels.")
	cmd.Flags().BoolVarP(&opts.RunV2, "use-new-run", "", false, "Use the experimental run implementation for detecting changes without requiring file system snapshots.")
	cmd.Flags().Var(&opts.Git, "git", "Branch to clone if build context is a git repository")
	cmd.Flags().BoolVarP(&opts.CacheCopyLayers, "cache-copy-layers", "", false, "Caches copy layers")
	cmd.Flags().BoolVarP(&opts.CacheRunLayers, "cache-run-layers", "", true, "Caches run layers")
	cmd.Flags().VarP(&opts.IgnorePaths, "ignore-path", "", "Ignore these paths when taking a snapshot. Set it repeatedly for multiple paths.")
	cmd.Flags().BoolVarP(&opts.SkipPushPermissionCheck, "skip-push-permission-check", "", false, "Skip check of the push permission")
	opts.Annotations = make(map[string]string)
	cmd.Flags().VarP(&opts.Annotations, "annotation", "", "Set metadata annotations for the image in key=value format. Set it repeatedly for multiple annotations.")
	cmd.Flags().BoolVarP(&opts.PredefinedAnnotations, "predefined-annotations", "", false, "Set the OCI pre-defined annotations kaniko can determine.")
	cmd.Flags().BoolVarP(&opts.Provenance, "provenance", "", false, "Attach a SLSA provenance attestation and push an OCI index.")
	cmd.Flags().BoolVarP(&opts.PreserveContext, "preserve-context", "", config.EnvBool("KANIKO_PRESERVE_CONTEXT"), "Preserve build context across build stages by taking a snapshot of the full filesystem before build and restore it after we switch stages. Restores in the end too if passed together with 'cleanup'")
	cmd.Flags().BoolVarP(&opts.Materialize, "materialize", "", false, "Guarantee that the final state of the file system corresponds to what was specified as the build target, even if we have 100% cache hitrate and wouldn't need to unpack any layers")
	opts.Secrets = make(config.SecretOptions)
	cmd.Flags().VarP(&opts.Secrets, "secret", "", "Set build secrets in key=value format. Set it repeatedly for multiple secrets.")
	cmd.Flags().BoolVarP(&opts.Dryrun, "dryrun", "", false, "Whether to only run a plan")
	cmd.Flags().BoolVarP(&opts.RequireAddChecksum, "require-add-checksum", "", false, "Fail if a remote ADD source does not specify a checksum")
	cmd.Flags().BoolVarP(&opts.RequireDigest, "require-digest", "", false, "Fail if a base image is not pinned by digest")

	AddRegistryOptionsFlags(cmd, &opts.RegistryOptions)

	// Deprecated flags.
	cmd.Flags().StringVarP(&opts.SnapshotModeDeprecated, "snapshotMode", "", "", "This flag is deprecated. Please use '--snapshot-mode'.")
	cmd.Flags().StringVarP(&opts.CustomPlatformDeprecated, "customPlatform", "", "", "This flag is deprecated. Please use '--custom-platform'.")
	cmd.Flags().StringVarP(&opts.TarPath, "tarPath", "", "", "This flag is deprecated. Please use '--tar-path'.")
	cmd.Flags().BoolVarP(&opts.ForceBuildMetadataDeprecated, "force-build-metadata", "", false, "This flag is deprecated. This is the new default behaviour")
	cmd.Flags().BoolVarP(&opts.SkipUnusedStagesDeprecated, "skip-unused-stages", "", false, "This flag is deprecated. This is the new default behaviour")
}

func AddRegistryOptionsFlags(cmd *cobra.Command, opts *config.RegistryOptions) {
	cmd.Flags().BoolVarP(&opts.Insecure, "insecure", "", false, "Push to insecure registry using plain HTTP")
	cmd.Flags().BoolVarP(&opts.SkipTLSVerify, "skip-tls-verify", "", false, "Push to insecure registry ignoring TLS verify")
	cmd.Flags().BoolVarP(&opts.InsecurePull, "insecure-pull", "", false, "Pull from insecure registry using plain HTTP")
	cmd.Flags().BoolVarP(&opts.SkipTLSVerifyPull, "skip-tls-verify-pull", "", false, "Pull from insecure registry ignoring TLS verify")
	cmd.Flags().IntVar(&opts.PushRetry, "push-retry", 0, "Number of retries for the push operation")
	cmd.Flags().BoolVar(&opts.PushIgnoreImmutableTagErrors, "push-ignore-immutable-tag-errors", false, "If true, known tag immutability errors are ignored and the push finishes with success.")
	cmd.Flags().IntVar(&opts.ImageDownloadRetry, "image-download-retry", 0, "Number of retries for downloading the remote image")
	cmd.Flags().VarP(&opts.InsecureRegistries, "insecure-registry", "", "Insecure registry using plain HTTP to push and pull. Set it repeatedly for multiple registries.")
	cmd.Flags().VarP(&opts.SkipTLSVerifyRegistries, "skip-tls-verify-registry", "", "Insecure registry ignoring TLS verify to push and pull. Set it repeatedly for multiple registries.")
	opts.RegistriesCertificates = make(map[string]string)
	cmd.Flags().VarP(&opts.RegistriesCertificates, "registry-certificate", "", "Use the provided certificate for TLS communication with the given registry. Expected format is 'my.registry.url=/path/to/the/server/certificate'.")
	opts.RegistriesClientCertificates = make(map[string]string)
	cmd.Flags().VarP(&opts.RegistriesClientCertificates, "registry-client-cert", "", "Use the provided client certificate for mutual TLS (mTLS) communication with the given registry. Expected format is 'my.registry.url=/path/to/client/cert,/path/to/client/key'.")
	opts.RegistryMaps = make(map[string][]string)
	cmd.Flags().VarP(&opts.RegistryMaps, "registry-map", "", "Registry map of mirror to use as pull-through cache instead. Expected format is 'orignal.registry=new.registry;other-original.registry=other-remap.registry'")
	cmd.Flags().VarP(&opts.RegistryMirrors, "registry-mirror", "", "Registry mirror to use as pull-through cache instead of docker.io. Set it repeatedly for multiple mirrors.")
	cmd.Flags().BoolVarP(&opts.SkipDefaultRegistryFallback, "skip-default-registry-fallback", "", false, "If an image is not found on any mirrors (defined with registry-mirror) do not fallback to the default registry. If registry-mirror is not defined, this flag is ignored.")
	cmd.Flags().VarP(&opts.CredentialHelpers, "credential-helpers", "", "Use these credential helpers automatically, select from (env, google, ecr, acr, gitlab). Set it repeatedly for multiple helpers, defaults to all, set it to empty string to deactivate.")
	cmd.Flags().VarP(&opts.HTTPVersion, "http-version", "", "HTTP version for registry connections (auto, 1.1, 2). Defaults to 2.")
}

// addHiddenFlags marks certain flags as hidden from the executor help text
func addHiddenFlags(cmd *cobra.Command) {
	// Hide this flag as we want to encourage people to use the --context flag instead
	err := cmd.Flags().MarkHidden("bucket")
	if err != nil {
		panic(err)
	}
}

// moveKanikoDir will move the entire kanikoDir and to a new location
func moveKanikoDir(src, target string) error {
	err := util.MoveDir(src, target)
	if err != nil {
		return err
	}

	// Update any env var pointing to the old Kaniko path
	for _, e := range os.Environ() {
		parts := strings.SplitN(e, "=", 2)
		key, val := parts[0], parts[1]
		// avoid replacing variables that happen to start with the same text
		// but actually point to a different directory. like `/kaniko2`
		if rest, ok := strings.CutPrefix(val, src+"/"); ok {
			// Case: starts with /kaniko/
			newVal := target + "/" + rest
			os.Setenv(key, newVal)
			logrus.Infof("updating env: %s=%s", key, newVal)
		} else if val == src {
			// Case: exactly /kaniko
			os.Setenv(key, target)
			logrus.Infof("updating env: %s=%s", key, target)
		}
	}

	return nil
}

func checkContained() bool {
	return proc.GetContainerRuntime(0, 0) != proc.RuntimeNotFound
}

// checkNoDeprecatedFlags return an error if deprecated flags are used.
func checkNoDeprecatedFlags() {
	// In version >=2.0.0 make it fail (`Warn` -> `Fatal`)
	if opts.CustomPlatformDeprecated != "" {
		logrus.Warn("Flag --customPlatform is deprecated. Use: --custom-platform")
		opts.CustomPlatform = opts.CustomPlatformDeprecated
	}

	if opts.SnapshotModeDeprecated != "" {
		logrus.Warn("Flag --snapshotMode is deprecated. Use: --snapshot-mode")
		opts.SnapshotMode = opts.SnapshotModeDeprecated
	}

	if opts.TarPathDeprecated != "" {
		logrus.Warn("Flag --tarPath is deprecated. Use: --tar-path")
		opts.TarPath = opts.TarPathDeprecated
	}

	if opts.ForceBuildMetadataDeprecated {
		logrus.Warn("Flag --force-build-metadata is deprecated. This is the new default behaviour")
	}

	if opts.SkipUnusedStagesDeprecated {
		logrus.Warn("Flag --skip-unused-stages is deprecated. This is the new default behaviour. If you want to build multiple independent stages pass them as --target instead")
	}

	if opts.KanikoDir != "" {
		logrus.Warn("Flag --kaniko-dir is deprecated. Use the environment variable KANIKO_DIR instead")
	}
}

// cacheFlagsValid makes sure the flags passed in related to caching are valid
func cacheFlagsValid(opts *config.KanikoOptions, target bake.ResolvedTarget) error {
	if len(target.CacheTo) > 0 && opts.NoPushCache {
		return errors.New("--no-push-cache cannot be combined with --cache-to")
	}
	if opts.CacheRepo != "" && (len(target.CacheFrom) > 0 || len(target.CacheTo) > 0) {
		return errors.New("--cache-repo cannot be combined with --cache-from or --cache-to")
	}
	if !opts.Cache {
		return nil
	}
	// If --cache=true and --no-push=true, then cache repo must be provided
	// since cache can't be inferred from destination
	if !opts.NoPushCache && opts.CacheRepo == "" && len(target.CacheFrom) == 0 && len(target.CacheTo) == 0 && opts.NoPush {
		return errors.New("if using cache with --no-push, specify cache repo with --cache-repo")
	}
	return nil
}

// gzip takes the range of compress/gzip, zstd the range of the zstd CLI.
func validateCompressionLevel(compression config.Compression, level int) error {
	if compression == config.ZStd {
		if level < 1 || level > 22 {
			return fmt.Errorf("--compression-level=%d is out of range for zstd, use 1 to 22", level)
		}
	} else if level < -2 || level > 9 {
		return fmt.Errorf("--compression-level=%d is out of range for gzip, use -2 to 9", level)
	}
	return nil
}

// resolveDockerfilePath resolves the Dockerfile path to an absolute path
func resolveDockerfilePath(opts *config.KanikoOptions) error {
	if util.IsURL(opts.DockerfilePath) {
		return nil
	}
	if util.FilepathExists(opts.DockerfilePath) {
		abs, err := filepath.Abs(opts.DockerfilePath)
		if err != nil {
			return fmt.Errorf("getting absolute path for dockerfile: %w", err)
		}
		opts.DockerfilePath = abs
		return copyDockerfile(opts)
	}
	// Otherwise, check if the path relative to the build context exists
	if util.FilepathExists(filepath.Join(opts.SrcContext, opts.DockerfilePath)) {
		abs, err := filepath.Abs(filepath.Join(opts.SrcContext, opts.DockerfilePath))
		if err != nil {
			return fmt.Errorf("getting absolute path for src context/dockerfile path: %w", err)
		}
		opts.DockerfilePath = abs
		return copyDockerfile(opts)
	}
	return errors.New("please provide a valid path to a Dockerfile within the build context with --dockerfile")
}

func resolveSecrets() error {
	for k, s := range opts.Secrets {
		if s.Type == "env" {
			_, ok := os.LookupEnv(s.Src)
			if !ok {
				return fmt.Errorf("environment variable for secret %q not set: %s", k, s.Src)
			}
		} else {
			// In multistage builds the original secret file might be deleted between stages.
			// We therefore safeguard it across stages by copying it into /kaniko.
			// We are not allowed to move it as it might be mounted into the container.
			// mz661: copy into KanikoExeDir so moveKanikoDir carries the file to
			// KanikoSecretsDir automatically. s.Src is set to the post-move path.
			destPathBefore := filepath.Join(config.KanikoSecretsBeforeDir, k)
			destPathAfter := filepath.Join(config.KanikoSecretsDir, k)
			err := os.MkdirAll(config.KanikoSecretsBeforeDir, 0o700)
			if err != nil {
				return err
			}
			err = util.CopyFileInternal(s.Src, destPathBefore, util.FileContext{})
			if err != nil {
				return fmt.Errorf("copying secret %s: %w", s.Src, err)
			}
			s.Src = destPathAfter
			// mz511: we need to write back to the dict to persist the update
			opts.Secrets[k] = s
		}
	}
	return nil
}

// copy Dockerfile to /kaniko/Dockerfile so that if it's specified in the .dockerignore
// it won't be copied into the image
func copyDockerfile(opts *config.KanikoOptions) error {
	if err := util.CopyFileInternal(opts.DockerfilePath, config.DockerfilePath, util.FileContext{}); err != nil {
		return fmt.Errorf("copying dockerfile: %w", err)
	}
	dockerignorePath := opts.DockerfilePath + ".dockerignore"
	if util.FilepathExists(dockerignorePath) {
		if err := util.CopyFileInternal(dockerignorePath, config.DockerfilePath+".dockerignore", util.FileContext{}); err != nil {
			return fmt.Errorf("copying Dockerfile.dockerignore: %w", err)
		}
	}
	opts.DockerfilePath = config.DockerfilePath
	return nil
}

// resolveSourceContext unpacks the source context if it is a tar in a bucket or in kaniko container
// it resets srcContext to be the path to the unpacked build context within the image
func resolveSourceContext(opts *config.KanikoOptions) error {
	if opts.SrcContext == "" && opts.Bucket == "" {
		return errors.New("please specify a path to the build context with the --context flag or a bucket with the --bucket flag")
	}
	if (!config.FF.LocalContextSubPath || opts.Bucket != "") && opts.SrcContext != "" && !strings.Contains(opts.SrcContext, "://") {
		if config.FF.ConfineContextRoot {
			return checkLocalContext(opts.SrcContext)
		}
		return nil
	}
	if opts.Bucket != "" {
		if !strings.Contains(opts.Bucket, "://") {
			// if no prefix use Google Cloud Storage as default for backwards compatibility
			opts.SrcContext = constants.GCSBuildContextPrefix + opts.Bucket
		} else {
			opts.SrcContext = opts.Bucket
		}
	}
	contextExecutor, err := buildcontext.GetBuildContext(opts.SrcContext, buildcontext.BuildOptions{
		GitBranch:            opts.Git.Branch,
		GitSingleBranch:      opts.Git.SingleBranch,
		GitDepth:             opts.Git.Depth,
		GitRecurseSubmodules: opts.Git.RecurseSubmodules,
		InsecureSkipTLS:      opts.Git.InsecureSkipTLS,
	})
	if err != nil {
		return err
	}
	logrus.Debugf("Getting source context from %s", opts.SrcContext)
	switch contextExecutor.(type) {
	case *buildcontext.Dir, *buildcontext.Tar:
		opts.SrcContext, err = contextExecutor.UnpackTarFromBuildContext()
	default:
		fetch := timing.Start("Fetching build context")
		opts.SrcContext, err = contextExecutor.UnpackTarFromBuildContext()
		fetch.End()
	}
	if err != nil {
		return err
	}
	if _, ok := contextExecutor.(*buildcontext.Dir); ok && config.FF.ConfineContextRoot {
		if err := checkLocalContext(opts.SrcContext); err != nil {
			return err
		}
	}
	if opts.ContextSubPath != "" {
		if config.FF.ConfineContextRoot {
			if err := checkContextSubPath(opts.SrcContext, opts.ContextSubPath); err != nil {
				return err
			}
		}
		opts.SrcContext = filepath.Join(opts.SrcContext, opts.ContextSubPath)
		if _, err := os.Stat(opts.SrcContext); os.IsNotExist(err) {
			return err
		}
	}
	logrus.Debugf("Build context located at %s", opts.SrcContext)
	return nil
}

// Outside the working directory kaniko cannot tell where the checkout begins, so only the directory itself is checked.
func checkLocalContext(contextPath string) error {
	absPath, err := filepath.Abs(contextPath)
	if err != nil {
		return fmt.Errorf("resolving build context path %s: %w", contextPath, err)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}
	base, rel := filepath.Dir(absPath), filepath.Base(absPath)
	below, err := filepath.Rel(cwd, absPath)
	if err == nil && cwd != string(filepath.Separator) && filepath.IsLocal(below) {
		base, rel = cwd, below
	}
	link := symlinkOnPath(base, rel)
	if link != "" {
		return fmt.Errorf("context %s leads through a symlink at %s, name the directory it points to instead", contextPath, link)
	}
	return nil
}

func checkContextSubPath(base, subPath string) error {
	rel, err := filepath.Rel(base, filepath.Join(base, subPath))
	if err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("context sub path %s escapes build context %s", subPath, base)
	}
	link := symlinkOnPath(base, rel)
	if link != "" {
		return fmt.Errorf("context sub path %s leads through a symlink at %s, name the directory it points to instead", subPath, link)
	}
	return nil
}

// A component that cannot be read ends the walk: the build then fails on reading the context.
func symlinkOnPath(base, rel string) string {
	cur := base
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		if part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			return ""
		}
		if util.IsSymlink(fi) {
			return cur
		}
	}
	return ""
}

func resolveRelativePaths() error {
	optsPaths := []*string{
		&opts.DockerfilePath,
		&opts.SrcContext,
		&opts.CacheDir,
		&opts.TarPath,
		&opts.DigestFile,
		&opts.ImageNameDigestFile,
		&opts.ImageNameTagDigestFile,
		&opts.OCILayoutPath,
	}

	for _, p := range optsPaths {
		if path := *p; shdSkip(path) {
			logrus.Debugf("Skip resolving path %s", path)
			continue
		}

		// Resolve relative path to absolute path
		var err error
		relp := *p // save original relative path
		if *p, err = filepath.Abs(*p); err != nil {
			return fmt.Errorf("couldn't resolve relative path %s to an absolute path: %w", *p, err)
		}
		logrus.Debugf("Resolved relative path %s to %s", relp, *p)
	}

	for _, certs := range []map[string]string{opts.RegistriesCertificates, opts.RegistriesClientCertificates} {
		for registry, value := range certs {
			paths := strings.Split(value, ",")
			for i, path := range paths {
				if shdSkip(path) {
					continue
				}
				abs, err := filepath.Abs(path)
				if err != nil {
					return fmt.Errorf("couldn't resolve relative path %s to an absolute path: %w", path, err)
				}
				paths[i] = abs
			}
			certs[registry] = strings.Join(paths, ",")
		}
	}
	return nil
}

func exit(err error) {
	execErr, ok := errors.AsType[*exec.ExitError](err)
	if ok {
		// if there is an exit code propagate it
		exitWithCode(err, execErr.ExitCode())
	}
	// otherwise exit with catch all 1
	exitWithCode(err, 1)
}

// exits with the given error and exit code
func exitWithCode(err error, exitCode int) {
	fmt.Fprintln(os.Stderr, hint.RedactTokens(err.Error()))
	util.LogRegistryConnections()
	tracing.Shutdown(err)
	os.Exit(exitCode)
}

func shdSkip(path string) bool {
	return path == "" || util.IsURL(path) || filepath.IsAbs(path)
}
