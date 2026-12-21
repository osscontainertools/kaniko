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
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/patternmatcher"
	"github.com/opencontainers/go-digest"
	"github.com/osscontainertools/kaniko/pkg/addcache"
	"github.com/osscontainertools/kaniko/pkg/assert"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

type AddCommand struct {
	BaseCommand
	cmd           *instructions.AddCommand
	fileContext   util.FileContext
	snapshotFiles []string
	shdCache      bool
	addCacheDir   string
	remoteOnly    bool
}

// ExecuteCommand executes the ADD command
// Special stuff about ADD:
//  1. If <src> is a remote file URL:
//     - destination will have permissions of 0600
//     - If remote file has HTTP Last-Modified header, we set the mtime of the file to that timestamp
//     - If dest doesn't end with a slash, the filepath is inferred to be <dest>/<filename>
//  2. If <src> is a local tar archive:
//     - it is unpacked at the dest, as 'tar -x' would
func (a *AddCommand) ExecuteCommand(config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)

	chmod, _, err := util.GetChmod(a.cmd.Chmod, replacementEnvs)
	if err != nil {
		return fmt.Errorf("getting permissions from chmod: %w", err)
	}

	owner, err := resolveOwner(&instructions.CopyCommand{Chown: a.cmd.Chown, Link: a.cmd.Link}, config, replacementEnvs)
	if err != nil {
		return err
	}

	var chownOwner *util.Owner
	if kConfig.FF.AddChownTar && a.cmd.Chown != "" {
		chownOwner = owner
	}

	srcs, dest, err := util.ResolveEnvAndWildcards(a.cmd.SourcesAndDest, a.fileContext, replacementEnvs, kConfig.FF.CopyLink && a.cmd.Link)
	if err != nil {
		return err
	}
	a.remoteOnly = len(srcs) > 0 && !slices.ContainsFunc(srcs, func(src string) bool { return !util.IsSrcRemoteFileURL(src) })

	var checksum digest.Digest
	if kConfig.FF.AddChecksum && a.cmd.Checksum != "" {
		checksum, err = ResolveChecksum(a.cmd.Checksum, srcs, replacementEnvs)
		if err != nil {
			return err
		}
	}

	// a local archive is unpacked and a download is not, --unpack overrides both
	unpackLocal, unpackRemote := true, false
	if kConfig.FF.AddUnpack && a.cmd.Unpack != nil {
		unpackLocal, unpackRemote = *a.cmd.Unpack, *a.cmd.Unpack
	}

	// an archive is downloaded outside the rootfs, only its contents belong in the image
	staging := ""
	if unpackRemote {
		var err error
		staging, err = os.MkdirTemp(kConfig.KanikoDir, "add-unpack-")
		if err != nil {
			return fmt.Errorf("creating staging dir for remote sources: %w", err)
		}
		defer os.RemoveAll(staging)
	}

	cwd := config.WorkingDir
	if !filepath.IsAbs(cwd) {
		cwd = filepath.Join(kConfig.RootDir, cwd)
	}

	var exclude *patternmatcher.PatternMatcher
	if kConfig.FF.CopyExclude && len(a.cmd.ExcludePatterns) > 0 {
		matcher, err := patternmatcher.New(a.cmd.ExcludePatterns)
		if err != nil {
			return fmt.Errorf("compiling exclude patterns: %w", err)
		}
		exclude = matcher
	}

	var unresolvedSrcs []string
	// If any of the sources are local tar archives:
	// 	1. Unpack them to the specified destination
	// If any of the sources is a remote file URL:
	//	1. Download and copy it to the specified dest
	// Else, add to the list of unresolved sources
	for _, src := range srcs {
		fullPath := filepath.Join(a.fileContext.Root, src)
		if checksum != "" && !util.IsSrcRemoteFileURL(src) {
			return fmt.Errorf("checksum requires HTTP(S) sources, got %s", src)
		}
		if util.IsSrcRemoteFileURL(src) {
			urlDest, err := util.URLDestinationFilepath(src, dest, cwd, replacementEnvs, kConfig.FF.CopyLink && a.cmd.Link)
			if err != nil {
				return err
			}
			intoDir := util.IsDestDir(dest)
			download := urlDest
			if unpackRemote {
				download = filepath.Join(staging, filepath.Base(urlDest))
			} else if kConfig.FF.CopyLink && a.cmd.Link {
				err = materializeLinkDest(urlDest, false)
				if err != nil {
					return fmt.Errorf("materializing link destination: %w", err)
				}
			} else if kConfig.FF.AddFollowSymlink {
				urlDest, err = resolveIfSymlink(urlDest)
				if err != nil {
					return fmt.Errorf("resolving dest symlink: %w", err)
				}
				download = urlDest
			}
			if !unpackRemote && kConfig.FF.ConfineCopyDest {
				if err := util.ConfineDest(urlDest, intoDir); err != nil {
					return err
				}
			}
			logrus.Infof("Adding remote URL %s to %s", src, urlDest)
			var dirPerm []os.FileMode
			if kConfig.FF.CopyChmodOnImplicitDirs {
				dirPerm = append(dirPerm, chmod.Apply(0o755))
			}
			cached := false
			if kConfig.FF.CacheAddSources && a.addCacheDir != "" && checksum != "" && checksum.Algorithm() == digest.SHA256 {
				cachePath := addcache.Path(a.addCacheDir, checksum)
				err = copyCachedSource(cachePath, download, owner, chmod.Apply(0o600), checksum, dirPerm...)
				if errors.Is(err, fs.ErrNotExist) {
					logrus.Debugf("No cached ADD source for %s", src)
				} else if err != nil {
					logrus.Warnf("Ignoring cached ADD source %s: %v", src, err)
				} else {
					logrus.Infof("Using cached ADD source %s", cachePath)
					cached = true
				}
			}
			if !cached {
				err = util.DownloadFileToDest(src, download, owner, chmod.Apply(0o600), checksum, dirPerm...)
				if err != nil {
					return fmt.Errorf("downloading remote source file: %w", err)
				}
			}

			switch {
			case !unpackRemote:
				a.snapshotFiles = append(a.snapshotFiles, urlDest)
			case util.IsFileTarArchive(download):
				tarDest, err := util.DestinationFilepath("", dest, cwd, kConfig.FF.CopyLink && a.cmd.Link)
				if err != nil {
					return fmt.Errorf("determining dest for tar: %w", err)
				}
				prepare := func() error {
					if kConfig.FF.CopyLink && a.cmd.Link {
						err := materializeLinkDest(tarDest, true)
						if err != nil {
							return fmt.Errorf("materializing link destination: %w", err)
						}
					}
					if kConfig.FF.ConfineCopyDest {
						err := util.CheckDest(tarDest)
						if err != nil {
							return err
						}
					}
					if chownOwner != nil {
						_, err := os.Stat(tarDest)
						if os.IsNotExist(err) {
							err = util.MkdirAllWithPermissions(tarDest, 0o755, *chownOwner, true)
							if err != nil {
								return fmt.Errorf("creating tar destination directory: %w", err)
							}
							a.snapshotFiles = append(a.snapshotFiles, tarDest)
						} else if err != nil {
							return fmt.Errorf("checking tar destination: %w", err)
						}
					}
					return nil
				}
				// a --link layer that extracts nothing leaves the destination alone
				var deferred func() error
				if kConfig.FF.CopyLink && a.cmd.Link {
					deferred = prepare
				} else {
					err = prepare()
					if err != nil {
						return err
					}
				}
				logrus.Infof("Unpacking remote archive %s to %s", src, tarDest)
				extractedFiles, err := util.UnpackLocalTarArchive(download, tarDest, chownOwner, exclude, deferred)
				if err != nil {
					return fmt.Errorf("unpacking remote archive: %w", err)
				}
				logrus.Debugf("Added %v from remote archive %s", extractedFiles, src)
				a.snapshotFiles = append(a.snapshotFiles, extractedFiles...)
			default:
				// docker places a download that turns out not to be an archive, --unpack is not an assertion
				// an existing parent is left alone, MkdirAllWithPermissions would replace a symlink with a directory
				if kConfig.FF.CopyLink && a.cmd.Link {
					err = materializeLinkDest(urlDest, false)
					if err != nil {
						return fmt.Errorf("materializing link destination: %w", err)
					}
				}
				if kConfig.FF.ConfineCopyDest {
					if err := util.ConfineDest(urlDest, true); err != nil {
						return err
					}
				}
				parent := filepath.Dir(urlDest)
				_, err := os.Lstat(parent)
				if os.IsNotExist(err) {
					dirOwner := util.Owner{}
					if owner != nil {
						dirOwner = *owner
					}
					if err := util.MkdirAllWithPermissions(parent, 0o755, dirOwner, false); err != nil {
						return err
					}
				} else if err != nil {
					return err
				}
				if err := util.MoveDir(download, urlDest); err != nil {
					return fmt.Errorf("placing remote source file: %w", err)
				}
				a.snapshotFiles = append(a.snapshotFiles, urlDest)
			}
		} else if unpackLocal && util.IsFileLocalTarArchive(fullPath) {
			if kConfig.FF.ConfineCopySource {
				resolved, err := filepath.EvalSymlinks(fullPath)
				if err != nil {
					return err
				}
				err = util.CheckSource(resolved, a.fileContext)
				if err != nil {
					return err
				}
			}
			tarDest, err := util.DestinationFilepath("", dest, cwd, kConfig.FF.CopyLink && a.cmd.Link)
			if err != nil {
				return fmt.Errorf("determining dest for tar: %w", err)
			}
			prepare := func() error {
				if kConfig.FF.CopyLink && a.cmd.Link {
					err := materializeLinkDest(tarDest, true)
					if err != nil {
						return fmt.Errorf("materializing link destination: %w", err)
					}
				}
				if kConfig.FF.ConfineCopyDest {
					err := util.CheckDest(tarDest)
					if err != nil {
						return err
					}
				}
				if chownOwner != nil {
					_, err := os.Stat(tarDest)
					if os.IsNotExist(err) {
						err = util.MkdirAllWithPermissions(tarDest, 0o755, *chownOwner, true)
						if err != nil {
							return fmt.Errorf("creating tar destination directory: %w", err)
						}
						a.snapshotFiles = append(a.snapshotFiles, tarDest)
					} else if err != nil {
						return fmt.Errorf("checking tar destination: %w", err)
					}
				}
				return nil
			}
			var deferred func() error
			if kConfig.FF.CopyLink && a.cmd.Link {
				deferred = prepare
			} else {
				err = prepare()
				if err != nil {
					return err
				}
			}
			logrus.Infof("Unpacking local tar archive %s to %s", src, tarDest)
			extractedFiles, err := util.UnpackLocalTarArchive(fullPath, tarDest, chownOwner, exclude, deferred)
			if err != nil {
				return fmt.Errorf("unpacking local tar: %w", err)
			}
			logrus.Debugf("Added %v from local tar archive %s", extractedFiles, src)
			a.snapshotFiles = append(a.snapshotFiles, extractedFiles...)
		} else {
			unresolvedSrcs = append(unresolvedSrcs, src)
		}
	}
	// With the remaining "normal" sources, create and execute a standard copy command
	heredocs := a.cmd.SourceContents
	if len(unresolvedSrcs) == 0 && len(heredocs) == 0 {
		return nil
	}

	copyCmd := CopyCommand{
		cmd: &instructions.CopyCommand{
			SourcesAndDest:  instructions.SourcesAndDest{SourcePaths: unresolvedSrcs, DestPath: dest, SourceContents: heredocs},
			Chown:           a.cmd.Chown,
			Chmod:           a.cmd.Chmod,
			Link:            a.cmd.Link,
			ExcludePatterns: a.cmd.ExcludePatterns,
		},
		fileContext:  a.fileContext,
		srcsResolved: kConfig.FF.AddResolveOnce,
	}

	if err := copyCmd.ExecuteCommand(config, buildArgs); err != nil {
		return fmt.Errorf("executing copy command: %w", err)
	}
	a.snapshotFiles = append(a.snapshotFiles, copyCmd.snapshotFiles...)
	return nil
}

