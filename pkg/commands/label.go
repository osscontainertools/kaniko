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
	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

type LabelCommand struct {
	BaseCommand
	cmd *instructions.LabelCommand
}

func (r *LabelCommand) ExecuteCommand(config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	if r.cmd.Unset {
		replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
		keys := make([]string, 0, len(r.cmd.Labels))
		for _, kvp := range r.cmd.Labels {
			key, err := util.ResolveEnvironmentReplacement(kvp.Key, replacementEnvs, false)
			if err != nil {
				return err
			}
			keys = append(keys, key)
		}
		for _, key := range keys {
			logrus.Infof("Removing label %s", key)
			delete(config.Labels, key)
		}
		return nil
	}
	return updateLabels(r.cmd.Labels, config, buildArgs)
}

func updateLabels(labels []instructions.KeyValuePair, config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	prevLabelCount := len(config.Labels)
	existingLabels := config.Labels
	if existingLabels == nil {
		existingLabels = make(map[string]string)
	}
	// Let's unescape values before setting the label
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
	for index, kvp := range labels {
		key, err := util.ResolveEnvironmentReplacement(kvp.Key, replacementEnvs, false)
		if err != nil {
			return err
		}
		unescaped, err := util.ResolveEnvironmentReplacement(kvp.Value, replacementEnvs, false)
		if err != nil {
			return err
		}
		labels[index] = instructions.KeyValuePair{
			Key:   key,
			Value: unescaped,
		}
	}
	for _, kvp := range labels {
		logrus.Infof("Applying label %s=%s", kvp.Key, kvp.Value)
		existingLabels[kvp.Key] = kvp.Value
	}

	config.Labels = existingLabels
	assert.Assert("label.count-monotone", len(config.Labels) >= prevLabelCount, "LABEL must not remove labels: count went from %d to %d", prevLabelCount, len(config.Labels))
	return nil
}

// String returns some information about the command for the image config history
func (r *LabelCommand) String() string {
	return r.cmd.String()
}
