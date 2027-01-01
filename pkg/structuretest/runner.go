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

package structuretest

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/sirupsen/logrus"
)

// Run executes all configured structure tests against img without mutating img
// or the filesystem.
func Run(cfg *Config, img v1.Image, rootDir string, unpacked bool) error {
	var failures []string

	if cfg.MetadataTest != nil {
		cf, err := img.ConfigFile()
		if err != nil {
			return fmt.Errorf("reading image config for structure tests: %w", err)
		}
		failures = append(failures, recordTestResult("metadataTest", runMetadataTest(cfg.MetadataTest, cf.Config))...)
	}

	if len(cfg.FileExistenceTests) > 0 || len(cfg.FileContentTests) > 0 {
		requests := buildFileRequests(cfg)
		entries, err := inspectFiles(img, rootDir, unpacked, requests)
		if err != nil {
			return fmt.Errorf("inspecting image files for structure tests: %w", err)
		}
		for _, t := range cfg.FileExistenceTests {
			label := fmt.Sprintf("fileExistenceTest %q (%s)", t.Name, t.Path)
			entry := entries[filepath.Clean("/"+t.Path)]
			failures = append(failures, recordTestResult(label, evalFileExistenceTest(t, entry))...)
		}
		for _, t := range cfg.FileContentTests {
			label := fmt.Sprintf("fileContentTest %q (%s)", t.Name, t.Path)
			entry := entries[filepath.Clean("/"+t.Path)]
			failures = append(failures, recordTestResult(label, evalFileContentTest(t, entry))...)
		}
	}

	if len(failures) > 0 {
		return fmt.Errorf("structure tests failed (%d failure(s)):\n  - %s", len(failures), strings.Join(failures, "\n  - "))
	}
	return nil
}

func recordTestResult(label string, testFailures []string) []string {
	if len(testFailures) == 0 {
		logrus.Infof("Structure test PASS: %s", label)
		return nil
	}
	for _, msg := range testFailures {
		logrus.Errorf("Structure test FAIL: %s", msg)
	}
	return testFailures
}

func buildFileRequests(cfg *Config) map[string]bool {
	requests := make(map[string]bool, len(cfg.FileExistenceTests)+len(cfg.FileContentTests))
	for _, t := range cfg.FileExistenceTests {
		clean := filepath.Clean("/" + t.Path)
		_, exists := requests[clean]
		if !exists {
			requests[clean] = false
		}
	}
	for _, t := range cfg.FileContentTests {
		requests[filepath.Clean("/"+t.Path)] = true
	}
	return requests
}

func runMetadataTest(mt *MetadataTest, cfg v1.Config) []string {
	var failures []string

	envMap := parseEnv(cfg.Env)
	failures = append(failures, checkKeyValues("env var", slices.Concat(mt.EnvVars, mt.Env), envMap)...)
	for _, unbound := range mt.UnboundEnvVars {
		actual, ok := envMap[unbound.Key]
		if ok {
			failures = append(failures, fmt.Sprintf("metadataTest: env var %q should not be set (got %q)", unbound.Key, actual))
		}
	}

	failures = append(failures, checkKeyValues("label", mt.Labels, cfg.Labels)...)

	for _, port := range mt.ExposedPorts {
		if !portExposed(cfg.ExposedPorts, port) {
			failures = append(failures, fmt.Sprintf("metadataTest: port %q is not exposed", port))
		}
	}
	for _, port := range mt.UnexposedPorts {
		if portExposed(cfg.ExposedPorts, port) {
			failures = append(failures, fmt.Sprintf("metadataTest: port %q should not be exposed", port))
		}
	}

	for _, vol := range mt.Volumes {
		_, ok := cfg.Volumes[vol]
		if !ok {
			failures = append(failures, fmt.Sprintf("metadataTest: volume %q is not mounted", vol))
		}
	}
	for _, vol := range mt.UnmountedVolumes {
		_, ok := cfg.Volumes[vol]
		if ok {
			failures = append(failures, fmt.Sprintf("metadataTest: volume %q should not be mounted", vol))
		}
	}

	if mt.Entrypoint != nil && !slices.Equal(cfg.Entrypoint, *mt.Entrypoint) {
		failures = append(failures, fmt.Sprintf("metadataTest: entrypoint %v does not match expected %v", cfg.Entrypoint, *mt.Entrypoint))
	}
	if mt.Cmd != nil && !slices.Equal(cfg.Cmd, *mt.Cmd) {
		failures = append(failures, fmt.Sprintf("metadataTest: cmd %v does not match expected %v", cfg.Cmd, *mt.Cmd))
	}
	if mt.Workdir != nil && cfg.WorkingDir != *mt.Workdir {
		failures = append(failures, fmt.Sprintf("metadataTest: workdir %q does not match expected %q", cfg.WorkingDir, *mt.Workdir))
	}
	if mt.User != nil && cfg.User != *mt.User {
		failures = append(failures, fmt.Sprintf("metadataTest: user %q does not match expected %q", cfg.User, *mt.User))
	}

	return failures
}

