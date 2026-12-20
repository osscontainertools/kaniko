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

package commands

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	securejoin "github.com/cyphar/filepath-securejoin"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/patternmatcher"
	"github.com/osscontainertools/kaniko/pkg/assert"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

// for testing
var (
	getUserGroup       = util.GetUserGroup
	getActiveUserGroup = util.GetActiveUserGroup
)

type CopyCommand struct {
	BaseCommand
	cmd           *instructions.CopyCommand
	fileContext   util.FileContext
	snapshotFiles []string
	shdCache      bool
	// ADD hands over sources it already matched, a second pass would match their names again
	srcsResolved bool
}

func (c *CopyCommand) ExecuteCommand(config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
	if c.cmd.From != "" {
		c.fileContext = util.FileContext{Root: filepath.Join(kConfig.KanikoInterStageDepsDir, c.cmd.From)}
	}
	owner, err := resolveOwner(c.cmd, config, replacementEnvs)
	if err != nil {
		return err
	}

	link := kConfig.FF.CopyLink && c.cmd.Link

	srcs, dest := c.cmd.SourcePaths, c.cmd.DestPath
	var kept []string
	if kConfig.FF.CopyParents && c.cmd.Parents {
		resolvedSrcs, resolvedKept, resolvedDest, err := resolveParentsSources(c.cmd.SourcesAndDest, c.fileContext, replacementEnvs, link)
		if err != nil {
			return fmt.Errorf("resolving src: %w", err)
		}
		srcs, kept, dest = resolvedSrcs, resolvedKept, resolvedDest
	} else if !c.srcsResolved {
		// sources from the Copy command are resolved with wildcards {*?[}
		var resolvedSrcs []string
		var resolvedDest string
		if link {
			resolvedSrcs, resolvedDest, err = util.ResolveLinkEnvAndWildcards(c.cmd.SourcesAndDest, c.fileContext, replacementEnvs)
		} else {
			resolvedSrcs, resolvedDest, err = util.ResolveEnvAndWildcards(c.cmd.SourcesAndDest, c.fileContext, replacementEnvs)
		}
		if err != nil {
			return fmt.Errorf("resolving src: %w", err)
		}
		srcs, dest = resolvedSrcs, resolvedDest
	}

	chmod, useDefaultChmod, err := util.GetChmod(c.cmd.Chmod, replacementEnvs)
	if err != nil {
		return fmt.Errorf("getting permissions from chmod: %w", err)
	}

	var exclude *patternmatcher.PatternMatcher
	if kConfig.FF.CopyExclude && len(c.cmd.ExcludePatterns) > 0 {
		// --exclude patterns are not variable-expanded
		matcher, err := patternmatcher.New(c.cmd.ExcludePatterns)
		if err != nil {
			return fmt.Errorf("compiling exclude patterns: %w", err)
		}
		exclude = matcher
	}

	// For each source, iterate through and copy it over
	for i, src := range srcs {
		fullPath := filepath.Join(c.fileContext.Root, src)
		srcPath, err := followSource(c.fileContext, src)
		if err != nil {
			return fmt.Errorf("resolving source: %w", err)
		}

		fi, err := os.Lstat(srcPath)
		if err != nil {
			return fmt.Errorf("could not copy source: %w", err)
		}
		// a directory copies its contents, anything else is matched by the name it gets under the destination
		if exclude != nil && !fi.IsDir() {
			name := filepath.Base(src)
			if kConfig.FF.CopyParents && c.cmd.Parents {
				name = kept[i]
			}
			excluded, err := exclude.MatchesOrParentMatches(name)
			if err != nil {
				return fmt.Errorf("matching exclude patterns: %w", err)
			}
			if excluded {
				continue
			}
		}
		if fi.IsDir() && !strings.HasSuffix(fullPath, string(os.PathSeparator)) {
			fullPath += "/"
		}
		if fi.IsDir() && !strings.HasSuffix(srcPath, string(os.PathSeparator)) {
			srcPath += "/"
		}
		cwd := config.WorkingDir
		if !filepath.IsAbs(cwd) {
			cwd = filepath.Join(kConfig.RootDir, cwd)
		}

		var destPath string
		excludePrefix := ""
		intoDir := true
		if kConfig.FF.CopyParents && c.cmd.Parents {
			destPath = filepath.Join(dest, kept[i])
			if !filepath.IsAbs(dest) {
				destPath = filepath.Join(cwd, destPath)
			}
			excludePrefix = kept[i]
		} else {
			if link {
				destPath, err = util.LinkDestinationFilepath(fullPath, dest, cwd)
			} else {
				destPath, err = util.DestinationFilepath(fullPath, dest, cwd)
			}
			if err != nil {
				return fmt.Errorf("find destination path: %w", err)
			}
			named := dest
			if !filepath.IsAbs(named) {
				named = filepath.Join(cwd, named)
			}
			intoDir = filepath.Clean(destPath) != filepath.Clean(named)
		}

		if !fi.IsDir() && c.fileContext.ExcludesFile(srcPath) {
			logrus.Debugf("%s found in .dockerignore, ignoring", srcPath)
			continue
		}
		if !fi.IsDir() && !util.IsSymlink(fi) && fi.Mode()&os.ModeNamedPipe == 0 && !fi.Mode().IsRegular() && kConfig.FF.CopySkipSpecialFiles {
			logrus.Warnf("Ignoring special file %s, not copying to %s", srcPath, destPath)
			continue
		}

		var dirFiles []string
		if fi.IsDir() {
			dirFiles, err = util.DirFiles(srcPath, c.fileContext, exclude, excludePrefix)
			if err != nil {
				return fmt.Errorf("copying dir: %w", err)
			}
		}

		if link {
			if !fi.IsDir() || len(dirFiles) > 0 {
				err = materializeLinkDest(destPath, fi.IsDir())
				if err != nil {
					return fmt.Errorf("materializing link destination: %w", err)
				}
			}
		} else {
			// If the destination dir is a symlink we need to resolve the path and use
			// that instead of the symlink path
			destPath, err = resolveIfSymlink(destPath)
			if err != nil {
				return fmt.Errorf("resolving dest symlink: %w", err)
			}
		}

		if kConfig.FF.CopyParents && c.cmd.Parents && kept[i] != "" && !c.fileContext.ExcludesFile(fullPath) && !util.CheckIgnoreList(destPath) {
			// no match if a symlink inside the kept path was resolved
			destRoot, ok := strings.CutSuffix(destPath, kept[i])
			if ok {
				err = util.CopyParentDirs(strings.TrimSuffix(filepath.Clean(fullPath), kept[i]), destRoot, kept[i], owner, chmod)
				if err != nil {
					return fmt.Errorf("copying parent dirs: %w", err)
				}
			}
		}

		if fi.IsDir() {
			if len(dirFiles) == 0 {
				continue
			}
			copiedFiles, err := util.CopyDirFiles(dirFiles, srcPath, destPath, c.fileContext, owner, chmod, useDefaultChmod, link)
			if err != nil {
				return fmt.Errorf("copying dir: %w", err)
			}
			c.snapshotFiles = append(c.snapshotFiles, copiedFiles...)
		} else if util.IsSymlink(fi) {
			// If file is a symlink, we want to copy the target file to destPath
			exclude, err := util.CopySymlink(srcPath, destPath, fi, c.fileContext, owner, false)
			if err != nil {
				return fmt.Errorf("copying symlink: %w", err)
			}
			if exclude {
				continue
			}
			c.snapshotFiles = append(c.snapshotFiles, destPath)
		} else if fi.Mode()&os.ModeNamedPipe != 0 {
			// Opening a fifo blocks until it has a writer, so recreate it instead.
			exclude, err := util.CreateFifo(srcPath, destPath, fi, c.fileContext, owner, chmod, useDefaultChmod, false)
			if err != nil {
				return fmt.Errorf("copying fifo: %w", err)
			}
			if exclude {
				continue
			}
			c.snapshotFiles = append(c.snapshotFiles, destPath)
		} else {
			// ... Else, we want to copy over a file
			exclude, err := util.CopyFile(srcPath, destPath, fi, c.fileContext, owner, chmod, useDefaultChmod, false, intoDir)
			if err != nil {
				return fmt.Errorf("copying file: %w", err)
			}
			if exclude {
				continue
			}
			c.snapshotFiles = append(c.snapshotFiles, destPath)
		}
	}

	// Heredocs
	for _, src := range c.cmd.SourceContents {
		fullPath := filepath.Join(c.fileContext.Root, src.Path)
		cwd := config.WorkingDir
		if !filepath.IsAbs(cwd) {
			cwd = filepath.Join(kConfig.RootDir, cwd)
		}
		var destPath string
		if link {
			destPath, err = util.LinkDestinationFilepath(fullPath, dest, cwd)
		} else {
			destPath, err = util.DestinationFilepath(fullPath, dest, cwd)
		}
		if err != nil {
			return fmt.Errorf("find destination path: %w", err)
		}
		if util.HasFilepathPrefix(destPath, kConfig.KanikoDir, false) {
			logrus.Warnf("Skipping copy targeting kaniko directory: %s", destPath)
			logrus.Info("Writes to the kaniko directory are blocked to prevent overwriting the executor.")
			logrus.Info("To copy files there, relocate kaniko with KANIKO_DIR: https://github.com/osscontainertools/kaniko#bootstrapping-kaniko")
			return nil
		}
		if kConfig.FF.ConfineCopyDest {
			named := dest
			if !filepath.IsAbs(named) {
				named = filepath.Join(cwd, named)
			}
			if err := util.ConfineDest(destPath, filepath.Clean(destPath) != filepath.Clean(named)); err != nil {
				return err
			}
		}
		if link {
			err = materializeLinkDest(destPath, false)
			if err != nil {
				return fmt.Errorf("materializing link destination: %w", err)
			}
		}

		data := src.Data
		if src.Expand && kConfig.FF.ExpandHeredoc {
			expanded, err := util.ResolveEnvironmentReplacementRaw(src.Data, replacementEnvs)
			if err != nil {
				return fmt.Errorf("expanding heredoc content: %w", err)
			}
			data = expanded
		}

		srcFile := strings.NewReader(data)
		var dirPerm []os.FileMode
		if kConfig.FF.CopyChmodOnImplicitDirs {
			dirPerm = append(dirPerm, chmod.Apply(0o755))
		}
		err = util.CreateFile(destPath, srcFile, chmod.Apply(0o644), owner, dirPerm...)
		if err != nil {
			return fmt.Errorf("creating file: %w", err)
		}
		c.snapshotFiles = append(c.snapshotFiles, destPath)
	}

	return nil
}

