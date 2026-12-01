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

package commands

import (
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

// MaintainerCommand handles the deprecated MAINTAINER instruction. The resolved
// value is exposed via Maintainer so the executor can set it on the image config
// file, which is not reachable through ExecuteCommand's *v1.Config.
type MaintainerCommand struct {
	BaseCommand
	cmd        *instructions.MaintainerCommand
	maintainer string
}

func (m *MaintainerCommand) ExecuteCommand(config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
	resolved, err := util.ResolveEnvironmentReplacement(m.cmd.Maintainer, replacementEnvs, false)
	if err != nil {
		return err
	}
	m.maintainer = resolved
	logrus.Infof("MAINTAINER is deprecated, use LABEL maintainer=%q instead", resolved)
	return nil
}

// Maintainer returns the resolved maintainer after environment expansion.
func (m *MaintainerCommand) Maintainer() string {
	return m.maintainer
}

// String returns some information about the command for the image config history
func (m *MaintainerCommand) String() string {
	return m.cmd.String()
}
