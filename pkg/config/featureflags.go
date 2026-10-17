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

package config

import (
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/sirupsen/logrus"
)

type FeatureFlags struct {
	AddChownTar                 bool
	AddFollowSymlink            bool
	AddResolveOnce              bool
	AlignHistory                bool
	ArgLiteralName              bool
	BakeDefaultLastStage        bool
	BakeResetVolumes            bool
	CacheAddSources             bool
	CacheCopyFrom               bool
	CacheImageIndex             bool
	CacheProbeAfterMiss         bool
	ChownOnImplicitDirs         bool
	ConfineContextRoot          bool
	ConfineCopyDest             bool
	CopyAsRoot                  bool
	CopyChmodOnImplicitDirs     bool
	CopyExclude                 bool
	CopyFollowSymlink           bool
	CopyFromSkipDockerignore    bool
	CopyKeepDestOwner           bool
	CopyLink                    bool
	CopyParents                 bool
	CopySubdirMode              bool
	CopySymlinkOwner            bool
	DeferCachePush              bool
	DisableHTTP2                bool
	DockerfileUnset             bool
	EnvOverrideArg              bool
	ExtractFifos                bool
	FastSecureJoin              bool
	FormatIndependentCacheKey   bool
	FromLexOnce                 bool
	FromPlatform                bool
	FromPredefinedArgs          bool
	FromReset                   bool
	GlobCharPaths               bool
	GlobalBuildArgs             bool
	IgnoreCacheDir              bool
	InheritCompression          bool
	IsolateCachePush            bool
	LiteralPathPrefix           bool
	LocalContextSubPath         bool
	LocalUnpackRequiresTar      bool
	Maintainer                  bool
	NativeInit                  bool
	NewRunDeletes               bool
	OCIScratchBase              bool
	ParallelGunzip              bool
	ParallelHash                bool
	ProbeCredentials            bool
	RegistryMapPathPrefix       bool
	RejectForwardStageRefs      bool
	ReproducibleSkipBaseRewrite bool
	ReproducibleStream          bool
	ResumeBlobDownloads         bool
	ReuseSnapshotLayer          bool
	RunCrossStageBindMount      bool
	RunHeredocScript            bool
	RunMountBindRelative        bool
	RunMountBindResolveSymlink  bool
	RunMountTmpfs               bool
	RunNetworkNone              bool
	ScopedDockerignore          bool
	ShallowSubmodules           bool
	SharedLayerCache            bool
	SkipCachedSources           bool
	SkipUnreadLayerCache        bool
	SkipUnreadSnapshots         bool
	SkipUnsetBuildArgs          bool
	SnapshotFileState           bool
	SnapshotSkipLinkTargets     bool
	SnapshotTrackCachedLayers   bool
	SnapshotVolumes             bool
	StageSkipMounts             bool
	StrictWhiteouts             bool
	TarImplicitDirMode          bool
	UnescapeMountPaths          bool
	UnpackXz                    bool
	UserDefaultRootGroup        bool
	WarmerBuildArgs             bool
	WarmerExecutorParity        bool
	WarmerFailOnError           bool
	WarmerPredefinedArgs        bool
}

var FF FeatureFlags

var (
	knownFeatureFlags     []string
	activeFeatureFlags    []string
	redundantFeatureFlags []string
	disabledFeatureFlags  []string
)

func featureFlag(name string, def bool) bool {
	value := EnvBoolDefault(name, def)
	_, explicit := os.LookupEnv(name)
	knownFeatureFlags = append(knownFeatureFlags, name)
	if value {
		activeFeatureFlags = append(activeFeatureFlags, name)
	}
	if def && explicit {
		if value {
			redundantFeatureFlags = append(redundantFeatureFlags, name)
		} else {
			disabledFeatureFlags = append(disabledFeatureFlags, name)
		}
	}
	return value
}

