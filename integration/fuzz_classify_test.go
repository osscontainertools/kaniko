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
	"regexp"
	"strings"
)

// knownDivergence recognizes one class of docker-versus-kaniko diff that is
// already understood. A diff row that matches a known class is counted, not
// reported. A row that matches nothing is novel and is the output we care about.
// This is the shape-matcher generalization of the per-file diffArgsMap in images.go.
type knownDivergence struct {
	name  string
	why   string
	flag  string // the FF_KANIKO_* that switches kaniko to buildkit behaviour, or "" if none yet
	match func(row string) bool
}

// Generated instructions whose divergence is already filed write to a distinctive path
// prefix, so a diff row can be attributed to the instruction that produced it rather than
// matched by shape. That keeps the suppression narrow: an unrelated bug touching some other
// path still reports, even in a case that also used one of these instructions.
var (
	// the existing directory, or the symlink p to the directory t
	copyLinkIntoDir = regexp.MustCompile(`\blkdir[0-9]+/|\blk[0-9]+/[pt]\b`)
	// a directory the --link shape writes under, its owner rows only
	copyLinkParentOwner = regexp.MustCompile(`\blk(s|[0-9]+)/(\S*/)?\s+(Uid|Gid) `)
	// a directory under the --parents shape, its mode row only
	copyParentsDirMode = regexp.MustCompile(`^File\s+parents[0-9]+/\S*/\s+Mode `)
	// the file the uid-only USER shape writes, its group row only
	userUIDWithoutGroup = regexp.MustCompile(`^File\s+tmp/u[0-9]+\s+Gid `)
	// a context file under the ARG-name shape's destination
	argNameExpanded = regexp.MustCompile(`^File\s+argname[0-9]+/.* only appears in input 0`)
	// a path under the relative WorkingDir of the relwd base
	relativeBaseWorkdir = regexp.MustCompile(`^File\s+relwd(/.*)? only appears in input [01]`)
	// the stage symlink a --chown COPY of /stage carries, its owner rows only
	chownSymlinkOwner = regexp.MustCompile(`^File\s+\S+/alink\s+(Uid|Gid) `)
	// the fifo of a fifo stage, missing on the kaniko side
	extractedFifo = regexp.MustCompile(`^File\s+\S*/fifo(-[0-9]+)?\s+only appears in input 0`)
	// a runtime path of the executor under a copied stage root
	stageRootRuntimePath = regexp.MustCompile(`^File\s+(ex|sd)[0-9]+/(\.dockerenv|dev|proc|sys|var/run|etc/(hostname|hosts|mtab|resolv\.conf|nsswitch\.conf))(/\S*)? only appears`)
	// the same paths as a layer entry, which the bake oracle compares
	stageRootRuntimeLayerEntry = regexp.MustCompile(`^Layer\s+\S+\s+name "(ex|sd)[0-9]+/(\.dockerenv|dev|proc|sys|var/run|etc/(hostname|hosts|mtab|resolv\.conf|nsswitch\.conf))(/\S*)?" only appears`)
	layerLengthMismatch        = regexp.MustCompile(`^Layer\s+\S+\s+length mismatch`)
	// any layer entry under the mount-target shape
	mountTargetLayerEntry = regexp.MustCompile(`^Layer\s+\S+\s+name "mp[0-9]+/`)
	// the parent directories of that shape's mount target, never the target or its content
	mountTargetParentLayerEntry = regexp.MustCompile(`^Layer\s+\S+\s+name "mp[0-9]+/(sub/)?" only appears in input [01]`)
)

