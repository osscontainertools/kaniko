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

package dockerfile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/containerd/platforms"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/command"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/linter"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	image_util "github.com/osscontainertools/kaniko/pkg/image"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

var GetRemoteConfig = getRemoteConfig

func ParseStages(dockerfilePath string, predefinedArgs, buildArgs []string) ([]instructions.Stage, []instructions.ArgCommand, error) {
	var err error
	var d []uint8
	match, _ := regexp.MatchString("^https?://", dockerfilePath)
	if match {
		resp, e := http.Get(dockerfilePath) //nolint:noctx
		if e != nil {
			return nil, nil, e
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return nil, nil, fmt.Errorf("request failed: %s", resp.Status)
		}
		d, err = io.ReadAll(resp.Body)
	} else {
		d, err = os.ReadFile(dockerfilePath)
	}

	if err != nil {
		return nil, nil, fmt.Errorf("reading dockerfile at path %s: %w", dockerfilePath, err)
	}

	stages, metaArgs, err := Parse(d)
	if err != nil {
		return nil, nil, fmt.Errorf("parsing dockerfile: %w", err)
	}

	metaArgs, err = expandNestedArgs(metaArgs, predefinedArgs, buildArgs)
	if err != nil {
		return nil, nil, fmt.Errorf("expanding meta ARGs: %w", err)
	}

	return stages, metaArgs, nil
}

// StageIndices maps each named stage to its index.
func StageIndices(stages []instructions.Stage) map[string]int {
	stageByName := make(map[string]int)
	for idx, s := range stages {
		if s.Name != "" {
			stageByName[s.Name] = idx
		}
	}
	return stageByName
}

// BaseImageIndex returns the index of the stage the current stage is built off
// returns -1 if the current stage isn't built off a previous stage
func BaseImageIndex(currentStage int, stages []instructions.Stage) int {
	currentStageBaseName := strings.ToLower(stages[currentStage].BaseName)

	for i, stage := range stages {
		if i >= currentStage {
			break
		}
		if stage.Name == currentStageBaseName {
			return i
		}
	}

	return -1
}

func lintWarnFunc(rulename, _, url, fmtmsg string, location []parser.Range) {
	if len(location) > 0 {
		logrus.Warnf("%s: %s (line %d)\n\t%s", rulename, fmtmsg, location[0].Start.Line, url)
	} else {
		logrus.Warnf("%s: %s\n\t%s", rulename, fmtmsg, url)
	}
}

// Parse parses the contents of a Dockerfile and returns a list of commands
func Parse(b []byte) ([]instructions.Stage, []instructions.ArgCommand, error) {
	p, err := parser.Parse(bytes.NewReader(b))
	if err != nil {
		return nil, nil, err
	}
	lintOptionStr, _, _, _ := parser.ParseDirective("check", b)
	lintConfig, err := linter.ParseLintOptions(lintOptionStr)
	if err != nil {
		return nil, nil, fmt.Errorf("parsing lint options: %w", err)
	}
	lintConfig.Warn = lintWarnFunc
	lint := linter.New(lintConfig)
	stages, metaArgs, err := instructions.Parse(p.AST, lint)
	if err != nil {
		return nil, nil, err
	}
	if !config.FF.FromReset {
		for _, s := range stages {
			if len(s.Reset) > 0 {
				return nil, nil, errors.New("FROM --reset requires FF_KANIKO_FROM_RESET=true")
			}
		}
	}

	metaArgs, err = stripEnclosingQuotes(metaArgs)
	if err != nil {
		return nil, nil, err
	}

	return stages, metaArgs, nil
}

