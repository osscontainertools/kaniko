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
	"path/filepath"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/osscontainertools/kaniko/pkg/assert"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

type VolumeCommand struct {
	BaseCommand
	cmd *instructions.VolumeCommand
}

func (v *VolumeCommand) ExecuteCommand(config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	logrus.Info("Cmd: VOLUME")
	volumes := v.cmd.Volumes
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
	resolvedVolumes, err := util.ResolveEnvironmentReplacementList(volumes, replacementEnvs, true)
	if err != nil {
		return err
	}
	if v.cmd.Unset {
		if !kConfig.FF.VolumeUnset {
			return fmt.Errorf("VOLUME --unset requires FF_KANIKO_VOLUME_UNSET=true")
		}
		unsetVolumes(config, resolvedVolumes)
		return nil
	}
	prevVolumeCount := len(config.Volumes)
	existingVolumes := config.Volumes
	if existingVolumes == nil {
		existingVolumes = map[string]struct{}{}
	}
	for _, volume := range resolvedVolumes {
		var x struct{}
		existingVolumes[volume] = x
		if !kConfig.FF.SnapshotVolumes {
			util.AddVolumePathToIgnoreList(volume)
		}
	}
	config.Volumes = existingVolumes
	assert.Assert("volume.count-monotone", len(config.Volumes) >= prevVolumeCount, "VOLUME must not remove volumes: count went from %d to %d", prevVolumeCount, len(config.Volumes))
	return nil
}

func unsetVolumes(config *v1.Config, resolvedVolumes []string) {
	prevVolumeCount := len(config.Volumes)
	if len(config.Volumes) > 0 {
		for _, volume := range resolvedVolumes {
			cleaned := filepath.Clean(volume)
			for existing := range config.Volumes {
				if existing == volume || filepath.Clean(existing) == cleaned {
					delete(config.Volumes, existing)
				}
			}
		}
		if len(config.Volumes) == 0 {
			config.Volumes = nil
		}
	}
	if !kConfig.FF.SnapshotVolumes {
		util.RemoveVolumePathsFromIgnoreList(resolvedVolumes)
	}
	assert.Assert("volume.unset-monotone", len(config.Volumes) <= prevVolumeCount, "VOLUME --unset must not add volumes: count went from %d to %d", prevVolumeCount, len(config.Volumes))
}

func (v *VolumeCommand) FilesToSnapshot() []string {
	return []string{}
}

func (v *VolumeCommand) String() string {
	return v.cmd.String()
}