func resolveOwner(cmd *instructions.CopyCommand, config *v1.Config, replacementEnvs []string) (*util.Owner, error) {
	var owner *util.Owner
	var err error
	if cmd.From != "" {
		if kConfig.FF.CopyLink && cmd.Link {
			owner, err = util.GetNumericUserGroup(cmd.Chown, replacementEnvs)
		} else {
			owner, err = getUserGroup(cmd.Chown, replacementEnvs)
		}
		if err != nil {
			return nil, fmt.Errorf("getting user group from chown: %w", err)
		}
	} else if kConfig.FF.CopyLink && cmd.Link {
		chown := cmd.Chown
		if chown == "" {
			chown = config.User
			if kConfig.FF.CopyAsRoot {
				chown = "0:0"
			}
		}
		owner, err = util.GetNumericUserGroup(chown, replacementEnvs)
		if err != nil && cmd.Chown == "" {
			return nil, fmt.Errorf("--link needs a numeric USER or --chown, got USER %q: %w", config.User, err)
		}
		if err != nil {
			return nil, fmt.Errorf("getting user group from chown: %w", err)
		}
		if owner == nil {
			owner = &util.Owner{}
		}
	} else {
		user := config.User
		if kConfig.FF.CopyAsRoot {
			// According to spec: https://docs.docker.com/reference/dockerfile/#copy---chown---chmod
			//   All files and directories copied from the build context
			//   are created with a default UID and GID of 0.
			// But this is a breaking change so we keep it optional for now
			user = "0:0"
		}
		owner, err = getActiveUserGroup(user, cmd.Chown, replacementEnvs)
		if err != nil {
			return nil, fmt.Errorf("getting user group from chown: %w", err)
		}
	}
	return owner, nil
}