// expandNestedArgs tries to resolve nested ARG value against the previously defined ARGs
func expandNestedArgs(metaArgs []instructions.ArgCommand, predefinedArgs, buildArgs []string) ([]instructions.ArgCommand, error) {
	prevArgs := predefinedArgs
	overrides := make(map[string]string)
	if config.FF.GlobalBuildArgs {
		for _, a := range buildArgs {
			k, v, found := strings.Cut(a, "=")
			if found {
				overrides[k] = v
			}
		}
		prevArgs = OverridePredefinedArgs(predefinedArgs, buildArgs)
		// defaults see build args only through their ARG declaration or prevArgs
		buildArgs = nil
	}
	for i, marg := range metaArgs {
		for j, arg := range marg.Args {
			v := arg.Value
			override, ok := overrides[arg.Key]
			if ok {
				prevArgs = append(prevArgs, arg.Key+"="+override)
				arg.Value = &override
				metaArgs[i].Args[j] = arg
			} else if v != nil {
				val, err := util.ResolveEnvironmentReplacement(*v, append(prevArgs, buildArgs...), false)
				if err != nil {
					return nil, err
				}
				prevArgs = append(prevArgs, arg.Key+"="+val)
				arg.Value = &val
				metaArgs[i].Args[j] = arg
			}
		}
	}
	return metaArgs, nil
}

// stripEnclosingQuotes removes quotes enclosing the value of each instructions.ArgCommand in a slice
// if the quotes are escaped it leaves them
func stripEnclosingQuotes(metaArgs []instructions.ArgCommand) ([]instructions.ArgCommand, error) {
	for i, marg := range metaArgs {
		for j, arg := range marg.Args {
			v := arg.Value
			if v != nil {
				val, err := extractValFromQuotes(*v)
				if err != nil {
					return nil, err
				}

				arg.Value = &val
				metaArgs[i].Args[j] = arg
			}
		}
	}
	return metaArgs, nil
}

func extractValFromQuotes(val string) (string, error) {
	backSlash := byte('\\')
	if len(val) < 2 {
		return val, nil
	}

	var leader string
	var tail string

	switch char := val[0]; char {
	case '\'', '"':
		leader = string([]byte{char})
	case backSlash:
		switch char := val[1]; char {
		case '\'', '"':
			leader = string([]byte{backSlash, char})
		}
	}

	// If the length of leader is greater than one then it must be an escaped
	// character.
	if len(leader) < 2 {
		switch char := val[len(val)-1]; char {
		case '\'', '"':
			tail = string([]byte{char})
		}
	} else {
		switch char := val[len(val)-2:]; char {
		case `\'`, `\"`:
			tail = char
		}
	}

	if leader != tail {
		logrus.Infof("Leader %s tail %s", leader, tail)
		return "", errors.New("quotes wrapping arg values must be matched")
	}

	if leader == "" {
		return val, nil
	}

	if len(leader) == 2 {
		return val, nil
	}

	return val[1 : len(val)-1], nil
}

// targetStage returns the indexes of the target stages kaniko is trying to build
func targetStages(stages []instructions.Stage, targets []string) ([]int, error) {
	if len(targets) == 0 {
		return []int{len(stages) - 1}, nil
	}
	var result []int
	for _, target := range targets {
		found := false
		for i, stage := range stages {
			if strings.EqualFold(stage.Name, target) {
				result = append(result, i)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("%q is not a valid target build stage", target)
		}
	}
	return result, nil
}

// ParseCommands parses an array of commands into an array of instructions.Command; used for onbuild
func ParseCommands(cmdArray []string) ([]instructions.Command, error) {
	if len(cmdArray) == 0 {
		return []instructions.Command{}, nil
	}
	var cmds []instructions.Command
	cmdString := strings.Join(cmdArray, "\n")
	ast, err := parser.Parse(strings.NewReader(cmdString))
	if err != nil {
		return nil, err
	}
	for _, child := range ast.AST.Children {
		cmd, err := instructions.ParseCommand(child)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, cmd)
	}
	return cmds, nil
}

