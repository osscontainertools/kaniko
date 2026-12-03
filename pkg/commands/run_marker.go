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
	"os"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

type RunMarkerCommand struct {
	BaseCommand
	cmd         *instructions.RunCommand
	Files       []string
	Deleted     map[string]struct{}
	fileContext util.FileContext
	secrets     config.SecretOptions
	shdCache    bool
}

func (r *RunMarkerCommand) ExecuteCommand(config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	// run command `touch filemarker`
	logrus.Debugf("Using new RunMarker command")
	prevFilesMap, _, err := util.GetFSInfoMap("/", map[string]os.FileInfo{})
	if err != nil {
		return err
	}
	if err := runCommandWithFlags(config, buildArgs, r.cmd, r.fileContext, r.secrets); err != nil {
		return err
	}
	_, r.Files, err = util.GetFSInfoMap("/", prevFilesMap)
	if err != nil {
		return err
	}
	r.Deleted = make(map[string]struct{}, len(prevFilesMap))
	for path := range prevFilesMap {
		r.Deleted[path] = struct{}{}
	}
	logrus.Debugf("Files changed %s", r.Files)
	return nil
}

// String returns some information about the command for the image config
func (r *RunMarkerCommand) String() string {
	return r.cmd.String()
}

func (r *RunMarkerCommand) FilesUsedFromContext(config *v1.Config, buildArgs *dockerfile.BuildArgs) ([]string, error) {
	return runCmdFilesUsedFromContext(config, buildArgs, r.cmd, r.fileContext)
}

func (r *RunMarkerCommand) FilesToSnapshot() []string {
	return r.Files
}

func (r *RunMarkerCommand) ProvidesFilesToSnapshot() bool {
	return true
}

func (r *RunMarkerCommand) IsArgsEnvsRequiredInCache() bool {
	return true
}

func (r *RunMarkerCommand) CacheKey(replacementEnvs []string) (string, error) {
	return runCacheKey(r.cmd), nil
}

func (r *RunMarkerCommand) instruction() *instructions.RunCommand {
	return r.cmd
}

// CacheCommand returns true since this command should be cached
func (r *RunMarkerCommand) CacheCommand(img v1.Image) DockerCommand {
	return &CachingRunCommand{
		caching:     caching{img: img},
		cmd:         r.cmd,
		fileContext: r.fileContext,
	}
}

func (r *RunMarkerCommand) MetadataOnly() bool {
	return false
}

func (r *RunMarkerCommand) RequiresUnpackedFS() bool {
	return true
}

func (r *RunMarkerCommand) ShouldCacheOutput() bool {
	return r.shdCache
}

func (r *RunMarkerCommand) ShouldDetectDeletedFiles() bool {
	return true
}
