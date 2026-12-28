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

package cmd

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/osscontainertools/kaniko/testutil"
)

func TestSkipPath(t *testing.T) {
	tests := []struct {
		description string
		path        string
		expected    bool
	}{
		{
			description: "path is a http url",
			path:        "http://test",
			expected:    true,
		},
		{
			description: "path is a https url",
			path:        "https://test",
			expected:    true,
		},
		{
			description: "path is a empty",
			path:        "",
			expected:    true,
		},
		{
			description: "path is already abs",
			path:        "/tmp/test",
			expected:    true,
		},
		{
			description: "path is relative",
			path:        ".././test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			testutil.CheckDeepEqual(t, tt.expected, shdSkip(tt.path))
		})
	}
}

func TestIsURL(t *testing.T) {
	tests := []struct {
		description string
		path        string
		expected    bool
	}{
		{
			description: "path is a http url",
			path:        "http://test",
			expected:    true,
		},
		{
			description: "path is a https url",
			path:        "https://test",
			expected:    true,
		},
		{
			description: "path is a empty",
			path:        "",
		},
		{
			description: "path is already abs",
			path:        "/tmp/test",
		},
		{
			description: "path is relative",
			path:        ".././test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			testutil.CheckDeepEqual(t, tt.expected, util.IsURL(tt.path))
		})
	}
}

// mz880: the build must not depend on the umask of the process that launched kaniko.
func TestPinUmask(t *testing.T) {
	tests := []struct {
		description string
		fixedUmask  bool
		expected    uint64
	}{
		{
			description: "flag off keeps the launcher's umask",
			expected:    0o077,
		},
		{
			description: "flag on pins the umask to 022",
			fixedUmask:  true,
			expected:    0o022,
		},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			previousFlag := config.FF.FixedUmask
			config.FF.FixedUmask = tt.fixedUmask
			previousUmask := syscall.Umask(0o077)
			t.Cleanup(func() {
				config.FF.FixedUmask = previousFlag
				syscall.Umask(previousUmask)
			})

			pinUmask()

			current := syscall.Umask(0)
			syscall.Umask(current)
			testutil.CheckDeepEqual(t, tt.expected, uint64(current))

			// RUN commands are child processes, they inherit the umask.
			out, err := exec.Command("sh", "-c", "umask").Output()
			if err != nil {
				t.Fatalf("running umask: %v", err)
			}
			inherited, err := strconv.ParseUint(strings.TrimSpace(string(out)), 8, 32)
			if err != nil {
				t.Fatalf("parsing umask %q: %v", out, err)
			}
			testutil.CheckDeepEqual(t, tt.expected, inherited)
		})
	}
}
