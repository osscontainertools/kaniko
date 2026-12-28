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

package snapshot

import (
	"path/filepath"
	"regexp"
	"slices"

	"github.com/osscontainertools/kaniko/pkg/hint"
)

type pkgManager struct {
	name     string
	index    string
	packages []string
	// apt and pacman leave an unchanged index untouched, so the files do not show every refresh
	freshInRun *regexp.Regexp
	advice     string
}

var pkgManagers = [...]pkgManager{
	{
		name:       "apt",
		index:      "/var/lib/apt/lists/*_Packages*",
		packages:   []string{"/var/lib/dpkg/info/*.list"},
		freshInRun: regexp.MustCompile(`(^|\s)update($|[\s;&|)'"])`),
		advice:     "run apt-get update in the same RUN",
	},
	{
		name:       "apk",
		index:      "/var/cache/apk/APKINDEX.*",
		packages:   []string{"/lib/apk/db/installed", "/usr/lib/apk/db/installed"},
		freshInRun: regexp.MustCompile(`(^|\s)--no-cache($|[\s;&|)'"])`),
		advice:     "use apk add --no-cache",
	},
	{
		name:       "pacman",
		index:      "/var/lib/pacman/sync/*.db",
		packages:   []string{"/var/lib/pacman/local/*/desc"},
		freshInRun: regexp.MustCompile(`(^|\s)(-S[a-z]*y|--refresh)`),
		advice:     "run pacman -Sy in the same RUN",
	},
}

// PkgIndexes holds per package manager the line of the RUN that put its index into the image, 0 for none.
type PkgIndexes [len(pkgManagers)]int

func ReportStalePkgIndex(written []string, run string, line int, indexes PkgIndexes) PkgIndexes {
	for i, m := range pkgManagers {
		matches := func(pattern string) bool {
			return slices.ContainsFunc(written, func(file string) bool {
				ok, err := filepath.Match(pattern, file)
				return err == nil && ok
			})
		}
		switch {
		case matches(m.index):
			indexes[i] = line
		case indexes[i] != 0 && !m.freshInRun.MatchString(run) && slices.ContainsFunc(m.packages, matches):
			hint.Report(hint.RunPackageUpdateSeparate, "%s packages are installed with the package index from line %d, which goes stale with --cache, %s", m.name, indexes[i], m.advice)
		}
	}
	return indexes
}