// FilesToSnapshot should return an empty array if still nil; no files were changed
func (c *CopyCommand) FilesToSnapshot() []string {
	return c.snapshotFiles
}

// String returns some information about the command for the image config
func (c *CopyCommand) String() string {
	return c.cmd.String()
}

func (c *CopyCommand) CacheKey(replacementEnvs []string) (string, error) {
	return resolvedCacheKey(c.cmd.String(), c.cmd.SourceContents, replacementEnvs)
}

// resolvedCacheKey resolves the instruction variables and folds in the resolved
// heredoc contents, expanded the same way the executor materializes them.
// cmd.String() omits the heredoc body, so without this a build arg referenced
// only inside a body would not invalidate the layer.
func resolvedCacheKey(instruction string, contents []instructions.SourceContent, replacementEnvs []string) (string, error) {
	resolved, err := util.ResolveVariables(instruction, replacementEnvs)
	if err != nil {
		return "", err
	}
	var key strings.Builder
	fmt.Fprintf(&key, "%d:%s", len(resolved), resolved)
	for _, src := range contents {
		content := src.Data
		if src.Expand && kConfig.FF.ExpandHeredoc {
			content, err = util.ResolveEnvironmentReplacementRaw(src.Data, replacementEnvs)
			if err != nil {
				return "", err
			}
		}
		fmt.Fprintf(&key, "%d:%s", len(content), content)
	}
	return key.String(), nil
}

