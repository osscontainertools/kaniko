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

package util

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"

	securejoin "github.com/cyphar/filepath-securejoin"
	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
)

var openat2Usable = sync.OnceValue(func() bool {
	fd, err := unix.Openat2(unix.AT_FDCWD, "/", &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		logrus.Debugf("openat2 unavailable, resolving paths with SecureJoin: %v", err)
		return false
	} else {
		unix.Close(fd)
		return true
	}
})

// gobra start

// containedJoin resolves unsafePath within root like securejoin.SecureJoin.
// unsafePath must be cleaned and must not start with "..".
// @ trusted
// @ ensures err == nil ==> filepath.Resolved(root, ret) && filepath.IsClean(ret)
// @ decreases
func containedJoin(root, unsafePath string) (ret string, err error) {
	// SecureJoin needs at most one lstat for a single element, a successful openat2 needs a close as well.
	if !config.FF.FastSecureJoin || !openat2Usable() || !strings.Contains(strings.TrimPrefix(unsafePath, "/"), "/") {
		return securejoin.SecureJoin(root, unsafePath)
	}
	joined := filepath.Join(root, unsafePath)
	fd, err := unix.Openat2(unix.AT_FDCWD, joined, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if err == nil {
		unix.Close(fd)
		resolved, resolveErr := securejoin.SecureJoin(root, unsafePath)
		assert.Assert("util.contained-join.matches-securejoin", resolveErr == nil && resolved == joined, "containedJoin resolves %q under %q like SecureJoin, got %q, SecureJoin %q (%v)", unsafePath, root, joined, resolved, resolveErr)
		return joined, nil
	} else if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) {
		// The walk stopped before any symlink, and nothing can exist below where it stopped.
		resolved, resolveErr := securejoin.SecureJoin(root, unsafePath)
		assert.Assert("util.contained-join.matches-securejoin", resolveErr == nil && resolved == joined, "containedJoin resolves %q under %q like SecureJoin, got %q, SecureJoin %q (%v)", unsafePath, root, joined, resolved, resolveErr)
		return joined, nil
	} else {
		return securejoin.SecureJoin(root, unsafePath)
	}
}

// gobra end
