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
	"bytes"
	"debug/elf"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	securejoin "github.com/cyphar/filepath-securejoin"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

func ReportMissingELFLoaders(root string, candidates map[string]struct{}) {
	for _, path := range slices.Sorted(maps.Keys(candidates)) {
		fi, err := os.Lstat(path)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				logrus.Debugf("Checking %s for ELF loader hints: %v", path, err)
			}
			continue
		}
		if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 {
			continue
		}
		loader, err := elfInterpreter(path)
		if err != nil {
			logrus.Debugf("Checking %s for ELF loader hints: %v", path, err)
			continue
		}
		if loader == "" {
			continue
		}
		resolved, err := securejoin.SecureJoin(root, loader)
		if err != nil {
			logrus.Debugf("Resolving ELF loader %s: %v", loader, err)
			continue
		}
		info, err := os.Stat(resolved)
		excluded := util.HasFilepathPrefix(resolved, config.KanikoDir, false)
		if excluded || errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || (err == nil && !info.Mode().IsRegular()) {
			name, relErr := filepath.Rel(root, path)
			if relErr != nil {
				logrus.Debugf("Resolving ELF program path %s: %v", path, relErr)
				continue
			}
			hint.Report(hint.ElfLoaderMissing, "/%s needs %s, which is missing from the image; use a compatible base image or build a static binary", name, loader)
		} else if err != nil {
			logrus.Debugf("Checking ELF loader %s: %v", loader, err)
		}
	}
}

func elfInterpreter(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() {
		err := f.Close()
		if err != nil {
			logrus.Debugf("Closing %s after checking for ELF loader hints: %v", path, err)
		}
	}()
	var magic [4]byte
	_, err = io.ReadFull(f, magic[:])
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if string(magic[:]) != "\x7fELF" {
		return "", nil
	}
	file, err := elf.NewFile(f)
	if err != nil {
		return "", err
	}
	for _, prog := range file.Progs {
		if prog.Type != elf.PT_INTERP || prog.Filesz < 2 || prog.Filesz > 4096 {
			continue
		}
		buf := make([]byte, int(prog.Filesz))
		_, err := io.ReadFull(prog.Open(), buf)
		if err != nil {
			return "", err
		}
		if buf[len(buf)-1] != 0 || bytes.IndexByte(buf[:len(buf)-1], 0) >= 0 {
			return "", nil
		}
		loader := string(buf[:len(buf)-1])
		if filepath.IsAbs(loader) {
			return loader, nil
		}
	}
	return "", nil
}
