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

package util

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/frontend/dockerfile/shell"
	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/sirupsen/logrus"
	mode "github.com/tonistiigi/dchapes-mode"
)

// for testing
var (
	getUIDAndGIDFunc = getUIDAndGID
)

const (
	pathSeparator = "/"
)

// ResolveEnvironmentReplacementList resolves a list of values by calling resolveEnvironmentReplacement
func ResolveEnvironmentReplacementList(values, envs []string, isFilepath bool) ([]string, error) {
	var resolvedValues []string
	for _, value := range values {
		resolved, err := ResolveEnvironmentReplacement(value, envs, isFilepath)
		logrus.Debugf("Resolved %s to %s", value, resolved)
		if err != nil {
			return nil, err
		}
		resolvedValues = append(resolvedValues, resolved)
	}
	assert.Assert("util.resolve-list.length", len(resolvedValues) == len(values), "ResolveEnvironmentReplacementList: output length %d must equal input length %d; each value must resolve to exactly one result", len(resolvedValues), len(values))
	return resolvedValues, nil
}

// ResolveVariables interpolates build args and env into a string, leaving
// quotes, escapes, unset variables, and wildcards verbatim.
func ResolveVariables(value string, envs []string) (string, error) {
	shlex := shell.NewLex(parser.DefaultEscapeToken)
	shlex.RawQuotes = true
	shlex.RawEscapes = true
	shlex.SkipUnsetEnv = true
	resolved, _, err := shlex.ProcessWord(value, shell.EnvsFromSlice(envs))
	return resolved, err
}

// ResolveEnvironmentReplacement resolves replacing env variables in some text from envs
// It takes in a string representation of the command, the value to be resolved, and a list of envs (config.Env)
// Ex: value = $foo/newdir, envs = [foo=/foodir], then this should return /foodir/newdir
// The dockerfile/shell package handles processing env values
// It handles escape characters and supports expansion from the config.Env array
// Shlex handles some of the following use cases (these and more are tested in integration tests)
// ""a'b'c"" -> "a'b'c"
// "Rex\ The\ Dog \" -> "Rex The Dog"
// "a\"b" -> "a"b"
func ResolveEnvironmentReplacement(value string, envs []string, isFilepath bool) (string, error) {
	shlex := shell.NewLex(parser.DefaultEscapeToken)
	fp, _, err := shlex.ProcessWord(value, shell.EnvsFromSlice(envs))
	// Check after replacement if value is a remote URL
	if !isFilepath || IsSrcRemoteFileURL(fp) {
		return fp, err
	}
	if err != nil {
		return "", err
	}
	isDir := strings.HasSuffix(fp, pathSeparator)
	fp = filepath.Clean(fp)
	if isDir && !strings.HasSuffix(fp, pathSeparator) {
		fp = fp + pathSeparator
	}
	return fp, nil
}

// ResolveEnvironmentReplacementRaw resolves env variables in raw content such as a
// heredoc body. Unlike ResolveEnvironmentReplacement it leaves quotes intact
// (SkipProcessQuotes), matching how docker expands COPY/ADD heredoc contents.
func ResolveEnvironmentReplacementRaw(value string, envs []string) (string, error) {
	shlex := shell.NewLex(parser.DefaultEscapeToken)
	shlex.SkipProcessQuotes = true
	fp, _, err := shlex.ProcessWord(value, shell.EnvsFromSlice(envs))
	return fp, err
}

// ResolveEnvironmentReplacementPath resolves environment variables in a COPY or
// ADD source without cleaning the result. ResolveEnvironmentReplacement calls
// filepath.Clean, which destroys the "/./" pivot and wildcard component shape
// that COPY --parents needs.
func ResolveEnvironmentReplacementPath(value string, envs []string) (string, error) {
	shlex := shell.NewLex(parser.DefaultEscapeToken)
	resolved, _, err := shlex.ProcessWord(value, shell.EnvsFromSlice(envs))
	if err != nil {
		return "", err
	}
	return resolved, nil
}

