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

package integration

import (
	"fmt"
	"io/fs"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Pinned base images so generation does not depend on tag state. alpine is a plain
// docker v2 manifest and debian is an OCI image index, so the mix covers manifest-list
// resolution as well as both media types, and debian's glibc and passwd db carry the
// USER and named-chown surface alpine's busybox does not. The harness adds an
// OCI-media-type base at runtime (fuzzBaseRefs), and kaniko mirrors whatever media type
// the base carries, so both output formats get tested. All carry a POSIX shell for the
// RUN vocabulary. debian is the slim variant: every kaniko build in a case extracts its
// base afresh, so the full variant's extra 20MB is pure write cost for no extra shape.
const (
	alpineFuzzBase = "alpine@sha256:5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a"
	debianFuzzBase = "debian:12-slim@sha256:abd67ffcfa541b485a3dff59865ab629aa048a6c613e639d36e7456b0b229241"
)

// chaosFlags are internal FF_KANIKO_* toggles the chaos build flips at random (on or off)
// purely to exercise flag-gated branches for coverage. It is a coverage-only build with no
// output comparison, so non-output-neutral flips are fine. DISABLE_HTTP (blocks the local
// registry), RUN_VIA_TINI and COPY_AS_ROOT (the harness needs them for RUN/COPY) are left
// out so the chaos build runs far enough to cover something.
var chaosFlags = []string{
	"FF_KANIKO_ADD_CHECKSUM", "FF_KANIKO_ADD_CHOWN_TAR",
	"FF_KANIKO_ADD_FOLLOW_SYMLINK", "FF_KANIKO_ADD_UNPACK",
	"FF_KANIKO_CACHE_COPY_FROM", "FF_KANIKO_COPY_KEEP_DEST_OWNER",
	"FF_KANIKO_COPY_LINK", "FF_KANIKO_COPY_SKIP_SPECIAL_FILES",
	"FF_KANIKO_COPY_SUBDIR_MODE", "FF_KANIKO_LOCAL_UNPACK_REQUIRES_TAR",
	"FF_KANIKO_RUN_HEREDOC_SCRIPT", "FF_KANIKO_RUN_MOUNT_BIND_RELATIVE",
	"FF_KANIKO_RUN_MOUNT_TMPFS",
	"FF_KANIKO_ALIGN_HISTORY", "FF_KANIKO_CONFINE_HARDLINK_TARGET",
	"FF_KANIKO_FROM_PREDEFINED_ARGS", "FF_KANIKO_GLOB_CHAR_PATHS",
	"FF_KANIKO_RUN_CROSS_STAGE_BIND_MOUNT", "FF_KANIKO_RUN_MOUNT_BIND_RESOLVE_SYMLINK",
	"FF_KANIKO_SNAPSHOT_TRACK_CACHED_LAYERS",
	"FF_KANIKO_ADD_RESOLVE_ONCE", "FF_KANIKO_COPY_EXCLUDE",
	"FF_KANIKO_COPY_PARENTS", "FF_KANIKO_FROM_LEX_ONCE",
	"FF_KANIKO_FROM_PLATFORM", "FF_KANIKO_GLOBAL_BUILD_ARGS",
	"FF_KANIKO_IGNORE_CACHE_DIR", "FF_KANIKO_LITERAL_PATH_PREFIX",
	"FF_KANIKO_MAINTAINER", "FF_KANIKO_REGISTRY_MAP_PATH_PREFIX",
	"FF_KANIKO_REJECT_FORWARD_STAGE_REFS", "FF_KANIKO_SKIP_UNSET_BUILD_ARGS",
	"FF_KANIKO_STRICT_WHITEOUTS", "FF_KANIKO_WARMER_BUILD_ARGS",
	"FF_KANIKO_WARMER_EXECUTOR_PARITY", "FF_KANIKO_WARMER_FAIL_ON_ERROR",
	"FF_KANIKO_WARMER_PREDEFINED_ARGS",
	"FF_KANIKO_COPY_FROM_SKIP_DOCKERIGNORE", "FF_KANIKO_SNAPSHOT_VOLUMES",
	"FF_KANIKO_CACHE_LOOKAHEAD",
	"FF_KANIKO_CACHE_PROBE_AFTER_MISS", "FF_KANIKO_CHOWN_ON_IMPLICIT_DIRS",
	"FF_KANIKO_CONFINE_COPY_SOURCE",
	"FF_KANIKO_COPY_CHMOD_ON_IMPLICIT_DIRS",
	"FF_KANIKO_CROSS_REPO_MOUNT", "FF_KANIKO_DEFER_CACHE_PUSH",
	"FF_KANIKO_DISABLE_HTTP2", "FF_KANIKO_EXPAND_HEREDOC",
	"FF_KANIKO_HASH_DIR_FRAMING",
	"FF_KANIKO_INFER_CROSS_STAGE_CACHE_KEY", "FF_KANIKO_LAYER_HINTS",
	"FF_KANIKO_OCI_SCRATCH_BASE",
	"FF_KANIKO_PATH_SCOPED_REGISTRY_AUTH", "FF_KANIKO_PRECOMPILE_DOCKERIGNORE",
	"FF_KANIKO_PRESERVE_MOUNTED_SYMLINKS",
	"FF_KANIKO_REPRODUCIBLE_PRESERVE_BASE_LAYERS",
	"FF_KANIKO_RESOLVE_CACHE_KEY", "FF_KANIKO_ROLLING_CACHE_KEY",
	"FF_KANIKO_RUN_HONOR_GROUP",
	"FF_KANIKO_SCOPED_DOCKERIGNORE",
	"FF_KANIKO_SHARED_BASE_CACHE", "FF_KANIKO_SKIP_CACHED_STAGES",
	"FF_KANIKO_SKIP_RELABEL_RECOMPRESS", "FF_KANIKO_SKIP_WRITE_WHITEOUTS",
	"FF_KANIKO_UNPACK_XZ", "FF_KANIKO_UNPACK_ZSTD",
	"FF_KANIKO_UNTAR_SKIP_ROOT",
	"FF_KANIKO_ARG_LITERAL_NAME", "FF_KANIKO_CONFINE_CONTEXT_ROOT",
	"FF_KANIKO_CONFINE_COPY_DEST", "FF_KANIKO_COPY_FOLLOW_SYMLINK",
	"FF_KANIKO_COPY_SYMLINK_OWNER", "FF_KANIKO_DOCKERFILE_UNSET",
	"FF_KANIKO_ENV_OVERRIDE_ARG", "FF_KANIKO_EXTRACT_FIFOS",
	"FF_KANIKO_FROM_RESET", "FF_KANIKO_INHERIT_COMPRESSION",
	"FF_KANIKO_RUN_NETWORK_NONE", "FF_KANIKO_UNESCAPE_MOUNT_PATHS",
	"FF_KANIKO_USER_DEFAULT_ROOT_GROUP",
}

// fixedFuzzEpoch is a constant mtime used for generated context files and touch
// targets so that two builds of the same case see identical inputs.
const fixedFuzzEpoch = 1000000000

// source hands out deterministic decisions from an opaque byte stream. The same
// bytes always yield the same Dockerfile, so a case is reproducible from its seed.
// This is the input model native Go fuzzing uses, so the same generator can later
// be driven by a fuzz corpus without change.
type source struct {
	b []byte
	i int
}

func (s *source) next() byte {
	if len(s.b) == 0 {
		return 0
	}
	v := s.b[s.i%len(s.b)]
	s.i++
	return v
}

func (s *source) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(s.next()) % n
}

func (s *source) chance(oneIn int) bool {
	return s.intn(oneIn) == 0
}

func srcPick[T any](s *source, opts []T) T {
	return opts[s.intn(len(opts))]
}

type fileKind int

const (
	kindRegular fileKind = iota
	kindSymlink
	kindHardlink
	kindTar
	kindTarGz
	kindTarZst
	kindTarXz
	kindTarBz2
	kindTarLzma
	kindGzipPlain
	kindDir
)

// fileSpec is one context entry the harness writes before building.
type fileSpec struct {
	name    string
	kind    fileKind
	content string
	target  string // symlink target, for kindSymlink
	mode    fs.FileMode
}

// genResult is a generated case: a Dockerfile, the context it references, and the
// kaniko flags to build it with. The flags apply to every kaniko build in the case
// (fresh, cache, determinism) so the kaniko-vs-kaniko oracles stay comparable.
type genResult struct {
	dockerfile  string
	context     []fileSpec
	kanikoFlags []string
	// buildArgs are the --build-arg NAME=VALUE or NAME values the case declares, threaded to
	// docker as well so the parity oracle stays valid. The kaniko side gets them via
	// kanikoFlags. argNames are just the declared names, for a collision oracle to reuse.
	buildArgs []string
	argNames  []string
	// envFlags are env overrides (NAME=VALUE) applied to every kaniko build of the case
	// and to the docker build: output-neutral FF_KANIKO_* toggles, so the flags are part
	// of the search space without breaking the kaniko-vs-kaniko oracles, and the values
	// of build args passed by name only.
	envFlags []string
	// cacheCompression, if set (zstd|gzip), is applied to both sides of the cache
	// comparison only, never the docker-compared fresh build.
	cacheCompression string
	// cacheLocal picks the cache backend for the populate-consume oracle: true routes it
	// to an on-disk OCI layout (--cache-repo=oci:/cache/layout, pkg/cache LayoutCache),
	// false to the registry. Backend choice must not change output, so the same oracle
	// applies either way.
	cacheLocal bool
	// cacheMode picks how the cache oracle names its cache: 0 --cache-repo on both builds,
	// 1 --cache-from and --cache-to of one repo on both, 2 populate --cache-to the main repo
	// and consume from an empty branch repo layered over it, writing to the branch.
	cacheMode int
	// target, if set, is the stage to build (--target). Passed to both docker and every
	// kaniko build so the comparison stays like-for-like; it also determines which
	// stage's base fixes the output media type.
	target string
	// labels are --label KEY=VALUE pairs set on the image config. Passed to both docker
	// and kaniko (kaniko via kanikoFlags), so the parity oracle checks kaniko writes the
	// same config labels docker does.
	labels []string
	// annotations are --annotation KEY=VALUE pairs set on the image manifest (OCI concept,
	// but both tools also write them on a docker v2 manifest). Passed to both tools so the
	// parity oracle checks kaniko writes the same manifest annotations docker does.
	annotations []string
	// usesSecret is set when the case declares a RUN --mount=type=secret, so both tools get
	// the --secret flag and the secret oracle scans the built image for the leaked value.
	usesSecret bool
	// chaosEnv is a random subset of internal FF_KANIKO_* toggles (on or off) for the
	// coverage-only chaos build; it is not applied to the output-checked builds.
	chaosEnv []string
	// mounts are container paths bind-mounted read-only into every kaniko build of the
	// case. Only drawn for a case built on the symlink base, whose directories they pin.
	// docker gets no mount, so the parity oracle checks the mount left no trace.
	mounts []string
}

// swapMountTargets are the directories the symlink base ships as a symlink, or names
// through one. A mount under any of them pins it as a real directory, and kaniko then has
// to keep the pinned directory and the symlink two names for one directory (mz1073).
var swapMountTargets = []string{"/opt/driver", "/opt/driver/sub", "/opt/driver/link", "/opt/driver/far", "/opt/via"}