func InitFeatureFlags() {
	knownFeatureFlags = nil
	activeFeatureFlags = nil
	redundantFeatureFlags = nil
	disabledFeatureFlags = nil

	FF = FeatureFlags{
		AddChownTar:                 featureFlag("FF_KANIKO_ADD_CHOWN_TAR", true),
		AddFollowSymlink:            featureFlag("FF_KANIKO_ADD_FOLLOW_SYMLINK", true),
		AddResolveOnce:              featureFlag("FF_KANIKO_ADD_RESOLVE_ONCE", true),
		AlignHistory:                featureFlag("FF_KANIKO_ALIGN_HISTORY", true),
		ArgLiteralName:              featureFlag("FF_KANIKO_ARG_LITERAL_NAME", true),
		BakeDefaultLastStage:        featureFlag("FF_KANIKO_BAKE_DEFAULT_LAST_STAGE", true),
		BakeResetVolumes:            featureFlag("FF_KANIKO_BAKE_RESET_VOLUMES", true),
		CacheAddSources:             featureFlag("FF_KANIKO_CACHE_ADD_SOURCES", true),
		CacheCopyFrom:               featureFlag("FF_KANIKO_CACHE_COPY_FROM", true),
		CacheImageIndex:             featureFlag("FF_KANIKO_CACHE_IMAGE_INDEX", true),
		CacheProbeAfterMiss:         featureFlag("FF_KANIKO_CACHE_PROBE_AFTER_MISS", false),
		ChownOnImplicitDirs:         featureFlag("FF_KANIKO_CHOWN_ON_IMPLICIT_DIRS", false),
		ConfineContextRoot:          featureFlag("FF_KANIKO_CONFINE_CONTEXT_ROOT", true),
		ConfineCopyDest:             featureFlag("FF_KANIKO_CONFINE_COPY_DEST", true),
		CopyAsRoot:                  featureFlag("FF_KANIKO_COPY_AS_ROOT", false),
		CopyChmodOnImplicitDirs:     featureFlag("FF_KANIKO_COPY_CHMOD_ON_IMPLICIT_DIRS", false),
		CopyExclude:                 featureFlag("FF_KANIKO_COPY_EXCLUDE", true),
		CopyFollowSymlink:           featureFlag("FF_KANIKO_COPY_FOLLOW_SYMLINK", true),
		CopyFromSkipDockerignore:    featureFlag("FF_KANIKO_COPY_FROM_SKIP_DOCKERIGNORE", true),
		CopyKeepDestOwner:           featureFlag("FF_KANIKO_COPY_KEEP_DEST_OWNER", true),
		CopyLink:                    featureFlag("FF_KANIKO_COPY_LINK", true),
		CopyParents:                 featureFlag("FF_KANIKO_COPY_PARENTS", true),
		CopySubdirMode:              featureFlag("FF_KANIKO_COPY_SUBDIR_MODE", true),
		CopySymlinkOwner:            featureFlag("FF_KANIKO_COPY_SYMLINK_OWNER", true),
		DeferCachePush:              featureFlag("FF_KANIKO_DEFER_CACHE_PUSH", true),
		DisableHTTP2:                featureFlag("FF_KANIKO_DISABLE_HTTP2", false),
		DockerfileUnset:             featureFlag("FF_KANIKO_DOCKERFILE_UNSET", false),
		EnvOverrideArg:              featureFlag("FF_KANIKO_ENV_OVERRIDE_ARG", true),
		ExtractFifos:                featureFlag("FF_KANIKO_EXTRACT_FIFOS", true),
		FastSecureJoin:              featureFlag("FF_KANIKO_FAST_SECUREJOIN", true),
		FormatIndependentCacheKey:   featureFlag("FF_KANIKO_FORMAT_INDEPENDENT_CACHE_KEY", true),
		FromLexOnce:                 featureFlag("FF_KANIKO_FROM_LEX_ONCE", true),
		FromPlatform:                featureFlag("FF_KANIKO_FROM_PLATFORM", true),
		FromPredefinedArgs:          featureFlag("FF_KANIKO_FROM_PREDEFINED_ARGS", true),
		FromReset:                   featureFlag("FF_KANIKO_FROM_RESET", false),
		GlobCharPaths:               featureFlag("FF_KANIKO_GLOB_CHAR_PATHS", true),
		GlobalBuildArgs:             featureFlag("FF_KANIKO_GLOBAL_BUILD_ARGS", true),
		IgnoreCacheDir:              featureFlag("FF_KANIKO_IGNORE_CACHE_DIR", true),
		InheritCompression:          featureFlag("FF_KANIKO_INHERIT_COMPRESSION", true),
		IsolateCachePush:            featureFlag("FF_KANIKO_ISOLATE_CACHE_PUSH", true),
		LiteralPathPrefix:           featureFlag("FF_KANIKO_LITERAL_PATH_PREFIX", true),
		LocalContextSubPath:         featureFlag("FF_KANIKO_LOCAL_CONTEXT_SUB_PATH", true),
		LocalUnpackRequiresTar:      featureFlag("FF_KANIKO_LOCAL_UNPACK_REQUIRES_TAR", true),
		Maintainer:                  featureFlag("FF_KANIKO_MAINTAINER", true),
		NativeInit:                  featureFlag("FF_KANIKO_NATIVE_INIT", true),
		NewRunDeletes:               featureFlag("FF_KANIKO_NEW_RUN_DELETES", true),
		OCIScratchBase:              featureFlag("FF_KANIKO_OCI_SCRATCH_BASE", false),
		ParallelGunzip:              featureFlag("FF_KANIKO_PARALLEL_GUNZIP", true),
		ParallelHash:                featureFlag("FF_KANIKO_PARALLEL_HASH", true),
		ProbeCredentials:            featureFlag("FF_KANIKO_PROBE_CREDENTIALS", true),
		RegistryMapPathPrefix:       featureFlag("FF_KANIKO_REGISTRY_MAP_PATH_PREFIX", true),
		RejectForwardStageRefs:      featureFlag("FF_KANIKO_REJECT_FORWARD_STAGE_REFS", true),
		ReproducibleSkipBaseRewrite: featureFlag("FF_KANIKO_REPRODUCIBLE_SKIP_BASE_REWRITE", true),
		ReproducibleStream:          featureFlag("FF_KANIKO_REPRODUCIBLE_STREAM", true),
		ResumeBlobDownloads:         featureFlag("FF_KANIKO_RESUME_BLOB_DOWNLOADS", true),
		ReuseSnapshotLayer:          featureFlag("FF_KANIKO_REUSE_SNAPSHOT_LAYER", true),
		RunCrossStageBindMount:      featureFlag("FF_KANIKO_RUN_CROSS_STAGE_BIND_MOUNT", true),
		RunHeredocScript:            featureFlag("FF_KANIKO_RUN_HEREDOC_SCRIPT", true),
		RunMountBindRelative:        featureFlag("FF_KANIKO_RUN_MOUNT_BIND_RELATIVE", true),
		RunMountBindResolveSymlink:  featureFlag("FF_KANIKO_RUN_MOUNT_BIND_RESOLVE_SYMLINK", true),
		RunMountTmpfs:               featureFlag("FF_KANIKO_RUN_MOUNT_TMPFS", true),
		RunNetworkNone:              featureFlag("FF_KANIKO_RUN_NETWORK_NONE", true),
		ScopedDockerignore:          featureFlag("FF_KANIKO_SCOPED_DOCKERIGNORE", false),
		ShallowSubmodules:           featureFlag("FF_KANIKO_SHALLOW_SUBMODULES", true),
		SharedLayerCache:            featureFlag("FF_KANIKO_SHARED_LAYER_CACHE", true),
		SkipCachedSources:           featureFlag("FF_KANIKO_SKIP_CACHED_SOURCES", true),
		SkipUnreadLayerCache:        featureFlag("FF_KANIKO_SKIP_UNREAD_LAYER_CACHE", true),
		SkipUnreadSnapshots:         featureFlag("FF_KANIKO_SKIP_UNREAD_SNAPSHOTS", true),
		SkipUnsetBuildArgs:          featureFlag("FF_KANIKO_SKIP_UNSET_BUILD_ARGS", true),
		SnapshotFileState:           featureFlag("FF_KANIKO_SNAPSHOT_FILE_STATE", true),
		SnapshotSkipLinkTargets:     featureFlag("FF_KANIKO_SNAPSHOT_SKIP_LINK_TARGETS", true),
		SnapshotTrackCachedLayers:   featureFlag("FF_KANIKO_SNAPSHOT_TRACK_CACHED_LAYERS", true),
		SnapshotVolumes:             featureFlag("FF_KANIKO_SNAPSHOT_VOLUMES", false),
		StageSkipMounts:             featureFlag("FF_KANIKO_STAGE_SKIP_MOUNTS", false),
		StrictWhiteouts:             featureFlag("FF_KANIKO_STRICT_WHITEOUTS", true),
		TarImplicitDirMode:          featureFlag("FF_KANIKO_TAR_IMPLICIT_DIR_MODE", true),
		UnescapeMountPaths:          featureFlag("FF_KANIKO_UNESCAPE_MOUNT_PATHS", true),
		UnpackXz:                    featureFlag("FF_KANIKO_UNPACK_XZ", true),
		UserDefaultRootGroup:        featureFlag("FF_KANIKO_USER_DEFAULT_ROOT_GROUP", false),
		WarmerBuildArgs:             featureFlag("FF_KANIKO_WARMER_BUILD_ARGS", true),
		WarmerExecutorParity:        featureFlag("FF_KANIKO_WARMER_EXECUTOR_PARITY", true),
		WarmerFailOnError:           featureFlag("FF_KANIKO_WARMER_FAIL_ON_ERROR", true),
		WarmerPredefinedArgs:        featureFlag("FF_KANIKO_WARMER_PREDEFINED_ARGS", true),
	}

	fields := reflect.TypeFor[FeatureFlags]().NumField()
	unique := len(slices.Compact(slices.Sorted(slices.Values(knownFeatureFlags))))
	assert.Assert("config.featureflags.unique", unique == len(knownFeatureFlags), "FeatureFlags registered %d flags but only %d are unique; each flag name must be registered once", len(knownFeatureFlags), unique)
	assert.Assert("config.featureflags.complete", fields == len(knownFeatureFlags), "FeatureFlags has %d fields but %d are initialized; every field must be set via featureFlag", fields, len(knownFeatureFlags))
}

func init() {
	InitFeatureFlags()
}

func LogFeatureFlags() {
	if len(activeFeatureFlags) > 0 {
		logrus.Infof("active feature flags: %s", strings.Join(activeFeatureFlags, ", "))
	}
	if len(redundantFeatureFlags) > 0 {
		logrus.Infof("feature flags enabled by default, setting them explicitly is no longer necessary: %s", strings.Join(redundantFeatureFlags, ", "))
	}
	if len(disabledFeatureFlags) > 0 {
		logrus.Warnf("feature flags explicitly disabled, please create an issue for your use-case: %s", strings.Join(disabledFeatureFlags, ", "))
	}
	var unknown []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "FF_KANIKO_") && !slices.Contains(knownFeatureFlags, name) {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		logrus.Warnf("unknown feature flags set but not recognised by this version of kaniko: %s", strings.Join(unknown, ", "))
	}
}