// SourceMatch pairs a resolved source path with the original source pattern
// that produced it. COPY --parents uses the pattern to find the optional pivot
// point, while the path identifies the file in the build context. Base is the
// (possibly wildcard-expanded) path before the pivot, used to map the match to
// its destination.
type SourceMatch struct {
	Path    string
	Pattern string
	Base    string
}

// ResolveEnvAndWildcardsForParents resolves sources for COPY --parents while
// retaining each source pattern. The pattern is needed after wildcard
// expansion to compute the destination relative to the "/./" pivot.
func ResolveEnvAndWildcardsForParents(sd instructions.SourcesAndDest, fileContext FileContext, envs []string) ([]SourceMatch, string, error) {
	patterns := make([]string, 0, len(sd.SourcePaths))
	for _, src := range sd.SourcePaths {
		resolved, err := ResolveEnvironmentReplacementPath(src, envs)
		if err != nil {
			return nil, "", fmt.Errorf("failed to resolve environment: %w", err)
		}
		patterns = append(patterns, resolved)
		logrus.Debugf("Resolved %s to %s", src, resolved)
	}

	dests, err := ResolveEnvironmentReplacementList([]string{sd.DestPath}, envs, true)
	if err != nil {
		return nil, "", fmt.Errorf("failed to resolve environment for dest path: %w", err)
	}
	assert.Assert("util.resolve-parents-dest.single", len(dests) == 1, "ResolveEnvironmentReplacementList returned %d results for a single dest path input", len(dests))
	dest := dests[0]
	sd.DestPath = dest

	matches, err := ResolveSourcesForParents(patterns, fileContext.Root)
	if err != nil {
		return nil, "", fmt.Errorf("failed to resolve sources: %w", err)
	}

	paths := make([]string, len(matches))
	for i, match := range matches {
		paths[i] = match.Path
	}
	if err := IsSrcsValid(sd, paths, fileContext); err != nil {
		return nil, "", err
	}
	return matches, dest, nil
}

func ResolveEnvAndWildcards(sd instructions.SourcesAndDest, fileContext FileContext, envs []string) ([]string, string, error) {
	// First, resolve any environment replacement
	resolvedEnvs, err := ResolveEnvironmentReplacementList(sd.SourcePaths, envs, true)
	if err != nil {
		return nil, "", fmt.Errorf("failed to resolve environment: %w", err)
	}
	dests, err := ResolveEnvironmentReplacementList([]string{sd.DestPath}, envs, true)
	if err != nil {
		return nil, "", fmt.Errorf("failed to resolve environment for dest path: %w", err)
	}
	assert.Assert("util.resolve-dest.single", len(dests) == 1, "ResolveEnvironmentReplacementList returned %d results for a single dest path input", len(dests))
	dest := dests[0]
	sd.DestPath = dest
	// Resolve wildcards and get a list of resolved sources
	srcs, err := ResolveSources(resolvedEnvs, fileContext.Root)
	if err != nil {
		return nil, "", fmt.Errorf("failed to resolve sources: %w", err)
	}
	err = IsSrcsValid(sd, srcs, fileContext)
	return srcs, dest, err
}

// ContainsWildcards returns true if any entry in paths contains wildcards
func ContainsWildcards(paths []string) bool {
	for _, path := range paths {
		if strings.ContainsAny(path, "*?[") {
			return true
		}
	}
	return false
}

// ResolveSources resolves the given sources if the sources contains wildcards
// It returns a list of resolved sources
func ResolveSources(srcs []string, root string) ([]string, error) {
	// If sources contain wildcards, we first need to resolve them to actual paths
	if !ContainsWildcards(srcs) {
		return srcs, nil
	}
	logrus.Infof("Resolving srcs %v...", srcs)
	files, err := RelativeFiles("", root)
	if err != nil {
		return nil, fmt.Errorf("resolving sources: %w", err)
	}
	resolved, err := matchSources(srcs, files)
	if err != nil {
		return nil, fmt.Errorf("matching sources: %w", err)
	}
	logrus.Debugf("Resolved sources to %v", resolved)
	return resolved, nil
}

