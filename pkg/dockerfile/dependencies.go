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

package dockerfile

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/opencontainers/go-digest"
	"github.com/osscontainertools/kaniko/pkg/addcache"
	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	image_util "github.com/osscontainertools/kaniko/pkg/image"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

// Dependencies describes the files and sources the selected stages read from
// other stages or from remote ADD sources.
type Dependencies struct {
	CrossStage  map[int][]string
	Mounts      map[int][]string
	CopySources map[*instructions.CopyCommand][]string
	AddSources  []addcache.Source
}

// ParseArg resolves an ARG key and value against the current stage.
func ParseArg(key string, val *string, env []string, ba *BuildArgs) (string, *string, error) {
	replacementEnvs := ba.ReplacementEnvs(env)
	resolvedKey, err := util.ResolveEnvironmentReplacement(key, replacementEnvs, false)
	if err != nil {
		return "", nil, err
	}
	var resolvedValue *string
	if val != nil {
		value, err := util.ResolveEnvironmentReplacement(*val, replacementEnvs, false)
		if err != nil {
			return "", nil, err
		}
		resolvedValue = &value
	} else {
		if value, ok := ba.GetAllAllowed()[resolvedKey]; ok {
			resolvedValue = &value
		} else if value, ok := ba.GetAllMeta()[resolvedKey]; ok {
			resolvedValue = &value
		}
	}
	return resolvedKey, resolvedValue, nil
}

// ExpandRunCommand expands a RUN command while preserving the stage index
// resolved into a cross-stage mount's from=.
func ExpandRunCommand(cmd *instructions.RunCommand, expand instructions.SingleWordExpander) error {
	mounts := instructions.GetMounts(cmd)
	if err := cmd.Expand(expand); err != nil {
		return err
	}
	for i, m := range instructions.GetMounts(cmd) {
		m.From = mounts[i].From
	}
	return nil
}

// RequireAddChecksum verifies that every remote ADD source has a checksum.
func RequireAddChecksum(cmd *instructions.AddCommand, fileContext util.FileContext, replacementEnvs []string) error {
	srcs, _, err := util.ResolveEnvAndWildcards(cmd.SourcesAndDest, fileContext, replacementEnvs)
	if err != nil {
		return err
	}
	if cmd.Checksum != "" {
		_, err := ResolveChecksum(cmd.Checksum, srcs, replacementEnvs)
		return err
	}
	for _, src := range srcs {
		if util.IsSrcRemoteFileURL(src) {
			return fmt.Errorf("--require-add-checksum: ADD %s has no --checksum", src)
		}
	}
	return nil
}

// ResolveChecksum resolves an ADD --checksum value.
func ResolveChecksum(raw string, srcs []string, replacementEnvs []string) (digest.Digest, error) {
	if len(srcs) > 1 {
		return "", errors.New("checksum can't be specified for multiple sources")
	}
	resolved, err := util.ResolveEnvironmentReplacement(raw, replacementEnvs, false)
	if err != nil {
		return "", fmt.Errorf("resolving checksum: %w", err)
	}
	checksum, err := digest.Parse(resolved)
	if err != nil {
		return "", fmt.Errorf("invalid checksum digest format: %w", err)
	}
	return checksum, nil
}

// dependencyResolver accumulates the files each stage must save for later
// stages. It is fed stages in order during MakeKanikoStages' final loop.
type dependencyResolver struct {
	opts        *config.KanikoOptions
	fileContext util.FileContext
	baseArgs    *BuildArgs
	images      map[int]v1.Image
	stageArgs   map[int]*BuildArgs
	deps        Dependencies
}

func newDependencyResolver(opts *config.KanikoOptions, stages []instructions.Stage, fileContext util.FileContext) (*dependencyResolver, error) {
	baseArgs := NewBuildArgs(opts.BuildArgs)
	if err := baseArgs.InitPredefinedArgs(opts.CustomPlatform, stages[len(stages)-1].Name); err != nil {
		return nil, err
	}
	return &dependencyResolver{
		opts:        opts,
		fileContext: fileContext,
		baseArgs:    baseArgs,
		images:      make(map[int]v1.Image),
		stageArgs:   make(map[int]*BuildArgs),
		deps: Dependencies{
			CrossStage:  map[int][]string{},
			Mounts:      map[int][]string{},
			CopySources: map[*instructions.CopyCommand][]string{},
		},
	}, nil
}