// ResolveCrossStageCommands resolves any calls to previous stages with names to indices
// Ex. --from=secondStage should be --from=1 for easier processing later on
// As third party library lowers stage name in FROM instruction, this function resolves stage case insensitively.
func resolveCrossStageCommands(cmds []instructions.Command, stageNameToIdx map[string]int, nStages int) error {
	for _, cmd := range cmds {
		switch c := cmd.(type) {
		case *instructions.CopyCommand:
			if c.From != "" {
				expanded, err := util.ResolveEnvironmentReplacement(c.From, nil, false)
				if err != nil {
					return err
				}
				if expanded != c.From {
					return fmt.Errorf("COPY --from=%s: variables are not supported in --from, use them in a FROM stage instead", c.From)
				}
				if val, ok := stageNameToIdx[strings.ToLower(c.From)]; ok {
					c.From = strconv.Itoa(val)
				}
				if idx, err := strconv.Atoi(c.From); err == nil {
					if idx < 0 || idx >= nStages {
						return fmt.Errorf("COPY --from=%d refers to a stage that does not exist", idx)
					}
				}
			}
		case *instructions.RunCommand:
			if config.FF.RunCrossStageBindMount {
				for _, m := range CrossStageMounts(c) {
					if val, ok := stageNameToIdx[strings.ToLower(m.From)]; ok {
						m.From = strconv.Itoa(val)
					}
					if idx, err := strconv.Atoi(m.From); err == nil {
						if idx < 0 || idx >= nStages {
							return fmt.Errorf("RUN --mount=from=%d refers to a stage that does not exist", idx)
						}
					}
				}
			}
		}
	}
	return nil
}

func CrossStageMounts(cmd *instructions.RunCommand) []*instructions.Mount {
	var mounts []*instructions.Mount
	for _, m := range instructions.GetMounts(cmd) {
		if m.Type == instructions.MountTypeBind && m.From != "" && m.From != "context" {
			mounts = append(mounts, m)
		}
	}
	return mounts
}

// ResolveStagesArgs resolves all the args from list of stages
func ResolveStagesArgs(stages []instructions.Stage, args []string) error {
	for i, s := range stages {
		resolvedBaseName, err := util.ResolveEnvironmentReplacement(s.BaseName, args, false)
		if err != nil {
			return fmt.Errorf("resolving base name %s: %w", s.BaseName, err)
		}
		if s.BaseName != resolvedBaseName {
			stages[i].BaseName = resolvedBaseName
		}
	}
	return nil
}

