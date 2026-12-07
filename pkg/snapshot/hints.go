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

package snapshot

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	units "github.com/docker/go-units"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/hint"
)

type HintSource int

const (
	SourceUnknown HintSource = iota
	SourceContext
	SourceStage
	SourceImage
	SourceRun
	SourceRemoteAdd // ADD from a remote URL: .dockerignore does not apply
	sourceCount
)

type advice [sourceCount]string

var (
	cacheAdvice = advice{
		SourceUnknown:   "use RUN --mount=type=cache or remove it in the same RUN",
		SourceContext:   "exclude it in .dockerignore",
		SourceStage:     "remove it in that stage or copy a narrower path",
		SourceImage:     "copy a narrower path",
		SourceRun:       "use RUN --mount=type=cache or remove it in the same RUN",
		SourceRemoteAdd: "fetch a narrower source or unpack only what you need",
	}
	apkAdvice = advice{
		SourceUnknown:   "use RUN --mount=type=cache,target=/etc/apk/cache or remove it in the same RUN",
		SourceContext:   "exclude it in .dockerignore",
		SourceStage:     "remove it in that stage or copy a narrower path",
		SourceImage:     "copy a narrower path",
		SourceRun:       "use RUN --mount=type=cache,target=/etc/apk/cache or remove it in the same RUN",
		SourceRemoteAdd: "fetch a narrower source or unpack only what you need",
	}
	gitAdvice = advice{
		SourceUnknown:   "exclude it in .dockerignore for COPY, use ADD <git url>, or git clone --depth 1 and remove it in the same RUN",
		SourceContext:   "exclude it in .dockerignore",
		SourceStage:     "remove it in that stage or copy a narrower path",
		SourceImage:     "copy a narrower path",
		SourceRun:       "use ADD <git url>, or git clone --depth 1 and remove it in the same RUN",
		SourceRemoteAdd: "fetch a narrower source or unpack only what you need",
	}
	vcsAdvice = advice{
		SourceUnknown:   "exclude it in .dockerignore for COPY or remove it in the same RUN",
		SourceContext:   "exclude it in .dockerignore",
		SourceStage:     "remove it in that stage or copy a narrower path",
		SourceImage:     "copy a narrower path",
		SourceRun:       "remove it in the same RUN",
		SourceRemoteAdd: "fetch a narrower source or unpack only what you need",
	}
	// buildOutputAdvice covers generated output and local junk that a cache mount
	// cannot keep out of the layer: the bytes only disappear if the same RUN
	// removes them or a separate stage builds them.
	buildOutputAdvice = advice{
		SourceUnknown:   "remove it before the layer is committed",
		SourceContext:   "exclude it in .dockerignore or copy a narrower path",
		SourceStage:     "remove it in that stage or copy a narrower path",
		SourceImage:     "copy a narrower path",
		SourceRun:       "remove it in the same RUN or build it in a separate stage",
		SourceRemoteAdd: "fetch a narrower source or unpack only what you need",
	}
)

// anchored rules match from the filesystem root, the others under any directory.
type pathRule struct {
	rule        hint.Rule
	dir         string
	anchored    bool
	advice      advice
	contextOnly bool
}

