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

package buildenv

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/sirupsen/logrus"
)

const (
	AnnotationCreated         = "org.opencontainers.image.created"
	AnnotationURL             = "org.opencontainers.image.url"
	AnnotationSource          = "org.opencontainers.image.source"
	AnnotationVersion         = "org.opencontainers.image.version"
	AnnotationRevision        = "org.opencontainers.image.revision"
	AnnotationBaseImageName   = "org.opencontainers.image.base.name"
	AnnotationBaseImageDigest = "org.opencontainers.image.base.digest"
)

type Source struct {
	URL      string
	Revision string
	Version  string
}

var errPathEscapesContext = errors.New("path escapes build context")

func GitSource(dir, cloneURL string) Source {
	return gitSource(dir, cloneURL, true)
}

func GitSourceUnconfined(dir, cloneURL string) Source {
	return gitSource(dir, cloneURL, false)
}

func gitSource(dir, cloneURL string, confine bool) Source {
	root, err := filepath.Abs(dir)
	if err != nil {
		logrus.Debugf("Not reading the source of the build context from git: %v", err)
		return Source{}
	}
	if confine {
		root, err = filepath.EvalSymlinks(root)
		if err != nil {
			logrus.Debugf("Not reading the source of the build context from git: %v", err)
			return Source{}
		}
	}
	gitDir, confineRoot, err := findGitDir(root, confine)
	if err != nil {
		logrus.Debugf("Not reading the source of the build context from git: %v", err)
		return Source{}
	}
	// a worktree keeps HEAD in its own git dir and the refs and config in the common one
	commonDir := gitDir
	_, lerr := os.Lstat(filepath.Join(gitDir, "commondir"))
	switch {
	case lerr == nil:
		commonDirFile, err := resolveGitPath(gitDir, gitDir, "commondir", confine)
		if err != nil {
			logrus.Warnf("Not reading the source of the build context from git, resolving commondir: %v", err)
			return Source{}
		}
		data, err := os.ReadFile(commonDirFile)
		if err != nil {
			logrus.Warnf("Not reading the source of the build context from git, reading commondir: %v", err)
			return Source{}
		}
		commonTarget := strings.TrimSpace(string(data))
		commonDir, err = resolveGitPath(confineRoot, gitDir, commonTarget, confine)
		if err != nil {
			logrus.Warnf("Not reading the source of the build context from git, resolving commondir target: %v", err)
			return Source{}
		}
	case !errors.Is(lerr, os.ErrNotExist):
		logrus.Warnf("Not reading the source of the build context from git, checking commondir: %v", lerr)
		return Source{}
	}
	head, err := checkedOutCommit(gitDir, commonDir, confine)
	if err != nil {
		logrus.Warnf("Not reading the source of the build context from git, resolving HEAD: %v", err)
		return Source{}
	}
	url := cloneURL
	if url == "" {
		url = originURL(commonDir, confine)
	}
	return Source{URL: withoutCredentials(url), Revision: head}
}

// The CI environment describes the pipeline, which is only the build context if the
// context is checked out at the pipeline's commit. A job can check out another commit,
// clone another repository or build in a submodule.
func ResolveSource(ci CI, git Source) Source {
	if ci.Forge == "" {
		return git
	}
	if git.Revision != "" && git.Revision != ci.Checkout.Revision {
		logrus.Warnf("The build context is checked out at %s, not at the pipeline's commit %s, annotating the checkout", git.Revision, ci.Checkout.Revision)
		return git
	}
	return ci.Checkout
}

// distribution/distribution spells Docker Hub docker.io, go-containerregistry index.docker.io
func QualifiedReference(ref string) string {
	parsed, err := name.ParseReference(ref, name.WeakValidation)
	if err != nil {
		return ref
	}
	qualified := parsed.Name()
	if parsed.Context().RegistryStr() == name.DefaultRegistry {
		qualified = "docker.io" + strings.TrimPrefix(qualified, name.DefaultRegistry)
	}
	return qualified
}

func Annotations(src Source) map[string]string {
	out := map[string]string{}
	if src.URL != "" {
		out[AnnotationSource] = src.URL
		out[AnnotationURL] = src.URL
	}
	if src.Revision != "" {
		out[AnnotationRevision] = src.Revision
	}
	if src.Version != "" {
		out[AnnotationVersion] = src.Version
	}
	return out
}

func withoutCredentials(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User = nil
	return u.String()
}

func originURL(commonDir string, confine bool) string {
	configPath, err := resolveGitPath(commonDir, commonDir, "config", confine)
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return ""
	}
	inOrigin := false
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inOrigin = line == `[remote "origin"]`
		} else if inOrigin {
			key, value, ok := strings.Cut(line, "=")
			if ok && strings.TrimSpace(key) == "url" {
				return scpToURL(strings.TrimSpace(value))
			}
		}
	}
	return ""
}

