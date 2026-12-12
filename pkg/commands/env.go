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
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
)

type EnvCommand struct {
	BaseCommand
	cmd *instructions.EnvCommand
}

func (e *EnvCommand) ExecuteCommand(config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	newEnvs := e.cmd.Env
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
	err := util.UpdateConfigEnv(newEnvs, config, replacementEnvs)
	if err != nil {
		return err
	}
	// 3344: An ENV declared after an ARG of the same name overrides it.
	for _, keyVal := range newEnvs {
		buildArgs.RemoveArg(keyVal.Key)
	}
	return nil
}

func (e *EnvCommand) Hint(config v1.Config, buildArgs *dockerfile.BuildArgs) error {
	if !kConfig.FF.LayerHints {
		return nil
	}
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
	for _, keyVal := range e.cmd.Env {
		key, err := util.ResolveEnvironmentReplacement(keyVal.Key, replacementEnvs, false)
		if err != nil {
			return err
		}
		value, err := util.ResolveEnvironmentReplacement(keyVal.Value, replacementEnvs, false)
		if err != nil {
			return err
		}
		if hint.ContainsToken(value) {
			hint.Report(hint.EnvSecret, "%s holds a token and is stored in the image config, use RUN --mount=type=secret,env=%s", key, key)
		}
	}
	return nil
}

// String returns some information about the command for the image config history
func (e *EnvCommand) String() string {
	return e.cmd.String()
}