func MakeKanikoStages(opts *config.KanikoOptions, stages []instructions.Stage, metaArgs []instructions.ArgCommand) ([]config.KanikoStage, []string, error) {
	if len(stages) == 0 {
		return nil, nil, errors.New("dockerfile must contain at least one FROM instruction")
	}
	if !config.FF.AddChecksum && opts.RequireAddChecksum {
		return nil, nil, errors.New("--require-add-checksum cannot be used with FF_KANIKO_ADD_CHECKSUM=false, checksums would not be verified")
	}
	targetStages, err := targetStages(stages, opts.Target)
	if err != nil {
		return nil, nil, fmt.Errorf("error finding target stage: %w", err)
	}
	pushStage := targetStages[0]
	slices.Sort(targetStages)
	targetStages = slices.Compact(targetStages)
	finalStage := targetStages[len(targetStages)-1]

	args := UnifyArgs(metaArgs, opts.BuildArgs)
	if config.FF.FromPredefinedArgs {
		predefinedArgs, err := PredefinedArgs(opts.CustomPlatform)
		if err != nil {
			return nil, nil, err
		}
		if config.FF.GlobalBuildArgs {
			predefinedArgs = OverridePredefinedArgs(predefinedArgs, opts.BuildArgs)
		}
		args = append(predefinedArgs, args...)
	}
	if err := ResolveStagesArgs(stages, args); err != nil {
		return nil, nil, fmt.Errorf("resolving args: %w", err)
	}
	if !config.FF.RejectForwardStageRefs {
		stages = stages[:finalStage+1]
	}
	var platformArgs []string
	if config.FF.FromPlatform {
		predefinedArgs, err := PredefinedArgs(opts.CustomPlatform)
		if err != nil {
			return nil, nil, err
		}
		platformArgs = append(predefinedArgs, args...)
	}

	stageByName := StageIndices(stages)

	kanikoStages := make([]config.KanikoStage, len(stages))
	// We now "count" references, it is only safe to squash
	// stages if the references are exactly 1 and there are no COPY references
	buildTargets := make([]bool, len(stages))
	stagesDependencies := make([]int, len(stages))
	copyDependencies := make([]int, len(stages))
	var externalImages []string
	for _, x := range targetStages {
		// buildTargets we just need to visit, but they
		// can be squashed together, we don't care.
		buildTargets[x] = true
	}
	allStages := opts.WarmerMode && len(opts.Target) == 0
	var prefetched map[remoteConfigKey]remoteConfigResult
	// without scoped certificates MakeTransport, which lookups call, appends to a pool other lookups read
	if config.FF.ParallelRegistryFetch && config.FF.ScopedRegistryCertificates {
		prefetched = prefetchRemoteConfigs(stages, stageByName, buildTargets, finalStage, allStages, platformArgs, metaArgs, opts)
	}
	for i := finalStage; i >= 0; i-- {
		if !allStages && !buildTargets[i] && stagesDependencies[i] == 0 && copyDependencies[i] == 0 {
			continue
		}
		stage := stages[i]
		if len(stage.Name) > 0 {
			logrus.Infof("Resolved base name of %s to %s", stage.Name, stage.BaseName)
		}
		baseImageIndex := BaseImageIndex(i, stages)
		baseImageStoredLocally := baseImageIndex != -1
		platform := opts.CustomPlatform
		if config.FF.FromPlatform && !baseImageStoredLocally && stage.BaseName != constants.NoBaseImage && stage.Platform != "" {
			var err error
			platform, err = resolveStagePlatform(stage.Platform, platformArgs)
			if err != nil {
				return nil, nil, fmt.Errorf("stage %d: %w", i, err)
			}
		}

		resetOnBuild := slices.Contains(stage.Reset, command.Onbuild)
		var onBuild []string
		var baseConfig v1.Config
		var baseImageDigest string
		if stage.BaseName == constants.NoBaseImage {
			// pass
		} else if baseImageStoredLocally {
			if !resetOnBuild {
				onBuild = getOnBuild(stages[baseImageIndex].Commands)
			}
		} else {
			if opts.RequireDigest {
				_, err = name.NewDigest(stage.BaseName)
				if err != nil {
					return nil, nil, fmt.Errorf("stage %d: --require-digest: %w", i, err)
				}
			}
			res, ok := prefetched[remoteConfigKey{baseName: stage.BaseName, platform: platform}]
			if ok {
				baseConfig, baseImageDigest, err = res.cfg, res.digest, res.err
			} else {
				baseConfig, baseImageDigest, err = GetRemoteConfig(stage.BaseName, platform, metaArgs, opts)
			}
			if err != nil && opts.WarmerMode {
				logrus.Warnf("Ignoring ONBUILD of %s: %v", stage.BaseName, err)
			} else if err != nil {
				return nil, nil, err
			}
			if !resetOnBuild {
				onBuild = baseConfig.OnBuild
			}
		}
		cmds, err := ParseCommands(onBuild)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to parse ONBUILD instructions: %w", err)
		}
		stage.Commands = append(cmds, stage.Commands...)
		err = resolveCrossStageCommands(stage.Commands, stageByName, len(stages))
		if err != nil {
			return nil, nil, fmt.Errorf("stage %d: %w", i, err)
		}
		if baseImageStoredLocally {
			stagesDependencies[baseImageIndex]++
		}
		for _, c := range stage.Commands {
			unset := false
			switch cmd := c.(type) {
			case *instructions.EnvCommand:
				unset = cmd.Unset
			case *instructions.LabelCommand:
				unset = cmd.Unset
			case *instructions.VolumeCommand:
				unset = cmd.Unset
			case *instructions.CopyCommand:
				if copyFromIndex, err := strconv.Atoi(cmd.From); err == nil && copyFromIndex >= i {
					return nil, nil, fmt.Errorf("%s refers to invalid stage: %d", cmd, copyFromIndex)
				} else if err == nil {
					copyDependencies[copyFromIndex]++
				} else if cmd.From != "" && !slices.Contains(externalImages, cmd.From) {
					externalImages = append(externalImages, cmd.From)
				}
			case *instructions.RunCommand:
				if config.FF.RunCrossStageBindMount {
					for _, m := range CrossStageMounts(cmd) {
						if fromIndex, err := strconv.Atoi(m.From); err == nil && fromIndex >= i {
							return nil, nil, fmt.Errorf("%s refers to invalid stage: %d", cmd, fromIndex)
						} else if err == nil {
							copyDependencies[fromIndex]++
						} else if !slices.Contains(externalImages, m.From) {
							externalImages = append(externalImages, m.From)
						}
					}
				}
			}
			if unset && !config.FF.DockerfileUnset {
				return nil, nil, fmt.Errorf("%s --unset requires FF_KANIKO_DOCKERFILE_UNSET=true", c.Name())
			}
		}
		saveStage := config.SaveStageNone
		if stagesDependencies[i] > 0 {
			saveStage = config.SaveStageDisk
		}
		kanikoStages[i] = config.KanikoStage{
			Name:                   stage.Name,
			BaseName:               stage.BaseName,
			Commands:               stage.Commands,
			BaseImageIndex:         baseImageIndex,
			BaseImageDigest:        baseImageDigest,
			BaseEnv:                baseConfig.Env,
			BaseImageStoredLocally: baseImageStoredLocally,
			SaveStage:              saveStage,
			Push:                   i == pushStage,
			Final:                  i == finalStage,
			MetaArgs:               metaArgs,
			Index:                  i,
			Platform:               platform,
			Reset:                  stage.Reset,
		}
	}
	for i, s := range kanikoStages {
		if buildTargets[i] || stagesDependencies[i] > 0 || copyDependencies[i] > 0 {
			if s.BaseImageStoredLocally {
				kanikoStages[i].Platform = kanikoStages[s.BaseImageIndex].Platform
			}
			if s.BaseImageStoredLocally && s.BaseImageIndex != pushStage && stagesDependencies[s.BaseImageIndex] == 1 && copyDependencies[s.BaseImageIndex] == 0 && len(s.Reset) == 0 {
				sb := kanikoStages[s.BaseImageIndex]
				// squash stages[i] into stages[i].BaseName
				logrus.Infof("Squashing stages: %s into %s", s.Name, sb.Name)
				// We squash the base stage into the current stage because,
				// no one else depends on the base stage so it can be freely moved,
				// the current stage might depend on other stages so it is not safe to move it.
				kanikoStages[i] = Squash(sb, s)
				stagesDependencies[s.BaseImageIndex] = 0
			}
		}
	}
	var onlyUsedStages []config.KanikoStage
	for i, s := range kanikoStages {
		if allStages || buildTargets[i] || stagesDependencies[i] > 0 || copyDependencies[i] > 0 {
			s.SaveStage = config.SaveStageNone
			if stagesDependencies[i] > 0 {
				s.SaveStage = config.SaveStageDisk
			}
			onlyUsedStages = append(onlyUsedStages, s)
		}
	}
	return onlyUsedStages, externalImages, nil
}