func (r *dependencyResolver) resolve(s config.KanikoStage) error {
	ba := r.baseArgs.Clone()
	if s.BaseImageStoredLocally {
		ba = r.stageArgs[s.BaseImageIndex].Clone()
	}
	ba.AddMetaArgs(s.MetaArgs)
	var image v1.Image
	var err error
	if s.BaseImageStoredLocally {
		image = r.images[s.BaseImageIndex]
		assert.Assert("executor.build.local-stage-built", image != nil, "stage %d references local stage %d which has not been built yet", s.Index, s.BaseImageIndex)
	} else if s.Name == constants.NoBaseImage {
		image = image_util.EmptyBaseImage
	} else {
		image, err = image_util.RetrieveSourceImage(s, r.opts)
		if err != nil && r.opts.WarmerMode {
			logrus.Warnf("Ignoring config of %s: %v", s.BaseName, err)
			image = image_util.EmptyBaseImage
		} else if err != nil {
			return err
		}
	}
	cfg, err := image_util.InitializeConfig(image, r.opts)
	if err != nil && r.opts.WarmerMode {
		logrus.Warnf("Ignoring image config of %s: %v", s.BaseName, err)
		image = image_util.EmptyBaseImage
		cfg = &v1.ConfigFile{
			Config: v1.Config{
				Env: constants.ScratchEnvVars,
			},
		}
	} else if err != nil {
		return err
	}

	for _, c := range s.Commands {
		switch cmd := c.(type) {
		case *instructions.AddCommand:
			if r.opts.RequireAddChecksum {
				if err := RequireAddChecksum(cmd, r.fileContext, ba.ReplacementEnvs(cfg.Config.Env)); err != nil {
					return err
				}
			}
			if r.opts.WarmerMode && config.FF.CacheAddSources && config.FF.AddChecksum && r.opts.AddCache {
				replacementEnvs := ba.ReplacementEnvs(cfg.Config.Env)
				srcs, err := util.ResolveEnvironmentReplacementList(cmd.SourcePaths, replacementEnvs, true)
				if err != nil {
					return err
				}
				var checksum digest.Digest
				if cmd.Checksum != "" {
					checksum, err = ResolveChecksum(cmd.Checksum, srcs, replacementEnvs)
					if err != nil {
						return err
					}
				}
				for _, src := range srcs {
					if util.IsSrcRemoteFileURL(src) {
						r.deps.AddSources = append(r.deps.AddSources, addcache.Source{URL: src, Checksum: checksum})
					}
				}
			}
		case *instructions.CopyCommand:
			if cmd.From != "" {
				resolved, err := util.ResolveEnvironmentReplacementList(cmd.SourcePaths, ba.ReplacementEnvs(cfg.Config.Env), true)
				if err != nil {
					return err
				}
				r.deps.CopySources[cmd] = resolved
				i, err := strconv.Atoi(cmd.From)
				if err != nil {
					continue
				}
				r.deps.CrossStage[i] = append(r.deps.CrossStage[i], resolved...)
			}
		case *instructions.RunCommand:
			if config.FF.RunCrossStageBindMount {
				replacementEnvs := ba.ReplacementEnvs(cfg.Config.Env)
				err := ExpandRunCommand(cmd, func(word string) (string, error) {
					return util.ResolveEnvironmentReplacement(word, replacementEnvs, false)
				})
				if err != nil {
					return err
				}
				for _, m := range CrossStageMounts(cmd) {
					i, err := strconv.Atoi(m.From)
					if err == nil {
						if config.FF.GlobCharPaths {
							r.deps.Mounts[i] = append(r.deps.Mounts[i], m.Source)
						} else {
							r.deps.CrossStage[i] = append(r.deps.CrossStage[i], m.Source)
						}
					}
				}
			}
		case *instructions.EnvCommand:
			if err := util.UpdateConfigEnv(cmd.Env, &cfg.Config, ba.ReplacementEnvs(cfg.Config.Env)); err != nil {
				return err
			}
			// Match EnvCommand: later ENV values override arguments of the same name.
			for _, keyVal := range cmd.Env {
				ba.RemoveArg(keyVal.Key)
			}
			image, err = mutate.Config(image, cfg.Config)
			if err != nil {
				return err
			}
		case *instructions.ArgCommand:
			for _, arg := range cmd.Args {
				k, v, err := ParseArg(arg.Key, arg.Value, cfg.Config.Env, ba)
				if err != nil {
					return err
				}
				ba.AddArg(k, v)
			}
		}
	}
	r.images[s.Index] = image
	r.stageArgs[s.Index] = ba
	return nil
}

func (r *dependencyResolver) finish() Dependencies {
	for i := range r.deps.CrossStage {
		slices.Sort(r.deps.CrossStage[i])
		r.deps.CrossStage[i] = slices.Compact(r.deps.CrossStage[i])
	}
	for i := range r.deps.Mounts {
		slices.Sort(r.deps.Mounts[i])
		r.deps.Mounts[i] = slices.Compact(r.deps.Mounts[i])
	}
	return r.deps
}