var pathRules = []pathRule{
	// Package and download caches: a cache mount keeps these out of the layer.
	{hint.SnapshotCacheDir, "/.cache/pip/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.cache/go-build/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.cache/yarn/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.npm/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.m2/repository/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.gradle/caches/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.cargo/registry/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/usr/local/cargo/registry/", true, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/var/cache/apt/archives/", true, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/var/lib/apt/lists/", true, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/var/cache/apk/", true, apkAdvice, false},
	{hint.SnapshotCacheDir, "/etc/apk/cache/", true, apkAdvice, false},
	{hint.SnapshotCacheDir, "/.cache/ty/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.mypy_cache/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.cache/uv/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.cache/pypoetry/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.cache/ms-playwright/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.pnpm-store/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.local/share/pnpm/store/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.bun/install/cache/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/go/pkg/mod/cache/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.cargo/git/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/var/cache/dnf/", true, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/var/cache/yum/", true, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.bundle/cache/", false, cacheAdvice, false},
	{hint.SnapshotCacheDir, "/.cache/composer/", false, cacheAdvice, false},
	// Generated output and local junk that a cache mount cannot remove.
	{hint.SnapshotCacheDir, "/target/", false, buildOutputAdvice, false},
	{hint.SnapshotCacheDir, "/__pycache__/", false, buildOutputAdvice, false},
	{hint.SnapshotCacheDir, "/.pytest_cache/", false, buildOutputAdvice, false},
	// Artifacts that are only a problem when copied from the build context:
	// they are legitimate in the final image when built in-image.
	{hint.SnapshotCacheDir, "/node_modules/", false, cacheAdvice, true},
	{hint.SnapshotCacheDir, "/.next/", false, cacheAdvice, true},
	{hint.SnapshotCacheDir, "/dist/", false, cacheAdvice, true},
	{hint.SnapshotCacheDir, "/build/", false, cacheAdvice, true},
	{hint.SnapshotCacheDir, "/.venv/", false, cacheAdvice, true},
	{hint.SnapshotCacheDir, "/venv/", false, cacheAdvice, true},
	{hint.SnapshotVCSDir, "/.git/", false, gitAdvice, false},
	{hint.SnapshotVCSDir, "/.hg/", false, vcsAdvice, false},
	{hint.SnapshotVCSDir, "/.svn/", false, vcsAdvice, false},
}

type dirUsage struct {
	rule  *pathRule
	bytes int64
	files int
}

func ReportHints(files []string, source HintSource, from string) {
	if !config.FF.LayerHints {
		return
	}
	origin := ""
	switch source {
	case SourceStage:
		origin = "copied from stage " + from + ", "
	case SourceImage:
		origin = "copied from image " + from + ", "
	case SourceRemoteAdd:
		origin = "added from a remote URL, "
	}
	usage := map[string]dirUsage{}
	for _, file := range files {
		for i := range pathRules {
			r := &pathRules[i]
			if r.contextOnly && source != SourceContext {
				continue
			}
			dir := matchDir(file, r)
			if dir != "" {
				fi, err := os.Lstat(file)
				if err == nil && fi.Mode().IsRegular() {
					u := usage[dir]
					u.rule = r
					u.bytes += fi.Size()
					u.files++
					usage[dir] = u
				}
			}
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(usage)) {
		u := usage[dir]
		if u.bytes > 0 {
			hint.Report(u.rule.rule, "%s in %d files under %s, %s%s", units.HumanSize(float64(u.bytes)), u.files, dir, origin, u.rule.advice[source])
		}
	}
}

var unchangedAdvice = advice{
	SourceContext:   "exclude them in .dockerignore or copy a narrower path",
	SourceStage:     "copy only what that stage changed",
	SourceImage:     "copy a narrower path",
	SourceRemoteAdd: "fetch a narrower source or unpack only what you need",
}

func ReportUnchanged(files []string, source HintSource, from string) {
	origin := ""
	switch source {
	case SourceStage:
		origin = "copied from stage " + from + " "
	case SourceImage:
		origin = "copied from image " + from + " "
	}
	var bytes int64
	count := 0
	common := ""
	for _, file := range files {
		fi, err := os.Lstat(file)
		if err == nil && fi.Mode().IsRegular() {
			bytes += fi.Size()
			count++
			if count == 1 {
				common = filepath.Dir(file)
			} else {
				for common != "/" && !strings.HasPrefix(file, common+"/") {
					common = filepath.Dir(common)
				}
			}
		}
	}
	if bytes > 0 {
		hint.Report(hint.SnapshotUnchanged, "%s in %d files under %s %sare identical to the files already there, %s", units.HumanSize(float64(bytes)), count, common, origin, unchangedAdvice[source])
	}
}

func matchDir(file string, r *pathRule) string {
	if r.anchored {
		if strings.HasPrefix(file, r.dir) {
			return strings.TrimSuffix(r.dir, "/")
		}
		return ""
	}
	i := strings.Index(file, r.dir)
	if i < 0 {
		return ""
	}
	return file[:i+len(r.dir)-1]
}
