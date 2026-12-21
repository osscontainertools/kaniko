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
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	ggcrremote "github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/osscontainertools/kaniko/pkg/addcache"
	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/cache"
	"github.com/osscontainertools/kaniko/pkg/commands"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	image_util "github.com/osscontainertools/kaniko/pkg/image"
	"github.com/osscontainertools/kaniko/pkg/mounts"
	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

type stageDep struct {
	sourceStage int
	externalRef string
	patterns    []string
	asMountDep  bool
}

type commandDeps struct {
	byInstruction map[instructions.Command][]stageDep
	copySources   map[*instructions.CopyCommand][]string
	allCopyDeps   map[int][]string
	allMountDeps  map[int][]string
	addSources    []addcache.Source
}

type plannedCommand struct {
	cmdCacheInfo
	line         int
	instruction  instructions.Command
	rawCommand   commands.DockerCommand
	layerAction  layerAction
	needsExtract bool
}

type plannedStage struct {
	stage     config.KanikoStage
	commands  []plannedCommand
	copyDeps  []string
	mountDeps []string
	unpackFS  bool
}

type buildPlan struct {
	opts                 *config.KanikoOptions
	fileContext          util.FileContext
	stageNames           map[int]string
	baseArgs             *dockerfile.BuildArgs
	stages               []plannedStage
	lastStageIndex       int
	stageFinalCacheKeys  map[int]string
	copySources          map[*instructions.CopyCommand][]string
	cmdDeps              *commandDeps
	externalImageDigests map[string]string
	externalImages       map[string]v1.Image
	sharedRemote         map[string]bool
	layerCache           *memoizedLayerCache
	preserveContext      bool
	preserveContextPrint bool
}

func stageIndex(from string) (int, bool) {
	idx, err := strconv.Atoi(from)
	if err != nil {
		return 0, false
	}
	return idx, true
}

func (p *buildPlan) stageConfigs() []config.KanikoStage {
	out := make([]config.KanikoStage, len(p.stages))
	for i, ps := range p.stages {
		out[i] = ps.stage
	}
	return out
}

func planBuild(opts *config.KanikoOptions) (*buildPlan, error) {
	var predefinedArgs []string
	var err error
	if config.FF.FromPredefinedArgs {
		predefinedArgs, err = dockerfile.PredefinedArgs(opts.CustomPlatform)
		if err != nil {
			return nil, err
		}
	}
	t := timing.Start("Parsing Dockerfile")
	stages, metaArgs, err := dockerfile.ParseStages(opts.DockerfilePath, predefinedArgs, opts.BuildArgs)
	t.End()
	if err != nil {
		return nil, err
	}

	kanikoStages, externalImages, err := dockerfile.MakeKanikoStages(opts, stages, metaArgs)
	if err != nil {
		return nil, err
	}
	stageNames := map[int]string{}
	for _, s := range kanikoStages {
		stageNames[s.Index] = s.Name
	}

	fileContext, err := util.NewFileContextFromDockerfile(opts.DockerfilePath, opts.SrcContext)
	if err != nil {
		return nil, err
	}

	cmdDeps, err := calculateCommandDependencies(kanikoStages, opts, fileContext)
	if err != nil {
		return nil, err
	}
	logrus.Infof("Built cross stage deps: %v", cmdDeps.allCopyDeps)

	assert.Assert("executor.build.stages-nonempty", len(kanikoStages) > 0, "no stages to build")

	externalImageDigests, extraStageImages, err := resolveExtraStageDigests(kanikoStages, externalImages, opts)
	if err != nil {
		return nil, err
	}
	lastStage := kanikoStages[len(kanikoStages)-1]
	assert.Assert("executor.build.last-stage-final", lastStage.Final, "last stage (index %d, name %q) must be the final stage", lastStage.Index, lastStage.Name)
	baseArgs := dockerfile.NewBuildArgs(opts.BuildArgs)
	err = baseArgs.InitPredefinedArgs(opts.CustomPlatform, lastStage.Name)
	if err != nil {
		return nil, err
	}

	addCacheDir := ""
	if opts.Cache {
		addCacheDir = opts.CacheDir
	}
	plannedStages := make([]plannedStage, len(kanikoStages))
	for i, s := range kanikoStages {
		cmds := make([]plannedCommand, len(s.Commands))
		for j, instr := range s.Commands {
			cmd, err := commands.GetCommand(instr, fileContext, opts.Secrets, opts.RunV2, opts.CacheCopyLayers, opts.CacheRunLayers, addCacheDir)
			if err != nil {
				return nil, err
			}
			cmds[j] = plannedCommand{
				line:        commandLine(instr),
				instruction: instr,
				rawCommand:  cmd,
			}
		}
		plannedStages[i] = plannedStage{stage: s, commands: cmds}
	}

	plan := buildPlan{
		opts:                 opts,
		fileContext:          fileContext,
		stageNames:           stageNames,
		baseArgs:             baseArgs,
		stages:               plannedStages,
		lastStageIndex:       lastStage.Index,
		stageFinalCacheKeys:  make(map[int]string),
		copySources:          cmdDeps.copySources,
		cmdDeps:              cmdDeps,
		externalImageDigests: externalImageDigests,
		externalImages:       extraStageImages,
		layerCache:           newMemoizedLayerCache(NewLayerCache(opts)),
	}

	if opts.Cache && config.FF.CacheLookahead {
		plan, err = passLookahead(plan)
		if err != nil {
			return nil, err
		}
	}
	// rolling cache keys are required, only resumable states keep the keys of
	// squashed and unsquashed chains identical
	canEliminate := opts.Cache && config.FF.SkipCachedStages && config.FF.CacheLookahead && config.FF.RollingCacheKey &&
		((opts.CacheCopyLayers && config.FF.InferCrossStageCacheKey) ||
			(config.FF.PruneBuildPlan && config.FF.RunCrossStageBindMount && opts.CacheRunLayers))
	if canEliminate {
		plan = passPruneAndSquash(plan)
	}
	if config.FF.PruneBuildPlan {
		plan = passPruneDependencies(plan)
	} else {
		plan = populateUnprunedDependencies(plan)
	}
	if opts.Cache && config.FF.CacheLookahead && config.FF.SharedLayerCache {
		plan = passSharedLayers(plan)
	}
	plan = passUnpackAndExtract(plan)
	if config.FF.SharedBaseCache {
		plan, err = passSharedRemoteBases(plan)
		if err != nil {
			return nil, err
		}
	}
	if opts.PreserveContext {
		plan = passPreserveContext(plan)
	}
	return &plan, nil
}