// generate turns a byte source into a Dockerfile and its context. It does not try
// to guarantee the build succeeds: docker is the arbiter of validity. A Dockerfile
// both tools reject is sterile, and one docker builds but kaniko does not (or the
// reverse) is a build-outcome divergence, which is exactly a case worth finding.
// RUN still uses a deterministic vocabulary with no wall-clock or network dependence
// so that a diff between two successful builds is a defect, not build nondeterminism.
func generate(s *source, bases []string) genResult {
	var ctx []fileSpec
	var regulars []string
	nfiles := 1 + s.intn(3)
	for i := 0; i < nfiles; i++ {
		name := fmt.Sprintf("ctx%d", i)
		ctx = append(ctx, fileSpec{
			name:    name,
			content: fmt.Sprintf("fuzz-content-%d\n", i),
			// Includes setuid, setgid, and sticky bits to exercise how the tar path
			// preserves special bits, an area diffoci compares as a mode diff. Modes
			// without owner-read are excluded: the buildkit client runs as the invoking
			// user and cannot read them, while kaniko reads the mounted context as root,
			// so they produce a context-access artifact rather than a build divergence.
			mode: srcPick(s, []fs.FileMode{
				0o644, 0o600, 0o755, 0o444, 0o777,
				fs.ModeSetuid | 0o755, fs.ModeSetgid | 0o750, fs.ModeSticky | 0o777,
			}),
		})
		regulars = append(regulars, name)
	}
	// A symlink into the context, to exercise how COPY treats a symlinked source.
	symName := ""
	if s.chance(2) {
		symName = "linkS"
		ctx = append(ctx, fileSpec{name: symName, kind: kindSymlink, target: regulars[0]})
	}
	// A tar in the context, to exercise ADD auto-extraction. Sometimes compressed with
	// gzip, zstd, xz or bzip2, which ADD also auto-extracts through kaniko's decompression
	// path. lzma is compressed but not a format ADD extracts, so it lands as a plain file.
	tarName := ""
	if s.chance(2) {
		arc := srcPick(s, []fileSpec{
			{name: "arc.tar", kind: kindTar},
			{name: "arc.tar.gz", kind: kindTarGz},
			{name: "arc.tar.zst", kind: kindTarZst},
			{name: "arc.tar.xz", kind: kindTarXz},
			{name: "arc.tar.bz2", kind: kindTarBz2},
			{name: "arc.tar.lzma", kind: kindTarLzma},
		})
		tarName = arc.name
		ctx = append(ctx, arc)
	}
	// A source ADD has to classify without extracting it: shorter than the archive header
	// peek, empty, or gzip around content that is not a tar.
	notTarName := ""
	if s.chance(3) {
		nt := srcPick(s, []fileSpec{
			{name: "tiny", content: "ab", mode: 0o644},
			{name: "empty", content: "", mode: 0o644},
			{name: "plain.gz", kind: kindGzipPlain},
		})
		notTarName = nt.name
		ctx = append(ctx, nt)
	}
	// A hardlink into the context, to exercise how COPY treats hardlinked sources.
	hlinkName := ""
	if s.chance(2) {
		hlinkName = "hlink"
		ctx = append(ctx, fileSpec{name: hlinkName, kind: kindHardlink, target: regulars[0]})
	}
	// A context subdirectory, to exercise a directory COPY (the CopyDir path).
	dirName := ""
	if s.chance(2) {
		dirName = "d0"
		ctx = append(ctx,
			fileSpec{name: "d0/f0", content: "d0-f0\n", mode: 0o644},
			fileSpec{name: "d0/f1", content: "d0-f1\n", mode: 0o600},
			fileSpec{name: "d0/sub/f2", content: "d0-sub-f2\n", mode: 0o644},
			// a mode no destination draws, so the one a COPY applies to an existing
			// subdirectory is visible
			fileSpec{name: "d0/sub", kind: kindDir, mode: 0o751})
	}
	// A source with a space in its name, to exercise odd-path handling.
	oddName := ""
	if s.chance(2) {
		oddName = "odd name.txt"
		ctx = append(ctx, fileSpec{name: oddName, content: "odd\n", mode: 0o644})
	}
	// Sources whose names hold glob and env characters. Only the ctx* glob picks them up,
	// and the matched name must not be matched or expanded again: ctx[1] also matches
	// ctx1, and ctx$x expands to ctx (#1557).
	if s.chance(2) {
		ctx = append(ctx,
			fileSpec{name: "ctx[1]", content: "bracket\n", mode: 0o644},
			fileSpec{name: "ctx$x", content: "dollar\n", mode: 0o644})
	}
	// A .dockerignore, sometimes, to exercise ignore matching against a full-context COPY
	// (FF_KANIKO_SCOPED_DOCKERIGNORE). docker and kaniko must select the same files. It
	// always excludes build-meta so the COPY does not pull the Dockerfile or the tar, plus
	// one fuzzed pattern (exact name, glob, dir, or nested) to test the matcher.
	hasIgnore := false
	if s.chance(2) {
		hasIgnore = true
		// Dedicated ignorable files, so an exclusion never collides with a directly-COPY'd
		// ctx file (which makes docker fail while kaniko copies it, a separate divergence
		// that would flood). Patterns exercise glob and negation matching against COPY .
		ctx = append(ctx,
			fileSpec{name: "ignoreme", content: "ign\n", mode: 0o644},
			fileSpec{name: "keepme", content: "keep\n", mode: 0o644})
		ig := "Dockerfile\n.dockerignore\n.buildctx.tar.gz\n*me\n!keepme\n"
		ctx = append(ctx, fileSpec{name: ".dockerignore", content: ig, mode: 0o644})
	}

	uids := []string{"0", "1000", "65534"}
	// user/group tokens for --chown and USER: numeric plus names present in both alpine and
	// debian (root, bin, daemon), so a named owner resolves from the base's /etc/passwd and
	// /etc/group. Kept separate from uids, which also feed numeric-only mount uid= fields.
	ug := []string{"0", "1000", "65534", "root", "bin", "daemon"}
	// USER draws from a root-weighted pool rather than from ug. Nearly every instruction the
	// generator emits writes to an absolute path at the filesystem root, which a non-root user
	// cannot create, so a stage that drops privileges early fails in both tools: the case is
	// sterile, testing nothing while still costing a build on each side. Weighting keeps the
	// non-root path in the search space without letting it dominate the campaign. ug itself is
	// unchanged so --chown keeps drawing named and numeric owners uniformly.
	userPool := []string{"0", "root", "0", "root", "0", "root", "1000", "65534", "bin", "daemon"}
	modes := []string{"0644", "0600", "0755", "0700", "0777"}
	// COPY and ADD --chmod also take symbolic notation, applied relative to the source mode
	chmods := append([]string{"u=rwx,go=rx", "a+r,u+w", "go-w", "u+x"}, modes...)
	stopsignals := []string{"SIGTERM", "SIGKILL", "9", "SIGQUIT"}

	var b strings.Builder
	var buildArgs []string
	var argNames []string
	var namedStages []int // earlier non-final stages, candidates for FROM inheritance
	globStages := map[int]bool{}
	// Stages that hold /stage/ignoreme, a name the context's .dockerignore excludes.
	ignoreStages := map[int]bool{}
	// Stages that hold the symlink /stage/alink to their artifact.
	linkStages := map[int]bool{}
	// Stages that hold the named pipe /stage/fifo.
	fifoStages := map[int]bool{}
	// Optionally declare a global base ARG so a stage can use a build-arg base
	// (FROM $SBASE). It must precede the first FROM; docker only allows pre-FROM ARGs in
	// FROM. Its default is a real base so finalBaseRef can resolve the media type.
	baseArg := ""
	// Whether FROM $SBASE resolves to the symlink base, so a stage using it gets the swap
	// instructions and the case gets the mounts.
	argBaseSwap := false
	if s.chance(3) {
		baseArg = "SBASE"
		argBase := srcPick(s, bases)
		fmt.Fprintf(&b, "ARG %s=%s\n", baseArg, argBase)
		// Sometimes override the default at build time (dynamic base), threaded to both
		// docker and kaniko via buildArgs so FROM $SBASE resolves to the overridden base.
		if s.chance(2) {
			argBase = srcPick(s, bases)
			buildArgs = append(buildArgs, baseArg+"="+argBase)
		}
		argBaseSwap = strings.Contains(argBase, symlinkBaseTag)
	}
	// Meta ARGs that refer to themselves and to each other, read back in the final stage.
	proxyArgs := false
	metaChain := s.chance(4)
	if metaChain {
		fmt.Fprintf(&b, "ARG G0=z\nARG GA=${G0}a\nARG GA=${GA}-b\nARG GB=${GA:-x}-c\n")
		if s.chance(2) {
			buildArgs = append(buildArgs, "GA=z")
		}
	}
	// Meta ARGs whose values are quoted, escaped quotes stay part of the value.
	metaQuoted := s.chance(4)
	if metaQuoted {
		fmt.Fprintf(&b, "ARG GQ1=\"a b\" GQ2='c d'\nARG GQ3=\\\"e\\\"\n")
	}
	// Sometimes build from an empty base (FROM scratch), which has no shell or base
	// filesystem, so the stage carries only file and metadata instructions, no RUN. A
	// scratch build's output media type is governed by FF_KANIKO_OCI_SCRATCH_BASE, tested
	// both on and off; docker is told to match whichever kaniko will emit. Single stage,
	// to keep the empty-base path self-contained.
	scratch := s.chance(5)
	scratchOCI := false
	if scratch {
		scratchOCI = s.chance(2)
	}
	// Set when a generated RUN --mount=type=secret appears, so both tools get the --secret
	// flag and the secret-leak oracle runs on the built image.
	usesSecret := false
	// Stages whose filesystem carries the symlink base's /opt tree, so a later FROM stageN
	// inherits it and its instructions can still reach the swapped paths.
	stageSwap := map[string]bool{}
	usesSwapBase := false
	nstages := 1 + s.intn(4)
	if scratch {
		nstages = 1
	}
	for stage := 0; stage < nstages; stage++ {
		last := stage == nstages-1
		// Base is normally an external image. For a non-first stage, sometimes inherit an
		// earlier named stage instead (FROM stageJ), which builds on its filesystem and
		// fires any ONBUILD triggers that stage registered (pkg/commands/onbuild.go).
		base := srcPick(s, bases)
		if scratch {
			base = "scratch"
		} else if len(namedStages) > 0 && s.chance(2) {
			base = fmt.Sprintf("stage%d", namedStages[s.intn(len(namedStages))])
		} else if baseArg != "" && s.chance(2) {
			base = "$" + baseArg // build-arg base (FROM $SBASE)
		} else if len(bases) > 1 && s.chance(8) {
			// The platform args are predefined in FROM, and the warmer has to resolve them the
			// way the executor does (#1210).
			base = fuzzArchBaseRef()
		}
		swapBase := strings.Contains(base, symlinkBaseTag) || stageSwap[base] || (baseArg != "" && base == "$"+baseArg && argBaseSwap)
		stageSwap[fmt.Sprintf("stage%d", stage)] = swapBase
		usesSwapBase = usesSwapBase || swapBase
		// --platform on an image base, all spellings name the host platform
		platform := ""
		if !scratch && !strings.HasPrefix(base, "stage") && s.chance(6) {
			platform = "--platform=" + srcPick(s, []string{"$BUILDPLATFORM", "$TARGETPLATFORM", "linux/" + runtime.GOARCH}) + " "
		}
		if last {
			fmt.Fprintf(&b, "FROM %s%s\n", platform, base)
			if metaChain {
				fmt.Fprintf(&b, "ARG GA\nARG GB\nLABEL fuzz.meta=${GA}/${GB}\n")
			}
			if metaQuoted {
				fmt.Fprintf(&b, "ARG GQ1\nARG GQ2\nARG GQ3\nLABEL fuzz.quoted=\"${GQ1}|${GQ2}|${GQ3}\"\n")
			}
			// A full-context COPY makes .dockerignore observable: docker and kaniko must
			// copy the same file set. Only when a .dockerignore is present, so it excludes
			// build-meta and the copied set is well-defined.
			if hasIgnore {
				fmt.Fprintf(&b, "COPY . /allctx/\n")
			}
			// Declare a few build args, reference them in one RUN, and pass generated
			// values. This exercises --build-arg parsing (pkg/config), env replacement,
			// and the build-arg cache key. Values are drawn from a pool biased toward
			// delimiter-heavy strings ("x-FB=z"), the shape that collides in the joined
			// composite cache key (mz873), so the corpus explores that surface.
			if !scratch && s.chance(2) {
				pool := []string{"FA", "FB", "FC"}
				nargs := 2 + s.intn(2)
				argNames = pool[:nargs]
				var refs strings.Builder
				for _, n := range argNames {
					fmt.Fprintf(&b, "ARG %s\n", n)
					fmt.Fprintf(&refs, "%s=[$%s] ", n, n)
				}
				fmt.Fprintf(&b, "RUN echo \"%s\" > /argout\n", strings.TrimSpace(refs.String()))
				for _, n := range argNames {
					v := argValue(s, argNames)
					buildArgs = append(buildArgs, n+"="+v)
				}
			}
		} else {
			// A non-final stage is named and exports an artifact so a later stage
			// has a real built file to COPY --from, exercising cross-stage ownership
			// and timestamp handling rather than just copying a base-image file.
			// the lowercase keyword trips buildkit's FromAsCasing lint warning
			fmt.Fprintf(&b, "FROM %s%s %s stage%d\n", platform, base, srcPick(s, []string{"AS", "AS", "AS", "as"}), stage)
			fmt.Fprintf(&b, "RUN mkdir -p /stage/sub && chmod 0751 /stage/sub && echo stage%d > /stage/artifact\n", stage)
			if s.chance(4) {
				fmt.Fprintf(&b, "RUN mkdir '/stage/[g]' && echo glob%d > '/stage/[g]/value'\n", stage)
				globStages[stage] = true
			}
			if s.chance(4) {
				// FA differs between the shared-cache oracle's two builds, so a COPY --from
				// cache key that skips this file serves the other build's content
				fmt.Fprintf(&b, "ARG FA\nRUN echo ign%d-$FA > /stage/ignoreme\n", stage)
				ignoreStages[stage] = true
			}
			if s.chance(4) {
				fmt.Fprintf(&b, "RUN ln -s artifact /stage/alink && ln -sfn alink /stage/achain && mkdir -p /stage/adir && echo d%d > /stage/adir/f && ln -sfn adir /stage/adirlink\n", stage)
				linkStages[stage] = true
			}
			if s.chance(6) {
				fmt.Fprintf(&b, "RUN mkfifo /stage/fifo\n")
				fifoStages[stage] = true
			}
			// Register an ONBUILD trigger that fires when a later stage does FROM this one
			// (pkg/commands/onbuild.go). Cover exec triggers (RUN/COPY) and metadata
			// triggers (LABEL/ENV), which take different handling paths.
			if s.chance(2) {
				switch s.intn(6) {
				case 4:
					// A trigger that pulls in another stage or an image, resolved in the child.
					if len(namedStages) > 0 && s.chance(2) {
						fmt.Fprintf(&b, "ONBUILD COPY --from=stage%d /stage/artifact /onbuild/from%d\n", namedStages[s.intn(len(namedStages))], stage)
					} else {
						fmt.Fprintf(&b, "ONBUILD COPY --from=%s /etc/hostname /onbuild/from%d\n", srcPick(s, bases), stage)
					}
				case 5:
					fmt.Fprintf(&b, "ONBUILD RUN <<EOF\nmkdir -p /onbuild\necho hd%d > /onbuild/hd%d\nEOF\n", stage, stage)
				case 0:
					fmt.Fprintf(&b, "ONBUILD RUN mkdir -p /onbuild && echo ob%d > /onbuild/m%d\n", stage, stage)
				case 1:
					f := srcPick(s, regulars)
					fmt.Fprintf(&b, "ONBUILD COPY %s /onbuild/%s\n", f, f)
				case 2:
					fmt.Fprintf(&b, "ONBUILD LABEL onbuild.stage%d=v%d\n", stage, stage)
				case 3:
					fmt.Fprintf(&b, "ONBUILD ENV ONBUILD_ENV_%d=v%d\n", stage, stage)
				}
			}
			namedStages = append(namedStages, stage)
		}

		// Cross-stage COPYs form the dependency graph. A stage may copy from several
		// earlier stages (a DAG, not just a chain), referenced by name or by numeric
		// index, sometimes with --chown. This stresses the cross-stage cache-key
		// inference and the shared snapshotter, where the recent bugs cluster
		// (mz334/mz782/mz872/mz876).
		for j := 0; j < stage; j++ {
			if !s.chance(2) {
				continue
			}
			ref := fmt.Sprintf("stage%d", j)
			if s.chance(2) {
				ref = fmt.Sprintf("%d", j) // numeric stage index, a distinct resolution path
			}
			opt := ""
			if s.chance(3) {
				opt = fmt.Sprintf(" --chown=%s:%s", srcPick(s, ug), srcPick(s, ug))
			}
			fmt.Fprintf(&b, "COPY --from=%s%s /stage/artifact /dest/from-%d\n", ref, opt, j)
			// the escaped pattern matches the directory literally named [g] (mz1373)
			if globStages[j] && s.chance(2) {
				fmt.Fprintf(&b, "COPY --from=%s%s /stage/[[]g] /dest/glob-%d\n", ref, opt, j)
			}
			if linkStages[j] && s.chance(2) {
				// a link source is followed: to a file, through a chain, or into a directory
				switch s.intn(3) {
				case 0:
					fmt.Fprintf(&b, "COPY --from=%s%s /stage/alink /dest/alink-%d\n", ref, opt, j)
				case 1:
					fmt.Fprintf(&b, "COPY --from=%s%s /stage/achain /dest/achain-%d\n", ref, opt, j)
				default:
					fmt.Fprintf(&b, "COPY --from=%s%s /stage/adirlink /dest/adirlink-%d/\n", ref, opt, j)
				}
			}
			if fifoStages[j] && s.chance(2) {
				fmt.Fprintf(&b, "COPY --from=%s%s /stage/fifo /dest/fifo-%d\n", ref, opt, j)
			}
			// the .dockerignore applies to the context only, not to a stage's files
			if ignoreStages[j] && s.chance(2) {
				fmt.Fprintf(&b, "COPY --from=%s%s /stage/ignoreme /dest/ignoreme-%d\n", ref, opt, j)
			}
			// the source names /stage/artifact only once the base image's ENV is applied
			if strings.Contains(base, richConfigBaseTag) && s.chance(2) {
				fmt.Fprintf(&b, "COPY --from=%s /stage/arti${FUZZ_BASE_ENV:+fact} /dest/${FUZZ_BASE_ENV}-%d\n", ref, j)
			}
		}

		ninstr := 2 + s.intn(6)
		for i := 0; i < ninstr; i++ {
			// the COPY/ADD modifiers and the symlink loop are one draw of several, so they get extra slots
			c := s.intn(64)
			switch {
			case c >= 62:
				c = 55
			case c >= 59:
				c = 35
			}
			// An empty base has no shell, so RUN-based instructions cannot execute at build
			// time; remap them to a context COPY, which scratch supports. Metadata and other
			// file instructions are already scratch-safe (ADD url downloads into the empty fs).
			if scratch && (c == 10 || c == 11 || c == 12 || c == 20 || c == 28 || c == 29 || c == 30 || c == 32 || c == 33 || c == 34 || (c >= 40 && c != 44)) {
				c = 0
			}
			switch c {
			case 0, 1, 2:
				// COPY a context file, sometimes with --chown or --chmod, the areas
				// where docker and kaniko most often disagree on ownership and mode.
				// Left unconstrained under USER on purpose: kaniko copies as root
				// (FF_KANIKO_COPY_AS_ROOT) where docker fails, a build-outcome divergence.
				f := srcPick(s, regulars)
				var opts string
				if s.chance(2) {
					opts += fmt.Sprintf(" --chown=%s:%s", srcPick(s, ug), srcPick(s, ug))
				}
				if s.chance(2) {
					opts += fmt.Sprintf(" --chmod=%s", srcPick(s, chmods))
				}
				fmt.Fprintf(&b, "COPY%s %s /dest/%s\n", opts, f, f)
			case 3:
				// ADD a plain file, which behaves like COPY.
				f := srcPick(s, regulars)
				fmt.Fprintf(&b, "ADD %s /added/%s\n", f, f)
			case 4:
				// ADD a tar, which docker and kaniko auto-extract unless --unpack=false, or a
				// source that has to be added whole whatever --unpack says.
				unpack := srcPick(s, []string{"", " --unpack=true", " --unpack=false"})
				switch {
				case notTarName != "" && s.chance(2):
					fmt.Fprintf(&b, "ADD%s %s /extract%d/\n", unpack, notTarName, i)
				case tarName != "":
					fmt.Fprintf(&b, "ADD%s %s /extract%d/\n", unpack, tarName, i)
				default:
					fmt.Fprintf(&b, "ENV FUZZ_KEY_%d=value%d\n", i, i)
				}
			case 5:
				// COPY a symlinked source.
				if symName != "" {
					fmt.Fprintf(&b, "COPY %s /dest/%s\n", symName, symName)
				} else {
					f := srcPick(s, regulars)
					fmt.Fprintf(&b, "COPY %s /dest/%s\n", f, f)
				}
			case 6:
				fmt.Fprintf(&b, "ENV FUZZ_KEY_%d=value%d\n", i, i)
			case 7:
				// Absolute or relative WORKDIR. A relative path resolves against the current
				// working dir (the previous WORKDIR or /), exercising that resolution and the
				// implicit-dir creation both tools must agree on.
				if s.chance(2) {
					fmt.Fprintf(&b, "WORKDIR /work/dir%d\n", i)
				} else {
					fmt.Fprintf(&b, "WORKDIR rel%d\n", i)
				}
			case 8:
				fmt.Fprintf(&b, "LABEL fuzz.label.%d=v%d\n", i, i)
			case 9:
				fmt.Fprintf(&b, "EXPOSE %d\n", 8000+i)
			case 10:
				// Deterministic RUN: create a dir and a file with a fixed mtime and mode.
				fmt.Fprintf(&b, "RUN mkdir -p /r/dir%d && touch -d @%d /r/dir%d/file%d && chmod %s /r/dir%d/file%d\n",
					i, fixedFuzzEpoch, i, i, srcPick(s, modes), i, i)
			case 11:
				// Deterministic RUN: create then remove a symlink.
				fmt.Fprintf(&b, "RUN mkdir -p /r && ln -sf /etc/hostname /r/link%d && rm -f /r/link%d\n", i, i)
			case 12:
				// Delete a builtin file, exercising whiteout handling on base content.
				fmt.Fprintf(&b, "RUN rm -f /etc/os-release\n")
			case 13:
				fmt.Fprintf(&b, "USER %s\n", srcPick(s, userPool))
			case 14:
				if s.chance(2) {
					fmt.Fprintf(&b, "ENTRYPOINT [\"/bin/echo\", \"hi%d\"]\n", i)
				} else {
					fmt.Fprintf(&b, "ENTRYPOINT /bin/echo hi%d\n", i)
				}
			case 15:
				if s.chance(2) {
					fmt.Fprintf(&b, "CMD [\"/bin/echo\", \"cmd%d\"]\n", i)
				} else {
					fmt.Fprintf(&b, "CMD /bin/echo cmd%d\n", i)
				}
			case 16:
				if s.chance(4) && !scratch {
					// cg574: a volume path with glob characters, next to a path the glob matches
					fmt.Fprintf(&b, "VOLUME [\"/data[%d]\"]\nRUN mkdir '/data[%d]x' && echo hi > '/data[%d]x/file'\n", i, i, i)
					break
				}
				fmt.Fprintf(&b, "VOLUME /vol%d\n", i)
				// later writes below the volume stay in the image
				switch s.intn(3) {
				case 0:
					f := srcPick(s, regulars)
					fmt.Fprintf(&b, "COPY %s /vol%d/%s\n", f, i, f)
				case 1:
					if !scratch {
						fmt.Fprintf(&b, "RUN mkdir -p /vol%d/sub && echo v > /vol%d/sub/f\n", i, i)
					}
				default:
					// the volume the base image declares
					if strings.Contains(base, richConfigBaseTag) {
						fmt.Fprintf(&b, "RUN echo b > /basevol/f%d\n", i)
					}
				}
			case 17:
				fmt.Fprintf(&b, "STOPSIGNAL %s\n", srcPick(s, stopsignals))
			case 18:
				fmt.Fprintf(&b, "SHELL [\"/bin/sh\", \"-c\"]\n")
			case 19:
				if s.chance(3) {
					fmt.Fprintf(&b, "HEALTHCHECK NONE\n")
				} else {
					fmt.Fprintf(&b, "HEALTHCHECK CMD /bin/true\n")
				}
			case 20:
				// ARG with a default, made observable by writing it to a file.
				fmt.Fprintf(&b, "ARG FUZZ_ARG_%d=arg%d\nRUN echo $FUZZ_ARG_%d > /arg%d\n", i, i, i, i)
			case 21:
				// Glob COPY or ADD of every context file.
				fmt.Fprintf(&b, "%s ctx* /glob%d/\n", srcPick(s, []string{"COPY", "ADD"}), i)
			case 22:
				// Multi-source COPY (needs a trailing-slash dir dest).
				if len(regulars) >= 2 {
					fmt.Fprintf(&b, "COPY %s %s /multi%d/\n", regulars[0], regulars[1], i)
				} else {
					fmt.Fprintf(&b, "ENV FUZZ_KEY_%d=value%d\n", i, i)
				}
			case 23:
				// Directory COPY, exercising the CopyDir path and its implicit-dir chmod.
				if dirName != "" {
					fmt.Fprintf(&b, "COPY %s /dircopy%d/\n", dirName, i)
				} else {
					f := srcPick(s, regulars)
					fmt.Fprintf(&b, "COPY %s /dest/%s\n", f, f)
				}
			case 24:
				// COPY a hardlinked source.
				if hlinkName != "" {
					fmt.Fprintf(&b, "COPY %s /dest/%s\n", hlinkName, hlinkName)
				} else {
					f := srcPick(s, regulars)
					fmt.Fprintf(&b, "COPY %s /dest/%s\n", f, f)
				}
			case 25:
				// COPY --from an external image, exercising cross-image copy.
				fmt.Fprintf(&b, "COPY --from=%s /etc/hostname /ext%d\n", srcPick(s, bases), i)
			case 26:
				// COPY a source whose name has a space, using the exec form.
				if oddName != "" {
					fmt.Fprintf(&b, "COPY [%q, %q]\n", oddName, fmt.Sprintf("/dest/oddname%d", i))
				} else {
					f := srcPick(s, regulars)
					fmt.Fprintf(&b, "COPY %s /dest/%s\n", f, f)
				}
			case 27:
				// ONBUILD in any stage, including the always-built final one, so
				// OnBuildCommand is processed (pkg/commands/onbuild.go) whether or not a
				// descendant later fires it. Both tools record it in the image config, so
				// a divergence in how the trigger is stored is a metadata finding.
				switch s.intn(3) {
				case 0:
					fmt.Fprintf(&b, "ONBUILD RUN echo onbuild%d > /ob%d\n", i, i)
				case 1:
					fmt.Fprintf(&b, "ONBUILD LABEL ob.k%d=v%d\n", i, i)
				case 2:
					f := srcPick(s, regulars)
					fmt.Fprintf(&b, "ONBUILD COPY %s /ob/%s\n", f, f)
				}
			case 28:
				// Heredoc forms, which docker and kaniko both support. COPY heredoc writes
				// inline content to a file; RUN heredoc runs a multi-line script.
				if s.chance(2) {
					fmt.Fprintf(&b, "COPY <<EOF /heredoc/f%d\nheredoc-content-%d\nEOF\n", i, i)
				} else {
					// The heredoc body is a shell script, so its own syntax is part of the
					// surface. A flat script only proves the heredoc was extracted; control
					// flow and command substitution are where kaniko's shell has diverged
					// from buildkit's (mz474).
					switch s.intn(5) {
					case 4:
						// A quoted delimiter means the body must not be expanded by the
						// outer shell, but it is still a script and still has to run.
						fmt.Fprintf(&b, "RUN <<'EOF'\nmkdir -p /hq%d\necho quoted-%d > /hq%d/out\nEOF\n", i, i, i)
					case 0:
						fmt.Fprintf(&b, "RUN <<EOF\nmkdir -p /hd%d\necho run-heredoc-%d > /hd%d/out\nEOF\n", i, i, i)
					case 1:
						fmt.Fprintf(&b, "RUN <<EOF\nif true; then\n  mkdir -p /hd%d && echo ok > /hd%d/out\nfi\nEOF\n", i, i)
					case 2:
						fmt.Fprintf(&b, "RUN <<EOF\nif true; then\n  echo $(echo plain%d) > /hd%d\nfi\nEOF\n", i, i)
					case 3:
						// mz474: a substitution whose output carries parentheses. kaniko's
						// shell reads them as syntax and aborts; buildkit runs it.
						fmt.Fprintf(&b, "RUN <<EOF\nif true; then\n  echo $(echo \"paren%d ()\") > /hd%d\nfi\nEOF\n", i, i)
					}
				}
			case 29:
				// RUN --mount=type=bind: a context file is mounted into the RUN but is
				// ephemeral, so it must not appear in the layer. Both tools support it,
				// a good test of mount-vs-layer.
				// With rw the RUN may write into the mount, and the write must stay out of the
				// layer and out of the context.
				f := srcPick(s, regulars)
				// a symlink source mounts the file it points to (mz1374)
				if symName != "" && s.chance(3) {
					f = symName
				}
				if s.chance(2) {
					fmt.Fprintf(&b, "RUN --mount=type=bind,source=%s,target=/mnt/%s,rw echo w%d >> /mnt/%s && cat /mnt/%s > /mnt-out%d\n", f, f, i, f, f, i)
				} else {
					fmt.Fprintf(&b, "RUN --mount=type=bind,source=%s,target=/mnt/%s cat /mnt/%s > /mnt-out%d\n", f, f, f, i)
				}
			case 30:
				// umask and explicit-mode RUN. Created file and dir modes must reflect the
				// umask, and chmod must set special bits (setuid/setgid/sticky) that survive
				// the snapshot. A docker-vs-kaniko mode divergence here is a real finding.
				if s.chance(2) {
					um := srcPick(s, []string{"077", "022", "002", "027", "000"})
					fmt.Fprintf(&b, "RUN umask %s && mkdir -p /um%d/d && touch /um%d/d/f && echo x > /um%d/g\n", um, i, i, i)
				} else {
					mode := srcPick(s, []string{"4755", "2755", "1777", "0640", "0600"})
					fmt.Fprintf(&b, "RUN touch /sm%d && chmod %s /sm%d && mkdir -p /smd%d && chmod %s /smd%d\n", i, mode, i, i, mode, i)
				}
			case 31:
				// ADD a remote URL, exercising kaniko's download path (DownloadFileToDest).
				// Both tools fetch the campaign's local file server; a --chown/--chmod
				// sometimes overrides the default 0600 both apply to a downloaded file.
				// A downloaded archive is kept whole unless --unpack=true extracts it.
				opt := ""
				if s.chance(2) {
					opt = fmt.Sprintf(" --chown=%s:%s", srcPick(s, ug), srcPick(s, ug))
				}
				if s.chance(2) {
					opt += fmt.Sprintf(" --chmod=%s", srcPick(s, chmods))
				}
				switch {
				case s.chance(4):
					// a source named through a variable, with --link keyed apart from the chain
					fmt.Fprintf(&b, "ARG ADDSRC%d=%s\n", i, srcPick(s, []string{addURL, srcPick(s, regulars)}))
					fmt.Fprintf(&b, "ADD%s%s ${ADDSRC%d} /addvar%d/\n", opt, srcPick(s, []string{"", " --link"}), i, i)
				case s.chance(2):
					opt += srcPick(s, []string{"", " --unpack=true", " --unpack=false"})
					fmt.Fprintf(&b, "ADD%s %s /urlget%d/\n", opt, addArcURL, i)
				default:
					// into a directory the file takes its name from the URL path, not the query
					url := srcPick(s, []string{addURL, addURL + "?v=1"})
					dest := srcPick(s, []string{fmt.Sprintf("/urlget%d/addfile", i), fmt.Sprintf("/urlget%d/", i), fmt.Sprintf("urlrel%d/", i)})
					fmt.Fprintf(&b, "ADD%s %s %s\n", opt, url, dest)
				}
			case 32:
				// RUN --mount=type=cache: an ephemeral cache mount (swapDir), whose content
				// must not appear in the layer. Write into it and read back to a real file, so
				// the layer captures the result but never the mount. Optional mode/uid and a
				// cache id exercise the chmod/chown and keyed-cache branches; all ephemeral, so
				// docker and kaniko must agree the mount leaves no trace.
				opt := ""
				if s.chance(2) {
					opt += fmt.Sprintf(",mode=%s,uid=%s", srcPick(s, modes), srcPick(s, uids))
				}
				if s.chance(3) {
					opt += fmt.Sprintf(",id=cacheid%d", i)
				}
				if s.chance(3) {
					opt += ",sharing=" + srcPick(s, []string{"shared", "private", "locked"})
				}
				fmt.Fprintf(&b, "RUN --mount=type=cache,target=/cache%d%s echo cache-data-%d > /cache%d/f && cat /cache%d/f > /cout%d\n", i, opt, i, i, i, i)
			case 33:
				// RUN --mount=type=secret: consume a build secret through an ephemeral mount
				// and persist only its byte length, never its value. The secret oracle then
				// asserts the value is absent from every layer and the config. Both tools get
				// the same secret so the length matches; the file and env delivery forms take
				// different handler branches.
				// An optional secret nobody passes is skipped, and mode/uid shape the mounted file.
				usesSecret = true
				switch s.intn(4) {
				case 0:
					fmt.Fprintf(&b, "RUN --mount=type=secret,id=%s,env=SEC%d printf '%%s' \"$SEC%d\" | wc -c > /seclen%d\n", secretID, i, i, i)
				case 1:
					fmt.Fprintf(&b, "RUN --mount=type=secret,id=%s,target=/sec%d wc -c < /sec%d > /seclen%d\n", secretID, i, i, i)
				case 2:
					fmt.Fprintf(&b, "RUN --mount=type=secret,id=%s,target=/sec%d,mode=%s,uid=%s stat -c '%%a %%u' /sec%d > /secstat%d\n", secretID, i, srcPick(s, []string{"0400", "0440", "0600"}), srcPick(s, uids), i, i)
				case 3:
					fmt.Fprintf(&b, "RUN --mount=type=secret,id=absent%d,required=false test ! -e /run/secrets/absent%d && echo none > /secabsent%d\n", i, i, i)
				}
			case 35:
				// COPY/ADD modifiers that change which content lands, so a wrong reading builds
				// clean and only the parity oracle can see it.
				switch s.intn(4) {
				case 0:
					if dirName != "" {
						// the source's parent dirs land under the dest, from the /./ marker on
						src := srcPick(s, []string{dirName + "/f0", dirName + "/./sub/f2", dirName + "/./sub", "./" + dirName + "/sub"})
						fmt.Fprintf(&b, "COPY --parents %s /parents%d/\n", src, i)
					} else {
						fmt.Fprintf(&b, "COPY %s /dest/%s\n", regulars[0], regulars[0])
					}
				case 1:
					if dirName != "" {
						fmt.Fprintf(&b, "COPY --exclude=f1 %s /excl%d/\n", dirName, i)
					} else {
						fmt.Fprintf(&b, "COPY %s /dest/%s\n", regulars[0], regulars[0])
					}
				case 2:
					// A correct checksum, so both tools succeed and the images match. Asserting
					// that a wrong checksum fails the build needs an oracle that tolerates
					// docker failing.
					fmt.Fprintf(&b, "ADD --checksum=sha256:%s %s /ck%d/addfile\n", addURLSha256, addURL, i)
				case 3:
					fmt.Fprintf(&b, "COPY --link %s /linked%d/\n", regulars[0], i)
				}
			case 34:
				// Relink shapes: a path whose type changes between two layers, which is what
				// a package install does when dpkg turns /var/run into a symlink to /run.
				// Each form emits two RUN lines so the transition crosses a layer boundary,
				// where the snapshotter has to agree with docker on whiteout-versus-symlink
				// for one path. A single-layer version of the same edit is far weaker.
				switch s.intn(6) {
				case 0:
					// Directory replaced by a symlink, the /var/run -> /run shape.
					fmt.Fprintf(&b, "RUN mkdir -p /rl%d/target /rl%d/p && echo a > /rl%d/p/f\n", i, i, i)
					fmt.Fprintf(&b, "RUN rm -rf /rl%d/p && ln -s target /rl%d/p\n", i, i)
				case 1:
					// Symlink replaced by a real directory, the reverse transition.
					fmt.Fprintf(&b, "RUN mkdir -p /rl%d/target && ln -s target /rl%d/p\n", i, i)
					fmt.Fprintf(&b, "RUN rm /rl%d/p && mkdir /rl%d/p && echo b > /rl%d/p/f\n", i, i, i)
				case 2:
					// Write through a symlinked directory: the new file lands in the target,
					// so the layer must record /rl/target/f and not /rl/p/f.
					fmt.Fprintf(&b, "RUN mkdir -p /rl%d/target && ln -s target /rl%d/p\n", i, i)
					fmt.Fprintf(&b, "RUN echo c > /rl%d/p/f\n", i)
				case 3:
					// Symlink that dangles in its own layer and only resolves in a later one.
					fmt.Fprintf(&b, "RUN mkdir -p /rl%d && ln -s later /rl%d/p\n", i, i)
					fmt.Fprintf(&b, "RUN mkdir -p /rl%d/later && echo d > /rl%d/later/f\n", i, i)
				case 4:
					// Directory replaced by a symlink to a regular file, so the path changes
					// type as well as target.
					fmt.Fprintf(&b, "RUN mkdir -p /rl%d/d && echo e > /rl%d/d/f && echo g > /rl%d/file\n", i, i, i)
					fmt.Fprintf(&b, "RUN rm -rf /rl%d/d && ln -s file /rl%d/d\n", i, i)
				case 5:
					// Relink a parent directory that already has populated children, the deep
					// form of the dpkg case.
					fmt.Fprintf(&b, "RUN mkdir -p /rl%d/real/sub /rl%d/a/sub && echo h > /rl%d/real/sub/f && echo i > /rl%d/a/sub/f\n", i, i, i, i)
					fmt.Fprintf(&b, "RUN rm -rf /rl%d/a && ln -s real /rl%d/a\n", i, i)
				}
			case 36:
				// Reach the symlink base's /opt tree through both names of a swapped pair.
				// The case is built with mounts pinning some of those directories, so kaniko
				// works on a swapped filesystem while docker works on the base as shipped, and
				// the two images still have to come out the same.
				if swapBase {
					switch s.intn(6) {
					case 0:
						// write through the alias, read it back through its target
						fmt.Fprintf(&b, "RUN echo sw%d > /opt/driver/d%d && cat /opt/real/d%d\n", i, i, i)
					case 1:
						// a base image file under a name a mount covers stays readable
						fmt.Fprintf(&b, "RUN cat /opt/driver/sub/b > /opt/read%d\n", i)
					case 2:
						// a hardlink under a swapped pair names another entry of the same tar
						fmt.Fprintf(&b, "RUN echo h%d > /opt/other/h%d && ln /opt/other/h%d /opt/other/l%d\n", i, i, i, i)
					case 3:
						// /opt/via names its target through /opt/link2, so the write lands under
						// /opt/deep/inner and the layer has to name it there
						fmt.Fprintf(&b, "RUN echo w%d > /opt/via/w%d && cat /opt/deep/inner/w%d\n", i, i, i)
					case 4:
						// the alias and the directory it names share one archive name
						fmt.Fprintf(&b, "RUN echo y%d > /opt/other/y%d && touch -h /opt/other\n", i, i)
					case 5:
						// deleting a swapped symlink has to take its alias with it
						fmt.Fprintf(&b, "RUN rm -rf /opt/real/far && echo p%d > /opt/elsewhere/p%d\n", i, i)
					}
				} else {
					f := srcPick(s, regulars)
					fmt.Fprintf(&b, "COPY %s /dest/%s\n", f, f)
				}
			case 37:
				// COPY --link builds its layer on an empty filesystem and keys it apart from
				// the chain (mz1133), so whatever an earlier instruction left at the
				// destination must not change the layer, only the merged image.
				f := srcPick(s, regulars)
				opt := ""
				// --link has no filesystem to look a name up in, so both tools take numeric owners only
				if s.chance(3) {
					opt += fmt.Sprintf(" --chown=%s:%s", srcPick(s, uids), srcPick(s, uids))
				}
				if s.chance(3) {
					opt += fmt.Sprintf(" --chmod=%s", srcPick(s, chmods))
				}
				switch s.intn(6) {
				case 0:
					// mz1178: a directory at a destination named without a trailing slash
					fmt.Fprintf(&b, "COPY %s /lkdir%d/app/keep\n", srcPick(s, regulars), i)
					fmt.Fprintf(&b, "COPY --link%s %s /lkdir%d/app\n", opt, f, i)
				case 1:
					fmt.Fprintf(&b, "COPY %s /lk%d/app/keep\n", srcPick(s, regulars), i)
					fmt.Fprintf(&b, "COPY --link%s %s /lk%d/app/\n", opt, f, i)
				case 2:
					fmt.Fprintf(&b, "COPY %s /lk%d/x\n", srcPick(s, regulars), i)
					fmt.Fprintf(&b, "COPY --link%s %s /lk%d/x\n", opt, f, i)
				case 3:
					// a symlink at the destination or at its parent is replaced, not written through
					if scratch {
						fmt.Fprintf(&b, "COPY --link%s %s /lk%d/p\n", opt, f, i)
					} else {
						fmt.Fprintf(&b, "RUN mkdir -p /lk%d/t && ln -s t /lk%d/p\n", i, i)
						fmt.Fprintf(&b, "COPY --link%s %s /lk%d/p%s\n", opt, f, i, srcPick(s, []string{"", "/"}))
					}
				case 4:
					// earlier stages, the current one excluded
					from := len(namedStages)
					if !last {
						from--
					}
					switch {
					case dirName != "" && s.chance(2):
						fmt.Fprintf(&b, "COPY --link%s %s /lk%d/\n", opt, dirName, i)
					case from > 0 && s.chance(2):
						fmt.Fprintf(&b, "COPY --link%s --from=stage%d /stage/artifact /lk%d/a\n", opt, namedStages[s.intn(from)], i)
					default:
						fmt.Fprintf(&b, "COPY --link%s --from=%s /etc/hostname /lk%d/host\n", opt, srcPick(s, bases), i)
					}
				case 5:
					// The same line in several stages shares one layer key over different
					// lower filesystems, so a reused layer has to stay right on each of them.
					switch {
					case !scratch && s.chance(3):
						fmt.Fprintf(&b, "RUN mkdir -p /lkt && ln -sfn /lkt /lks\n")
					case s.chance(2):
						fmt.Fprintf(&b, "COPY %s /lks/%s\n", srcPick(s, regulars), regulars[0])
					}
					fmt.Fprintf(&b, "COPY --link %s /lks/\n", regulars[0])
				}
			case 38:
				// mz1254: --chown and --chmod apply to what the COPY creates, so a destination
				// directory that already exists keeps its owner and mode.
				switch {
				case !scratch && s.chance(2):
					fmt.Fprintf(&b, "RUN mkdir -p /ex%d && chmod %s /ex%d\n", i, srcPick(s, modes), i)
				case !scratch && s.chance(2):
					fmt.Fprintf(&b, "RUN mkdir -p /ex%d && chown %s:%s /ex%d\n", i, srcPick(s, uids), srcPick(s, uids), i)
				default:
					fmt.Fprintf(&b, "COPY %s /ex%d/\n", srcPick(s, regulars), i)
				}
				opt := ""
				if !s.chance(4) {
					opt += fmt.Sprintf(" --chown=%s:%s", srcPick(s, ug), srcPick(s, ug))
				}
				if s.chance(2) {
					opt += fmt.Sprintf(" --chmod=%s", srcPick(s, chmods))
				}
				// earlier stages, the current one excluded
				from := len(namedStages)
				if !last {
					from--
				}
				switch {
				case dirName != "" && s.chance(2):
					fmt.Fprintf(&b, "COPY%s %s%s /ex%d/\n", opt, dirName, srcPick(s, []string{"", "/"}), i)
				case from > 0 && s.chance(2):
					fmt.Fprintf(&b, "COPY%s --from=stage%d /stage /ex%d/\n", opt, namedStages[s.intn(from)], i)
				default:
					fmt.Fprintf(&b, "COPY%s %s /ex%d/\n", opt, srcPick(s, regulars), i)
				}
			case 39:
				// A relative destination resolves against WORKDIR, or the root without one, on
				// every source ADD and COPY take (mz1339).
				switch s.intn(4) {
				case 0:
					src := srcPick(s, regulars)
					if tarName != "" && s.chance(2) {
						src = tarName
					}
					fmt.Fprintf(&b, "ADD %s rel%d/\n", src, i)
				case 1:
					fmt.Fprintf(&b, "ADD %s relurl%d.txt\n", addURL, i)
				case 2:
					fmt.Fprintf(&b, "ADD --unpack=true %s relarc%d/\n", addArcURL, i)
				case 3:
					f := srcPick(s, regulars)
					fmt.Fprintf(&b, "COPY %s relc%d/%s\n", f, i, f)
				}
			case 40:
				// A destination whose parent is a symlink to a directory is written through it,
				// whichever source the instruction fetches (mz1152).
				fmt.Fprintf(&b, "RUN mkdir -p /real%d && ln -s /real%d /ln%d\n", i, i, i)
				switch s.intn(4) {
				case 0:
					fmt.Fprintf(&b, "ADD %s /ln%d/\n", addURL, i)
				case 1:
					fmt.Fprintf(&b, "ADD %s ln%d/rel%d\n", addURL, i, i)
				case 2:
					fmt.Fprintf(&b, "ADD --unpack=true %s /ln%d/\n", addArcURL, i)
				case 3:
					fmt.Fprintf(&b, "COPY %s /ln%d/\n", srcPick(s, regulars), i)
				}
			case 41:
				// A relative bind target resolves against WORKDIR (mz1213).
				if s.chance(2) {
					fmt.Fprintf(&b, "WORKDIR /bw%d\n", i)
				}
				f := srcPick(s, regulars)
				fmt.Fprintf(&b, "RUN --mount=type=bind,source=%s,target=mnt%d/%s cat mnt%d/%s > /bwout%d\n", f, i, f, i, f, i)
			case 42:
				// A mount target whose parents do not exist yet. The RUN creates them, and they
				// stay in the layer only where the command wrote into them (mz1336). Or the
				// parents exist from an earlier layer, so creating the target only touches
				// their mtime (mz1666).
				if s.chance(2) {
					fmt.Fprintf(&b, "RUN mkdir -p /mp%d/sub\n", i)
				}
				var mnt string
				switch s.intn(4) {
				case 0:
					mnt = fmt.Sprintf("type=cache,target=/mp%d/sub/c", i)
				case 1:
					usesSecret = true
					mnt = fmt.Sprintf("type=secret,id=%s,target=/mp%d/sub/s", secretID, i)
				case 2:
					mnt = fmt.Sprintf("type=bind,source=%s,target=/mp%d/sub/b", srcPick(s, regulars), i)
				case 3:
					mnt = fmt.Sprintf("type=tmpfs,target=/mp%d/sub/t", i)
				}
				if s.chance(2) {
					fmt.Fprintf(&b, "RUN --mount=%s echo kept > /mp%d/out\n", mnt, i)
				} else {
					fmt.Fprintf(&b, "RUN --mount=%s true\n", mnt)
				}
			case 43:
				// tmpfs: an empty directory for the command whose content is discarded, over a
				// fresh path or one an earlier layer filled.
				opt := srcPick(s, []string{"", ",size=1m"})
				if s.chance(2) {
					fmt.Fprintf(&b, "RUN --mount=type=tmpfs,target=/tmp/t%d%s echo t > /tmp/t%d/f && cp /tmp/t%d/f /tout%d\n", i, opt, i, i, i)
				} else {
					fmt.Fprintf(&b, "RUN mkdir -p /td%d && echo keep > /td%d/k\n", i, i)
					fmt.Fprintf(&b, "RUN --mount=type=tmpfs,target=/td%d%s test ! -e /td%d/k && echo n > /td%d/n\n", i, opt, i, i)
				}
			case 44:
				// An ARG and an ENV of the same name, the later declaration wins, and the
				// dependency prepass has to resolve COPY --from paths the same way (mz1233). Only
				// the winning value names a path that exists, so resolving the other one fails.
				from := len(namedStages)
				if !last {
					from--
				}
				copyLine := fmt.Sprintf("COPY --from=%s /$CP%d/hostname /dest/envarg%d\n", srcPick(s, bases), i, i)
				dir := "etc"
				if from > 0 && s.chance(2) {
					copyLine = fmt.Sprintf("COPY --from=stage%d /$CP%d/artifact /dest/envarg%d\n", namedStages[s.intn(from)], i, i)
					dir = "stage"
				}
				if s.chance(2) {
					fmt.Fprintf(&b, "ARG CP%d=nope\nENV CP%d=%s\n%s", i, i, dir, copyLine)
				} else {
					fmt.Fprintf(&b, "ENV CP%d=nope\nARG CP%d=%s\n%s", i, i, dir, copyLine)
				}
			case 45:
				// A directory COPY onto a subdirectory that already exists gives it the source
				// mode (mz1258).
				fmt.Fprintf(&b, "RUN mkdir -p /sd%d/sub && chmod %s /sd%d/sub\n", i, srcPick(s, []string{"0700", "0755", "0777"}), i)
				from := len(namedStages)
				if !last {
					from--
				}
				switch {
				case dirName != "" && s.chance(2):
					fmt.Fprintf(&b, "COPY %s /sd%d/\n", dirName, i)
				case from > 0:
					fmt.Fprintf(&b, "COPY --from=stage%d /stage /sd%d/\n", namedStages[s.intn(from)], i)
				default:
					fmt.Fprintf(&b, "COPY %s /sd%d/sub/\n", srcPick(s, regulars), i)
				}
			case 46:
				// One path in several stages, deleted in some. A stage must not inherit another
				// stage's files and white them out (mz876, #1316).
				if s.chance(2) {
					fmt.Fprintf(&b, "RUN mkdir -p /xs/keep /xs/drop && touch /xs/keep/k /xs/drop/d && rm -rf /xs/drop\n")
				} else {
					fmt.Fprintf(&b, "RUN mkdir -p /xs/keep /xs/drop && touch /xs/keep/k /xs/drop/d\n")
				}
			case 47:
				// RUN --mount=type=bind,from=<stage|image>: the dependency prepass has to save
				// the mounted source for the later stage (#1280).
				from := len(namedStages)
				if !last {
					from--
				}
				if from == 0 {
					fmt.Fprintf(&b, "RUN --mount=type=bind,from=%s,source=/etc,target=/xb%d cat /xb%d/hostname > /xbind%d\n", srcPick(s, bases), i, i, i)
					break
				}
				src := fmt.Sprintf("stage%d", namedStages[s.intn(from)])
				switch s.intn(7) {
				case 0:
					fmt.Fprintf(&b, "RUN --mount=type=bind,from=%s,source=/stage/artifact,target=/xb%d cat /xb%d > /xbind%d\n", src, i, i, i)
				case 1:
					// A directory source keeps its mode and owner in the mount.
					fmt.Fprintf(&b, "RUN --mount=type=bind,from=%s,source=/stage,target=/xb%d stat -c '%%a %%u %%g %%n' /xb%d /xb%d/* > /xbind%d\n", src, i, i, i, i)
				case 2:
					// No source mounts the stage root, a relative source resolves from it.
					fmt.Fprintf(&b, "RUN --mount=type=bind,from=%s,target=/xb%d cat /xb%d/stage/artifact > /xbind%d\n", src, i, i, i)
				case 3:
					fmt.Fprintf(&b, "RUN --mount=type=bind,from=%s,source=stage/artifact,target=/xb%d cat /xb%d > /xbind%d\n", src, i, i, i)
				case 4:
					// Writes to an rw mount are discarded, in the image and in the source stage.
					fmt.Fprintf(&b, "RUN --mount=type=bind,from=%s,source=/stage,target=/xb%d,rw echo w > /xb%d/artifact && rm -rf /xb%d/sub && ls /xb%d > /xbind%d\n", src, i, i, i, i, i)
				case 5:
					fmt.Fprintf(&b, "RUN --mount=type=bind,from=%s,source=/stage/artifact,target=/xb%d/a --mount=type=bind,from=%s,source=/etc,target=/xb%d/e cat /xb%d/a /xb%d/e/hostname > /xbind%d\n", src, i, srcPick(s, bases), i, i, i, i)
				default:
					// A mount over a directory the stage has hides it only for the RUN.
					fmt.Fprintf(&b, "RUN mkdir -p /xo%d && echo keep > /xo%d/k\n", i, i)
					fmt.Fprintf(&b, "RUN --mount=type=bind,from=%s,source=/stage,target=/xo%d ls /xo%d > /xbind%d\n", src, i, i, i)
				}
			case 48:
				// Parameter expansion modifiers in instructions the builder expands itself.
				// MU is declared without a value, ME is empty and MS is set, the states that
				// "-" and ":-" tell apart. A --build-arg can set MU to empty.
				u, e, m := fmt.Sprintf("MU%d", i), fmt.Sprintf("ME%d", i), fmt.Sprintf("MS%d", i)
				fmt.Fprintf(&b, "ARG %s\nARG %s=\nARG %s=stage\n", u, e, m)
				if s.chance(3) {
					buildArgs = append(buildArgs, u+"=")
				}
				switch s.intn(5) {
				case 0:
					fmt.Fprintf(&b, "ENV MOD%d=\"${%s:-a}-${%s-b}-${%s:-c}-${%s-d}-${%s:+e}-${%s:+g}-${%s+f}\"\n", i, u, u, e, e, m, u, m)
				case 1:
					fmt.Fprintf(&b, "LABEL fuzz.mod%d=\"${%s#st}|${%s##*a}|${%s%%ge}|${%s%%%%a*}|${%s/ta/TA}|${%s//a/A}|${%s:?unset}\"\n", i, m, m, m, m, m, m, m)
				case 2:
					fmt.Fprintf(&b, "COPY %s /${%s:-dest}/${%s%%e}%d\n", srcPick(s, regulars), u, m, i)
				case 3:
					fmt.Fprintf(&b, "WORKDIR /w${%s#s}${%s:+x}%d\n", m, u, i)
				default:
					fmt.Fprintf(&b, "ENV LIT%d=\\$%s DOLLAR%d=a$ MIX%d=${%s}\\${%s}\n", i, m, i, i, m, m)
					// The destination expands to a literal $ that must not be expanded again.
					fmt.Fprintf(&b, "%s %s /lit%d/${LIT%d}\n", srcPick(s, []string{"COPY", "ADD"}), srcPick(s, regulars), i, i)
				}
			case 49:
				// "." and "./" as the destination resolve against WORKDIR.
				fmt.Fprintf(&b, "WORKDIR /cd%d\n", i)
				switch s.intn(5) {
				case 4:
					// Several URL sources into one directory.
					fmt.Fprintf(&b, "ADD %s %s ./\n", addURL, addArcURL)
				case 0:
					fmt.Fprintf(&b, "COPY %s .\n", srcPick(s, regulars))
				case 1:
					fmt.Fprintf(&b, "COPY %s ./\n", srcPick(s, regulars))
				case 2:
					fmt.Fprintf(&b, "ADD %s .\n", srcPick(s, regulars))
				default:
					fmt.Fprintf(&b, "COPY ctx* .\n")
				}
			case 50:
				// Heredoc forms beyond a plain RUN <<EOF.
				switch s.intn(7) {
				case 0:
					fmt.Fprintf(&b, "RUN <<-EOF\n\tmkdir -p /hc%d\n\techo chomp > /hc%d/out\n\tEOF\n", i, i)
				case 1:
					// A heredoc starting with a shebang runs as a script file.
					fmt.Fprintf(&b, "RUN <<EOF\n#!/bin/sh\nset -e\nmkdir -p /hs%d\necho shebang > /hs%d/out\nEOF\n", i, i)
				case 2:
					fmt.Fprintf(&b, "RUN cat <<EOF > /hi%d\nin-command %d\nEOF\n", i, i)
				case 3:
					fmt.Fprintf(&b, "RUN <<A%d cat > /hm%da && <<B%d cat > /hm%db\nfirst\nA%d\nsecond\nB%d\n", i, i, i, i, i, i)
				case 4:
					fmt.Fprintf(&b, "COPY <<A%d <<B%d /hcp%d/\nfirst\nA%d\nsecond\nB%d\n", i, i, i, i, i)
				case 5:
					// An unquoted COPY heredoc expands args, a quoted one keeps them.
					fmt.Fprintf(&b, "ARG HX%d=hx\nCOPY <<EOF /hx%d\n${HX%d:-d} $HX%d\nEOF\nCOPY <<'EOF' /hq%d\n$HX%d\nEOF\n", i, i, i, i, i, i)
				default:
					fmt.Fprintf(&b, "COPY --chmod=0755 <<-EOF /hcc%d\n\t#!/bin/sh\n\techo x\n\tEOF\n", i)
				}
			case 51:
				// ENV and LABEL forms: several pairs, quoting, legacy space syntax, and a pair
				// that references one set on the same line.
				switch s.intn(6) {
				case 0:
					fmt.Fprintf(&b, "ENV E1_%d=\"x y\" E2_%d=c\\ d E3_%d='q $HOME'\n", i, i, i)
				case 1:
					fmt.Fprintf(&b, "ENV EL%d legacy value %d\n", i, i)
				case 2:
					fmt.Fprintf(&b, "LABEL \"fuzz.q%d\"=\"x y\" fuzz.r%d=s\n", i, i)
				case 3:
					fmt.Fprintf(&b, "LABEL fuzz.legacy%d v w\n", i)
				case 4:
					fmt.Fprintf(&b, "MAINTAINER fuzz <fuzz@example.invalid>\n")
				default:
					fmt.Fprintf(&b, "ENV EA%d=a EB%d=${EA%d}b\n", i, i, i)
				}
			case 52:
				// Mount options: read-only spellings, rw writes that are discarded, a cache
				// gid without uid, a cache shared by id, and a required secret.
				f := srcPick(s, regulars)
				switch s.intn(5) {
				case 0:
					fmt.Fprintf(&b, "RUN --mount=type=bind,source=%s,target=/mro%d,%s cat /mro%d > /mroout%d\n", f, i, srcPick(s, []string{"ro", "readonly", "readonly=true", "rw=false", "readwrite=false"}), i, i)
				case 1:
					fmt.Fprintf(&b, "RUN --mount=type=bind,source=%s,target=/mrw%d,rw=true echo w >> /mrw%d && cat /mrw%d > /mrwout%d\n", f, i, i, i, i)
				case 2:
					fmt.Fprintf(&b, "RUN --mount=type=cache,target=/cg%d,gid=%s stat -c '%%g' /cg%d > /cgout%d\n", i, srcPick(s, uids), i, i)
				case 3:
					fmt.Fprintf(&b, "RUN --mount=type=cache,id=shared%d,target=/cs%da echo x > /cs%da/f\n", i, i, i)
					fmt.Fprintf(&b, "RUN --mount=type=cache,id=shared%d,target=/cs%db,sharing=locked cat /cs%db/f > /csout%d\n", i, i, i, i)
				default:
					usesSecret = true
					fmt.Fprintf(&b, "RUN --mount=type=secret,id=%s,%s wc -c < /run/secrets/%s > /sreq%d\n", secretID, srcPick(s, []string{"required", "required=true"}), secretID, i)
				}
			case 53:
				// HEALTHCHECK options, EXPOSE ranges and protocols, and STOPSIGNAL, USER and
				// EXPOSE through args.
				switch s.intn(8) {
				case 6:
					// a modifier in the group is expanded before the split on ':' (mz1386)
					fmt.Fprintf(&b, "USER root:${G%d:-0}\n", i)
				case 0:
					fmt.Fprintf(&b, "HEALTHCHECK --interval=30s --timeout=5s --start-period=1s --start-interval=2s --retries=3 CMD /bin/true\n")
				case 1:
					fmt.Fprintf(&b, "HEALTHCHECK --interval=1m30s CMD [\"/bin/true\"]\n")
				case 2:
					fmt.Fprintf(&b, "EXPOSE 8000-8010/tcp 53/udp 9000\n")
				case 3:
					fmt.Fprintf(&b, "ARG PORT%d=7000\nEXPOSE ${PORT%d}/udp $PORT%d\n", i, i, i)
				case 4:
					fmt.Fprintf(&b, "ARG SIG%d=SIGINT\nSTOPSIGNAL $SIG%d\n", i, i)
				case 5:
					fmt.Fprintf(&b, "ARG U%d=0\nUSER ${U%d}:${U%d:-0}\n", i, i, i)
				default:
					fmt.Fprintf(&b, "SHELL [\"/bin/sh\", \"-e\", \"-c\"]\n")
				}
			case 54:
				// Proxy build args are predefined and stay out of the image history.
				if !proxyArgs {
					proxyArgs = true
					buildArgs = append(buildArgs, "HTTP_PROXY=http://127.0.0.1:9", "no_proxy=example.invalid")
				}
				if s.chance(2) {
					fmt.Fprintf(&b, "ARG HTTP_PROXY\n")
				}
				fmt.Fprintf(&b, "RUN echo \"$HTTP_PROXY $no_proxy\" > /proxy%d\n", i)
			case 55:
				// A symlink that resolves to itself, directly or through its directory.
				switch s.intn(3) {
				case 0:
					fmt.Fprintf(&b, "RUN ln -s loop%d /loop%d\n", i, i)
				case 1:
					fmt.Fprintf(&b, "RUN mkdir -p /sl%d && ln -s self /sl%d/self\n", i, i)
				default:
					fmt.Fprintf(&b, "RUN mkdir -p /sl%d && ln -s /sl%d/self /sl%d/self\n", i, i, i)
				}
			case 56:
				// The image's layers are extracted by the copy itself, so their whiteouts have
				// to apply: /wo/gone and /wo/x are absent, /wo/opq holds only new.
				ref := fuzzWhiteoutBaseRef()
				if s.chance(2) {
					fmt.Fprintf(&b, "COPY --from=%s /wo /wo%d/\n", ref, i)
				} else {
					fmt.Fprintf(&b, "RUN --mount=type=bind,from=%s,source=/wo,target=/wm%d ls -AR /wm%d > /wmout%d\n", ref, i, i, i)
				}
			case 57:
				// An ARG whose name is a variable, read back as the COPY source.
				if s.chance(2) {
					fmt.Fprintf(&b, "ENV AN%d=an%d\nARG ${AN%d}=%s\nCOPY $an%d /argname%d/\n", i, i, i, srcPick(s, regulars), i, i)
					break
				}
				// An ENV whose name is a variable overrides the build argument it names.
				fmt.Fprintf(&b, "ARG EN%d=ev%d\nARG ev%d=old\nENV ${EN%d}=new\nRUN touch \"/envarg%d-$ev%d\"\n", i, i, i, i, i, i)
			case 58:
				// A uid without a passwd entry writes where it can. Without a group the
				// file's group comes from the user database, so it is 0.
				if s.chance(2) {
					fmt.Fprintf(&b, "USER 1001:1001\nRUN echo g > /tmp/ug%d\n", i)
				}
				fmt.Fprintf(&b, "USER 1001\nRUN echo u > /tmp/u%d\nUSER root\n", i)
			}
		}
	}

	// Flag variety, drawn from the same byte source. These are output-neutral for
	// the docker oracle (the final image should match docker regardless), except
	// --single-snapshot, which squashes layers; buildAndClassify relaxes the docker
	// layer-count comparison when it is present. All exercise flag-gated code and
	// config parsing that a fixed flag set never reaches.
	var flags []string
	switch s.intn(3) {
	case 1:
		flags = append(flags, "--snapshot-mode=redo")
	case 2:
		flags = append(flags, "--snapshot-mode=time")
	}
	if s.chance(4) {
		flags = append(flags, "--single-snapshot")
	}
	if s.chance(3) {
		flags = append(flags, "--compressed-caching=false")
	}
	// Push outputs written next to the build, never into the image. --digest-file stays
	// with digestFileOracle, which reads it back.
	if s.chance(4) {
		flags = append(flags, "--image-name-with-digest-file=/kaniko/name-digest", "--image-name-tag-with-digest-file=/kaniko/tag-digest")
	}
	var outputEnv []string
	if s.chance(4) {
		outputEnv = append(outputEnv, "BUILDER_OUTPUT=/kaniko")
	}
	// More output-neutral flags: the final image is unchanged, so all oracles stay
	// valid. --cache-run-layers toggles RUN-layer caching (cache-side), --use-new-run
	// selects the experimental snapshotless run implementation (RunV2).
	if s.chance(4) {
		flags = append(flags, "--cache-run-layers=false")
	}
	if s.chance(4) {
		flags = append(flags, "--use-new-run")
	}
	// --materialize forces the final filesystem to be unpacked even on a full cache hit,
	// and --cleanup wipes the working filesystem after the build. Both leave the built
	// image unchanged, so they belong in the output-neutral flag pool.
	if s.chance(4) {
		flags = append(flags, "--materialize")
	}
	if s.chance(4) {
		flags = append(flags, "--cleanup")
	}
	// Retry counts are output-neutral: nothing here fails transiently, so a higher bound
	// just leaves the retry loop unentered, but the flag parse and plumbing get covered.
	if s.chance(4) {
		flags = append(flags, "--push-retry="+srcPick(s, []string{"1", "2"}))
	}
	if s.chance(4) {
		flags = append(flags, "--image-download-retry="+srcPick(s, []string{"1", "2"}))
	}
	// --cache-ttl only ever gets a value long enough that nothing expires during a campaign.
	// A short TTL, like --no-push-cache, defeats the cache on purpose: the consume build then
	// finds nothing to reuse and rebuilds, and a rebuilt layer carries fresh timestamps. The
	// populate-versus-consume oracle compares byte-strict with no ignores, so it reports that
	// as a cache divergence, correctly but uselessly. Neither flag belongs in a pool the cache
	// oracle sees, so --no-push-cache is not drawn at all and the TTL stays long. Covering the
	// expiry branch needs a build whose output nothing compares.
	if s.chance(4) {
		flags = append(flags, "--cache-ttl="+srcPick(s, []string{"720h", "336h"}))
	}
	// Only safe when every remote source carries a checksum, else kaniko fails where docker builds.
	if s.chance(4) && !uncheckedRemote(b.String()) {
		flags = append(flags, "--require-add-checksum")
	}
	// Deprecated and now the default behaviour, so passing it must be a no-op.
	if s.chance(5) {
		flags = append(flags, "--skip-unused-stages")
	}
	// Only read under FF_KANIKO_PARALLEL_HASH. One worker is the serial order through the
	// pool, three splits the work unevenly.
	if s.chance(4) {
		flags = append(flags, "--snapshot-hash-workers="+srcPick(s, []string{"1", "3"}))
	}
	// Compression is tested only around caching. On an OCI base it changes the layer
	// media type (tar+zstd vs docker's tar+gzip), which diffoci flags as a descriptor
	// diff, so it must not touch the docker-compared fresh build. Applied to both sides
	// of the cache comparison, it exercises how cache layers are stored and read back.
	cacheCompression := ""
	switch s.intn(3) {
	case 1:
		cacheCompression = "zstd"
	case 2:
		cacheCompression = "gzip"
	}

	// --image-format forces the output manifest, config and layer media types to one vendor
	// instead of inheriting the base's. It is the only thing that reaches pkg/image's relabel
	// machinery (WithMediaType, relabelLayers, layerRelabeledImage), all of which is dead on
	// the inherit path. Deliberately not output-neutral: dockerWantsOCI reads the flag back
	// and has docker emit the same vendor, so the parity oracle compares like for like and
	// checks the relabelling against buildkit rather than only executing it.
	//
	// docker schema2 has no zstd layer media type and the executor refuses that combination,
	// so a zstd case can only be forced to oci.
	if s.chance(3) {
		formats := []string{"oci", "docker"}
		if cacheCompression == "zstd" {
			formats = []string{"oci"}
		}
		flags = append(flags, "--image-format="+srcPick(s, formats))
	}

	// Feature-flag search space: output-neutral FF_KANIKO_* toggles drawn from the byte
	// source and applied to every kaniko build of the case (fresh, cache, determinism,
	// warmer), so all oracles exercise them. They must not change the built image; a
	// divergence is a real bug. Only flags verified output-neutral versus docker go here,
	// so the docker-parity oracle stays valid. These are cache-focused, where the recent
	// bugs clustered (mz872/mz873/mz876). Add more as they are verified.
	// Each flag is drawn to on, off, or left at whatever KanikoEnv set, from a single
	// byte. Drawing both directions matters: envFlags are appended after KanikoEnv on the
	// executor's env, so an explicit =0 is the only way a case reaches the off path of a
	// flag the suite pins on.
	envFlags := outputEnv
	for _, ff := range []string{
		"FF_KANIKO_CACHE_PROBE_AFTER_MISS",            // after a miss, keep probing later layers
		"FF_KANIKO_ROLLING_CACHE_KEY",                 // recursive-hash composite cache key (mz873)
		"FF_KANIKO_SKIP_RELABEL_RECOMPRESS",           // relabel a converted layer without recompress; digest-asserted equal
		"FF_KANIKO_DISABLE_HTTP2",                     // registry transport over HTTP/1.1, image unaffected
		"FF_KANIKO_POOL_REGISTRY_CONNECTIONS",         // one connection pool per registry (mz961), transport-only
		"FF_KANIKO_SHARED_BASE_CACHE",                 // dedup base-image downloads across stages (mz936), image unaffected
		"FF_KANIKO_SKIP_CACHED_STAGES",                // squash fully cached stages after lookahead (mz334), final image unaffected
		"FF_KANIKO_CROSS_REPO_MOUNT",                  // mount a blob the registry already holds instead of uploading it (mz989)
		"FF_KANIKO_PATH_SCOPED_REGISTRY_AUTH",         // scope the registry token to the repository path, transport-only
		"FF_KANIKO_DEFER_CACHE_PUSH",                  // upload cache layers in the background, awaited before exit
		"FF_KANIKO_LAYER_HINTS",                       // log layer hints, image unaffected
		"FF_KANIKO_PEEK_ARCHIVE_HEADER",               // detect ADD archive compression from the header only
		"FF_KANIKO_PARALLEL_HASH",                     // hash snapshot files on a worker pool
		"FF_KANIKO_CACHE_HASH_BLAKE3",                 // fold COPY/ADD inputs into the cache key with blake3
		"FF_KANIKO_PLATFORM_CACHE_KEY",                // target platform in the cache key
		"FF_KANIKO_FORMAT_INDEPENDENT_CACHE_KEY",      // cache key ignores the manifest format
		"FF_KANIKO_DEPRECATE_LAYERLESS_CACHE_ENTRIES", // reject cache entries without a layer, none are written
		"FF_KANIKO_ISOLATE_CACHE_PUSH",                // digest files for the final image only
		"FF_KANIKO_CACHE_IMAGE_INDEX",                 // warmer and executor cache the base's index too
		"FF_KANIKO_IMAGE_STAGES",                      // a fully cached stage is used as an image, not unpacked
		"FF_KANIKO_NATIVE_COPY",                       // kaniko's own copy for stage files and bind mounts
		"FF_KANIKO_NATIVE_INIT",                       // kaniko reaps and forwards signals itself
		"FF_KANIKO_REPRODUCIBLE_PRESERVE_FORMAT",      // --reproducible keeps the format, both sides draw it alike
		"FF_KANIKO_PARALLEL_GUNZIP",                   // decompress gzip base layers ahead of extraction
		"FF_KANIKO_FAST_SECUREJOIN",                   // cross-check a faster extraction path, a mismatch fails the build
		"FF_KANIKO_NEW_RUN_DELETES",                   // --use-new-run skips the filesystem scan before the first RUN
		"FF_KANIKO_VERIFY_LAYER_DIGEST",               // read every layer to its end and check the digest
		"FF_KANIKO_CACHE_ADD_SOURCES",                 // cache ADD --checksum url sources in --cache-dir
		"FF_KANIKO_PROBE_CREDENTIALS",                 // use the first credential source the registry accepts
		"FF_KANIKO_RESUME_BLOB_DOWNLOADS",             // continue a dropped layer download with a Range request
		"FF_KANIKO_SCOPED_REGISTRY_CERTIFICATES",      // trust each --registry-certificate only for its registry
		"FF_KANIKO_REPRODUCIBLE_SKIP_BASE_REWRITE",    // --reproducible rewrites only the layers kaniko added
		"FF_KANIKO_REUSE_SNAPSHOT_LAYER",              // push the image's compressed layer to the cache too
		"FF_KANIKO_SHARED_LAYER_CACHE",                // a cached layer two stages share is stored under /kaniko/layers once
		"FF_KANIKO_SKIP_UNREAD_LAYER_CACHE",           // --compressed-caching keeps only layers something reads again
		"FF_KANIKO_SNAPSHOT_FILE_STATE",               // compare file metadata directly instead of hashing its text
		"FF_KANIKO_SNAPSHOT_SKIP_LINK_TARGETS",        // a changed symlink no longer drags its unchanged target into the layer
		"FF_KANIKO_REPRODUCIBLE_STREAM",               // --reproducible rewrites layers through files instead of memory
		"FF_KANIKO_SKIP_CACHED_SOURCES",               // no download of a COPY --from source that only cached steps read
	} {
		switch s.intn(4) {
		case 0:
			envFlags = append(envFlags, ff+"=0")
		case 1:
			envFlags = append(envFlags, ff+"=1")
		}
	}
	// For a scratch build, pin the empty-base output media type explicitly and test both
	// values. buildAndClassify reads this back to tell docker which media type to match.
	if scratch {
		v := "0"
		if scratchOCI {
			v = "1"
		}
		envFlags = append(envFlags, "FF_KANIKO_OCI_SCRATCH_BASE="+v)
	}

	// Sometimes build only up to an earlier named stage (--target), exercising stage
	// pruning. Passed to every kaniko build via kanikoFlags; the docker side gets it via
	// genResult.target. The target stage's base fixes the output media type.
	target := ""
	if len(namedStages) > 0 && s.chance(3) {
		target = fmt.Sprintf("stage%d", namedStages[s.intn(len(namedStages))])
		flags = append(flags, "--target="+target)
	}

	// Image labels: --label KEY=VALUE set on the config, passed to both tools so the parity
	// oracle checks kaniko writes the same labels docker does. Values reuse the build-arg
	// pool, which includes strings with '=' and dashes, stressing the SplitN key=value parse.
	var labels []string
	if s.chance(2) {
		n := 1 + s.intn(2)
		for i := 0; i < n; i++ {
			labels = append(labels, fmt.Sprintf("lbl%d=%s", i, argValue(s, argNames)))
		}
		for _, kv := range labels {
			flags = append(flags, "--label="+kv)
		}
	}

	// Image manifest annotations: --annotation KEY=VALUE, passed to both tools. Values are
	// kept simple (no embedded '=') so the check targets annotation propagation, not the
	// key=value parse the labels already stress.
	var annotations []string
	if s.chance(2) {
		n := 1 + s.intn(2)
		for i := 0; i < n; i++ {
			annotations = append(annotations, fmt.Sprintf("ann%d=%s", i, srcPick(s, []string{"v", "1.2.3", "a-b-c"})))
		}
		for _, kv := range annotations {
			flags = append(flags, "--annotation="+kv)
		}
	}

	// A case that uses a build secret gets the --secret flag on every kaniko build; the
	// docker side gets it via genResult.usesSecret. The value itself rides in KanikoEnv.
	if usesSecret {
		flags = append(flags, secretFlag)
	}

	// Route the cache oracle to the on-disk OCI-layout backend on a third of cases so the
	// LayoutCache read/write path is exercised alongside the registry backend. The backend
	// must not change output, so the populate-consume oracle is identical either way. Drawn
	// last so it does not perturb the byte positions the Dockerfile, target, and base
	// resolution depend on (a mid-stream draw shifts them and breaks the docker oracle).
	cacheLocal := s.chance(3)

	// Chaos flags: a random subset of internal FF_KANIKO_* toggles set on or off, for the
	// coverage-only chaos build (FUZZ_CHAOSFLAGS). Drawn last so it does not perturb the
	// byte positions the output-checked builds depend on.
	var chaosEnv []string
	for _, ff := range chaosFlags {
		if s.chance(2) {
			v := "0"
			if s.chance(2) {
				v = "1"
			}
			chaosEnv = append(chaosEnv, ff+"="+v)
		}
	}

	// Pin a subset of the symlink base's directories, at least one. Which combination of
	// paths a runtime mounts is what no fixture can enumerate, and each pinned path is one
	// more swap the build has to get right at once.
	var mounts []string
	if usesSwapBase {
		for _, t := range swapMountTargets {
			if s.chance(2) {
				mounts = append(mounts, t+"/lib.so")
			}
		}
		if len(mounts) == 0 {
			mounts = append(mounts, srcPick(s, swapMountTargets)+"/lib.so")
		}
	}

	cacheMode := s.intn(3)

	dockerfile, indirectArgs := argIndirection(s, b.String())
	dockerfile = lineSyntax(s, dockerfile)
	buildArgs = append(buildArgs, indirectArgs...)

	// --build-arg NAME takes the value from the environment, which may hold a value, an
	// empty value or nothing. Proxy args stay inline, in the environment they would
	// route the registry traffic. Drawn last so it does not perturb the byte positions
	// the Dockerfile depends on.
	for i, kv := range buildArgs {
		name, value, _ := strings.Cut(kv, "=")
		if !strings.Contains(strings.ToLower(name), "proxy") {
			// an empty base name only reaches docker rejecting unused stages kaniko skips
			d := s.intn(8)
			switch {
			case d == 0:
				envFlags = append(envFlags, name+"="+value)
				buildArgs[i] = name
			case d == 1 && name != baseArg:
				envFlags = append(envFlags, name+"=")
				buildArgs[i] = name
			case d == 2:
				buildArgs[i] = name
			case d == 3 && name != baseArg:
				buildArgs[i] = name + "="
			}
		}
		// Every kaniko build of the case gets the same args, the docker side gets them
		// through genResult.buildArgs.
		flags = append(flags, "--build-arg="+buildArgs[i])
	}

	return genResult{dockerfile: dockerfile, context: ctx, kanikoFlags: flags, buildArgs: buildArgs, argNames: argNames, envFlags: envFlags, cacheCompression: cacheCompression, cacheLocal: cacheLocal, cacheMode: cacheMode, target: target, labels: labels, annotations: annotations, usesSecret: usesSecret, chaosEnv: chaosEnv, mounts: mounts}
}