func copyCachedSource(src, dest string, owner *util.Owner, perm os.FileMode, checksum digest.Digest, dirPerm ...os.FileMode) error {
	f, err := util.FSys.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	digester := digest.Canonical.Digester()
	if err := util.CreateFile(dest, io.TeeReader(f, digester.Hash()), perm, owner, dirPerm...); err != nil {
		return err
	}
	got := digester.Digest()
	if got != checksum {
		return fmt.Errorf("cached digest mismatch for %s: got %s, want %s", src, got, checksum)
	}
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	return os.Chtimes(dest, fi.ModTime(), fi.ModTime())
}

func RequireAddChecksum(cmd *instructions.AddCommand, fileContext util.FileContext, replacementEnvs []string) error {
	srcs, _, err := util.ResolveEnvAndWildcards(cmd.SourcesAndDest, fileContext, replacementEnvs, kConfig.FF.CopyLink && cmd.Link)
	if err != nil {
		return err
	}
	if cmd.Checksum != "" {
		_, err := ResolveChecksum(cmd.Checksum, srcs, replacementEnvs)
		return err
	}
	for _, src := range srcs {
		if util.IsSrcRemoteFileURL(src) {
			return fmt.Errorf("--require-add-checksum: ADD %s has no --checksum", src)
		}
	}
	return nil
}