// matchSources returns a list of sources that match wildcards
func matchSources(srcs, files []string) ([]string, error) {
	var matchedSources []string
	for _, src := range srcs {
		if IsSrcRemoteFileURL(src) {
			matchedSources = append(matchedSources, src)
			continue
		}
		src = filepath.Clean(src)
		for _, file := range files {
			if filepath.IsAbs(src) {
				file = filepath.Join(config.RootDir, file)
			}
			matched, err := filepath.Match(src, file)
			if err != nil {
				return nil, err
			}
			if matched || src == file {
				matchedSources = append(matchedSources, file)
			}
		}
	}
	return matchedSources, nil
}

// ResolveSourcesForParents expands wildcards in COPY --parents sources. Unlike
// ResolveSources, "**" matches zero or more path components, and each match
// remembers the pattern that produced it so destination paths can honor the
// optional "/./" pivot.
func ResolveSourcesForParents(patterns []string, root string) ([]SourceMatch, error) {
	var matches []SourceMatch
	var files []string
	var filesLoaded bool

	for _, pattern := range patterns {
		if IsSrcRemoteFileURL(pattern) {
			matches = append(matches, SourceMatch{Path: pattern, Pattern: pattern})
			continue
		}

		parent, include, hasPivot := strings.Cut(pattern, "/./")
		if !hasPivot {
			parent = ""
			include = pattern
		}
		basePattern := normalizeParentsPath(parent)
		include = normalizeParentsPath(include)

		if !ContainsWildcards([]string{basePattern}) && !ContainsWildcards([]string{include}) {
			src := include
			if basePattern != "" {
				src = path.Join(basePattern, include)
			}
			if src == "" {
				src = "."
			}
			matches = append(matches, SourceMatch{Path: filepath.FromSlash(src), Pattern: pattern, Base: basePattern})
			continue
		}

		if !filesLoaded {
			var err error
			files, err = RelativeFiles("", root)
			if err != nil {
				return nil, fmt.Errorf("resolving sources: %w", err)
			}
			filesLoaded = true
		}

		for _, file := range files {
			rel := normalizeParentsPath(filepath.ToSlash(file))
			if rel == "" {
				continue
			}
			bases := []parentsBaseMatch{{Base: "", Tail: rel}}
			if basePattern != "" {
				var err error
				bases, err = matchParentsBases(basePattern, rel)
				if err != nil {
					return nil, fmt.Errorf("matching parents base: %w", err)
				}
			}
			for _, candidate := range bases {
				matched, err := matchParentsPattern(include, candidate.Tail)
				if err != nil {
					return nil, fmt.Errorf("matching sources: %w", err)
				}
				if matched {
					matches = append(matches, SourceMatch{Path: filepath.FromSlash(rel), Pattern: pattern, Base: candidate.Base})
					break
				}
			}
		}
	}
	return matches, nil
}

// parentsBaseMatch is one way a pivot base pattern can consume a source path.
type parentsBaseMatch struct {
	Base string
	Tail string
}

// matchParentsBases matches a pivot base against the leading components of
// name. Ordinary components use filepath.Match rules; "**" consumes zero or
// more components. Every viable consumed base is returned so the include
// pattern can decide which depth matches.
func matchParentsBases(pattern, name string) ([]parentsBaseMatch, error) {
	return matchParentsBaseParts(collapseParentsRecursive(strings.Split(pattern, "/")), strings.Split(name, "/"))
}

// collapseParentsRecursive reduces adjacent "**" components to one. They are
// equivalent to a single recursive wildcard, but leaving both in place makes
// the matcher explore the same split of name components more than once.
func collapseParentsRecursive(pattern []string) []string {
	collapsed := make([]string, 0, len(pattern))
	for _, part := range pattern {
		if part == "**" && len(collapsed) > 0 && collapsed[len(collapsed)-1] == "**" {
			continue
		}
		collapsed = append(collapsed, part)
	}
	return collapsed
}

