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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/containerd/platforms"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/osscontainertools/kaniko/pkg/bake"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/logging"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/osscontainertools/kaniko/pkg/warmer"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

var (
	opts         = &config.WarmerOptions{}
	logLevel     string
	logFormat    string
	logTimestamp bool
	bakeSet      []string
	bakeVar      []string
	bakePrint    bool
)

func init() {
	RootCmd.PersistentFlags().StringVarP(&logLevel, "verbosity", "v", logging.DefaultLevel, "Log level (trace, debug, info, warn, error, fatal, panic)")
	RootCmd.PersistentFlags().StringVar(&logFormat, "log-format", logging.FormatColor, "Log format (text, color, json)")
	RootCmd.PersistentFlags().BoolVar(&logTimestamp, "log-timestamp", logging.DefaultLogTimestamp, "Timestamp in log output")

	AddWarmerFlags(RootCmd, opts)

	AddWarmerBakeFlags(bakeCmd, opts, &bakeSet, &bakeVar)
	bakeCmd.Flags().BoolVar(&bakePrint, "print", false, "Print the resolved targets as JSON and exit without warming")
	RootCmd.AddCommand(bakeCmd)
}

var RootCmd = &cobra.Command{
	Use: "cache warmer",
	PersistentPreRunE: func(_ *cobra.Command, _ []string) error {
		if err := logging.Configure(logLevel, logFormat, logTimestamp); err != nil {
			return err
		}
		config.LogFeatureFlags()

		// Allow setting --registry-maps using an environment variable.
		err := config.ApplyRegistryMapEnv(&opts.RegistryOptions)
		if err != nil {
			return err
		}
		err = config.ApplyRegistryMirrors(&opts.RegistryOptions)
		if err != nil {
			return err
		}
		config.LogRegistryMaps(&opts.RegistryOptions)

		if config.FF.WarmerBuildArgs {
			opts.BuildArgs = dockerfile.ResolveEnvironmentBuildArgs(opts.BuildArgs)
		}

		return nil
	},
	PreRunE: func(_ *cobra.Command, _ []string) error {
		if len(opts.Images) == 0 && opts.DockerfilePath == "" {
			return errors.New("you must select at least one image to cache or a dockerfilepath to parse")
		}

		if opts.DockerfilePath != "" {
			if err := validateDockerfilePath(); err != nil {
				return fmt.Errorf("error validating dockerfile path: %w", err)
			}
		}

		return nil
	},
	Run: func(_ *cobra.Command, _ []string) {
		if !opts.Dryrun {
			err := os.MkdirAll(opts.CacheDir, 0o755)
			if err != nil {
				exit(fmt.Errorf("failed to create cache directory: %w", err))
			}
		}
		if err := warmer.WarmCache(opts); err != nil {
			exit(fmt.Errorf("failed warming cache: %w", err))
		}
		util.LogRegistryConnections()
	},
}

