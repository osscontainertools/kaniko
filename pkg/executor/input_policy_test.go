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

package executor

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	"github.com/osscontainertools/kaniko/pkg/policy"
)

func fakeConftest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "conftest")
	// Deny when policy contains DENY_LOCAL / DENY_HTTP / DENY_IMAGE markers.
	content := `#!/bin/sh
set -eu
input="$2"
policy_dir=""
while [ $# -gt 0 ]; do
  case "$1" in
    --policy) policy_dir="$2"; shift 2;;
    *) shift;;
  esac
done
if grep -q DENY_LOCAL "$policy_dir"/*.rego && grep -q '"local":true' "$input"; then
  echo '[{"filename":"input.json","namespace":"docker","successes":0,"failures":[{"msg":"local input denied by policy"}]}]'
  exit 1
fi
if grep -q DENY_HTTP "$policy_dir"/*.rego && grep -q '"http":' "$input"; then
  echo '[{"filename":"input.json","namespace":"docker","successes":0,"failures":[{"msg":"input denied by policy"}]}]'
  exit 1
fi
if grep -q DENY_IMAGE "$policy_dir"/*.rego && grep -q '"image":' "$input"; then
  echo '[{"filename":"input.json","namespace":"docker","successes":0,"failures":[{"msg":"input denied by policy"}]}]'
  exit 1
fi
echo '[{"filename":"input.json","namespace":"docker","successes":1}]'
exit 0
`
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return script
}

func writePolicy(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name+".rego")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDoBuildDryrunSkipsInputPolicyEnforcement(t *testing.T) {
	testDir, cleanup := setupMultistageTests(t)
	defer cleanup()

	oldBin := policy.BinaryPath
	policy.BinaryPath = func() string { return fakeConftest(t) }
	t.Cleanup(func() { policy.BinaryPath = oldBin })

	prev := config.FF.InputPolicy
	config.FF.InputPolicy = true
	t.Cleanup(func() { config.FF.InputPolicy = prev })

	workspace := filepath.Join(testDir, "workspace")
	dockerfilePath := filepath.Join(workspace, "Dockerfile")
	if err := os.WriteFile(dockerfilePath, []byte("FROM scratch\nADD https://example.invalid/payload /payload\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	denyAllPath := writePolicy(t, workspace, "Dockerfile", "package docker\n# DENY_LOCAL\n# DENY_HTTP\n")
	p, err := policy.Load(denyAllPath)
	if err != nil {
		t.Fatal(err)
	}

	opts := &config.KanikoOptions{
		DockerfilePath:  dockerfilePath,
		SrcContext:      workspace,
		SnapshotMode:    constants.SnapshotModeFull,
		Dryrun:          true,
		InputPolicy:     p,
		InputPolicyPath: denyAllPath,
	}
	var plan bytes.Buffer
	previousOut := Out
	Out = &plan
	t.Cleanup(func() { Out = previousOut })

	if _, err := DoBuild(opts); err != nil {
		t.Fatalf("DoBuild() dry-run error = %v, want nil", err)
	}
	if !strings.Contains(plan.String(), "ADD https://example.invalid/payload /payload") {
		t.Fatalf("dry-run plan does not include ADD command:\n%s", plan.String())
	}

	t.Run("context policy remains enforced", func(t *testing.T) {
		ctxPolicy := writePolicy(t, workspace, "ctx", "package docker\n# DENY_LOCAL\n")
		cp, err := policy.Load(ctxPolicy)
		if err != nil {
			t.Fatal(err)
		}
		opts := &config.KanikoOptions{
			DockerfilePath:  dockerfilePath,
			SrcContext:      workspace,
			SnapshotMode:    constants.SnapshotModeFull,
			InputPolicy:     cp,
			InputPolicyPath: ctxPolicy,
		}
		_, err = DoBuild(opts)
		if err == nil || !strings.Contains(err.Error(), "local input denied by policy") {
			t.Fatalf("DoBuild() error = %v, want local input denied", err)
		}
	})

	t.Run("ADD policy remains enforced", func(t *testing.T) {
		addPolicy := writePolicy(t, workspace, "add", "package docker\n# DENY_HTTP\n")
		ap, err := policy.Load(addPolicy)
		if err != nil {
			t.Fatal(err)
		}
		opts := &config.KanikoOptions{
			DockerfilePath:  dockerfilePath,
			SrcContext:      workspace,
			SnapshotMode:    constants.SnapshotModeFull,
			InputPolicy:     ap,
			InputPolicyPath: addPolicy,
		}
		_, err = DoBuild(opts)
		if err == nil || !strings.Contains(err.Error(), "input denied by policy") {
			t.Fatalf("DoBuild() error = %v, want add input denied", err)
		}
	})
}