func matchParentsBaseParts(pattern, name []string) ([]parentsBaseMatch, error) {
	if len(pattern) == 0 {
		return []parentsBaseMatch{{Tail: strings.Join(name, "/")}}, nil
	}
	if pattern[0] == "**" {
		matches, err := matchParentsBaseParts(pattern[1:], name)
		if err != nil {
			return nil, err
		}
		if len(name) > 0 {
			longer, err := matchParentsBaseParts(pattern, name[1:])
			if err != nil {
				return nil, err
			}
			for _, m := range longer {
				matches = append(matches, parentsBaseMatch{Base: joinParentsBase(name[0], m.Base), Tail: m.Tail})
			}
		}
		return matches, nil
	}
	if len(name) == 0 {
		return nil, nil
	}
	ok, err := filepath.Match(pattern[0], name[0])
	if err != nil || !ok {
		return nil, err
	}
	matches, err := matchParentsBaseParts(pattern[1:], name[1:])
	if err != nil {
		return nil, err
	}
	for i := range matches {
		matches[i].Base = joinParentsBase(name[0], matches[i].Base)
	}
	return matches, nil
}

func joinParentsBase(first, rest string) string {
	if rest == "" {
		return first
	}
	return first + "/" + rest
}

// normalizeParentsPath cleans a COPY --parents path relative to the copy root.
// Parent directory navigation is discarded, but names that merely begin with
// ".." (such as "..foo") are preserved.
func normalizeParentsPath(p string) string {
	for {
		p = strings.TrimPrefix(path.Clean(p), "/")
		switch {
		case p == "" || p == "." || p == "..":
			return ""
		case strings.HasPrefix(p, "../"):
			p = strings.TrimPrefix(p, "../")
		default:
			return p
		}
	}
}