var bakeCmd = &cobra.Command{
	Use:   "bake <bakefile> [target...]",
	Short: "Warm the base images of targets defined in a bakefile",
	Long: `Warm the base images of targets defined in a bakefile into --cache-dir. Name
the targets or groups to warm, or omit them to warm the default group, or all
targets without one. Each target's dockerfile is parsed
as a whole, its stage is ignored unless FF_KANIKO_WARMER_EXECUTOR_PARITY is set,
and so are destination, cache_from and cache_to.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		if len(opts.Images) > 0 {
			return errors.New("--image cannot be used with bake, base images come from the targets' dockerfiles")
		}
		targets, err := bake.Load(args[0], args[1:], bakeSet, bakeVar)
		if err != nil {
			return err
		}
		if bakePrint {
			out, err := bake.Print(targets)
			if err != nil {
				return err
			}
			_, err = fmt.Println(string(out))
			return err
		}
		if !opts.Dryrun {
			err := os.MkdirAll(opts.CacheDir, 0o755)
			if err != nil {
				return fmt.Errorf("failed to create cache directory: %w", err)
			}
		}
		err = WarmTargets(opts, targets)
		if err != nil {
			return err
		}
		util.LogRegistryConnections()
		return nil
	},
}

func AddWarmerBakeFlags(cmd *cobra.Command, opts *config.WarmerOptions, set, vars *[]string) {
	AddSharedWarmerFlags(cmd, opts)
	cmd.Flags().StringArrayVar(set, "set", nil, "Override a bakefile target field: <target>.<field>=<value>. Set it repeatedly for multiple overrides.")
	cmd.Flags().StringArrayVar(vars, "var", nil, "Set a bakefile variable: <name>=<value>. Set it repeatedly for multiple variables.")
}

func WarmTargets(opts *config.WarmerOptions, targets []bake.ResolvedTarget) error {
	var errs []error
	for _, t := range targets {
		topts := *opts
		topts.BuildArgs = t.BuildArgs()
		if config.FF.WarmerExecutorParity && t.Stage != "" {
			topts.Target = []string{t.Stage}
			topts.TestTarget = t.TestTarget
		}
		remote := strings.Contains(t.Context, "://")
		switch {
		case util.IsURL(t.Dockerfile) || (t.Dockerfile != "" && !remote):
			topts.DockerfilePath = t.Dockerfile
		case remote:
			return fmt.Errorf("target %q: the warmer does not unpack remote context %s, set dockerfile to a local path or URL", t.ID, t.Context)
		case t.Context != "":
			topts.DockerfilePath = filepath.Join(t.Context, "Dockerfile")
		default:
			topts.DockerfilePath = "Dockerfile"
		}
		err := warmer.WarmCache(&topts)
		if err != nil {
			errs = append(errs, fmt.Errorf("target %q: failed warming cache: %w", t.ID, err))
		}
	}
	return errors.Join(errs...)
}

// AddWarmerFlags configures opts
func AddWarmerFlags(cmd *cobra.Command, opts *config.WarmerOptions) {
	AddSharedWarmerFlags(cmd, opts)
	cmd.Flags().VarP(&opts.BuildArgs, "build-arg", "", "This flag should be used in conjunction with the dockerfile flag for scenarios where dynamic replacement of the base image is required.")
	cmd.Flags().StringSliceVarP(&opts.Target, "target", "", []string{}, "Target stage name(s) to warm. When specified, only base images needed to build these stages and their dependencies are cached.")
	cmd.Flags().StringVar(&opts.TestTarget, "test-target", "", "Test-only stage (FROM <target> AS <test-target>) whose base and copy images should also be warmed.")
}

func AddSharedWarmerFlags(cmd *cobra.Command, opts *config.WarmerOptions) {
	cmd.Flags().VarP(&opts.Images, "image", "i", "Image to cache. Set it repeatedly for multiple images.")
	cmd.Flags().StringVarP(&opts.CacheDir, "cache-dir", "c", "/cache", "Directory of the cache.")
	cmd.Flags().BoolVarP(&opts.Force, "force", "f", false, "Force cache overwriting.")
	cmd.Flags().DurationVarP(&opts.CacheTTL, "cache-ttl", "", time.Hour*336, "Cache timeout in hours. Defaults to two weeks.")
	cmd.Flags().BoolVarP(&opts.InsecurePull, "insecure-pull", "", false, "Pull from insecure registry using plain HTTP")
	cmd.Flags().BoolVarP(&opts.SkipTLSVerifyPull, "skip-tls-verify-pull", "", false, "Pull from insecure registry ignoring TLS verify")
	cmd.Flags().VarP(&opts.InsecureRegistries, "insecure-registry", "", "Insecure registry using plain HTTP to pull. Set it repeatedly for multiple registries.")
	cmd.Flags().VarP(&opts.SkipTLSVerifyRegistries, "skip-tls-verify-registry", "", "Insecure registry ignoring TLS verify to pull. Set it repeatedly for multiple registries.")
	opts.RegistriesCertificates = make(map[string]string)
	cmd.Flags().VarP(&opts.RegistriesCertificates, "registry-certificate", "", "Use the provided certificate for TLS communication with the given registry. Expected format is 'my.registry.url=/path/to/the/server/certificate'.")
	opts.RegistriesClientCertificates = make(map[string]string)
	cmd.Flags().VarP(&opts.RegistriesClientCertificates, "registry-client-cert", "", "Use the provided client certificate for mutual TLS (mTLS) communication with the given registry. Expected format is 'my.registry.url=/path/to/client/cert,/path/to/client/key'.")
	opts.RegistryMaps = make(map[string][]string)
	cmd.Flags().VarP(&opts.RegistryMaps, "registry-map", "", "Registry map of mirror to use as pull-through cache instead. Expected format is 'orignal.registry=new.registry;other-original.registry=other-remap.registry'")
	cmd.Flags().VarP(&opts.RegistryMirrors, "registry-mirror", "", "Registry mirror to use as pull-through cache instead of docker.io. Set it repeatedly for multiple mirrors.")
	cmd.Flags().BoolVarP(&opts.SkipDefaultRegistryFallback, "skip-default-registry-fallback", "", false, "If an image is not found on any mirrors (defined with registry-mirror) do not fallback to the default registry. If registry-mirror is not defined, this flag is ignored.")
	cmd.Flags().StringVarP(&opts.CustomPlatform, "customPlatform", "", "", "Specify the build platform if different from the current host")
	cmd.Flags().StringVarP(&opts.DockerfilePath, "dockerfile", "d", "", "Path to the dockerfile to be cached. The kaniko warmer will parse and write out each stage's base image layers to the cache-dir. Using the same dockerfile path as what you plan to build in the kaniko executor is the expected usage.")
	cmd.Flags().BoolVarP(&opts.Dryrun, "dryrun", "", false, "Whether to only print the images that would be cached")
	cmd.Flags().BoolVarP(&opts.RequireDigest, "require-digest", "", false, "Fail if a base image is not pinned by digest")
	cmd.Flags().BoolVarP(&opts.AddCache, "add-cache", "", true, "Cache remote ADD sources that have a sha256 --checksum in the cache-dir")

	// Default the custom platform flag to our current platform, and validate it.
	if opts.CustomPlatform == "" {
		opts.CustomPlatform = platforms.Format(platforms.Normalize(platforms.DefaultSpec()))
	}
	if _, err := v1.ParsePlatform(opts.CustomPlatform); err != nil {
		logrus.Fatalf("Invalid platform %q: %v", opts.CustomPlatform, err)
	}
}

func validateDockerfilePath() error {
	if util.IsURL(opts.DockerfilePath) {
		return nil
	}
	if util.FilepathExists(opts.DockerfilePath) {
		abs, err := filepath.Abs(opts.DockerfilePath)
		if err != nil {
			return fmt.Errorf("getting absolute path for dockerfile: %w", err)
		}
		opts.DockerfilePath = abs
		return nil
	}

	return errors.New("please provide a valid path to a Dockerfile within the build context with --dockerfile")
}

func exit(err error) {
	fmt.Println(hint.RedactTokens(err.Error()))
	util.LogRegistryConnections()
	os.Exit(1)
}