// argValue returns a build-arg value drawn from a pool biased toward strings that stress
// the composite cache key. The last case emits a value containing "-<name>=", the
// delimiter-overlap shape that made two distinct arg sets join to the same cache key in
// mz873, so the fuzzer exercises that surface rather than only benign values.
// argIndirection routes paths through args that every planning pass has to resolve the
// way the build does (mz1372). A stage gets FZS=stage, FZD=dest and the predefined
// TARGETOS and TARGETARCH from its own default, a global meta ARG, a --build-arg, or its
// parent stage, writes /stage/arch-$TARGETOS-$TARGETARCH, and some of its instructions
// spell /stage/ and /dest/ through them. The values are the literals they replace, so
// the case keeps its meaning.
var heredocStart = regexp.MustCompile(`<<-?['"]?([A-Za-z0-9_]+)`)

// lineSyntax varies how instructions are spelled without changing what they do: an
// escape directive, RUN lines continued over several lines, and comments and empty
// lines inside a continuation. The backtick escape only applies when no line uses a
// backslash, whose meaning it would change.
// uncheckedRemote reports a URL on a line without --checksum. An ARG that holds a URL counts,
// an ADD can name it through the variable.
func uncheckedRemote(dockerfile string) bool {
	for line := range strings.SplitSeq(dockerfile, "\n") {
		if strings.Contains(line, "://") && !strings.Contains(line, "--checksum") {
			return true
		}
	}
	return false
}