// git reads user@host:path as ssh when there is no scheme and no slash before the colon
func scpToURL(remote string) string {
	host, path, found := strings.Cut(remote, ":")
	if !found || strings.Contains(remote, "://") || strings.Contains(host, "/") {
		return remote
	}
	return "ssh://" + host + "/" + strings.TrimPrefix(path, "/")
}

func checkedOutCommit(gitDir, commonDir string, confine bool) (string, error) {
	headPath, err := resolveGitPath(gitDir, gitDir, "HEAD", confine)
	if err != nil {
		return "", fmt.Errorf("resolving HEAD: %w", err)
	}
	data, err := os.ReadFile(headPath)
	if err != nil {
		return "", err
	}
	head := strings.TrimSpace(string(data))
	ref, symbolic := strings.CutPrefix(head, "ref: ")
	if !symbolic {
		if confine && !isValidGitSHA(head) {
			return "", fmt.Errorf("invalid commit SHA in HEAD")
		}
		return head, nil
	}
	if confine && (filepath.IsAbs(ref) || !filepath.IsLocal(ref) || !strings.HasPrefix(filepath.Clean(ref), "refs/")) {
		return "", fmt.Errorf("invalid ref %q: %w", ref, errPathEscapesContext)
	}
	refPath, err := resolveGitPath(commonDir, commonDir, ref, confine)
	if err == nil {
		data, err = os.ReadFile(refPath)
		if err == nil {
			sha := strings.TrimSpace(string(data))
			if confine && !isValidGitSHA(sha) {
				return "", fmt.Errorf("invalid commit SHA in %s", ref)
			}
			return sha, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("resolving %s: %w", ref, err)
	}
	packedPath, err := resolveGitPath(commonDir, commonDir, "packed-refs", confine)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", ref, err)
	}
	packed, err := os.ReadFile(packedPath)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", ref, err)
	}
	for line := range strings.SplitSeq(string(packed), "\n") {
		sha, name, ok := strings.Cut(line, " ")
		if ok && name == ref {
			if confine && !isValidGitSHA(sha) {
				return "", fmt.Errorf("invalid commit SHA for %s in packed-refs", ref)
			}
			return sha, nil
		}
	}
	return "", fmt.Errorf("resolving %s: not found", ref)
}

// A .git inside contextRoot is untrusted context content, so gitdir: and commondir
// targets stay within contextRoot; an ancestor .git above contextRoot returns an empty
// confineRoot while HEAD, refs, packed-refs, and config remain confined to gitDir/commonDir.
func findGitDir(contextRoot string, confine bool) (gitDir, confineRoot string, err error) {
	dir := contextRoot
	for {
		dotGit := filepath.Join(dir, ".git")
		_, lerr := os.Lstat(dotGit)
		switch {
		case errors.Is(lerr, os.ErrNotExist):
			parent := filepath.Dir(dir)
			if parent == dir {
				return "", "", errors.New("not inside a git repository")
			}
			dir = parent
			continue
		case lerr != nil:
			return "", "", lerr
		}

		root := ""
		if confine && dir == contextRoot {
			root = contextRoot
		}
		resolvedDotGit, err := resolveGitPath(root, dir, ".git", confine)
		if err != nil {
			return "", "", err
		}
		fi, err := os.Stat(resolvedDotGit)
		if err != nil {
			return "", "", err
		}
		if fi.IsDir() {
			return resolvedDotGit, root, nil
		}
		data, err := os.ReadFile(resolvedDotGit)
		if err != nil {
			return "", "", err
		}
		target, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
		if !ok {
			return "", "", fmt.Errorf("%s is not a gitdir file", dotGit)
		}
		resolved, err := resolveGitPath(root, dir, target, confine)
		if err != nil {
			return "", "", fmt.Errorf("resolving gitdir %q: %w", target, err)
		}
		if confine {
			resolvedInfo, err := os.Stat(resolved)
			if err != nil {
				return "", "", err
			}
			if !resolvedInfo.IsDir() {
				return "", "", fmt.Errorf("gitdir %q is not a directory", target)
			}
		}
		return resolved, root, nil
	}
}

func resolveGitPath(root, base, target string, confine bool) (string, error) {
	if !confine {
		return resolve(base, target), nil
	}
	if root == "" {
		return filepath.EvalSymlinks(resolve(base, target))
	}
	return confinedPath(root, base, target)
}

func confinedPath(root, base, target string) (string, error) {
	if target == "" {
		return "", fmt.Errorf("empty path: %w", errPathEscapesContext)
	}
	candidate := resolve(base, target)
	rel, err := filepath.Rel(root, candidate)
	if err != nil || (rel != "." && !filepath.IsLocal(rel)) {
		return "", fmt.Errorf("%s: %w", target, errPathEscapesContext)
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", err
	}
	resolvedRel, err := filepath.Rel(root, resolved)
	if err != nil || (resolvedRel != "." && !filepath.IsLocal(resolvedRel)) {
		return "", fmt.Errorf("%s -> %s: %w", target, resolved, errPathEscapesContext)
	}
	return resolved, nil
}

func isValidGitSHA(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func resolve(base, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}
