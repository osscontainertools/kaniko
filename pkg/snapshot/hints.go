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
	"archive/tar"
	"cmp"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	units "github.com/docker/go-units"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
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
		SourceStage:     "leave it out of the copy and use RUN --mount=type=secret",
		SourceImage:     "leave it out of the copy and use RUN --mount=type=secret",
		SourceRun:       "use RUN --mount=type=secret or remove it in the same RUN",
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
	{hint.SnapshotCacheDir, "/opt/conda/pkgs/", true, cacheAdvice},
	{hint.SnapshotCacheDir, "/.nuget/packages/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.ivy2/cache/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.cache/coursier/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.ccache/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/.cache/bazel/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/node_modules/.cache/", false, cacheAdvice},
	{hint.SnapshotCacheDir, "/var/cache/zypp/", true, cacheAdvice},
	{hint.SnapshotCacheDir, "/var/cache/pacman/pkg/", true, cacheAdvice},
	{hint.SnapshotVCSDir, "/.git/", false, gitAdvice},
	{hint.SnapshotVCSDir, "/.hg/", false, vcsAdvice},
	{hint.SnapshotVCSDir, "/.svn/", false, vcsAdvice},
}

// The variables move a tool's cache, sub is the cache inside the directory they name.
var cacheEnvs = []struct {
	name string
	sub  string
}{
	{"PIP_CACHE_DIR", ""},
	{"UV_CACHE_DIR", ""},
	{"POETRY_CACHE_DIR", ""},
	{"GOCACHE", ""},
	{"GOMODCACHE", "cache"},
	{"NPM_CONFIG_CACHE", ""},
	{"npm_config_cache", ""},
	{"YARN_CACHE_FOLDER", ""},
	{"BUN_INSTALL_CACHE_DIR", ""},
	{"COMPOSER_CACHE_DIR", ""},
	{"CARGO_HOME", "registry"},
	{"CARGO_HOME", "git"},
	{"GRADLE_USER_HOME", "caches"},
}

func cacheEnvRules(env []string, workdir string) []pathRule {
	var rules []pathRule
	for _, c := range cacheEnvs {
		val := ""
		for _, kv := range env {
			k, v, ok := strings.Cut(kv, "=")
			if ok && k == c.name {
				val = v
			}
		}
		if val == "" {
			continue
		}
		if !filepath.IsAbs(val) {
			val = "/" + workdir + "/" + val
		}
		if c.sub != "" {
			val += "/" + c.sub
		}
		// Joining would clean `..` before a symlink in val is resolved.
		target := filepath.Clean(val)
		// The snapshot walk does not follow symlinks, it reports files under the link's target.
		dir, err := filepath.EvalSymlinks(val)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				logrus.Debugf("Resolving cache directory %s: %v", target, err)
			}
			dir = target
		}
		r := pathRule{hint.SnapshotCacheDir, dir + "/", true, cacheAdvice}
		known := func(d pathRule) bool { return matchDir(r.dir, &d) != "" }
		if dir == "/" || slices.ContainsFunc(pathRules, known) || slices.ContainsFunc(rules, known) {
			continue
		}
		fix := "use RUN --mount=type=cache,target=" + target + " or remove it in the same RUN"
		r.advice[SourceUnknown] = fix
		r.advice[SourceRun] = fix
		rules = append(rules, r)
	}
	return rules
}

var sensitivePaths = []string{
	"/.pypirc",
	"/.netrc",
	"/.aws/credentials",
	"/.git-credentials",
	"/.pgpass",
	"/.config/gcloud/application_default_credentials.json",
	"/.ssh/id_rsa",
	"/.ssh/id_ed25519",
	"/.ssh/id_ecdsa",
	"/.cargo/credentials.toml",
	"/.gem/credentials",
	"/.vault-token",
}

var sensitiveTokenPaths = []string{
	"/.npmrc",
	"/.yarnrc.yml",
	"/.docker/config.json",
	"/.kube/config",
	"/.m2/settings.xml",
	"/.composer/auth.json",
	"/.config/gh/hosts.yml",
}

const maxSensitiveFileBytes = 1 << 20

