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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/osscontainertools/kaniko/pkg/hint"
	"golang.org/x/sys/unix"
)

type pkgManager struct {
	name     string
	index    string
	packages []string
	// every refresh touches this directory, also one that leaves the index unchanged
	refreshDir string
	// apk add --no-cache leaves no trace of the index it fetches
	noCacheFlag string
	advice      string
}

var pkgManagers = [...]pkgManager{
	{
		name:       "apt",
		index:      "/var/lib/apt/lists/*_Packages*",
		packages:   []string{"/var/lib/dpkg/info/*.list"},
		refreshDir: "/var/lib/apt/lists/partial",
		advice:     "run apt-get update in the same RUN",
	},
	{
		name:        "apk",
		index:       "/var/cache/apk/APKINDEX.*",
		packages:    []string{"/lib/apk/db/installed", "/usr/lib/apk/db/installed"},
		refreshDir:  "/var/cache/apk",
		noCacheFlag: "--no-cache",
		advice:      "use apk add --no-cache",
	},
	{
		name:       "pacman",
		index:      "/var/lib/pacman/sync/*.db",
		packages:   []string{"/var/lib/pacman/local/*/desc"},
		refreshDir: "/var/lib/pacman/sync",
		advice:     "run pacman -Sy in the same RUN",
	},
}

type PkgRefreshTimes struct {
	taken time.Time
	dirs  [len(pkgManagers)]time.Time
}

func StatPkgRefreshDirs() PkgRefreshTimes {
	// file timestamps come from the coarse clock, which lags time.Now()
	var now unix.Timespec
	_ = unix.ClockGettime(unix.CLOCK_REALTIME_COARSE, &now)
	times := PkgRefreshTimes{taken: time.Unix(now.Unix())}
	for i, m := range pkgManagers {
		info, err := os.Stat(m.refreshDir)
		if err == nil {
			times.dirs[i] = info.ModTime()
		}
	}
	return times
}

func ReportStalePkgIndex(written []string, run string, before PkgRefreshTimes) {
	after := StatPkgRefreshDirs()
	for i, m := range pkgManagers {
		matches := func(pattern string) bool {
			return slices.ContainsFunc(written, func(file string) bool {
				ok, err := filepath.Match(pattern, file)
				return err == nil && ok
			})
		}
		installed := slices.ContainsFunc(written, func(file string) bool {
			isPackage := slices.ContainsFunc(m.packages, func(pattern string) bool {
				ok, err := filepath.Match(pattern, file)
				return err == nil && ok
			})
			if !isPackage {
				return false
			}
			// chmod and chown put a file in the layer but keep its modification time
			info, err := os.Lstat(file)
			return err == nil && !info.ModTime().Before(before.taken)
		})
		if !installed || matches(m.index) || !after.dirs[i].Equal(before.dirs[i]) {
			continue
		}
		if m.noCacheFlag != "" && strings.Contains(run, m.noCacheFlag) {
			continue
		}
		indexes, err := filepath.Glob(m.index)
		if err == nil && len(indexes) > 0 {
			hint.Report(hint.RunPackageUpdateSeparate, "%s packages are installed with a package index that this RUN did not refresh, which goes stale with --cache, %s", m.name, m.advice)
		}
	}
}
