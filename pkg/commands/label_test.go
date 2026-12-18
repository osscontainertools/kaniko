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
	"reflect"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/testutil"
)

func TestUpdateLabels(t *testing.T) {
	cfg := &v1.Config{
		Labels: map[string]string{
			"foo": "bar",
		},
	}

	labels := []instructions.KeyValuePair{
		{
			Key:   "foo",
			Value: "override",
		},
		{
			Key:   "bar",
			Value: "baz",
		},
		{
			Key:   "multiword",
			Value: "lots\\ of\\ words",
		},
		{
			Key:   "backslashes",
			Value: "lots\\\\ of\\\\ words",
		},
		{
			Key:   "$label",
			Value: "foo",
		},
	}

	arguments := []string{
		"label=build_arg_label",
	}

	buildArgs := dockerfile.NewBuildArgs(arguments)
	buildArgs.AddArg("label", nil)
	expectedLabels := map[string]string{
		"foo":             "override",
		"bar":             "baz",
		"multiword":       "lots of words",
		"backslashes":     "lots\\ of\\ words",
		"build_arg_label": "foo",
	}
	err := updateLabels(labels, cfg, buildArgs)
	testutil.CheckErrorAndDeepEqual(t, false, err, expectedLabels, cfg.Labels)
}

func TestLabelUnset(t *testing.T) {
	tests := []struct {
		name     string
		labels   map[string]string
		keys     []string
		expected map[string]string
	}{
		{
			name:     "multiple inherited labels and missing key",
			labels:   map[string]string{"remove": "one", "expanded": "two", "keep": ""},
			keys:     []string{"remove", "$key", "missing"},
			expected: map[string]string{"keep": ""},
		},
		{
			name:     "all labels",
			labels:   map[string]string{"remove": "one"},
			keys:     []string{"remove"},
			expected: map[string]string{},
		},
		{
			name: "nil labels",
			keys: []string{"missing"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &v1.Config{Labels: tt.labels, Env: []string{"key=expanded"}}
			cmd := &instructions.LabelCommand{Unset: true}
			for _, key := range tt.keys {
				cmd.Labels = append(cmd.Labels, instructions.KeyValuePair{Key: key})
			}
			err := (&LabelCommand{cmd: cmd}).ExecuteCommand(cfg, dockerfile.NewBuildArgs(nil))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(cfg.Labels, tt.expected) {
				t.Errorf("labels = %v, want %v", cfg.Labels, tt.expected)
			}
		})
	}
}