func (c *CopyCommand) FilesUsedFromContext(config *v1.Config, buildArgs *dockerfile.BuildArgs) ([]string, error) {
	return copyCmdFilesUsedFromContext(config, buildArgs, c.cmd, c.fileContext)
}

func (c *CopyCommand) MetadataOnly() bool {
	return false
}

func (c *CopyCommand) RequiresUnpackedFS() bool {
	return true
}

func (c *CopyCommand) From() string {
	return c.cmd.From
}

func (c *CopyCommand) Instruction() *instructions.CopyCommand {
	return c.cmd
}

func (c *CopyCommand) HasIndependentCacheKey() bool {
	if !kConfig.FF.CopyLink || !c.cmd.Link {
		return false
	}
	if !kConfig.FF.ResolveCacheKey {
		return !namesVariables(c.cmd.String(), c.cmd.SourceContents)
	}
	return true
}

func namesVariables(instruction string, contents []instructions.SourceContent) bool {
	return strings.Contains(instruction, "$") || slices.ContainsFunc(contents, func(src instructions.SourceContent) bool {
		return src.Expand && strings.Contains(src.Data, "$")
	})
}

func (c *CopyCommand) ShouldCacheOutput() bool {
	return c.shdCache
}

// CacheCommand returns true since this command should be cached
func (c *CopyCommand) CacheCommand(img v1.Image) DockerCommand {
	return &CachingCopyCommand{
		caching:     caching{img: img},
		cmd:         c.cmd,
		fileContext: c.fileContext,
	}
}

type CachingCopyCommand struct {
	BaseCommand
	caching
	cmd         *instructions.CopyCommand
	fileContext util.FileContext
}

func (cr *CachingCopyCommand) FilesUsedFromContext(config *v1.Config, buildArgs *dockerfile.BuildArgs) ([]string, error) {
	return copyCmdFilesUsedFromContext(config, buildArgs, cr.cmd, cr.fileContext)
}

func (cr *CachingCopyCommand) MetadataOnly() bool {
	return false
}

func (cr *CachingCopyCommand) String() string {
	if cr.cmd == nil {
		return "nil command"
	}
	return cr.cmd.String()
}

func (cr *CachingCopyCommand) CacheKey(replacementEnvs []string) (string, error) {
	return resolvedCacheKey(cr.cmd.String(), cr.cmd.SourceContents, replacementEnvs)
}

func (cr *CachingCopyCommand) From() string {
	return cr.cmd.From
}

func (cr *CachingCopyCommand) Instruction() *instructions.CopyCommand {
	return cr.cmd
}

func (cr *CachingCopyCommand) HasIndependentCacheKey() bool {
	if !kConfig.FF.CopyLink || !cr.cmd.Link {
		return false
	}
	if !kConfig.FF.ResolveCacheKey {
		return !namesVariables(cr.cmd.String(), cr.cmd.SourceContents)
	}
	return true
}

