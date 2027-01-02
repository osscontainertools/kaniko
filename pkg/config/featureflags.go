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
	AddChecksum                    bool
	AddChownTar                    bool
	AddFollowSymlink               bool
	AddResolveOnce                 bool
	AddUnpack                      bool
	AlignHistory                   bool
	ArgLiteralName                 bool
	BackgroundPushCheck            bool
	BakeDefaultLastStage           bool
	BakeEnvVars                    bool
	BakeResetVolumes               bool
	BakeSinglePass                 bool
	CacheAddSources                bool
	CacheCopyFrom                  bool
	CacheHashBlake3                bool
	CacheImageIndex                bool
	CacheLookahead                 bool
	CacheProbeAfterMiss            bool
	ChownOnImplicitDirs            bool
	ConfineContextRoot             bool
	ConfineCopyDest                bool
	ConfineCopySource              bool
	ConfineHardlinkTarget          bool
	CopyAsRoot                     bool
	CopyChmodOnImplicitDirs        bool
	CopyExclude                    bool
	CopyFollowSymlink              bool
	CopyFromSkipDockerignore       bool
	CopyKeepDestOwner              bool
	CopyLink                       bool
	CopyParents                    bool
	CopySkipSpecialFiles           bool
	CopySubdirMode                 bool
	CopySymlinkOwner               bool
	CrossRepoMount                 bool
	DeferCachePush                 bool
	DeprecateKanikoDir             bool
	DeprecateLayerlessCacheEntries bool
	DisableHTTP2                   bool
	DockerfileUnset                bool
	EnvOverrideArg                 bool
	ExpandHeredoc                  bool
	ExtractFifos                   bool
	FastSecureJoin                 bool
	FixedUmask                     bool
	FormatIndependentCacheKey      bool
	FromLexOnce                    bool
	FromPlatform                   bool
	FromPredefinedArgs             bool
	FromReset                      bool
	GlobCharPaths                  bool
	GlobalBuildArgs                bool
	HashDirFraming                 bool
	IgnoreCacheDir                 bool
	ImageStages                    bool
	InferCrossStageCacheKey        bool
	InheritCompression             bool
	IsolateCachePush               bool
	LayerHints                     bool
	LiteralPathPrefix              bool
	LocalContextSubPath            bool
	LocalUnpackRequiresTar         bool
	Maintainer                     bool
	NativeCopy                     bool
	NativeInit                     bool
	NewRunDeletes                  bool
	OCIScratchBase                 bool
	ParallelCacheLookup            bool
	ParallelDelete                 bool
	ParallelGunzip                 bool
	ParallelHash                   bool
	ParallelPushCheck              bool
	ParallelRegistryFetch          bool
	PathScopedRegistryAuth         bool
	PeekArchiveHeader              bool
	PlatformCacheKey               bool
	PoolRegistryConnections        bool
	PrecompileDockerignore         bool
	PrefetchLayers                 bool
	PreserveMountedSymlinks        bool
	ProbeCredentials               bool
	ProbeUploadWindow              bool
	RegistryMapPathPrefix          bool
	RejectForwardStageRefs         bool
	ReproduciblePreserveBaseLayers bool
	ReproduciblePreserveFormat     bool
	ReproducibleSkipBaseRewrite    bool
	ReproducibleStream             bool
	ResolveCacheKey                bool
	ResumeBlobDownloads            bool
	ReuseSnapshotLayer             bool
	RollingCacheKey                bool
	RunCrossStageBindMount         bool
	RunHeredocScript               bool
	RunHonorGroup                  bool
	RunMountBindRelative           bool
	RunMountBindResolveSymlink     bool
	RunMountTmpfs                  bool
	RunNetworkNone                 bool
	RunViaTini                     bool
	ScopedDockerignore             bool
	ScopedRegistryCertificates     bool
	ShallowSubmodules              bool
	SharedBaseCache                bool
	SharedLayerCache               bool
	SkipCachedSources              bool
	SkipCachedStages               bool
	SkipInterstageCleanup          bool
	SkipRelabelRecompress          bool
	SkipUnreadLayerCache           bool
	SkipUnreadSnapshots            bool
	SkipUnsetBuildArgs             bool
	SkipWriteWhiteouts             bool
	SnapshotFileState              bool
	SnapshotSkipLinkTargets        bool
	SnapshotTrackCachedLayers      bool
	SnapshotVolumes                bool
	SourceDateEpoch                bool
	StageSkipMounts                bool
	StrictWhiteouts                bool
	StripLayerAnnotations          bool
	TarImplicitDirMode             bool
	UnescapeMountPaths             bool
	UnpackXz                       bool
	UnpackZstd                     bool
	UntarSkipRoot                  bool
	UserDefaultRootGroup           bool
	VerifyLayerDigest              bool
	WarmerBuildArgs                bool
	WarmerExecutorParity           bool
	WarmerFailOnError              bool
	WarmerPredefinedArgs           bool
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
		AddChecksum:                    featureFlag("FF_KANIKO_ADD_CHECKSUM", true),
		AddChownTar:                    featureFlag("FF_KANIKO_ADD_CHOWN_TAR", false),
		AddFollowSymlink:               featureFlag("FF_KANIKO_ADD_FOLLOW_SYMLINK", false),
		AddResolveOnce:                 featureFlag("FF_KANIKO_ADD_RESOLVE_ONCE", false),
		AddUnpack:                      featureFlag("FF_KANIKO_ADD_UNPACK", true),
		AlignHistory:                   featureFlag("FF_KANIKO_ALIGN_HISTORY", false),
		ArgLiteralName:                 featureFlag("FF_KANIKO_ARG_LITERAL_NAME", false),
		BackgroundPushCheck:            featureFlag("FF_KANIKO_BACKGROUND_PUSH_CHECK", false),
		BakeDefaultLastStage:           featureFlag("FF_KANIKO_BAKE_DEFAULT_LAST_STAGE", false),
		BakeEnvVars:                    featureFlag("FF_KANIKO_BAKE_ENV_VARS", false),
		BakeResetVolumes:               featureFlag("FF_KANIKO_BAKE_RESET_VOLUMES", false),
		BakeSinglePass:                 featureFlag("FF_KANIKO_BAKE_SINGLE_PASS", false),
		CacheAddSources:                featureFlag("FF_KANIKO_CACHE_ADD_SOURCES", false),
		CacheCopyFrom:                  featureFlag("FF_KANIKO_CACHE_COPY_FROM", false),
		CacheHashBlake3:                featureFlag("FF_KANIKO_CACHE_HASH_BLAKE3", true),
		CacheImageIndex:                featureFlag("FF_KANIKO_CACHE_IMAGE_INDEX", false),
		CacheLookahead:                 featureFlag("FF_KANIKO_CACHE_LOOKAHEAD", true),
		CacheProbeAfterMiss:            featureFlag("FF_KANIKO_CACHE_PROBE_AFTER_MISS", false),
		ChownOnImplicitDirs:            featureFlag("FF_KANIKO_CHOWN_ON_IMPLICIT_DIRS", false),
		ConfineContextRoot:             featureFlag("FF_KANIKO_CONFINE_CONTEXT_ROOT", true),
		ConfineCopyDest:                featureFlag("FF_KANIKO_CONFINE_COPY_DEST", true),
		ConfineCopySource:              featureFlag("FF_KANIKO_CONFINE_COPY_SOURCE", true),
		ConfineHardlinkTarget:          featureFlag("FF_KANIKO_CONFINE_HARDLINK_TARGET", true),
		CopyAsRoot:                     featureFlag("FF_KANIKO_COPY_AS_ROOT", false),
		CopyChmodOnImplicitDirs:        featureFlag("FF_KANIKO_COPY_CHMOD_ON_IMPLICIT_DIRS", false),
		CopyExclude:                    featureFlag("FF_KANIKO_COPY_EXCLUDE", false),
		CopyFollowSymlink:              featureFlag("FF_KANIKO_COPY_FOLLOW_SYMLINK", false),
		CopyFromSkipDockerignore:       featureFlag("FF_KANIKO_COPY_FROM_SKIP_DOCKERIGNORE", false),
		CopyKeepDestOwner:              featureFlag("FF_KANIKO_COPY_KEEP_DEST_OWNER", false),
		CopyLink:                       featureFlag("FF_KANIKO_COPY_LINK", false),
		CopyParents:                    featureFlag("FF_KANIKO_COPY_PARENTS", false),
		CopySkipSpecialFiles:           featureFlag("FF_KANIKO_COPY_SKIP_SPECIAL_FILES", true),
		CopySubdirMode:                 featureFlag("FF_KANIKO_COPY_SUBDIR_MODE", false),
		CopySymlinkOwner:               featureFlag("FF_KANIKO_COPY_SYMLINK_OWNER", false),
		CrossRepoMount:                 featureFlag("FF_KANIKO_CROSS_REPO_MOUNT", true),
		DeferCachePush:                 featureFlag("FF_KANIKO_DEFER_CACHE_PUSH", false),
		DeprecateKanikoDir:             featureFlag("FF_KANIKO_DEPRECATE_KANIKO_DIR", false),
		DeprecateLayerlessCacheEntries: featureFlag("FF_KANIKO_DEPRECATE_LAYERLESS_CACHE_ENTRIES", true),
		DisableHTTP2:                   featureFlag("FF_KANIKO_DISABLE_HTTP2", false),
		DockerfileUnset:                featureFlag("FF_KANIKO_DOCKERFILE_UNSET", false),
		EnvOverrideArg:                 featureFlag("FF_KANIKO_ENV_OVERRIDE_ARG", false),
		ExpandHeredoc:                  featureFlag("FF_KANIKO_EXPAND_HEREDOC", true),
		ExtractFifos:                   featureFlag("FF_KANIKO_EXTRACT_FIFOS", false),
		FastSecureJoin:                 featureFlag("FF_KANIKO_FAST_SECUREJOIN", false),
		FixedUmask:                     featureFlag("FF_KANIKO_FIXED_UMASK", false),
		FormatIndependentCacheKey:      featureFlag("FF_KANIKO_FORMAT_INDEPENDENT_CACHE_KEY", false),
		FromLexOnce:                    featureFlag("FF_KANIKO_FROM_LEX_ONCE", false),
		FromPlatform:                   featureFlag("FF_KANIKO_FROM_PLATFORM", false),
		FromPredefinedArgs:             featureFlag("FF_KANIKO_FROM_PREDEFINED_ARGS", false),
		FromReset:                      featureFlag("FF_KANIKO_FROM_RESET", false),
		GlobCharPaths:                  featureFlag("FF_KANIKO_GLOB_CHAR_PATHS", false),
		GlobalBuildArgs:                featureFlag("FF_KANIKO_GLOBAL_BUILD_ARGS", false),
		HashDirFraming:                 featureFlag("FF_KANIKO_HASH_DIR_FRAMING", true),
		IgnoreCacheDir:                 featureFlag("FF_KANIKO_IGNORE_CACHE_DIR", false),
		ImageStages:                    featureFlag("FF_KANIKO_IMAGE_STAGES", true),
		InferCrossStageCacheKey:        featureFlag("FF_KANIKO_INFER_CROSS_STAGE_CACHE_KEY", true),
		InheritCompression:             featureFlag("FF_KANIKO_INHERIT_COMPRESSION", false),
		IsolateCachePush:               featureFlag("FF_KANIKO_ISOLATE_CACHE_PUSH", false),
		LayerHints:                     featureFlag("FF_KANIKO_LAYER_HINTS", true),
		LiteralPathPrefix:              featureFlag("FF_KANIKO_LITERAL_PATH_PREFIX", false),
		LocalContextSubPath:            featureFlag("FF_KANIKO_LOCAL_CONTEXT_SUB_PATH", false),
		LocalUnpackRequiresTar:         featureFlag("FF_KANIKO_LOCAL_UNPACK_REQUIRES_TAR", false),
		Maintainer:                     featureFlag("FF_KANIKO_MAINTAINER", false),
		NativeCopy:                     featureFlag("FF_KANIKO_NATIVE_COPY", true),
		NativeInit:                     featureFlag("FF_KANIKO_NATIVE_INIT", false),
		NewRunDeletes:                  featureFlag("FF_KANIKO_NEW_RUN_DELETES", false),
		OCIScratchBase:                 featureFlag("FF_KANIKO_OCI_SCRATCH_BASE", false),
		ParallelCacheLookup:            featureFlag("FF_KANIKO_PARALLEL_CACHE_LOOKUP", false),
		ParallelDelete:                 featureFlag("FF_KANIKO_PARALLEL_DELETE", false),
		ParallelGunzip:                 featureFlag("FF_KANIKO_PARALLEL_GUNZIP", false),
		ParallelHash:                   featureFlag("FF_KANIKO_PARALLEL_HASH", false),
		ParallelPushCheck:              featureFlag("FF_KANIKO_PARALLEL_PUSH_CHECK", false),
		ParallelRegistryFetch:          featureFlag("FF_KANIKO_PARALLEL_REGISTRY_FETCH", false),
		PathScopedRegistryAuth:         featureFlag("FF_KANIKO_PATH_SCOPED_REGISTRY_AUTH", true),
		PeekArchiveHeader:              featureFlag("FF_KANIKO_PEEK_ARCHIVE_HEADER", true),
		PlatformCacheKey:               featureFlag("FF_KANIKO_PLATFORM_CACHE_KEY", true),
		PoolRegistryConnections:        featureFlag("FF_KANIKO_POOL_REGISTRY_CONNECTIONS", true),
		PrecompileDockerignore:         featureFlag("FF_KANIKO_PRECOMPILE_DOCKERIGNORE", true),
		PrefetchLayers:                 featureFlag("FF_KANIKO_PREFETCH_LAYERS", false),
		PreserveMountedSymlinks:        featureFlag("FF_KANIKO_PRESERVE_MOUNTED_SYMLINKS", true),
		ProbeCredentials:               featureFlag("FF_KANIKO_PROBE_CREDENTIALS", false),
		ProbeUploadWindow:              featureFlag("FF_KANIKO_PROBE_UPLOAD_WINDOW", false),
		RegistryMapPathPrefix:          featureFlag("FF_KANIKO_REGISTRY_MAP_PATH_PREFIX", false),
		RejectForwardStageRefs:         featureFlag("FF_KANIKO_REJECT_FORWARD_STAGE_REFS", false),
		ReproduciblePreserveBaseLayers: featureFlag("FF_KANIKO_REPRODUCIBLE_PRESERVE_BASE_LAYERS", true),
		ReproduciblePreserveFormat:     featureFlag("FF_KANIKO_REPRODUCIBLE_PRESERVE_FORMAT", true),
		ReproducibleSkipBaseRewrite:    featureFlag("FF_KANIKO_REPRODUCIBLE_SKIP_BASE_REWRITE", false),
		ReproducibleStream:             featureFlag("FF_KANIKO_REPRODUCIBLE_STREAM", false),
		ResolveCacheKey:                featureFlag("FF_KANIKO_RESOLVE_CACHE_KEY", true),
		ResumeBlobDownloads:            featureFlag("FF_KANIKO_RESUME_BLOB_DOWNLOADS", false),
		ReuseSnapshotLayer:             featureFlag("FF_KANIKO_REUSE_SNAPSHOT_LAYER", false),
		RollingCacheKey:                featureFlag("FF_KANIKO_ROLLING_CACHE_KEY", true),
		RunCrossStageBindMount:         featureFlag("FF_KANIKO_RUN_CROSS_STAGE_BIND_MOUNT", false),
		RunHeredocScript:               featureFlag("FF_KANIKO_RUN_HEREDOC_SCRIPT", false),
		RunHonorGroup:                  featureFlag("FF_KANIKO_RUN_HONOR_GROUP", true),
		RunMountBindRelative:           featureFlag("FF_KANIKO_RUN_MOUNT_BIND_RELATIVE", false),
		RunMountBindResolveSymlink:     featureFlag("FF_KANIKO_RUN_MOUNT_BIND_RESOLVE_SYMLINK", false),
		RunMountTmpfs:                  featureFlag("FF_KANIKO_RUN_MOUNT_TMPFS", false),
		RunNetworkNone:                 featureFlag("FF_KANIKO_RUN_NETWORK_NONE", false),
		RunViaTini:                     featureFlag("FF_KANIKO_RUN_VIA_TINI", false),
		ScopedDockerignore:             featureFlag("FF_KANIKO_SCOPED_DOCKERIGNORE", false),
		ScopedRegistryCertificates:     featureFlag("FF_KANIKO_SCOPED_REGISTRY_CERTIFICATES", true),
		ShallowSubmodules:              featureFlag("FF_KANIKO_SHALLOW_SUBMODULES", false),
		SharedBaseCache:                featureFlag("FF_KANIKO_SHARED_BASE_CACHE", true),
		SharedLayerCache:               featureFlag("FF_KANIKO_SHARED_LAYER_CACHE", false),
		SkipCachedSources:              featureFlag("FF_KANIKO_SKIP_CACHED_SOURCES", false),
		SkipCachedStages:               featureFlag("FF_KANIKO_SKIP_CACHED_STAGES", true),
		SkipInterstageCleanup:          featureFlag("FF_KANIKO_SKIP_INTERSTAGE_CLEANUP", false),
		SkipRelabelRecompress:          featureFlag("FF_KANIKO_SKIP_RELABEL_RECOMPRESS", true),
		SkipUnreadLayerCache:           featureFlag("FF_KANIKO_SKIP_UNREAD_LAYER_CACHE", false),
		SkipUnreadSnapshots:            featureFlag("FF_KANIKO_SKIP_UNREAD_SNAPSHOTS", false),
		SkipUnsetBuildArgs:             featureFlag("FF_KANIKO_SKIP_UNSET_BUILD_ARGS", false),
		SkipWriteWhiteouts:             featureFlag("FF_KANIKO_SKIP_WRITE_WHITEOUTS", true),
		SnapshotFileState:              featureFlag("FF_KANIKO_SNAPSHOT_FILE_STATE", false),
		SnapshotSkipLinkTargets:        featureFlag("FF_KANIKO_SNAPSHOT_SKIP_LINK_TARGETS", false),
		SnapshotTrackCachedLayers:      featureFlag("FF_KANIKO_SNAPSHOT_TRACK_CACHED_LAYERS", false),
		SnapshotVolumes:                featureFlag("FF_KANIKO_SNAPSHOT_VOLUMES", false),
		SourceDateEpoch:                featureFlag("FF_KANIKO_SOURCE_DATE_EPOCH", false),
		StageSkipMounts:                featureFlag("FF_KANIKO_STAGE_SKIP_MOUNTS", false),
		StrictWhiteouts:                featureFlag("FF_KANIKO_STRICT_WHITEOUTS", false),
		StripLayerAnnotations:          featureFlag("FF_KANIKO_STRIP_LAYER_ANNOTATIONS", false),
		TarImplicitDirMode:             featureFlag("FF_KANIKO_TAR_IMPLICIT_DIR_MODE", false),
		UnescapeMountPaths:             featureFlag("FF_KANIKO_UNESCAPE_MOUNT_PATHS", false),
		UnpackXz:                       featureFlag("FF_KANIKO_UNPACK_XZ", false),
		UnpackZstd:                     featureFlag("FF_KANIKO_UNPACK_ZSTD", true),
		UntarSkipRoot:                  featureFlag("FF_KANIKO_UNTAR_SKIP_ROOT", true),
		UserDefaultRootGroup:           featureFlag("FF_KANIKO_USER_DEFAULT_ROOT_GROUP", false),
		VerifyLayerDigest:              featureFlag("FF_KANIKO_VERIFY_LAYER_DIGEST", true),
		WarmerBuildArgs:                featureFlag("FF_KANIKO_WARMER_BUILD_ARGS", false),
		WarmerExecutorParity:           featureFlag("FF_KANIKO_WARMER_EXECUTOR_PARITY", false),
		WarmerFailOnError:              featureFlag("FF_KANIKO_WARMER_FAIL_ON_ERROR", false),
		WarmerPredefinedArgs:           featureFlag("FF_KANIKO_WARMER_PREDEFINED_ARGS", false),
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