// PredefinedArgs returns the predefined platform args, targeting the host when customPlatform is empty.
func PredefinedArgs(customPlatform string) ([]string, error) {
	build := platforms.Normalize(platforms.DefaultSpec())
	if customPlatform == "" {
		customPlatform = platforms.Format(build)
	}
	target, err := platforms.Parse(customPlatform)
	if err != nil {
		return nil, fmt.Errorf("failed to parse target platform %q: %w", customPlatform, err)
	}
	return []string{
		"BUILDPLATFORM=" + platforms.Format(build),
		"BUILDOS=" + build.OS,
		"BUILDOSVERSION=" + build.OSVersion,
		"BUILDARCH=" + build.Architecture,
		"BUILDVARIANT=" + build.Variant,
		"TARGETPLATFORM=" + customPlatform,
		"TARGETOS=" + target.OS,
		"TARGETOSVERSION=" + target.OSVersion,
		"TARGETARCH=" + target.Architecture,
		"TARGETVARIANT=" + target.Variant,
	}, nil
}

// OverridePredefinedArgs returns predefinedArgs with each value replaced by the build arg of the same name
func OverridePredefinedArgs(predefinedArgs, buildArgs []string) []string {
	args := slices.Clone(predefinedArgs)
	for i, a := range args {
		k, _, _ := strings.Cut(a, "=")
		for _, b := range buildArgs {
			if strings.HasPrefix(b, k+"=") {
				args[i] = b
			}
		}
	}
	return args
}