func passLookahead(plan buildPlan) (buildPlan, error) {
	opts := plan.opts
	size := plan.lastStageIndex + 1
	images := make([]v1.Image, size)
	stageArgs := make([]*dockerfile.BuildArgs, size)
	stageConfigs := make([]v1.Config, size)
	stageFinalCacheKeys := maps.Clone(plan.stageFinalCacheKeys)
	nextStages := make([]plannedStage, len(plan.stages))

	for i, ps := range plan.stages {
		stage := ps.stage
		var baseImage v1.Image
		var err error
		if stage.BaseImageStoredLocally {
			baseImage = images[stage.BaseImageIndex]
		} else {
			baseImage, err = image_util.RetrieveSourceImage(stage, opts)
			if err != nil {
				return plan, fmt.Errorf("precompute: failed to get baseImage: %w", err)
			}
		}
		baseImage, err = image_util.WithImageConfigType(image_util.WithoutAnnotations(baseImage))
		if err != nil {
			return plan, fmt.Errorf("precompute: %w", err)
		}
		args := plan.baseArgs
		if stage.BaseImageStoredLocally {
			args = resetArgs(stage, stageArgs[stage.BaseImageIndex], stageConfigs[stage.BaseImageIndex].Env)
		}
		assert.Assert("executor.build.stage-order", args != nil, "stages must be processed in order: base stage %d not yet in stageArgs", stage.BaseImageIndex)

		sb, err := newStageBuilderFromPlanned(baseImage, args, opts, ps)
		if err != nil {
			return plan, err
		}
		sb.stageNames = plan.stageNames

		var compositeKey *CompositeCache
		switch {
		case stage.BaseImageStoredLocally:
			cacheKey, ok := stageFinalCacheKeys[stage.BaseImageIndex]
			if ok {
				compositeKey = ResumeCompositeCache(cacheKey)
			}
		case config.FF.PlatformCacheKey:
			compositeKey = NewCompositeCache(sb.baseImageDigest, sb.platformKey)
		default:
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
		finalCacheKey, ci, resultCfg, err := sb.optimizeWithPlan(compositeKey, cfg, sb.args, opts, plan.fileContext, plan.layerCache, stageFinalCacheKeys, plan.externalImageDigests, false, nil)
		if err != nil {
			return plan, fmt.Errorf("precompute: failed to optimize stage %d: %w", stage.Index, err)
		}

		nextCmds := make([]plannedCommand, len(ps.commands))
		for j, pc := range ps.commands {
			pc.cmdCacheInfo = ci[j]
			nextCmds[j] = pc
		}
		ps.commands = nextCmds
		nextStages[i] = ps

		if finalCacheKey != "" {
			stageFinalCacheKeys[stage.Index] = finalCacheKey
		}
		stageArgs[stage.Index] = sb.args
		stageConfigs[stage.Index] = resultCfg
		images[stage.Index] = baseImage
	}

	plan.stages = nextStages
	plan.stageFinalCacheKeys = stageFinalCacheKeys
	return plan, nil
}

func passPruneAndSquash(plan buildPlan) buildPlan {
	opts := plan.opts
	stages := slices.Clone(plan.stages)
	buildTargets := make(map[int]bool, len(stages))
	position := make(map[int]int, len(stages))
	stagesDependencies := make(map[int]int, len(stages))
	copyDependencies := make(map[int]int, len(stages))

	for i, ps := range stages {
		s := ps.stage
		isTarget := slices.ContainsFunc(opts.Target, func(t string) bool { return strings.EqualFold(t, s.Name) })
		if s.Push || s.Final || isTarget {
			buildTargets[s.Index] = true
		}
		if s.Push {
			// push stage cannot be squashed
			stagesDependencies[s.Index] = 1
		}
		position[s.Index] = i
	}

	for _, ps := range slices.Backward(stages) {
		s := ps.stage
		if !buildTargets[s.Index] && stagesDependencies[s.Index] == 0 && copyDependencies[s.Index] == 0 {
			// counts only grow from later stages, liveness is final here
			logrus.Infof("Eliminating stage '%v' [idx: '%v'], all consumers are served from cache", s.BaseName, s.Index)
			continue
		}
		if s.BaseImageStoredLocally {
			stagesDependencies[s.BaseImageIndex]++
		}
		for _, pc := range ps.commands {
			if pc.cacheHit {
				continue
			}
			switch cmd := pc.rawCommand.(type) {
			case *commands.CopyCommand:
				copyFromIndex, ok := stageIndex(cmd.From())
				if ok {
					copyDependencies[copyFromIndex]++
				}
			case *commands.RunCommand, *commands.RunMarkerCommand:
				for _, from := range commands.MountSources(cmd) {
					fromIndex, ok := stageIndex(from)
					if ok {
						copyDependencies[fromIndex]++
					}
				}
			}
		}
	}

squash:
	for i, ps := range stages {
		s := ps.stage
		if buildTargets[s.Index] || stagesDependencies[s.Index] > 0 || copyDependencies[s.Index] > 0 {
			if s.BaseImageStoredLocally && stagesDependencies[s.BaseImageIndex] == 1 && copyDependencies[s.BaseImageIndex] == 0 && len(s.Reset) == 0 {
				basePS := stages[position[s.BaseImageIndex]]
				sb := basePS.stage
				for _, c := range sb.Commands {
					_, isOnbuild := c.(*instructions.OnbuildCommand)
					if isOnbuild {
						// mz960: squashing drops the base stage's ONBUILD declarations, so the
						// merged chain hashes fewer commands than the lookahead did and every
						// key after the ONBUILD diverges
						continue squash
					}
				}
				logrus.Infof("Squashing stages: %s into %s", s.Name, sb.Name)
				ps.commands = mergePlannedCommands(basePS.commands, ps.commands)
				ps.stage = dockerfile.Squash(sb, s)
				stages[i] = ps
				stagesDependencies[s.BaseImageIndex] = 0
			}
		}
	}

	var onlyUsed []plannedStage
	for _, ps := range stages {
		s := ps.stage
		if buildTargets[s.Index] || stagesDependencies[s.Index] > 0 || copyDependencies[s.Index] > 0 {
			ps.stage.SaveStage = stagesDependencies[s.Index] > 0
			onlyUsed = append(onlyUsed, ps)
		}
	}
	plan.stages = onlyUsed
	return plan
}

func mergePlannedCommands(base, child []plannedCommand) []plannedCommand {
	merged := make([]plannedCommand, 0, len(base)+len(child))
	for _, pc := range base {
		_, isOnbuild := pc.instruction.(*instructions.OnbuildCommand)
		if !isOnbuild {
			merged = append(merged, pc)
		}
	}
	return append(merged, child...)
}

func populateUnprunedDependencies(plan buildPlan) buildPlan {
	nextStages := slices.Clone(plan.stages)
	for i, ps := range nextStages {
		ps.copyDeps = slices.Clone(plan.cmdDeps.allCopyDeps[ps.stage.Index])
		ps.mountDeps = slices.Clone(plan.cmdDeps.allMountDeps[ps.stage.Index])
		nextStages[i] = ps
	}
	plan.stages = nextStages
	return plan
}

func passPruneDependencies(plan buildPlan) buildPlan {
	nextStages := slices.Clone(plan.stages)
	copyDepsByStage := map[int][]string{}
	mountDepsByStage := map[int][]string{}
	liveExternal := map[string]v1.Image{}

	for _, ps := range nextStages {
		for _, pc := range ps.commands {
			deps := plan.cmdDeps.byInstruction[pc.instruction]
			if len(deps) == 0 {
				continue
			}
			_, isCopy := pc.instruction.(*instructions.CopyCommand)
			// sync with optimizeWithPlan: without SkipCachedStages, pinned copy hits still hash /kaniko/deps/<from>
			if pc.cacheHit && (!isCopy || (pc.redirectHit && config.FF.SkipCachedStages)) {
				continue
			}
			for _, d := range deps {
				switch {
				case d.sourceStage >= 0 && d.asMountDep:
					mountDepsByStage[d.sourceStage] = append(mountDepsByStage[d.sourceStage], d.patterns...)
				case d.sourceStage >= 0:
					copyDepsByStage[d.sourceStage] = append(copyDepsByStage[d.sourceStage], d.patterns...)
				case d.externalRef != "":
					img, exists := plan.externalImages[d.externalRef]
					if exists {
						liveExternal[d.externalRef] = img
					}
				}
			}
		}
	}

	for i, ps := range nextStages {
		cDeps := copyDepsByStage[ps.stage.Index]
		slices.Sort(cDeps)
		ps.copyDeps = slices.Compact(cDeps)

		mDeps := mountDepsByStage[ps.stage.Index]
		slices.Sort(mDeps)
		ps.mountDeps = slices.Compact(mDeps)

		nextStages[i] = ps
	}

	plan.stages = nextStages
	plan.externalImages = liveExternal
	return plan
}

func passSharedLayers(plan buildPlan) buildPlan {
	opts := plan.opts
	type use struct {
		key      string
		stagePos int
		cmd      int
		hit      bool
		consumer bool
	}
	uses := map[string][]use{}
	for pos, ps := range plan.stages {
		s := ps.stage
		// sync with shouldUnpack and unpacked in stageBuilder.build
		unpack := len(ps.copyDeps) > 0 || len(ps.mountDeps) > 0 || (s.Final && opts.Materialize) || (s.Index == 0 && opts.InitialFSUnpacked)
		// sync with stopCache in stageBuilder.optimizeWithPlan
		stopCache := false
		var stageUses []use
		for jdx, pc := range ps.commands {
			cmd := pc.rawCommand
			if cmd == nil {
				continue
			}
			ck := pc.cacheKey
			eligible := ck != "" && cmd.ShouldCacheOutput()
			hit := pc.cacheHit
			load := eligible && !hit && len(uses[ck]) > 0 && (!stopCache || cmd.HasIndependentCacheKey())
			if !hit && !load && cmd.RequiresUnpackedFS() {
				unpack = true
			}
			switch {
			case hit || load:
				stageUses = append(stageUses, use{key: ck, stagePos: pos, cmd: jdx, hit: hit, consumer: true})
			case eligible:
				if !config.FF.CacheProbeAfterMiss {
					stopCache = true
				}
				canStoreLocally := len(opts.CacheTo) > 0 || config.FF.PruneBuildPlan
				if shouldTakeSnapshot(cmd.MetadataOnly(), jdx == len(ps.commands)-1, opts) && canStoreLocally {
					stageUses = append(stageUses, use{key: ck, stagePos: pos, cmd: jdx})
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

	nextStages := make([]plannedStage, len(plan.stages))
	for i, ps := range plan.stages {
		ps.commands = slices.Clone(ps.commands)
		nextStages[i] = ps
	}
	for _, us := range uses {
		if len(us) > 1 {
			for i, u := range us {
				if i == 0 {
					nextStages[u.stagePos].commands[u.cmd].layerAction = layerStore
				} else {
					nextStages[u.stagePos].commands[u.cmd].layerAction = layerLoad
				}
			}
		}
	}
	plan.stages = nextStages
	return plan
}

func passUnpackAndExtract(plan buildPlan) buildPlan {
	opts := plan.opts
	nextStages := make([]plannedStage, len(plan.stages))

	for i, ps := range plan.stages {
		s := ps.stage
		cmds := slices.Clone(ps.commands)
		lastFS := -1
		for j, pc := range cmds {
			if pc.rawCommand == nil {
				continue
			}
			cached := opts.Cache && config.FF.CacheLookahead && pc.cacheHit
			loaded := config.FF.PruneBuildPlan && pc.layerAction == layerLoad
			if !cached && !loaded && pc.rawCommand.RequiresUnpackedFS() {
				lastFS = j
			}
		}

		hasDeps := len(ps.copyDeps) > 0 || len(ps.mountDeps) > 0 || (s.Final && opts.Materialize)
		initialUnpacked := s.Index == 0 && opts.InitialFSUnpacked
		unpackFS := !initialUnpacked && (hasDeps || lastFS >= 0)
		effectiveUnpacked := unpackFS || initialUnpacked

		var extractBefore int
		switch {
		case !config.FF.ImageStages:
			extractBefore = len(cmds)
		case !effectiveUnpacked:
			extractBefore = 0
		case !config.FF.PruneBuildPlan || hasDeps || opts.SingleSnapshot:
			extractBefore = len(cmds)
		default:
			extractBefore = max(lastFS, 0)
		}
		for j := range cmds {
			cmds[j].needsExtract = j < extractBefore
		}

		ps.commands = cmds
		ps.unpackFS = unpackFS
		nextStages[i] = ps
	}

	plan.stages = nextStages
	return plan
}

func passSharedRemoteBases(plan buildPlan) (buildPlan, error) {
	opts := plan.opts
	shared := map[string]bool{}
	reads := map[string]int{}
	retried := config.FF.VerifyLayerDigest && opts.ImageFSExtractRetry > 0

	for _, ps := range plan.stages {
		s := ps.stage
		if s.BaseImageDigest == "" {
			continue
		}
		if ps.unpackFS {
			reads[s.BaseImageDigest]++
			// a streamed layer is verified only after its files are written, so a retried extraction
			// must read the base from the store, where layers are verified before they are kept
			if retried {
				shared[s.BaseImageDigest] = true
			}
		}
		pushRereads := false
		if s.Push {
			rereads, err := pushStageRereadsBase(s, opts)
			if err != nil {
				return plan, err
			}
			pushRereads = rereads
		}
		if (s.SaveStage && !s.Final) || pushRereads {
			reads[s.BaseImageDigest]++
		}
	}
	for ref := range plan.externalImages {
		digest, ok := plan.externalImageDigests[ref]
		if ok {
			reads[digest]++
		}
	}
	for digest, n := range reads {
		if n > 1 {
			shared[digest] = true
		}
	}
	plan.sharedRemote = shared
	return plan, nil
}

func passPreserveContext(plan buildPlan) buildPlan {
	opts := plan.opts
	if !config.FF.PruneBuildPlan {
		plan.preserveContext = len(plan.stages) > 1 || opts.PreCleanup || opts.Cleanup
		plan.preserveContextPrint = true
		return plan
	}
	anyUnpack := slices.ContainsFunc(plan.stages, func(ps plannedStage) bool { return ps.unpackFS })
	plan.preserveContext = opts.PreCleanup || opts.Cleanup || (len(plan.stages) > 1 && anyUnpack)
	plan.preserveContextPrint = plan.preserveContext
	return plan
}

func renderPlan(w io.Writer, plan *buildPlan) (retErr error) {
	printf := func(format string, args ...any) {
		if retErr == nil {
			_, retErr = fmt.Fprintf(w, format, args...)
		}
	}
	opts := plan.opts

	if plan.preserveContextPrint {
		printf("SAVE CONTEXT\n")
	}
	if opts.PreCleanup {
		printf("CLEAN\n")
	}
	sources := mounts.Snapshot()
	stageLayers := map[int][]pushedLayer{}
	stageMediaTypes := map[int]types.MediaType{}
	stageHasZstd := map[int]bool{}
	for _, ref := range slices.Sorted(maps.Keys(plan.externalImages)) {
		if plan.sharedRemote[plan.externalImageDigests[ref]] {
			printf("FETCH %s\n", ref)
			printf("UNPACK %s %s%s\n", ref, config.KanikoInterStageDepsDir, ref)
		} else {
			printf("STREAM %s %s%s\n", ref, config.KanikoInterStageDepsDir, ref)
		}
	}
	for _, ps := range plan.stages {
		s := ps.stage
		needsRootFS := len(ps.copyDeps) > 0 || len(ps.mountDeps) > 0 || (s.Index == 0 && opts.InitialFSUnpacked)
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
			printf("  UNPACK %s%d\n", config.KanikoIntermediateStagesDir, s.BaseImageIndex)
			// The stored stage is read back from its layout, which does not know where a layer came from.
			for _, l := range stageLayers[s.BaseImageIndex] {
				layers = append(layers, pushedLayer{name: l.name, key: l.key})
			}
			mediaType = stageMediaTypes[s.BaseImageIndex]
			stageHasZstd[s.Index] = stageHasZstd[s.BaseImageIndex]
		} else {
			switch {
			case plan.sharedRemote[s.BaseImageDigest]:
				printf("  FETCH %s\n", s.BaseName)
				printf("  UNPACK %s\n", s.BaseName)
			case s.BaseName != constants.NoBaseImage:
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
				if ok && !plan.sharedRemote[s.BaseImageDigest] {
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
		stageOpts := inheritCompression(opts, mediaType, stageHasZstd[s.Index])
		for jdx, pc := range ps.commands {
			cmd := pc.rawCommand
			if cmd == nil {
				continue
			}
			printf("%s\n", cmd)
			action := pc.layerAction
			cached := opts.Cache && config.FF.CacheLookahead && pc.cacheHit
			if !cached && action != layerLoad && cmd.RequiresUnpackedFS() {
				needsRootFS = true
			}
			snapshots := shouldTakeSnapshot(cmd.MetadataOnly(), jdx == len(ps.commands)-1, opts)
			var key v1.Hash
			var origin *name.Repository
			if opts.Cache && opts.CacheCopyLayers && config.FF.InferCrossStageCacheKey && config.FF.CacheLookahead {
				copyCmd, ok := pc.instruction.(*instructions.CopyCommand)
				if ok && copyCmd.From != "" && pc.redirectKey != "" {
					if pc.redirectHit {
						printf("  CACHE REDIRECT HIT: %s\n", pc.redirectKey)
					} else {
						printf("  CACHE REDIRECT MISS: %s\n", pc.redirectKey)
					}
				}
			}
			if opts.Cache && config.FF.CacheLookahead && pc.cacheKey != "" {
				ck := pc.cacheKey
				stored := filepath.Join(config.KanikoLayersDir, ck)
				switch {
				case pc.cacheHit:
					if action == layerLoad {
						printf("  LOAD %s\n", stored)
					} else {
						printf("  CACHE HIT: %s\n", ck)
					}
					cachedImg, err := plan.layerCache.RetrieveLayer(ck)
					if err != nil {
						return err
					}
					cachedLayers, err := cachedImg.Layers()
					if err != nil {
						return err
					}
					if len(cachedLayers) == 1 && snapshots {
						key, origin, err = planLayerMediaType(cachedLayers[0], mediaType, stageOpts)
						if err != nil {
							return err
						}
					}
				case action == layerLoad:
					printf("  LOAD %s\n", stored)
					if snapshots {
						key = mounts.PlannedDigest(ck)
					}
				default:
					printf("  CACHE MISS: %s\n", ck)
					if snapshots && cmd.ShouldCacheOutput() && len(opts.CacheTo) > 0 {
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
			if snapshots {
				layers = append(layers, pushedLayer{name: cmd.String(), key: key, origin: origin})
			}
		}
		stageLayers[s.Index] = layers
		if s.Push && !opts.NoPush {
			printf("PUSH %v\n", opts.Destinations)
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
					printf("  MOUNT %s FROM %s\n", l.name, source)
				} else {
					printf("  UPLOAD %s\n", l.name)
				}
			}
		}
		if s.Final {
			if opts.Cleanup {
				printf("CLEAN\n")
			}
			return retErr
		}
		if s.SaveStage {
			printf("SAVE STAGE %s%d\n", config.KanikoIntermediateStagesDir, s.Index)
		}
		filesToSave := slices.Concat(ps.copyDeps, ps.mountDeps)
		if len(filesToSave) > 0 {
			printf("SAVE FILES %v %s%d\n", filesToSave, config.KanikoInterStageDepsDir, s.Index)
		}
		if !config.FF.ImageStages || needsRootFS {
			printf("CLEAN\n")
		}
		printf("\n")
	}
	assert.Unreachable("we should always have a final stage")
	return retErr
}