// materializeLinkDest removes entries along destPath that contradict a --link
// copy onto an empty filesystem: non-directory ancestors, a non-directory at
// destPath when copying a directory, or a directory or non-regular file at
// destPath when copying a file.
func materializeLinkDest(destPath string, isDir bool) error {
	if !filepath.IsAbs(destPath) {
		return errors.New("dest path must be abs")
	}

	names := strings.Trim(destPath, "/")
	if names == "" {
		return nil
	}

	parts := strings.Split(names, "/")
	// shallowest first. lstat on a deeper path resolves through an ancestor
	// symlink, so the remove below would land wherever that symlink points.
	p := "/"
	for i, name := range parts {
		p = filepath.Join(p, name)
		fi, err := os.Lstat(p)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lstat %s: %w", p, err)
		}
		last := i == len(parts)-1
		if last && !isDir {
			if fi.IsDir() || !fi.Mode().IsRegular() {
				if util.HasFilepathPrefix(p, kConfig.KanikoDir, false) {
					return nil
				}
				if util.CheckIgnoreList(p) {
					return fmt.Errorf("cannot remove %s: path is ignored", p)
				}
				if util.ChildDirInIgnoreList(p) {
					return fmt.Errorf("cannot remove %s: contains an ignored path", p)
				}
				logrus.Debugf("Removing %s for a --link copy", p)
				err = os.RemoveAll(p)
				if err != nil {
					return err
				}
			}
			return nil
		}
		if !fi.IsDir() {
			if util.HasFilepathPrefix(p, kConfig.KanikoDir, false) {
				return nil
			}
			if util.CheckIgnoreList(p) {
				return fmt.Errorf("cannot remove %s: path is ignored", p)
			}
			logrus.Debugf("Removing %s for a --link copy", p)
			err = os.Remove(p)
			if err != nil {
				return err
			}
			return nil
		}
	}

	return nil
}

func followSource(fileContext util.FileContext, src string) (string, error) {
	fullPath := filepath.Join(fileContext.Root, src)
	if !kConfig.FF.CopyFollowSymlink {
		return fullPath, nil
	}
	fi, err := os.Lstat(fullPath)
	if err != nil || !util.IsSymlink(fi) {
		return fullPath, nil
	}
	if fileContext.ExcludesFile(fullPath) {
		return fullPath, nil
	}
	return securejoin.SecureJoin(filepath.Clean(fileContext.Root), src)
}

func resolveIfSymlink(destPath string) (string, error) {
	if !filepath.IsAbs(destPath) {
		return "", errors.New("dest path must be abs")
	}

	var nonexistentPaths []string
	newPath := destPath

	// Do not resolve a destination symlink itself: COPY must replace it rather
	// than write through it to its target.
	if fi, err := os.Lstat(destPath); err == nil && util.IsSymlink(fi) {
		nonexistentPaths = append(nonexistentPaths, filepath.Base(destPath))
		newPath = filepath.Dir(destPath)
	}

	for newPath != "/" {
		_, err := os.Lstat(newPath)
		if err != nil {
			if os.IsNotExist(err) {
				dir, file := filepath.Split(newPath)
				newPath = filepath.Clean(dir)
				nonexistentPaths = append(nonexistentPaths, file)
				continue
			} else {
				return "", fmt.Errorf("failed to lstat: %w", err)
			}
		}

		newPath, err = filepath.EvalSymlinks(newPath)
		if err != nil {
			return "", fmt.Errorf("failed to eval symlinks: %w", err)
		}
		break
	}

	for _, nonexistentPath := range slices.Backward(nonexistentPaths) {
		newPath = filepath.Join(newPath, nonexistentPath)
	}

	if destPath != newPath {
		logrus.Tracef("Updating destination path from %v to %v due to symlink", destPath, newPath)
	}

	return filepath.Clean(newPath), nil
}

func resolveParentsSources(sd instructions.SourcesAndDest, fileContext util.FileContext, envs []string, link bool) ([]string, []string, string, error) {
	var dest string
	var err error
	if link {
		dest, err = util.ResolveLinkDest(sd.DestPath, envs)
	} else {
		dest, err = util.ResolveEnvironmentReplacement(sd.DestPath, envs, true)
	}
	if err != nil {
		return nil, nil, "", err
	}
	sd.DestPath = dest
	patterns := make([]string, len(sd.SourcePaths))
	for i, raw := range sd.SourcePaths {
		// a cleaned path loses its "/./" pivot
		patterns[i], err = util.ResolveEnvironmentReplacement(raw, envs, false)
		if err != nil {
			return nil, nil, "", err
		}
	}
	srcs, kept, err := ParentsSources(patterns, fileContext.Root)
	if err != nil {
		return nil, nil, "", err
	}
	if link {
		return srcs, kept, dest, util.IsLinkSrcsValid(sd, srcs, fileContext)
	}
	return srcs, kept, dest, util.IsSrcsValid(sd, srcs, fileContext)
}