// UnifyArgs returns the unified args between metaArgs and --build-arg
// by default --build-arg overrides metaArgs except when --build-arg is empty
func UnifyArgs(metaArgs []instructions.ArgCommand, buildArgs []string) []string {
	argsMap := make(map[string]string)
	for _, marg := range metaArgs {
		for _, arg := range marg.Args {
			if arg.Value != nil {
				argsMap[arg.Key] = *arg.Value
			}
		}
	}
	// expandNestedArgs and OverridePredefinedArgs apply the build args
	if !config.FF.GlobalBuildArgs {
		splitter := "="
		for _, a := range buildArgs {
			s := strings.Split(a, splitter)
			if len(s) > 1 && s[1] != "" {
				argsMap[s[0]] = s[1]
			}
		}
	}
	var args []string
	for k, v := range argsMap {
		args = append(args, fmt.Sprintf("%s=%s", k, v))
	}
	return args
}

func getOnBuild(cmds []instructions.Command) []string {
	var out []string
	for _, c := range cmds {
		switch cmd := c.(type) {
		case *instructions.OnbuildCommand:
			out = append(out, cmd.Expression)
		}
	}
	return out
}

func getRemoteConfig(baseName, platform string, metaArgs []instructions.ArgCommand, opts *config.KanikoOptions) (v1.Config, string, error) {
	image, err := image_util.RetrieveSourceImageInternal(baseName, platform, false, -1, metaArgs, opts)
	if err != nil {
		return v1.Config{}, "", err
	}
	cfg, err := image.ConfigFile()
	if err != nil {
		return v1.Config{}, "", err
	}
	digest, err := image.Digest()
	if err != nil {
		return v1.Config{}, "", err
	}
	return cfg.Config, digest.String(), nil
}

func resolveStagePlatform(rawPlatform string, platformArgs []string) (string, error) {
	expanded, err := util.ResolveEnvironmentReplacement(rawPlatform, platformArgs, false)
	if err != nil {
		return "", fmt.Errorf("resolving platform %s: %w", rawPlatform, err)
	}
	parsed, err := platforms.Parse(expanded)
	if err != nil {
		return "", fmt.Errorf("parsing platform %q: %w", expanded, err)
	}
	return platforms.Format(platforms.Normalize(parsed)), nil
}

const maxRemoteConfigConcurrency = 8

type remoteConfigKey struct {
	baseName string
	platform string
}

type remoteConfigResult struct {
	cfg    v1.Config
	digest string
	err    error
}