func ResolveChecksum(raw string, srcs []string, replacementEnvs []string) (digest.Digest, error) {
	if len(srcs) > 1 {
		return "", errors.New("checksum can't be specified for multiple sources")
	}
	resolved, err := util.ResolveEnvironmentReplacement(raw, replacementEnvs, false)
	if err != nil {
		return "", fmt.Errorf("resolving checksum: %w", err)
	}
	checksum, err := digest.Parse(resolved)
	if err != nil {
		return "", fmt.Errorf("invalid checksum digest format: %w", err)
	}
	return checksum, nil
}

// FilesToSnapshot should return an empty array if still nil; no files were changed
func (a *AddCommand) FilesToSnapshot() []string {
	return a.snapshotFiles
}

// String returns some information about the command for the image config
func (a *AddCommand) String() string {
	return a.cmd.String()
}

func (a *AddCommand) OnlyRemoteSources() bool {
	return a.remoteOnly
}

func (a *AddCommand) CacheKey(replacementEnvs []string) (string, error) {
	return resolvedCacheKey(a.cmd.String(), a.cmd.SourceContents, replacementEnvs)
}

func (a *AddCommand) FilesUsedFromContext(config *v1.Config, buildArgs *dockerfile.BuildArgs) ([]string, error) {
	return addCmdFilesUsedFromContext(config, buildArgs, a.cmd, a.fileContext)
}