func lineSyntax(s *source, dockerfile string) string {
	esc := `\`
	var out []string
	if !strings.ContainsAny(dockerfile, "\\`") && s.chance(4) {
		esc = "`"
		out = append(out, "# escape=`")
	}
	if s.chance(4) {
		out = append(out, "# check=skip=all")
	}
	var pending []string
	for line := range strings.SplitSeq(strings.TrimRight(dockerfile, "\n"), "\n") {
		opens := heredocStart.FindAllStringSubmatch(line, -1)
		switch {
		case len(pending) > 0:
			if strings.TrimLeft(line, "\t") == pending[0] {
				pending = pending[1:]
			}
			opens = nil
		case len(opens) == 0 && strings.HasPrefix(line, "RUN ") && strings.Contains(line, " && ") && s.chance(3):
			sep := " " + esc + "\n"
			switch s.intn(3) {
			case 0:
				sep += "# continued\n"
			case 1:
				sep += "\n"
			}
			line = strings.Replace(line, " && ", sep+"    && ", 1)
		case len(opens) == 0 && s.chance(8):
			out = append(out, "# comment")
		}
		out = append(out, line)
		for _, m := range opens {
			pending = append(pending, m[1])
		}
	}
	return strings.Join(out, "\n") + "\n"
}

func argIndirection(s *source, dockerfile string) (string, []string) {
	scoped := map[string]bool{}
	var meta bool
	var buildArgs []string
	var out []string
	inScope := false
	archFile := false
	// Terminators of the open heredocs, in the order their bodies follow.
	var pending []string
	for line := range strings.SplitSeq(strings.TrimRight(dockerfile, "\n"), "\n") {
		fields := fromFields(line)
		opens := heredocStart.FindAllStringSubmatch(line, -1)
		switch {
		case len(pending) > 0:
			if strings.TrimLeft(line, "\t") == pending[0] {
				pending = pending[1:]
			}
			opens = nil
			out = append(out, line)
		case len(fields) > 0 && fields[0] == "FROM":
			out = append(out, line)
			name := ""
			if len(fields) == 4 {
				name = fields[3]
			}
			inScope = scoped[fields[1]]
			archFile = false
			switch {
			case inScope && s.chance(2):
				out = append(out, "ARG TARGETOS", "ARG TARGETARCH")
			case inScope:
			case s.chance(2):
				inScope = true
				out = append(out, "ARG TARGETOS", "ARG TARGETARCH")
				switch s.intn(3) {
				case 0:
					out = append(out, "ARG FZS=stage", "ARG FZD=dest")
				case 1:
					meta = true
					out = append(out, "ARG FZS", "ARG FZD")
				default:
					if len(buildArgs) == 0 {
						buildArgs = []string{"FZS=stage", "FZD=dest"}
					}
					out = append(out, "ARG FZS", "ARG FZD")
				}
			}
			scoped[name] = inScope
		case !inScope || len(fields) == 0:
			out = append(out, line)
		case !archFile && strings.HasPrefix(line, "RUN mkdir -p /stage/sub "):
			archFile = true
			out = append(out, line+" && cp /stage/artifact /stage/arch-$TARGETOS-$TARGETARCH")
		default:
			rewritable := len(opens) == 0 && !strings.ContainsAny(line, "'[") && slices.Contains([]string{"COPY", "ADD", "RUN", "WORKDIR", "VOLUME", "ENV", "LABEL"}, fields[0])
			if rewritable && s.chance(2) {
				if s.chance(2) && stageArchSource(line, scoped) {
					line = strings.Replace(line, "/stage/artifact", "/stage/arch-${TARGETOS}-${TARGETARCH}", 1)
				}
				line = strings.ReplaceAll(line, "/stage/", "/${FZS}/")
				line = strings.ReplaceAll(line, "/stage ", "/${FZS} ")
				line = strings.ReplaceAll(line, "/stage,", "/${FZS},")
				line = strings.ReplaceAll(line, "/dest/", "/${FZD}/")
			}
			out = append(out, line)
		}
		for _, m := range opens {
			pending = append(pending, m[1])
		}
	}
	if meta {
		out = append([]string{"ARG FZS=stage", "ARG FZD=dest"}, out...)
	}
	return strings.Join(out, "\n") + "\n", buildArgs
}

// stageArchSource reports whether line reads /stage/artifact from a stage that writes
// the arch file, named or by index.
func stageArchSource(line string, scoped map[string]bool) bool {
	if !strings.Contains(line, "/stage/artifact") {
		return false
	}
	for f := range strings.SplitSeq(strings.ReplaceAll(line, ",", " "), " ") {
		ref, ok := strings.CutPrefix(strings.TrimPrefix(f, "--"), "from=")
		if ok {
			if !strings.HasPrefix(ref, "stage") {
				ref = "stage" + ref
			}
			return scoped[ref]
		}
	}
	return false
}

func argValue(s *source, names []string) string {
	switch s.intn(6) {
	case 0:
		return "v"
	case 1:
		return "1.2.3"
	case 2:
		return "a-b-c"
	case 3:
		return "--opt=1"
	case 4:
		return "k=v"
	default:
		// A value that collides with another arg name in the joined composite cache key
		// (mz873). With no other names to borrow, fall back to a plain delimiter-heavy value.
		if len(names) == 0 {
			return "x-y=z"
		}
		return fmt.Sprintf("x-%s=z", srcPick(s, names))
	}
}