func checkKeyValues(kind string, expected []KeyValue, actualMap map[string]string) []string {
	var failures []string
	for _, want := range expected {
		actual, ok := actualMap[want.Key]
		if !ok {
			failures = append(failures, fmt.Sprintf("metadataTest: %s %q is not set", kind, want.Key))
			continue
		}
		if want.IsRegex {
			if !want.re.MatchString(actual) {
				failures = append(failures, fmt.Sprintf("metadataTest: %s %q value %q does not match regex %q", kind, want.Key, actual, want.Value))
			}
		} else if actual != want.Value {
			failures = append(failures, fmt.Sprintf("metadataTest: %s %q value %q does not match expected %q", kind, want.Key, actual, want.Value))
		}
	}
	return failures
}

func parseEnv(envs []string) map[string]string {
	m := make(map[string]string, len(envs))
	for _, e := range envs {
		k, v, ok := strings.Cut(e, "=")
		if ok {
			m[k] = v
		}
	}
	return m
}

func portExposed(exposed map[string]struct{}, want string) bool {
	if strings.Contains(want, "/") {
		_, ok := exposed[want]
		if ok {
			return true
		}
		bare, cut := strings.CutSuffix(want, "/tcp")
		if cut {
			_, found := exposed[bare]
			return found
		}
		return false
	}
	for p := range exposed {
		port, _, _ := strings.Cut(p, "/")
		if port == want {
			return true
		}
	}
	return false
}

func evalFileExistenceTest(t FileExistenceTest, entry fileEntry) []string {
	if entry.err != nil {
		return []string{fmt.Sprintf("fileExistenceTest %q (%s): %v", t.Name, t.Path, entry.err)}
	}
	shouldExist := *t.ShouldExist
	if !entry.exists {
		if shouldExist {
			return []string{fmt.Sprintf("fileExistenceTest %q (%s): file does not exist", t.Name, t.Path)}
		}
		return nil
	}
	if !shouldExist {
		return []string{fmt.Sprintf("fileExistenceTest %q (%s): file should not exist", t.Name, t.Path)}
	}

	var failures []string
	if t.Permissions != "" && entry.mode.String() != t.Permissions {
		failures = append(failures, fmt.Sprintf("fileExistenceTest %q (%s): permissions %q do not match expected %q", t.Name, t.Path, entry.mode.String(), t.Permissions))
	}
	if t.UID != nil && *t.UID >= 0 && entry.uid != *t.UID {
		failures = append(failures, fmt.Sprintf("fileExistenceTest %q (%s): uid %d does not match expected %d", t.Name, t.Path, entry.uid, *t.UID))
	}
	if t.GID != nil && *t.GID >= 0 && entry.gid != *t.GID {
		failures = append(failures, fmt.Sprintf("fileExistenceTest %q (%s): gid %d does not match expected %d", t.Name, t.Path, entry.gid, *t.GID))
	}
	if t.IsExecutableBy != "" && !isExecutableBy(entry.mode, t.IsExecutableBy) {
		failures = append(failures, fmt.Sprintf("fileExistenceTest %q (%s): file mode %q is not executable by %s", t.Name, t.Path, entry.mode.String(), t.IsExecutableBy))
	}
	return failures
}

func isExecutableBy(mode os.FileMode, who string) bool {
	perm := mode.Perm()
	switch who {
	case "owner":
		return perm&0o100 != 0
	case "group":
		return perm&0o010 != 0
	case "other":
		return perm&0o001 != 0
	case "any":
		return perm&0o111 != 0
	default:
		return false
	}
}

func evalFileContentTest(t FileContentTest, entry fileEntry) []string {
	if entry.err != nil {
		return []string{fmt.Sprintf("fileContentTest %q (%s): %v", t.Name, t.Path, entry.err)}
	}
	if !entry.exists {
		return []string{fmt.Sprintf("fileContentTest %q (%s): file does not exist", t.Name, t.Path)}
	}

	var failures []string
	for i, re := range t.expectedRegexps {
		if !re.Match(entry.content) {
			failures = append(failures, fmt.Sprintf("fileContentTest %q (%s): expected content %q not found", t.Name, t.Path, t.ExpectedContents[i]))
		}
	}
	for i, re := range t.excludedRegexps {
		if re.Match(entry.content) {
			failures = append(failures, fmt.Sprintf("fileContentTest %q (%s): excluded content %q found", t.Name, t.Path, t.ExcludedContents[i]))
		}
	}
	return failures
}