func isSensitiveFile(file string, source HintSource) bool {
	hasSuffix := func(p string) bool { return strings.HasSuffix(file, p) }
	always := false
	switch {
	case slices.ContainsFunc(sensitivePaths, hasSuffix):
		always = true
	case slices.ContainsFunc(sensitiveTokenPaths, hasSuffix):
	case source == SourceContext && strings.HasPrefix(filepath.Base(file), ".env"):
	default:
		return false
	}
	fi, err := os.Lstat(file)
	if err != nil {
		logrus.Debugf("Checking %s for hints: %v", file, err)
		return false
	}
	if !fi.Mode().IsRegular() || fi.Size() == 0 {
		return false
	}
	if always {
		return true
	}
	f, err := util.FSys.Open(file)
	if err != nil {
		logrus.Debugf("Reading %s for hints: %v", file, err)
		return false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSensitiveFileBytes))
	closeErr := f.Close()
	if closeErr != nil {
		logrus.Debugf("Closing %s for hints: %v", file, closeErr)
	}
	if err != nil {
		logrus.Debugf("Reading %s for hints: %v", file, err)
		return false
	}
	if hint.ContainsToken(string(data)) {
		return true
	}
	switch {
	case strings.HasSuffix(file, "/.docker/config.json"):
		return dockerConfigHasSecret(data)
	case strings.HasSuffix(file, "/.kube/config"):
		return kubeConfigHasSecret(data)
	default:
		return false
	}
}

func decodeBase64(s string) (string, error) {
	s = strings.TrimSpace(s)
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		b, err = base64.RawStdEncoding.DecodeString(s)
	}
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func dockerConfigHasSecret(data []byte) bool {
	var cfg struct {
		Auths map[string]struct {
			Auth          string `json:"auth"`
			Password      string `json:"password"`
			IdentityToken string `json:"identitytoken"`
			RegistryToken string `json:"registrytoken"`
		} `json:"auths"`
	}
	err := json.Unmarshal(data, &cfg)
	if err != nil {
		logrus.Debugf("Parsing docker config for hints: %v", err)
		return false
	}
	for _, entry := range cfg.Auths {
		if entry.Auth != "" {
			decoded, err := decodeBase64(entry.Auth)
			if err != nil {
				logrus.Debugf("Decoding docker auth for hints: %v", err)
			} else {
				_, pass, hasPass := strings.Cut(decoded, ":")
				if hint.ContainsToken(decoded) || (hasPass && hint.IsSecretValue(pass)) {
					return true
				}
			}
		}
		if slices.ContainsFunc([]string{entry.Password, entry.IdentityToken, entry.RegistryToken}, hint.IsSecretValue) {
			return true
		}
	}
	return false
}

var kubeFieldFormat = regexp.MustCompile(`(?:^|[{,\s])"?(client-key-data|token|password)"?\s*:\s*(?:"([^"\n]+)"|'([^'\n]+)'|([^\s#,\}\]]+))`)

func kubeConfigHasSecret(data []byte) bool {
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		for _, m := range kubeFieldFormat.FindAllStringSubmatch(line, -1) {
			key := m[1]
			val := cmp.Or(m[2], m[3], m[4])
			if key == "client-key-data" {
				decoded, err := decodeBase64(val)
				if err != nil {
					logrus.Debugf("Decoding kubeconfig %s for hints: %v", key, err)
				} else if hint.ContainsToken(decoded) {
					return true
				}
			} else if hint.IsSecretValue(val) {
				return true
			}
		}
	}
	return false
}

type ruleUsage struct {
	dirs  map[string]bool
	bytes int64
	files int
}

