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
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/osscontainertools/kaniko/testutil"
)

func TestMaintainerExecute(t *testing.T) {
	tests := []struct {
		name       string
		maintainer string
		env        []string
		arg        *string
		expected   string
	}{
		{
			name:       "literal",
			maintainer: "nobody@domain.test",
			expected:   "nobody@domain.test",
		},
		{
			name:       "environment variable",
			maintainer: "${MAINTAINER_NAME}",
			env:        []string{"MAINTAINER_NAME=nobody@domain.test"},
			expected:   "nobody@domain.test",
		},
		{
			name:       "build arg",
			maintainer: "$MAINTAINER_NAME",
			arg:        ptr("nobody@domain.test"),
			expected:   "nobody@domain.test",
		},
		{
			name:       "empty",
			maintainer: `""`,
			expected:   "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := &v1.Config{Env: test.env}
			buildArgs := dockerfile.NewBuildArgs([]string{})
			if test.arg != nil {
				buildArgs.AddArg("MAINTAINER_NAME", test.arg)
			}
			cmd := &MaintainerCommand{
				cmd: &instructions.MaintainerCommand{Maintainer: test.maintainer},
			}

			err := cmd.ExecuteCommand(cfg, buildArgs)
			testutil.CheckErrorAndDeepEqual(t, false, err, test.expected, cmd.Maintainer())
		})
	}
}

func TestGetCommandMaintainer(t *testing.T) {
	previous := kConfig.FF.Maintainer
	t.Cleanup(func() { kConfig.FF.Maintainer = previous })

	cmd := &instructions.MaintainerCommand{Maintainer: "nobody@domain.test"}

	kConfig.FF.Maintainer = false
	got, err := GetCommand(cmd, util.FileContext{}, kConfig.SecretOptions{}, false, false, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Errorf("disabled flag returned %T, want nil", got)
	}

	kConfig.FF.Maintainer = true
	got, err = GetCommand(cmd, util.FileContext{}, kConfig.SecretOptions{}, false, false, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.(*MaintainerCommand); !ok {
		t.Errorf("enabled flag returned %T, want *MaintainerCommand", got)
	}
}

func ptr(value string) *string {
	return &value
}
