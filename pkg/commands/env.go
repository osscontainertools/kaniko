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
	"fmt"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
)

var buildOnlyEnvs = map[string]bool{
	"DEBIAN_FRONTEND":               true,
	"DEBCONF_NONINTERACTIVE_SEEN":   true,
	"DEBCONF_NOWARNINGS":            true,
	"PIP_NO_CACHE_DIR":              true,
	"PIP_DISABLE_PIP_VERSION_CHECK": true,
	"PIP_ROOT_USER_ACTION":          true,
	"PIP_PROGRESS_BAR":              true,
	"NPM_CONFIG_LOGLEVEL":           true,
	"NPM_CONFIG_UPDATE_NOTIFIER":    true,
	"NPM_CONFIG_FUND":               true,
	"NPM_CONFIG_AUDIT":              true,
	"POETRY_NO_INTERACTION":         true,
	"UV_COMPILE_BYTECODE":           true,
	"UV_LINK_MODE":                  true,
	"HOMEBREW_NO_AUTO_UPDATE":       true,
	"HOMEBREW_NO_INSTALL_CLEANUP":   true,
}

type EnvCommand struct {
	BaseCommand
	cmd *instructions.EnvCommand
}

func (e *EnvCommand) ExecuteCommand(config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	newEnvs := e.cmd.Env
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)

	if e.cmd.Unset {
		if !kConfig.FF.EnvUnset {
			return fmt.Errorf("ENV --unset requires FF_KANIKO_ENV_UNSET=true")
		}
		for _, keyVal := range newEnvs {
			key, err := util.ResolveEnvironmentReplacement(keyVal.Key, replacementEnvs, false)
			if err != nil {
				return err
			}
			util.DeleteConfigEnv(key, config)
			buildArgs.RemoveArg(key)
		}
		return nil
	}

	err := util.UpdateConfigEnv(newEnvs, config, replacementEnvs)
	if err != nil {
		return err
	}
	if kConfig.FF.LayerHints {
		for _, keyVal := range newEnvs {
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
			switch {
			case dockerfile.IsBuiltinBuildArg(key):
				hint.Report(hint.EnvBuildOnly, "%s is stored in the image config, it is a predefined ARG, pass it with --build-arg %s", key, key)
			case buildOnlyEnvs[key]:
				hint.Report(hint.EnvBuildOnly, "%s only affects the build and is stored in the image config, use ARG %s", key, key)
			}
		}
	}
	// 3344: An ENV declared after an ARG of the same name overrides it.
	for _, keyVal := range newEnvs {
		buildArgs.RemoveArg(keyVal.Key)
	}
	return nil
}

// String returns some information about the command for the image config history
func (e *EnvCommand) String() string {
	return e.cmd.String()
}