// matchParentsPattern matches a slash-delimited path against a COPY pattern.
// A "**" component matches zero or more path components; every other
// component is matched with shell wildcard rules within that component.
func matchParentsPattern(pattern, name string) (bool, error) {
	return matchParentsComponents(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchParentsComponents(pattern, name []string) (bool, error) {
	if len(pattern) == 0 {
		return len(name) == 0, nil
	}
	if pattern[0] == "**" {
		if matched, err := matchParentsComponents(pattern[1:], name); err != nil || matched {
			return matched, err
		}
		if len(name) == 0 {
			return false, nil
		}
		return matchParentsComponents(pattern, name[1:])
	}
	if len(name) == 0 {
		return false, nil
	}
	matched, err := path.Match(pattern[0], name[0])
	if err != nil || !matched {
		return false, err
	}
	return matchParentsComponents(pattern[1:], name[1:])
}

func IsDestDir(path string) bool {
	// try to stat the path
	fileInfo, err := os.Stat(path)
	if err != nil {
		// fall back to string-based determination
		return strings.HasSuffix(path, pathSeparator) || path == "."
	}
	// if it's a real path, check the fs response
	return fileInfo.IsDir()
}

// DestinationFilepath returns the destination filepath from the build context to the image filesystem
// If source is a file:
//
//	If dest is a dir, copy it to /dest/relpath
//	If dest is a file, copy directly to dest
//
// If source is a dir:
//
//	Assume dest is also a dir, and copy to dest/
//
// If dest is not an absolute filepath, add /cwd to the beginning
func DestinationFilepath(src, dest, cwd string) (string, error) {
	_, srcFileName := filepath.Split(src)
	newDest := dest

	if !filepath.IsAbs(newDest) {
		newDest = filepath.Join(cwd, newDest)
		// join call clean on all results.
		if strings.HasSuffix(dest, pathSeparator) || strings.HasSuffix(dest, ".") {
			newDest += pathSeparator
		}
	}
	if IsDestDir(newDest) {
		newDest = filepath.Join(newDest, srcFileName)
	}

	if len(srcFileName) <= 0 && !strings.HasSuffix(newDest, pathSeparator) {
		newDest += pathSeparator
	}

	return newDest, nil
}

// CopyParentsDestinationFilepath calculates the destination path when COPY --parents is used.
// pattern is the env-expanded source pattern and match is the resolved source
// path relative to the copy root. If the pattern contains a "/./" pivot, only
// the part after the pivot is kept under dest. Parent directory navigation is
// discarded, while names beginning with ".." are preserved.
func CopyParentsDestinationFilepath(pattern, match, base, dest, copyRoot, cwd string) (string, error) {
	relative := parentsDestinationRelativePath(base, match)

	// The normalized path must stay inside the copy root. This is a defensive
	// check: normalizeParentsPath already clamps parent navigation at the root.
	if copyRoot != "" {
		full := filepath.Join(copyRoot, filepath.FromSlash(relative))
		if !HasFilepathPrefix(full, copyRoot, false) {
			return "", fmt.Errorf("COPY --parents: source path %q escapes copy root", pattern)
		}
	}

	newDest := dest
	if !filepath.IsAbs(newDest) {
		newDest = filepath.Join(cwd, newDest)
		if strings.HasSuffix(dest, pathSeparator) || strings.HasSuffix(dest, ".") {
			newDest += pathSeparator
		}
	}
	return filepath.Join(newDest, filepath.FromSlash(relative)), nil
}

// ParentsSourceRelativePath returns the path an exclusion pattern should be
// matched against for a COPY --parents source. With a "/./" pivot it is the
// portion after the (possibly wildcard-expanded) base; without one it is the
// full preserved source path.
func ParentsSourceRelativePath(match SourceMatch) string {
	return parentsDestinationRelativePath(match.Base, match.Path)
}

// parentsDestinationRelativePath strips the consumed pivot base from a matched
// path. An empty base means no components were consumed, so the normalized
// match is returned unchanged rather than inferring a pivot from the pattern.
func parentsDestinationRelativePath(base, match string) string {
	matched := normalizeParentsPath(match)
	if base == "" {
		return matched
	}
	if matched == base {
		return ""
	}
	if stripped, ok := strings.CutPrefix(matched, base+"/"); ok {
		return stripped
	}
	return matched
}

// URLDestinationFilepath gives the destination a file from a remote URL should be saved to
func URLDestinationFilepath(rawurl, dest, cwd string, envs []string) (string, error) {
	if !IsDestDir(dest) {
		if !filepath.IsAbs(dest) {
			return filepath.Join(cwd, dest), nil
		}
		return dest, nil
	}

	urlBase, err := ResolveEnvironmentReplacement(rawurl, envs, true)
	if err != nil {
		return "", err
	}

	urlBase, err = extractFilename(urlBase)
	if err != nil {
		return "", err
	}

	destPath := filepath.Join(dest, urlBase)

	if !filepath.IsAbs(dest) {
		destPath = filepath.Join(cwd, destPath)
	}
	return destPath, nil
}

func IsSrcsValid(srcsAndDest instructions.SourcesAndDest, resolvedSources []string, fileContext FileContext) error {
	srcs := srcsAndDest.SourcePaths
	dest := srcsAndDest.DestPath

	if !ContainsWildcards(srcs) {
		totalSrcs := 0
		for _, src := range srcs {
			if fileContext.ExcludesFile(src) {
				continue
			}
			totalSrcs++
		}
		if totalSrcs > 1 && !IsDestDir(dest) {
			return errors.New("when specifying multiple sources in a COPY command, destination must be a directory and end in '/'")
		}
	}

	// If there is only one source and it's a directory, docker assumes the dest is a directory
	if len(resolvedSources) == 1 {
		if IsSrcRemoteFileURL(resolvedSources[0]) {
			return nil
		}
		path := filepath.Join(fileContext.Root, resolvedSources[0])
		fi, err := os.Lstat(path)
		if err != nil {
			return fmt.Errorf("failed to get fileinfo for %v: %w", path, err)
		}
		if fi.IsDir() {
			return nil
		}
	}

	totalFiles := 0
	for _, src := range resolvedSources {
		if IsSrcRemoteFileURL(src) {
			totalFiles++
			continue
		}
		src = filepath.Clean(src)
		files, err := RelativeFiles(src, fileContext.Root)
		if err != nil {
			return fmt.Errorf("failed to get relative files: %w", err)
		}
		for _, file := range files {
			if fileContext.ExcludesFile(file) {
				continue
			}
			totalFiles++
		}
	}
	// If there are wildcards, and the destination is a file, there must be exactly one file to copy over,
	// Otherwise, return an error
	if !IsDestDir(dest) && totalFiles > 1 {
		return errors.New("when specifying multiple sources in a COPY command, destination must be a directory and end in '/'")
	}
	return nil
}

func IsSrcRemoteFileURL(rawurl string) bool {
	u, err := url.ParseRequestURI(rawurl)
	return err == nil && u.Scheme != "" && u.Host != ""
}

func UpdateConfigEnv(envVars []instructions.KeyValuePair, config *v1.Config, replacementEnvs []string) error {
	newEnvs := make([]instructions.KeyValuePair, len(envVars))
	for index, pair := range envVars {
		expandedKey, err := ResolveEnvironmentReplacement(pair.Key, replacementEnvs, false)
		if err != nil {
			return err
		}
		expandedValue, err := ResolveEnvironmentReplacement(pair.Value, replacementEnvs, false)
		if err != nil {
			return err
		}
		newEnvs[index] = instructions.KeyValuePair{
			Key:   expandedKey,
			Value: expandedValue,
		}
	}

	// First, convert config.Env array to []instruction.KeyValuePair
	var kvps []instructions.KeyValuePair
	for _, env := range config.Env {
		key, value, _ := strings.Cut(env, "=")
		kvps = append(kvps, instructions.KeyValuePair{
			Key:   key,
			Value: value,
		})
	}
	// Iterate through new environment variables, and replace existing keys
	// We can't use a map because we need to preserve the order of the environment variables
Loop:
	for _, newEnv := range newEnvs {
		for index, kvp := range kvps {
			// If key exists, replace the KeyValuePair...
			if kvp.Key == newEnv.Key {
				logrus.Debugf("Replacing environment variable %v with %v in config", kvp, newEnv)
				kvps[index] = newEnv
				continue Loop
			}
		}
		// ... Else, append it as a new env variable
		kvps = append(kvps, newEnv)
	}
	// Convert back to array and set in config
	envArray := []string{}
	for _, kvp := range kvps {
		entry := kvp.Key + "=" + kvp.Value
		envArray = append(envArray, entry)
	}
	config.Env = envArray
	return nil
}

func GetActiveUserGroup(configUser string, chownStr string, replacementEnvs []string) (*Owner, error) {
	user, err := user.Current()
	if err != nil {
		return nil, fmt.Errorf("failed to lookup current user: %w", err)
	}
	uid32, gid32, err := getUIDAndGIDFunc(user.Uid, user.Gid)
	if err != nil {
		return nil, fmt.Errorf("failed parsing uid and gid %s:%s: %w", user.Uid, user.Gid, err)
	}
	owner := Owner{UID: uid32, GID: gid32}

	if configUser != "" {
		configOwner, err := GetUserGroup(configUser, replacementEnvs)
		if err != nil {
			return nil, fmt.Errorf("identifying uid and gid for user %s: %w", configUser, err)
		}
		owner = *configOwner
	}

	if chownStr != "" {
		chownOwner, err := GetUserGroup(chownStr, replacementEnvs)
		if err != nil {
			return nil, fmt.Errorf("getting user group from chown: %w", err)
		}
		owner = *chownOwner
	}

	return &owner, nil
}

func GetUserGroup(chownStr string, env []string) (*Owner, error) {
	if chownStr == "" {
		return nil, nil
	}

	chown, err := ResolveEnvironmentReplacement(chownStr, env, false)
	if err != nil {
		return nil, err
	}

	uid32, gid32, err := getUIDAndGIDFromString(chown)
	if err != nil {
		return nil, err
	}

	return &Owner{UID: uid32, GID: gid32}, nil
}

func GetNumericUserGroup(chownStr string, env []string) (*Owner, error) {
	if chownStr == "" {
		return nil, nil
	}

	chown, err := ResolveEnvironmentReplacement(chownStr, env, false)
	if err != nil {
		return nil, err
	}

	userStr, groupStr, hasGroup := strings.Cut(chown, ":")
	uid32, err := getUID(userStr)
	if err != nil {
		return nil, fmt.Errorf("user %q is not numeric: %w", userStr, err)
	}
	gid32 := uid32
	if hasGroup {
		gid32, err = getGID(groupStr)
		if err != nil {
			return nil, fmt.Errorf("group %q is not numeric: %w", groupStr, err)
		}
	}

	return &Owner{UID: uid32, GID: gid32}, nil
}

func GetChmod(chmodStr string, env []string) (chmod mode.Set, useDefault bool, err error) {
	if chmodStr == "" {
		return mode.Set{}, true, nil
	}
	resolved, err := ResolveEnvironmentReplacement(chmodStr, env, false)
	if err != nil {
		return mode.Set{}, false, err
	}
	chmod, err = mode.ParseWithUmask(resolved, 0)
	if err != nil {
		return mode.Set{}, false, fmt.Errorf("parsing value from chmod: %w", err)
	}
	return chmod, false, nil
}

// Extract user and group id from a string formatted 'user:group'.
// UserID and GroupID don't need to be present on the system.
func getUIDAndGIDFromString(userGroupString string) (uint32, uint32, error) {
	userAndGroup := strings.Split(userGroupString, ":")
	userStr := userAndGroup[0]
	var groupStr string
	if len(userAndGroup) > 1 {
		groupStr = userAndGroup[1]
	}
	return getUIDAndGIDFunc(userStr, groupStr)
}

func getUIDAndGID(userStr string, groupStr string) (uint32, uint32, error) {
	user, err := LookupUser(userStr)
	if err != nil {
		return 0, 0, err
	}
	uid32, err := getUID(user.Uid)
	if err != nil {
		return 0, 0, err
	}

	if groupStr != "" {
		gid32, err := getGIDFromName(groupStr)
		if err != nil {
			if errors.Is(err, fallbackToUIDError) {
				return uid32, uid32, nil
			}
			return 0, 0, err
		}
		return uid32, gid32, nil
	}

	return uid32, uid32, nil
}

// getGID tries to parse the gid
func getGID(groupStr string) (uint32, error) {
	gid, err := strconv.ParseUint(groupStr, 10, 32)
	if err != nil {
		return 0, err
	}
	return uint32(gid), nil
}

// getGIDFromName tries to parse the groupStr into an existing group.
func getGIDFromName(groupStr string) (uint32, error) {
	group, err := user.LookupGroup(groupStr)
	if err != nil {
		// unknown group error could relate to a non existing group
		_, ok := errors.AsType[user.UnknownGroupError](err)
		if ok {
			return getGID(groupStr)
		}
		group, err = user.LookupGroupId(groupStr)
		if err != nil {
			return getGID(groupStr)
		}
	}
	return getGID(group.Gid)
}

var fallbackToUIDError = new(fallbackToUIDErrorType)

type fallbackToUIDErrorType struct{}

func (e fallbackToUIDErrorType) Error() string {
	return "fallback to uid"
}

// LookupUser will try to lookup the userStr inside the passwd file.
// If the user does not exists, the function will fallback to parsing the userStr as an uid.
func LookupUser(userStr string) (*user.User, error) {
	userObj, err := user.Lookup(userStr)
	if err != nil {
		unknownUserErr := new(user.UnknownUserError)
		// only return if it's not an unknown user error or the passwd file does not exist
		if !errors.As(err, unknownUserErr) && !os.IsNotExist(err) {
			return nil, err
		}

		// Lookup by id
		userObj, err = user.LookupId(userStr)
		if err != nil {
			uid, err := getUID(userStr)
			if err != nil {
				// at this point, the user does not exist and the userStr is not a valid number.
				return nil, fmt.Errorf("user %v is not a uid and does not exist on the system", userStr)
			}
			userObj = &user.User{
				Uid:     strconv.FormatUint(uint64(uid), 10),
				HomeDir: "/",
			}
		}
	}
	return userObj, nil
}

func getUID(userStr string) (uint32, error) {
	// checkif userStr is a valid id
	uid, err := strconv.ParseUint(userStr, 10, 32)
	if err != nil {
		return 0, err
	}
	return uint32(uid), nil
}

// ExtractFilename extracts the filename from a URL without its query url
func extractFilename(rawURL string) (string, error) {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	filename := filepath.Base(parsedURL.Path)
	return filename, nil
}