func ParentsSources(patterns []string, root string) ([]string, []string, error) {
	var srcs, kept []string
	for _, pattern := range patterns {
		base, include, pivot := strings.Cut(pattern, "/./")
		if !pivot {
			base, include = "/", pattern
		}
		// rooting at "/" discards ".." segments and makes the path relative to the context
		base = strings.TrimPrefix(filepath.Join("/", base), "/")
		include = strings.TrimPrefix(filepath.Join("/", include), "/")
		if util.ContainsWildcards([]string{base, include}) {
			// only below the pivot does "**" span directories, the base globs one path component at a time
			bases, err := filepath.Glob(filepath.Join(root, base))
			if err != nil {
				return nil, nil, err
			}
			pm, err := patternmatcher.New([]string{include})
			if err != nil {
				return nil, nil, err
			}
			// the walk starts at the directory above the first wildcard or escape
			prefix := include
			wildcard := strings.IndexAny(include, "*?[\\")
			if wildcard >= 0 {
				prefix = include[:wildcard]
			}
			for _, b := range bases {
				rel, err := filepath.Rel(root, b)
				if err != nil {
					return nil, nil, err
				}
				start := filepath.Join(b, filepath.Dir(prefix))
				err = filepath.WalkDir(start, func(path string, d fs.DirEntry, err error) error {
					switch {
					case path == start && (errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)):
						return nil
					case err != nil:
						return err
					case path == b:
						return nil
					// the mounts on the live rootfs are not part of the stage
					case root == kConfig.RootDir && util.CheckIgnoreList(path):
						if d.IsDir() {
							return filepath.SkipDir
						}
						return nil
					}
					file, err := filepath.Rel(b, path)
					if err != nil {
						return err
					}
					matched, err := pm.MatchesOrParentMatches(file)
					if err != nil {
						return err
					}
					if matched {
						srcs = append(srcs, filepath.Join(rel, file))
						kept = append(kept, file)
						// a matched directory is copied with its contents
						if d.IsDir() {
							return filepath.SkipDir
						}
					}
					return nil
				})
				if err != nil {
					return nil, nil, err
				}
			}
		} else {
			srcs = append(srcs, filepath.Join(base, include))
			kept = append(kept, include)
		}
	}
	return srcs, kept, nil
}

func copyCmdFilesUsedFromContext(
	config *v1.Config, buildArgs *dockerfile.BuildArgs, cmd *instructions.CopyCommand,
	fileContext util.FileContext,
) ([]string, error) {
	if cmd.From != "" {
		fileContext = util.FileContext{Root: filepath.Join(kConfig.KanikoInterStageDepsDir, cmd.From)}
	}

	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)

	link := kConfig.FF.CopyLink && cmd.Link

	var srcs []string
	var err error
	switch {
	case kConfig.FF.CopyParents && cmd.Parents:
		srcs, _, _, err = resolveParentsSources(cmd.SourcesAndDest, fileContext, replacementEnvs, link)
	case link:
		srcs, _, err = util.ResolveLinkEnvAndWildcards(cmd.SourcesAndDest, fileContext, replacementEnvs)
	default:
		srcs, _, err = util.ResolveEnvAndWildcards(
			cmd.SourcesAndDest, fileContext, replacementEnvs,
		)
	}
	if err != nil {
		return nil, err
	}

	files := []string{}
	for _, src := range srcs {
		fullPath, err := followSource(fileContext, src)
		if err != nil {
			return nil, err
		}
		files = append(files, fullPath)
	}

	assert.Assert("copy.files-count", len(files) <= len(srcs), "copyCmdFilesUsedFromContext: result cannot exceed source count (srcs=%d, files=%d)", len(srcs), len(files))
	logrus.Debugf("Using files from context: %v", files)

	return files, nil
}

// AbstractCopyCommand can either be a CopyCommand or a CachingCopyCommand.
type AbstractCopyCommand interface {
	From() string
	Instruction() *instructions.CopyCommand
}

// CastAbstractCopyCommand tries to convert a command to an AbstractCopyCommand.
func CastAbstractCopyCommand(cmd any) (AbstractCopyCommand, bool) {
	switch v := cmd.(type) {
	case *CopyCommand:
		return v, true
	case *CachingCopyCommand:
		return v, true
	}

	return nil, false
}