// Errors are returned through the map so the sequential loop handles them in deterministic stage order.
func prefetchRemoteConfigs(stages []instructions.Stage, stageByName map[string]int, buildTargets []bool, finalStage int, allStages bool, platformArgs []string, metaArgs []instructions.ArgCommand, opts *config.KanikoOptions) map[remoteConfigKey]remoteConfigResult {
	needed := slices.Clone(buildTargets)
	seen := map[remoteConfigKey]bool{}
	var keys []remoteConfigKey

	for i := finalStage; i >= 0; i-- {
		if !allStages && !needed[i] {
			continue
		}
		stage := stages[i]
		baseIdx := BaseImageIndex(i, stages)
		switch {
		case baseIdx != -1:
			needed[baseIdx] = true
		case stage.BaseName != constants.NoBaseImage:
			platform := opts.CustomPlatform
			if config.FF.FromPlatform && stage.Platform != "" {
				resolved, err := resolveStagePlatform(stage.Platform, platformArgs)
				if err != nil {
					// MakeKanikoStages reports the stage-indexed error in order.
					break
				}
				platform = resolved
			}
			if opts.RequireDigest {
				_, err := name.NewDigest(stage.BaseName)
				if err != nil {
					// MakeKanikoStages reports the stage-indexed error in order.
					break
				}
			}
			key := remoteConfigKey{baseName: stage.BaseName, platform: platform}
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
		for _, c := range stage.Commands {
			switch cmd := c.(type) {
			case *instructions.CopyCommand:
				idx, ok := resolveStageRef(cmd.From, stageByName, i)
				if ok {
					needed[idx] = true
				}
			case *instructions.RunCommand:
				if config.FF.RunCrossStageBindMount {
					for _, m := range CrossStageMounts(cmd) {
						idx, ok := resolveStageRef(m.From, stageByName, i)
						if ok {
							needed[idx] = true
						}
					}
				}
			}
		}
	}

	if len(keys) <= 1 {
		return nil
	}

	results := make([]remoteConfigResult, len(keys))
	sem := make(chan struct{}, maxRemoteConfigConcurrency)
	var wg sync.WaitGroup
	for i, key := range keys {
		sem <- struct{}{}
		wg.Add(1)
		go func(i int, key remoteConfigKey) {
			defer wg.Done()
			defer func() { <-sem }()
			cfg, digest, err := GetRemoteConfig(key.baseName, key.platform, metaArgs, opts)
			results[i] = remoteConfigResult{cfg: cfg, digest: digest, err: err}
		}(i, key)
	}
	wg.Wait()

	out := make(map[remoteConfigKey]remoteConfigResult, len(keys))
	for i, key := range keys {
		out[key] = results[i]
	}
	return out
}

func resolveStageRef(from string, stageByName map[string]int, currentStage int) (int, bool) {
	if from == "" {
		return 0, false
	}
	idx, ok := stageByName[strings.ToLower(from)]
	if !ok {
		parsed, err := strconv.Atoi(from)
		if err != nil {
			return 0, false
		}
		idx = parsed
	}
	if idx < 0 || idx >= currentStage {
		return 0, false
	}
	return idx, true
}

func filterOnBuild(cmds []instructions.Command) []instructions.Command {
	var out []instructions.Command
	for _, c := range cmds {
		switch cmd := c.(type) {
		case *instructions.OnbuildCommand:
			// Skip ONBUILD commands
		default:
			out = append(out, cmd)
		}
	}
	return out
}

func Squash(a, b config.KanikoStage) config.KanikoStage {
	acmds := filterOnBuild(a.Commands)
	return config.KanikoStage{
		Name:                   b.Name,
		BaseName:               a.BaseName,
		BaseImageDigest:        a.BaseImageDigest,
		BaseEnv:                a.BaseEnv,
		Commands:               append(acmds, b.Commands...),
		BaseImageIndex:         a.BaseImageIndex,
		Push:                   b.Push,
		Final:                  b.Final,
		BaseImageStoredLocally: a.BaseImageStoredLocally,
		SaveStage:              b.SaveStage,
		MetaArgs:               append(a.MetaArgs, b.MetaArgs...),
		Index:                  b.Index,
		Platform:               a.Platform,
		Reset:                  a.Reset,
		BakeTarget:             b.BakeTarget,
	}
}
