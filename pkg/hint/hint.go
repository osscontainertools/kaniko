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

package hint

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/attribute"
)

type Rule string

// Keep ValidateFailures in sync when adding rules.
const (
	SnapshotCacheDir        Rule = "SnapshotCacheDir"
	SnapshotVCSDir          Rule = "SnapshotVCSDir"
	SnapshotSensitiveFile   Rule = "SnapshotSensitiveFile"
	SnapshotUnchanged       Rule = "SnapshotUnchanged"
	SnapshotRemovedLater    Rule = "SnapshotRemovedLater"
	SnapshotMetadataRewrite Rule = "SnapshotMetadataRewrite"
	SnapshotNonReproducible Rule = "SnapshotNonReproducible"
	ForeignArch             Rule = "ForeignArch"
	ElfLoaderMissing        Rule = "ElfLoaderMissing"
	EntrypointNotRunnable   Rule = "EntrypointNotRunnable"
	RunApkCacheMount        Rule = "RunApkCacheMount"
	RunSecret               Rule = "RunSecret"
	WorkdirIgnored          Rule = "WorkdirIgnored"
	EnvSecret               Rule = "EnvSecret"
	EnvBuildOnly            Rule = "EnvBuildOnly"
	ArgSecret               Rule = "ArgSecret"
	DanglingSymlink         Rule = "DanglingSymlink"
	BrokenShebang           Rule = "BrokenShebang"
	UserUnknown             Rule = "UserUnknown"
	GroupUnknown            Rule = "GroupUnknown"
)

var (
	ignoredHints map[Rule]struct{}
	fatalHints   map[Rule]struct{}
	failureMu    sync.Mutex
	failure      Rule
)

func init() {
	ignoredHints = parseRules(os.Getenv("KANIKO_IGNORE_HINTS"))
	fatalHints = parseRules(os.Getenv("KANIKO_FAIL_ON_HINTS"))
}

func parseRules(val string) map[Rule]struct{} {
	rules := make(map[Rule]struct{})
	for name := range strings.SplitSeq(val, ",") {
		name = strings.TrimSpace(name)
		if name != "" {
			rules[Rule(name)] = struct{}{}
		}
	}
	return rules
}

func ValidateFailures(enabled bool) error {
	if len(fatalHints) > 0 && !enabled {
		return fmt.Errorf("KANIKO_FAIL_ON_HINTS requires FF_KANIKO_LAYER_HINTS=true")
	}
	for rule := range fatalHints {
		switch rule {
		case SnapshotCacheDir, SnapshotVCSDir, SnapshotSensitiveFile, SnapshotUnchanged,
			SnapshotRemovedLater, SnapshotMetadataRewrite, SnapshotNonReproducible,
			ForeignArch, ElfLoaderMissing, EntrypointNotRunnable, RunApkCacheMount, RunSecret,
			WorkdirIgnored, EnvSecret, EnvBuildOnly, ArgSecret, DanglingSymlink, BrokenShebang,
			UserUnknown, GroupUnknown:
		default:
			return fmt.Errorf("KANIKO_FAIL_ON_HINTS: unknown hint %q", rule)
		}
	}
	return nil
}

func ClearFailure() {
	if len(fatalHints) == 0 {
		return
	}
	failureMu.Lock()
	failure = ""
	failureMu.Unlock()
}

func Failure() error {
	if len(fatalHints) == 0 {
		return nil
	}
	failureMu.Lock()
	defer failureMu.Unlock()
	if failure != "" {
		return fmt.Errorf("build failed on hint %s (KANIKO_FAIL_ON_HINTS)", failure)
	}
	return nil
}

func Report(rule Rule, format string, args ...any) {
	_, fatal := fatalHints[rule]
	if _, ignored := ignoredHints[rule]; ignored && !fatal {
		return
	}
	msg := fmt.Sprintf(format, args...)
	logrus.Infof("HINT %s: %s", rule, msg)
	timing.AddEvent("kaniko.hint",
		attribute.String("kaniko.hint.rule", string(rule)),
		attribute.String("kaniko.hint.message", msg),
	)
	if fatal {
		failureMu.Lock()
		if failure == "" {
			failure = rule
		}
		failureMu.Unlock()
	}
}