func ReportHints(files []string, source HintSource, from string, env []string, workdir string) {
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
	rules := append(slices.Clip(pathRules), cacheEnvRules(env, workdir)...)
	usage := make([]ruleUsage, len(rules))
	for _, file := range files {
		for i := range rules {
			r := &rules[i]
			dir := matchDir(file, r)
			if dir != "" {
				fi, err := os.Lstat(file)
				if err == nil && fi.Mode().IsRegular() {
					u := &usage[i]
					if u.dirs == nil {
						u.dirs = map[string]bool{}
					}
					u.dirs[dir] = true
					u.bytes += fi.Size()
					u.files++
				}
			}
		}
		if isSensitiveFile(file, source) {
			hint.Report(hint.SnapshotSensitiveFile, "%s, %s%s", file, origin, sensitiveAdvice[source])
		}
	}
	for i, u := range usage {
		if u.bytes > 0 {
			r := &rules[i]
			dirs := slices.Sorted(maps.Keys(u.dirs))
			where := dirs[0]
			if len(dirs) > 1 {
				common := filepath.Dir(dirs[0])
				for _, dir := range dirs[1:] {
					for common != "/" && !strings.HasPrefix(dir, common+"/") {
						common = filepath.Dir(common)
					}
				}
				where = fmt.Sprintf("%d %s directories in %s", len(dirs), strings.Trim(r.dir, "/"), common)
			}
			hint.Report(r.rule, "%s in %d files under %s, %s%s", units.HumanSize(float64(u.bytes)), u.files, where, origin, r.advice[source])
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

type LayerOrigin struct {
	Source HintSource
	From   string
	Line   int
}

var removedLaterAdvice = advice{
	SourceUnknown:   "remove %[1]s in the command that adds %[1]s",
	SourceContext:   "use RUN --mount=type=bind if only one RUN needs %[1]s, or exclude %[1]s in .dockerignore",
	SourceStage:     "use RUN --mount=type=bind,from=<stage> or remove %[1]s in that stage",
	SourceImage:     "use RUN --mount=type=bind,from=<image> instead of copying %[1]s",
	SourceRun:       "remove %[1]s in the same RUN",
	SourceRemoteAdd: "download %[1]s in the RUN that uses %[1]s",
}

var removedLaterArchiveAdvice = advice{
	SourceContext:   "use ADD to unpack %[1]s, or RUN --mount=type=bind",
	SourceRemoteAdd: "use ADD --unpack or download %[1]s in the RUN that uses %[1]s",
}

func ReportRemovedLater(removed map[string][]string, origins map[string]LayerOrigin) {
	tars := slices.SortedFunc(maps.Keys(removed), func(a, b string) int {
		return origins[a].Line - origins[b].Line
	})
	for _, tarPath := range tars {
		o, ok := origins[tarPath]
		if ok {
			wanted := map[string]string{}
			for _, file := range removed[tarPath] {
				wanted[strings.TrimLeft(strings.TrimPrefix(file, config.RootDir), "/")] = file
			}
			sniff := o.Source == SourceContext || o.Source == SourceRemoteAdd
			var size int64
			count := 0
			archives := 0
			common := ""
			first := ""
			f, err := os.Open(tarPath)
			if err != nil {
				logrus.Debugf("Reading layer %s for hints: %v", tarPath, err)
			} else {
				tr := tar.NewReader(f)
				for {
					hdr, err := tr.Next()
					if err != nil {
						if err != io.EOF {
							logrus.Debugf("Reading layer %s for hints: %v", tarPath, err)
						}
						break
					}
					file, found := wanted[hdr.Name]
					if found && hdr.Typeflag == tar.TypeReg {
						size += hdr.Size
						count++
						if sniff && util.IsTarArchive(tr) {
							archives++
						}
						if count == 1 {
							first = file
							common = filepath.Dir(file)
						} else {
							for common != "/" && !strings.HasPrefix(file, common+"/") {
								common = filepath.Dir(common)
							}
						}
					}
				}
				err = f.Close()
				if err != nil {
					logrus.Debugf("Closing layer %s for hints: %v", tarPath, err)
				}
			}
			if size > 0 {
				origin := originText(o)
				fix := removedLaterAdvice[o.Source]
				if archives == count && removedLaterArchiveAdvice[o.Source] != "" {
					fix = removedLaterArchiveAdvice[o.Source]
				}
				if count == 1 {
					hint.Report(hint.SnapshotRemovedLater, "%s in %s %s is deleted again and still takes space in the image, %s", units.HumanSize(float64(size)), first, origin, fmt.Sprintf(fix, "it"))
				} else {
					hint.Report(hint.SnapshotRemovedLater, "%s in %d files under %s %s are deleted again and still take space in the image, %s", units.HumanSize(float64(size)), count, common, origin, fmt.Sprintf(fix, "them"))
				}
			}
		}
	}
}

func originText(o LayerOrigin) string {
	origin := "added"
	switch o.Source {
	case SourceStage:
		origin = "copied from stage " + o.From
	case SourceImage:
		origin = "copied from image " + o.From
	case SourceRemoteAdd:
		origin = "downloaded"
	}
	if o.Line > 0 {
		origin += fmt.Sprintf(" on line %d", o.Line)
	}
	return origin
}

var metadataRewriteAdvice = advice{
	SourceUnknown:   "set ownership and permissions in the command that adds %[1]s",
	SourceContext:   "use COPY --chown and --chmod",
	SourceStage:     "use COPY --chown and --chmod",
	SourceImage:     "use COPY --chown and --chmod",
	SourceRun:       "set ownership and permissions in the RUN that creates %[1]s",
	SourceRemoteAdd: "use ADD --chown and --chmod",
}

var metadataRewritePartialAdvice = advice{
	SourceContext: "set the mode in the build context, or COPY %[1]s on its own with --chown and --chmod",
	SourceStage:   "set ownership and permissions in that stage, or COPY %[1]s on its own with --chown and --chmod",
	SourceImage:   "COPY %[1]s on its own with --chown and --chmod",
}

func ReportMetadataRewrite(rewritten map[string]Rewritten, origins map[string]LayerOrigin) {
	tars := slices.SortedFunc(maps.Keys(rewritten), func(a, b string) int {
		return origins[a].Line - origins[b].Line
	})
	for _, tarPath := range tars {
		o, ok := origins[tarPath]
		if ok {
			var size int64
			count := 0
			common := ""
			first := ""
			for _, file := range rewritten[tarPath].Files {
				fi, err := os.Lstat(file)
				if err == nil && fi.Mode().IsRegular() {
					size += fi.Size()
					count++
					if count == 1 {
						first = file
						common = filepath.Dir(file)
					} else {
						for common != "/" && !strings.HasPrefix(file, common+"/") {
							common = filepath.Dir(common)
						}
					}
				}
			}
			fix := metadataRewriteAdvice[o.Source]
			if !rewritten[tarPath].AllOfLayer && metadataRewritePartialAdvice[o.Source] != "" {
				fix = metadataRewritePartialAdvice[o.Source]
			}
			if count == 1 {
				hint.Report(hint.SnapshotMetadataRewrite, "%s in %s %s had its metadata (mode/owner) rewritten, %s", units.HumanSize(float64(size)), first, originText(o), fmt.Sprintf(fix, "it"))
			} else if count > 1 {
				hint.Report(hint.SnapshotMetadataRewrite, "%s in %d files under %s %s had their metadata (mode/owner) rewritten, %s", units.HumanSize(float64(size)), count, common, originText(o), fmt.Sprintf(fix, "them"))
			}
		}
	}
}

const (
	buildTimePyc = iota
	buildTimeGzip
	buildTimeLog
	buildTimeWgetHsts
	buildTimeCount
)

var buildTimeAdvice = [buildTimeCount]string{
	buildTimePyc:      "set ARG PYTHONDONTWRITEBYTECODE=1 and SOURCE_DATE_EPOCH=0",
	buildTimeGzip:     "compress with gzip -n",
	buildTimeLog:      "remove the log in the same RUN",
	buildTimeWgetHsts: "use wget --no-hsts or remove .wget-hsts in the same RUN",
}

// ReportNonReproducible hints at files of a RUN which record a time of this build.
func ReportNonReproducible(files []string, started time.Time) {
	var found [buildTimeCount]struct {
		first string
		count int
	}
	since := started.Unix()
	for _, file := range files {
		var kind int
		switch {
		case strings.HasSuffix(file, ".pyc"):
			kind = buildTimePyc
		case strings.HasSuffix(file, ".gz"), strings.HasSuffix(file, ".tgz"):
			kind = buildTimeGzip
		case file == "/var/log/dpkg.log", file == "/var/log/alternatives.log", file == "/var/log/apt/history.log", file == "/var/log/apt/term.log":
			kind = buildTimeLog
		case strings.HasSuffix(file, "/.wget-hsts"):
			kind = buildTimeWgetHsts
		default:
			continue
		}
		fi, err := fs.Lstat(util.FSys, file)
		if err != nil {
			logrus.Debugf("Checking %s for hints: %v", file, err)
			continue
		}
		if !fi.Mode().IsRegular() || fi.Size() == 0 || fi.ModTime().Unix() < since {
			continue
		}
		if kind == buildTimePyc || kind == buildTimeGzip {
			var header [12]byte
			f, err := util.FSys.Open(file)
			if err != nil {
				logrus.Debugf("Checking %s for hints: %v", file, err)
				continue
			}
			_, err = io.ReadFull(f, header[:])
			if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				logrus.Debugf("Checking %s for hints: %v", file, err)
			}
			err = f.Close()
			if err != nil {
				logrus.Debugf("Closing %s for hints: %v", file, err)
			}
			// A .pyc with zero flags holds the mtime of its source, gzip holds the mtime of its input.
			if kind == buildTimePyc && (header[2] != '\r' || header[3] != '\n' || binary.LittleEndian.Uint32(header[4:]) != 0 || int64(binary.LittleEndian.Uint32(header[8:])) < since) {
				continue
			}
			if kind == buildTimeGzip && (header[0] != 0x1f || header[1] != 0x8b || int64(binary.LittleEndian.Uint32(header[4:])) < since) {
				continue
			}
		}
		if found[kind].count == 0 {
			found[kind].first = file
		}
		found[kind].count++
	}
	for kind, f := range found {
		if f.count == 1 {
			hint.Report(hint.SnapshotNonReproducible, "%s records the build time, %s", f.first, buildTimeAdvice[kind])
		} else if f.count > 1 {
			hint.Report(hint.SnapshotNonReproducible, "%s and %d more record the build time, %s", f.first, f.count-1, buildTimeAdvice[kind])
		}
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