func (a *AddCommand) MetadataOnly() bool {
	return false
}

func (a *AddCommand) RequiresUnpackedFS() bool {
	return true
}

func (a *AddCommand) ShouldCacheOutput() bool {
	return a.shdCache
}

func (a *AddCommand) HasIndependentCacheKey() bool {
	if !kConfig.FF.CopyLink || !a.cmd.Link {
		return false
	}
	if !kConfig.FF.ResolveCacheKey {
		return !namesVariables(a.cmd.String(), a.cmd.SourceContents)
	}
	return true
}

// CacheCommand returns true since this command should be cached
func (a *AddCommand) CacheCommand(img v1.Image) DockerCommand {
	return &CachingAddCommand{
		caching:     caching{img: img},
		cmd:         a.cmd,
		fileContext: a.fileContext,
	}
}

type CachingAddCommand struct {
	BaseCommand
	caching
	cmd         *instructions.AddCommand
	fileContext util.FileContext
}

func (ca *CachingAddCommand) FilesUsedFromContext(config *v1.Config, buildArgs *dockerfile.BuildArgs) ([]string, error) {
	return addCmdFilesUsedFromContext(config, buildArgs, ca.cmd, ca.fileContext)
}

func (ca *CachingAddCommand) MetadataOnly() bool {
	return false
}

func (ca *CachingAddCommand) String() string {
	if ca.cmd == nil {
		return "nil command"
	}
	return ca.cmd.String()
}

func (ca *CachingAddCommand) CacheKey(replacementEnvs []string) (string, error) {
	return resolvedCacheKey(ca.cmd.String(), ca.cmd.SourceContents, replacementEnvs)
}

func (ca *CachingAddCommand) HasIndependentCacheKey() bool {
	if !kConfig.FF.CopyLink || !ca.cmd.Link {
		return false
	}
	if !kConfig.FF.ResolveCacheKey {
		return !namesVariables(ca.cmd.String(), ca.cmd.SourceContents)
	}
	return true
}

func addCmdFilesUsedFromContext(config *v1.Config, buildArgs *dockerfile.BuildArgs, cmd *instructions.AddCommand,
	fileContext util.FileContext,
) ([]string, error) {
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)

	srcs, _, err := util.ResolveEnvAndWildcards(cmd.SourcesAndDest, fileContext, replacementEnvs, kConfig.FF.CopyLink && cmd.Link)
	if err != nil {
		return nil, err
	}

	files := []string{}
	for _, src := range srcs {
		if util.IsSrcRemoteFileURL(src) {
			continue
		}
		if util.IsFileLocalTarArchive(src) {
			continue
		}
		fullPath := filepath.Join(fileContext.Root, src)
		// ExecuteCommand unpacks a local archive through fullPath, not through followSource
		if (!kConfig.FF.AddUnpack || cmd.Unpack == nil || *cmd.Unpack) && util.IsFileLocalTarArchive(fullPath) {
			files = append(files, fullPath)
			continue
		}
		fullPath, err := followSource(fileContext, src)
		if err != nil {
			return nil, err
		}
		files = append(files, fullPath)
	}

	// Remote URLs and tar archives are filtered out, so the result cannot exceed the source count.
	assert.Assert("add.files-count", len(files) <= len(srcs), "addCmdFilesUsedFromContext: result exceeds source count (srcs=%d, files=%d)", len(srcs), len(files))
	logrus.Infof("Using files from context: %v", files)
	return files, nil
}
