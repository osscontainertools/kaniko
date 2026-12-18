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
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/osscontainertools/kaniko/testutil"
)

func TestUpdateVolume(t *testing.T) {
	cfg := &v1.Config{
		Env: []string{
			"VOLUME=/etc",
		},
		Volumes: map[string]struct{}{},
	}

	volumes := []string{
		"/tmp",
		"/var/lib",
		"$VOLUME",
	}

	volumeCmd := &VolumeCommand{
		cmd: &instructions.VolumeCommand{
			Volumes: volumes,
		},
	}

	expectedVolumes := map[string]struct{}{
		"/tmp":     {},
		"/var/lib": {},
		"/etc":     {},
	}
	buildArgs := dockerfile.NewBuildArgs([]string{})
	err := volumeCmd.ExecuteCommand(cfg, buildArgs)
	testutil.CheckErrorAndDeepEqual(t, false, err, expectedVolumes, cfg.Volumes)
}

func TestUnsetVolume(t *testing.T) {
	prevVolumeUnset := kConfig.FF.VolumeUnset
	prevSnapshotVolumes := kConfig.FF.SnapshotVolumes
	kConfig.FF.VolumeUnset = true
	kConfig.FF.SnapshotVolumes = true
	t.Cleanup(func() {
		kConfig.FF.VolumeUnset = prevVolumeUnset
		kConfig.FF.SnapshotVolumes = prevSnapshotVolumes
	})

	cfg := &v1.Config{
		Env: []string{
			"VOLUME=/etc",
		},
		Volumes: map[string]struct{}{
			"/keep":    {},
			"/tmp":     {},
			"/var/lib": {},
			"/etc":     {},
		},
	}

	volumeCmd := &VolumeCommand{
		cmd: &instructions.VolumeCommand{
			Volumes: []string{"/tmp", "/var/lib/", "$VOLUME", "/missing"},
			Unset:   true,
		},
	}

	expectedVolumes := map[string]struct{}{
		"/keep": {},
	}
	buildArgs := dockerfile.NewBuildArgs([]string{})
	err := volumeCmd.ExecuteCommand(cfg, buildArgs)
	testutil.CheckErrorAndDeepEqual(t, false, err, expectedVolumes, cfg.Volumes)

	// Unsetting the final volume clears config.Volumes to nil.
	clearCmd := &VolumeCommand{
		cmd: &instructions.VolumeCommand{
			Volumes: []string{"/keep"},
			Unset:   true,
		},
	}
	err = clearCmd.ExecuteCommand(cfg, buildArgs)
	testutil.CheckErrorAndDeepEqual(t, false, err, map[string]struct{}(nil), cfg.Volumes)

	t.Run("flag disabled returns error", func(t *testing.T) {
		kConfig.FF.VolumeUnset = false
		t.Cleanup(func() { kConfig.FF.VolumeUnset = true })

		err := clearCmd.ExecuteCommand(&v1.Config{Volumes: map[string]struct{}{"/keep": {}}}, buildArgs)
		if err == nil {
			t.Fatal("expected error when FF_KANIKO_VOLUME_UNSET is false")
		}
	})

	t.Run("unset removes volume ignore list entry", func(t *testing.T) {
		kConfig.FF.SnapshotVolumes = false
		t.Cleanup(func() { kConfig.FF.SnapshotVolumes = true })

		util.AddVolumePathToIgnoreList("/temp/volume/")
		if !util.CheckIgnoreList("/temp/volume/file") {
			t.Fatal("expected volume path to be ignored before unset")
		}

		unsetCmd := &VolumeCommand{
			cmd: &instructions.VolumeCommand{
				Volumes: []string{"/temp/volume"},
				Unset:   true,
			},
		}
		err := unsetCmd.ExecuteCommand(&v1.Config{
			Volumes: map[string]struct{}{"/temp/volume": {}},
		}, buildArgs)
		if err != nil {
			t.Fatalf("unexpected unset error: %v", err)
		}
		if util.CheckIgnoreList("/temp/volume/file") {
			t.Error("expected volume ignore list entry to be removed")
		}
	})
}
