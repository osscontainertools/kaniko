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
	"os"
	"path/filepath"
	"slices"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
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

	// Resolve and compile exclude patterns if feature is enabled
	var excludeMatcher *util.ExcludeMatcher
	if kConfig.FF.CopyExclude && len(c.cmd.ExcludePatterns) > 0 {
		var err error
		excludeMatcher, err = util.CreateExcludeMatcherIfEnabled(c.cmd.ExcludePatterns, replacementEnvs)
		if err != nil {
			return fmt.Errorf("creating exclude matcher: %w", err)
		}
	}

	// sources from the Copy command are resolved with wildcards {*?[}
	srcs, dest, err := util.ResolveEnvAndWildcards(c.cmd.SourcesAndDest, c.fileContext, replacementEnvs)
	if err != nil {
		return fmt.Errorf("resolving src: %w", err)
	}

	chmod, useDefaultChmod, err := util.GetChmod(c.cmd.Chmod, replacementEnvs)
	if err != nil {
		return fmt.Errorf("getting permissions from chmod: %w", err)
	}

	// For each source, iterate through and copy it over
	for _, src := range srcs {
		fullPath := filepath.Join(c.fileContext.Root, src)

		fi, err := os.Lstat(fullPath)
		if err != nil {
			return fmt.Errorf("could not copy source: %w", err)
		}

		// Check if source matches exclude patterns
		if excludeMatcher != nil && excludeMatcher.Excludes(src) {
			logrus.Debugf("Source %s excluded by --exclude pattern", src)
			continue
		}

		if fi.IsDir() && !strings.HasSuffix(fullPath, string(os.PathSeparator)) {
			fullPath += "/"
		}
		cwd := config.WorkingDir
		if cwd == "" {
			cwd = kConfig.RootDir
		}

		destPath, err := util.DestinationFilepath(fullPath, dest, cwd)
		if err != nil {
			return fmt.Errorf("find destination path: %w", err)
		}

		if kConfig.FF.CopyLink && c.cmd.Link {
			err = materializeLinkDest(destPath)
			if err != nil {
				return fmt.Errorf("materializing link destination: %w", err)
			}
		} else {
			// If the destination dir is a symlink we need to resolve the path and use
			// that instead of the symlink path
			destPath, err = resolveIfSymlink(destPath)
			if err != nil {
				return fmt.Errorf("resolving dest symlink: %w", err)
			}
		}

		if fi.IsDir() {
			copiedFiles, err := util.CopyDirWithExclude(fullPath, destPath, c.fileContext, owner, chmod, useDefaultChmod, excludeMatcher, src)
			if err != nil {
				return fmt.Errorf("copying dir: %w", err)
			}
			c.snapshotFiles = append(c.snapshotFiles, copiedFiles...)
		} else if util.IsSymlink(fi) {
			// If file is a symlink, we want to copy the target file to destPath
			exclude, err := util.CopySymlink(fullPath, destPath, c.fileContext, false)
			if err != nil {
				return fmt.Errorf("copying symlink: %w", err)
			}
			if exclude {
				continue
			}
			c.snapshotFiles = append(c.snapshotFiles, destPath)
		} else if fi.Mode()&os.ModeNamedPipe != 0 {
			// Opening a fifo blocks until it has a writer, so recreate it instead.
			exclude, err := util.CreateFifo(fullPath, destPath, fi, c.fileContext, owner, chmod, useDefaultChmod, false)
			if err != nil {
				return fmt.Errorf("copying fifo: %w", err)
			}
			if exclude {
				continue
			}
			c.snapshotFiles = append(c.snapshotFiles, destPath)
		} else if !fi.Mode().IsRegular() && kConfig.FF.CopySkipSpecialFiles {
			logrus.Warnf("Ignoring special file %s, not copying to %s", fullPath, destPath)
			continue
		} else {
			// ... Else, we want to copy over a file
			exclude, err := util.CopyFile(fullPath, destPath, fi, c.fileContext, owner, chmod, useDefaultChmod, false)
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
		if cwd == "" {
			cwd = kConfig.RootDir
		}
		destPath, err := util.DestinationFilepath(fullPath, dest, cwd)
		if err != nil {
			return fmt.Errorf("find destination path: %w", err)
		}
		if util.HasFilepathPrefix(destPath, kConfig.KanikoDir, false) {
			logrus.Warnf("Skipping copy targeting kaniko directory: %s", destPath)
			logrus.Info("Writes to the kaniko directory are blocked to prevent overwriting the executor.")
			logrus.Info("To copy files there, relocate kaniko with KANIKO_DIR: https://github.com/osscontainertools/kaniko#bootstrapping-kaniko")
			return nil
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
		err = util.CreateFile(destPath, srcFile, chmod.Apply(0o644), chmod.Apply(0o755), owner)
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

// materializeLinkDest drops the symlinks along destPath. A --link copy writes
// to the literal path, not through what the layers below put there.
func materializeLinkDest(destPath string) error {
	if !filepath.IsAbs(destPath) {
		return errors.New("dest path must be abs")
	}

	names := strings.Trim(destPath, "/")

	// shallowest first. lstat on a deeper path resolves through an ancestor
	// symlink, so the remove below would land wherever that symlink points.
	p := "/"
	for name := range strings.SplitSeq(names, "/") {
		p = filepath.Join(p, name)
		fi, err := os.Lstat(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("lstat %s: %w", p, err)
		}
		if util.IsSymlink(fi) {
			logrus.Debugf("Removing symlink %s for a --link copy", p)
			err = os.Remove(p)
			if err != nil {
				return err
			}
		}
	}

	return nil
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

func copyCmdFilesUsedFromContext(
	config *v1.Config, buildArgs *dockerfile.BuildArgs, cmd *instructions.CopyCommand,
	fileContext util.FileContext,
) ([]string, error) {
	if cmd.From != "" {
		fileContext = util.FileContext{Root: filepath.Join(kConfig.KanikoInterStageDepsDir, cmd.From)}
	}

	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)

	srcs, _, err := util.ResolveEnvAndWildcards(
		cmd.SourcesAndDest, fileContext, replacementEnvs,
	)
	if err != nil {
		return nil, err
	}

	// Resolve and compile exclude patterns if feature is enabled
	var excludeMatcher *util.ExcludeMatcher
	if kConfig.FF.CopyExclude && len(cmd.ExcludePatterns) > 0 {
		var err error
		excludeMatcher, err = util.CreateExcludeMatcherIfEnabled(cmd.ExcludePatterns, replacementEnvs)
		if err != nil {
			return nil, fmt.Errorf("creating exclude matcher: %w", err)
		}
	}

	files := []string{}
	for _, src := range srcs {
		fullPath := filepath.Join(fileContext.Root, src)
		fi, err := os.Lstat(fullPath)
		if err != nil {
			logrus.Warnf("Could not stat source file %s: %v", fullPath, err)
			continue
		}

		// Check if source matches exclude patterns
		if excludeMatcher != nil && excludeMatcher.Excludes(src) {
			logrus.Debugf("Source %s excluded by --exclude pattern, skipping for cache", src)
			continue
		}

		// For directories, enumerate included files; otherwise just add the file
		if fi.IsDir() {
			relFiles, err := util.RelativeFiles("", fullPath)
			if err != nil {
				logrus.Warnf("Could not enumerate directory %s: %v", fullPath, err)
				files = append(files, fullPath)
				continue
			}
			for _, relFile := range relFiles {
				// Check if the file or any parent directory matches exclude patterns
				if excludeMatcher != nil && excludeMatcher.ExcludesOrParentMatches(filepath.Join(src, relFile)) {
					continue
				}
				files = append(files, filepath.Join(fullPath, relFile))
			}
		} else {
			files = append(files, fullPath)
		}
	}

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