// dockerKnownDivergences are the classes observed on the docker oracle. The cache
// oracle passes no allowlist, so any cache diff is treated as novel.
var dockerKnownDivergences = []knownDivergence{
	{
		name: "copy-link-into-existing-dir",
		why:  "mz1178: COPY --link to a destination without a trailing slash copies into a directory an earlier layer made, also through a symlink to it, where buildkit replaces the directory with the file. With --chmod buildkit writes through the symlink instead",
		flag: "FF_KANIKO_COPY_LINK",
		match: func(row string) bool {
			return copyLinkIntoDir.MatchString(row)
		},
	},
	{
		name: "copy-link-chown-existing-parent",
		why:  "mz1214: COPY --link --chown keeps the owner of a parent directory an earlier layer made, where buildkit's link layer carries the parent with the --chown owner",
		flag: "",
		match: func(row string) bool {
			return copyLinkParentOwner.MatchString(row)
		},
	},
	{
		name: "copy-parents-dir-mode",
		why:  "mz1639: COPY --parents creates the kept parent directories as 755 where docker keeps their source mode",
		flag: "",
		match: func(row string) bool {
			return copyParentsDirMode.MatchString(row)
		},
	},
	{
		name: "user-uid-without-group",
		why:  "mz1641: USER with a uid without passwd entry runs with the uid as gid, docker with gid 0",
		flag: "",
		match: func(row string) bool {
			return userUIDWithoutGroup.MatchString(row)
		},
	},
	{
		name: "arg-name-expanded",
		why:  "mz1642: ARG expands variables in its name, docker keeps it and the COPY takes the whole context",
		flag: "",
		match: func(row string) bool {
			return argNameExpanded.MatchString(row)
		},
	},
	{
		name: "copy-chown-symlink-owner",
		why:  "mz1647: COPY --chown leaves symlinks owned by root, docker applies the owner to them",
		flag: "",
		match: func(row string) bool {
			return chownSymlinkOwner.MatchString(row)
		},
	},
	{
		name: "extract-drops-fifo",
		why:  "mz1648: extracting a layer skips fifo entries, so a stage rebuilt from another stage's image loses its fifo",
		flag: "",
		match: func(row string) bool {
			return extractedFifo.MatchString(row)
		},
	},
	{
		name: "relative-base-workdir",
		why:  "a base image with a relative WorkingDir: kaniko resolves it against /, buildkit nests a relative WORKDIR under it (accepted, see test_issue_mz725 in images.go)",
		flag: "",
		match: func(row string) bool {
			return relativeBaseWorkdir.MatchString(row)
		},
	},
	{
		name: "save-stage-root-runtime-paths",
		why:  "mz1387: COPY --from=<stage> / saves the live root, which drops the executor's mount points and keeps its /.dockerenv and /etc/nsswitch.conf",
		flag: "",
		match: func(row string) bool {
			return stageRootRuntimePath.MatchString(row)
		},
	},
	{
		name: "history-metadata-instructions",
		why:  "kaniko omits history rows for metadata-only instructions (ENV, LABEL, ...) that docker records with empty_layer=true, and formats created_by differently (\"RUN mkdir\" vs buildkit's \"RUN /bin/sh -c mkdir # buildkit\"), so the history arrays differ in length and content",
		flag: "",
		match: func(row string) bool {
			// Both the array-level "History: length mismatch" row and the
			// per-index "History[N]" rows are the same class.
			return strings.HasPrefix(row, "Cfg") && strings.Contains(row, "History")
		},
	},
	{
		name: "copy-symlink-dereference",
		why:  "COPY of a symlink source: kaniko preserves the symlink, docker dereferences it, so the copied entry differs by Linkname (diffArgsMap copy_symlink, kaniko considered correct)",
		flag: "",
		match: func(row string) bool {
			return strings.HasPrefix(row, "File") && strings.Contains(row, "Linkname")
		},
	},
	{
		name: "noop-run-unchanged-dir-layer",
		why:  "when a RUN makes no net filesystem change, docker emits an empty layer but kaniko includes the unchanged parent directory, so layer contents and count diverge (mz595)",
		flag: "",
		match: func(row string) bool {
			return strings.HasPrefix(row, "Layer") && !mountTargetLayerEntry.MatchString(row) && (strings.Contains(row, "length mismatch") || strings.Contains(row, "only appears in input"))
		},
	},
	{
		name: "mount-target-touches-parent",
		why:  "creating a mount target touches the mtime of its existing parent directories, and docker and kaniko each keep a different set of them in the layer (diffArgsMap mz1666)",
		flag: "",
		match: func(row string) bool {
			return mountTargetParentLayerEntry.MatchString(row)
		},
	},
}

// knownBuildFailures recognize a kaniko build failure (kaniko fails, docker builds)
// that is already understood, matched against kaniko's output rather than a diff row.
// A failure matching none of these is reported as a build-outcome divergence.
var knownBuildFailures = []knownDivergence{
	{
		name: "dangling-symlink-dest-resolution",
		why:  "COPY of a symlink whose target is absent leaves a dangling symlink; a later COPY resolving its destination through that symlink fails in kaniko (lstat ... no such file) while docker builds",
		flag: "",
		match: func(out string) bool {
			return strings.Contains(out, "resolving dest symlink: failed to eval symlinks")
		},
	},
	{
		name: "chown-named-owner-no-passwd-db",
		why:  "mz897: COPY/ADD --chown with a named user or group on a base with no /etc/passwd or /etc/group (scratch) fails; kaniko parses the name as a numeric id and errors while docker resolves it",
		flag: "",
		match: func(out string) bool {
			return strings.Contains(out, "getting user group from chown")
		},
	},
	{
		name: "workdir-named-user-no-passwd-db",
		why:  "mz1173: WORKDIR after USER with a name fails on a scratch base, the same lookup as mz897 reached from WORKDIR",
		flag: "",
		match: func(out string) bool {
			return strings.Contains(out, "is not a uid and does not exist on the system")
		},
	},
	{
		name: "copy-relative-dest-relative-workdir",
		why:  "mz1645: COPY to a relative destination on a base with a relative WorkingDir fails, the joined destination stays relative",
		flag: "",
		match: func(out string) bool {
			return strings.Contains(out, "resolving dest symlink: dest path must be abs")
		},
	},
	{
		name: "cached-layer-drops-fifo",
		why:  "mz1648: a cached layer is extracted without its fifo, so a later COPY --from of it finds nothing",
		flag: "",
		match: func(out string) bool {
			return strings.Contains(out, "lstat /kaniko/deps/") && strings.Contains(out, "/fifo: no such file or directory")
		},
	},
	{
		name: "save-stage-root-proc",
		why:  "mz1387: RUN --mount=type=bind,from=<stage> without source saves the stage root, and the copy walks into /proc",
		flag: "",
		match: func(out string) bool {
			return strings.Contains(out, "could not save file") && strings.Contains(out, "/proc")
		},
	},
	{
		name: "rm-symlink-behind-symlink-busy",
		why:  "mz1369: removing a base image symlink that a runtime mount reaches through a second symlink hits the busy mount",
		flag: "FF_KANIKO_PRESERVE_MOUNTED_SYMLINKS",
		match: func(out string) bool {
			// busybox and coreutils word EBUSY differently
			return strings.Contains(out, "can't remove '/opt/") && strings.Contains(out, "esource busy")
		},
	},
}

