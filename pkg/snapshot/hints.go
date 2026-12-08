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
	"fmt"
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
	SourceRemoteAdd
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
	buildOutputAdvice = advice{
		SourceUnknown:   "remove it in the same RUN or build it in a separate stage",
		SourceContext:   "exclude it in .dockerignore or copy a narrower path",
		SourceStage:     "remove it in that stage or copy a narrower path",
		SourceImage:     "copy a narrower path",
		SourceRun:       "remove it in the same RUN or build it in a separate stage",
		SourceRemoteAdd: "fetch a narrower source or unpack only what you need",
	}
	pycacheAdvice = advice{
		SourceUnknown:   "set ARG PYTHONDONTWRITEBYTECODE=1",
		SourceContext:   "exclude it in .dockerignore",
		SourceStage:     "set ARG PYTHONDONTWRITEBYTECODE=1 in that stage",
		SourceImage:     "copy a narrower path",
		SourceRun:       "set ARG PYTHONDONTWRITEBYTECODE=1",
		SourceRemoteAdd: "fetch a narrower source or unpack only what you need",
	}
	sensitiveAdvice = advice{
		SourceUnknown:   "use RUN --mount=type=secret or remove it in the same RUN",
		SourceContext:   "exclude it in .dockerignore or provide it with RUN --mount=type=secret",
		SourceStage:     "don't copy it from that stage or remove it in that stage",
		SourceImage:     "copy a narrower path",
		SourceRun:       "use RUN --mount=type=secret and remove it in the same RUN",
		SourceRemoteAdd: "fetch a narrower source or unpack only what you need",
	}
)

// anchored rules match from the filesystem root, the others under any directory.
type pathRule struct {
	rule     hint.Rule
	dir      string
	anchored bool
	advice   advice
}

var pathRules = []pathRule{
	{hint.SnapshotCacheDir, "/.cache/pip/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.cache/go-build/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.cache/yarn/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.npm/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.m2/repository/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.gradle/caches/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.cargo/registry/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/usr/local/cargo/registry/", true, cacheAdvice},
	{hint.SnapshotCacheDir, "/var/cache/apt/archives/", true, cacheAdvice},
	{hint.SnapshotCacheDir, "/var/lib/apt/lists/", true, cacheAdvice},
	{hint.SnapshotCacheDir, "/var/cache/apk/", true, apkAdvice},
	{hint.SnapshotCacheDir, "/etc/apk/cache/", true, apkAdvice},
	{hint.SnapshotCacheDir, "/.cache/ty/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.mypy_cache/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.cache/uv/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.cache/pypoetry/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.cache/ms-playwright/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.pnpm-store/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.local/share/pnpm/store/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.bun/install/cache/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/go/pkg/mod/cache/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.cargo/git/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/var/cache/dnf/", true, cacheAdvice},
	{hint.SnapshotCacheDir, "/var/cache/yum/", true, cacheAdvice},
	{hint.SnapshotCacheDir, "/.bundle/cache/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.cache/composer/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/__pycache__/", false, pycacheAdvice},
	{hint.SnapshotCacheDir, "/.pytest_cache/", false, buildOutputAdvice},
	{hint.SnapshotVCSDir, "/.git/", false, gitAdvice},
	{hint.SnapshotVCSDir, "/.hg/", false, vcsAdvice},
	{hint.SnapshotVCSDir, "/.svn/", false, vcsAdvice},
}

// sensitivePaths are suffix-matched against files added by a command.
// Detection is name-based; file contents are never read.
var sensitivePaths = []string{
	"/.npmrc",
	"/.pypirc",
	"/.netrc",
	"/.aws/credentials",
	"/.docker/config.json",
	"/.git-credentials",
	"/.pgpass",
	"/.kube/config",
	"/.config/gcloud/application_default_credentials.json",
	"/.ssh/id_rsa",
	"/.ssh/id_ed25519",
	"/.ssh/id_ecdsa",
	"/.cargo/credentials.toml",
	"/.gem/credentials",
}

type ruleUsage struct {
	dirs  map[string]bool
	bytes int64
	files int
}

func addUsage(u *ruleUsage, key string, size int64) {
	if u.dirs == nil {
		u.dirs = map[string]bool{}
	}
	u.dirs[key] = true
	u.bytes += size
	u.files++
}

func usageWhere(u *ruleUsage, label, kind string) string {
	dirs := slices.Sorted(maps.Keys(u.dirs))
	where := dirs[0]
	if len(dirs) > 1 {
		common := filepath.Dir(dirs[0])
		for _, dir := range dirs[1:] {
			for common != "/" && !strings.HasPrefix(dir, common+"/") {
				common = filepath.Dir(common)
			}
		}
		where = fmt.Sprintf("%d %s %s in %s", len(dirs), label, kind, common)
	}
	return where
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
	usage := make([]ruleUsage, len(pathRules))
	sensitiveUsage := make([]ruleUsage, len(sensitivePaths))
	seenSensitive := map[string]struct{}{}
	for _, file := range files {
		for i := range pathRules {
			r := &pathRules[i]
			dir := matchDir(file, r)
			if dir != "" {
				fi, err := os.Lstat(file)
				if err == nil && fi.Mode().IsRegular() {
					addUsage(&usage[i], dir, fi.Size())
				}
			}
		}
		if _, seen := seenSensitive[file]; seen {
			continue
		}
		for i, sensitivePath := range sensitivePaths {
			if !strings.HasSuffix(file, sensitivePath) {
				continue
			}
			fi, err := os.Lstat(file)
			if err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
				addUsage(&sensitiveUsage[i], file, fi.Size())
				seenSensitive[file] = struct{}{}
			}
			break
		}
	}
	for i, u := range usage {
		if u.bytes > 0 {
			r := &pathRules[i]
			hint.Report(r.rule, "%s in %d files under %s, %s%s", units.HumanSize(float64(u.bytes)), u.files, usageWhere(&u, strings.Trim(r.dir, "/"), "directories"), origin, r.advice[source])
		}
	}
	for i, u := range sensitiveUsage {
		if u.bytes > 0 {
			hint.Report(hint.SnapshotSensitiveFile, "%s in %d files under %s, %s%s", units.HumanSize(float64(u.bytes)), u.files, usageWhere(&u, strings.Trim(sensitivePaths[i], "/"), "files"), origin, sensitiveAdvice[source])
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
	case SourceRemoteAdd:
		origin = "added from a remote URL "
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