// knownCrashes recognize a kaniko crash or assertion that is already filed and would
// otherwise flood a campaign, matched against the crash line followed by the case's
// Dockerfile and flags. A crash matching one of
// these is counted, not reported, so novel crashes still surface. Remove an entry once
// its issue is fixed so the fuzzer guards against regressions again.
var knownCrashes = []knownDivergence{
	{
		name: "cache-lookahead-align-history",
		why:  "mz1646: with FF_KANIKO_ALIGN_HISTORY the build keys a misaligned base by its aligned digest, the lookahead precompute by the original",
		flag: "",
		match: func(crash string) bool {
			return strings.Contains(crash, "executor.build.cache-lookahead") && strings.Contains(crash, "test-issue-mz1469")
		},
	},
}

// knownWarmerGaps recognize an image the executor pulls and the warmer does not warm that
// is already understood, matched against a warmerPlanOracle row. Remove an entry once its
// fix is on main so the fuzzer guards the regression.
var knownWarmerGaps = []knownDivergence{}

// onlyStageRootRuntime reports a layer diff made only of mz1387's runtime paths under a copied
// stage root, which the executor's environment decides, plus the length mismatch they cause.
func onlyStageRootRuntime(rows []string) bool {
	runtime := false
	for _, row := range rows {
		switch {
		case stageRootRuntimeLayerEntry.MatchString(row):
			runtime = true
		case layerLengthMismatch.MatchString(row):
		default:
			return false
		}
	}
	return runtime
}

// knownCrashName returns the class name if the crash line matches a known filed crash,
// else "". Used to count-not-report crashes that are already understood.
func knownCrashName(crash string) string {
	for _, kc := range knownCrashes {
		if kc.match(crash) {
			return kc.name
		}
	}
	return ""
}

// allKnownClasses is every known class, for reporting the campaign baseline.
func allKnownClasses() []knownDivergence {
	classes := append([]knownDivergence{}, dockerKnownDivergences...)
	classes = append(classes, knownBuildFailures...)
	classes = append(classes, knownCrashes...)
	return append(classes, knownWarmerGaps...)
}

// diffTypes are the leading tokens diffoci uses for a diff row. A line starting
// with one of these, after the table header, is a real diff and not a log line.
var diffTypes = map[string]struct{}{
	"Desc": {}, "Cfg": {}, "Layer": {}, "File": {}, "Dir": {}, "Symlink": {}, "Mode": {}, "Whiteout": {},
}

// diffRows extracts the diff rows from diffoci output, dropping the leading pull
// and load log lines and the table header.
func diffRows(out string) []string {
	var rows []string
	seenHeader := false
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "TYPE" {
			seenHeader = true
			continue
		}
		if !seenHeader {
			continue
		}
		if _, ok := diffTypes[fields[0]]; ok {
			rows = append(rows, line)
		}
	}
	return rows
}

// classification splits a diff into counts of known classes and the rows that
// match no known class.
type classification struct {
	known map[string]int
	novel []string
}

func classify(out string, allowlist []knownDivergence) classification {
	return classifyRows(diffRows(out), allowlist)
}

func classifyRows(rows []string, allowlist []knownDivergence) classification {
	c := classification{known: map[string]int{}}
	for _, row := range rows {
		matched := false
		for _, kd := range allowlist {
			if kd.match(row) {
				c.known[kd.name]++
				matched = true
				break
			}
		}
		if !matched {
			c.novel = append(c.novel, row)
		}
	}
	return c
}
