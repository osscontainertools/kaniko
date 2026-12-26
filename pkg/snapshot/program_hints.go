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
	"debug/elf"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/containerd/platforms"
	securejoin "github.com/cyphar/filepath-securejoin"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	specs "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

var compat32 = map[string]string{"amd64": "386", "arm64": "arm", "mips64": "mips", "mips64le": "mipsle"}

var archAliases = map[string][]string{"386": {"i686"}, "amd64": {"x86_64", "x86-64", "x64"}, "arm64": {"aarch64"}}

func ReportProgramHints(cfg v1.Config, target string) {
	target = platforms.Normalize(specs.Platform{Architecture: target}).Architecture
	path := ""
	for _, env := range cfg.Env {
		value, ok := strings.CutPrefix(env, "PATH=")
		if ok {
			path = value
		}
	}
	dirs := []string{}
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) || util.CheckIgnoreList(dir) {
			continue
		}
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				logrus.Debugf("Resolving %s for program hints: %v", dir, err)
			}
			continue
		}
		if !util.CheckIgnoreList(resolved) && !slices.Contains(dirs, resolved) {
			dirs = append(dirs, resolved)
		}
	}
	var healthcheck []string
	if cfg.Healthcheck != nil && len(cfg.Healthcheck.Test) > 0 && cfg.Healthcheck.Test[0] == "CMD" {
		healthcheck = cfg.Healthcheck.Test[1:]
	}
	programs := []string{}
	for _, command := range [][]string{cfg.Entrypoint, cfg.Cmd, healthcheck} {
		if len(command) == 0 || command[0] == "" {
			continue
		}
		switch {
		case filepath.IsAbs(command[0]):
			programs = append(programs, command[0])
		case strings.Contains(command[0], "/"):
			programs = append(programs, filepath.Join("/", cfg.WorkingDir, command[0]))
		default:
			for _, dir := range dirs {
				candidate := filepath.Join(dir, command[0])
				fi, err := os.Stat(candidate)
				if err != nil {
					if !errors.Is(err, fs.ErrNotExist) {
						logrus.Debugf("Looking up %s for foreign architecture: %v", candidate, err)
					}
					continue
				}
				if fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0 {
					programs = append(programs, candidate)
					break
				}
			}
		}
	}
	seen := map[string]bool{}
	byArch := map[string][]string{}
	byLoader := map[string][]string{}
	for _, root := range slices.Concat(programs, dirs) {
		err := fs.WalkDir(util.FSys, root, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				if !errors.Is(err, fs.ErrNotExist) {
					logrus.Debugf("Walking %s for program hints: %v", file, err)
				}
				return nil
			}
			if d.IsDir() {
				if file == root && slices.Contains(dirs, root) {
					return nil
				}
				return fs.SkipDir
			}
			if strings.HasPrefix(filepath.Base(file), "qemu-") {
				return nil
			}
			resolved, err := filepath.EvalSymlinks(file)
			if err != nil {
				if !errors.Is(err, fs.ErrNotExist) {
					logrus.Debugf("Resolving %s for foreign architecture: %v", file, err)
				}
				return nil
			}
			if seen[resolved] || util.CheckIgnoreList(resolved) {
				return nil
			}
			fi, err := os.Lstat(resolved)
			if err != nil {
				logrus.Debugf("Checking %s for program hints: %v", resolved, err)
				return nil
			}
			if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 || fi.Size() < 20 {
				return nil
			}
			f, err := util.FSys.Open(resolved)
			if err != nil {
				logrus.Debugf("Opening %s for program hints: %v", resolved, err)
				return nil
			}
			defer func() {
				err := f.Close()
				if err != nil {
					logrus.Debugf("Closing %s after checking it for program hints: %v", resolved, err)
				}
			}()
			r, ok := f.(io.ReaderAt)
			if !ok {
				logrus.Debugf("Checking %s for program hints: not seekable", resolved)
				return nil
			}
			var header [20]byte
			_, err = r.ReadAt(header[:], 0)
			if err != nil {
				logrus.Debugf("Reading %s for program hints: %v", resolved, err)
				return nil
			}
			arch := elfArch(header)
			if arch == "" {
				return nil
			}
			if arch != target && compat32[target] != arch {
				name := filepath.Base(file)
				named := strings.Contains(name, arch) || slices.ContainsFunc(archAliases[arch], func(alias string) bool { return strings.Contains(name, alias) })
				if named && !slices.Contains(programs, file) {
					return nil
				}
				seen[resolved] = true
				byArch[arch] = append(byArch[arch], file)
				return nil
			}
			seen[resolved] = true
			loader, err := elfInterpreter(r)
			if err != nil {
				logrus.Debugf("Reading the ELF loader of %s: %v", resolved, err)
				return nil
			}
			if loader == "" {
				return nil
			}
			interpreter, err := securejoin.SecureJoin(config.RootDir, loader)
			if err != nil {
				logrus.Debugf("Resolving ELF loader %s: %v", loader, err)
				return nil
			}
			info, err := os.Stat(interpreter)
			excluded := util.HasFilepathPrefix(interpreter, config.KanikoDir, false)
			switch {
			case excluded || errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || (err == nil && !info.Mode().IsRegular()):
				byLoader[loader] = append(byLoader[loader], file)
			case err != nil:
				logrus.Debugf("Checking ELF loader %s: %v", loader, err)
			}
			return nil
		})
		if err != nil {
			logrus.Debugf("Walking %s for program hints: %v", root, err)
		}
	}
	for _, arch := range slices.Sorted(maps.Keys(byArch)) {
		foreign := byArch[arch]
		if len(foreign) == 1 {
			hint.Report(hint.ForeignArch, "%s is built for %s, but the stage targets %s, use the %s build or cross-compile for %s", foreign[0], arch, target, target, target)
			continue
		}
		hint.Report(hint.ForeignArch, "%s and %d more are built for %s, but the stage targets %s, use the %s build or cross-compile for %s", foreign[0], len(foreign)-1, arch, target, target, target)
	}
	for _, loader := range slices.Sorted(maps.Keys(byLoader)) {
		broken := byLoader[loader]
		if len(broken) == 1 {
			hint.Report(hint.ElfLoaderMissing, "%s needs %s, which is missing from the image; use a compatible base image or build a static binary", broken[0], loader)
			continue
		}
		hint.Report(hint.ElfLoaderMissing, "%s and %d more need %s, which is missing from the image; use a compatible base image or build a static binary", broken[0], len(broken)-1, loader)
	}
}

func elfInterpreter(r io.ReaderAt) (string, error) {
	file, err := elf.NewFile(r)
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
		loader, rest, terminated := strings.Cut(string(buf), "\x00")
		if terminated && rest == "" && filepath.IsAbs(loader) {
			return loader, nil
		}
	}
	return "", nil
}

func elfArch(h [20]byte) string {
	if string(h[:4]) != "\x7fELF" || h[elf.EI_VERSION] != byte(elf.EV_CURRENT) {
		return ""
	}
	class := elf.Class(h[elf.EI_CLASS])
	data := elf.Data(h[elf.EI_DATA])
	var order binary.ByteOrder
	switch data {
	case elf.ELFDATA2LSB:
		order = binary.LittleEndian
	case elf.ELFDATA2MSB:
		order = binary.BigEndian
	default:
		return ""
	}
	typ := elf.Type(order.Uint16(h[16:18]))
	if typ != elf.ET_EXEC && typ != elf.ET_DYN {
		return ""
	}
	switch elf.Machine(order.Uint16(h[18:20])) {
	case elf.EM_386:
		return "386"
	case elf.EM_X86_64:
		return "amd64"
	case elf.EM_ARM:
		return "arm"
	case elf.EM_AARCH64:
		return "arm64"
	case elf.EM_LOONGARCH:
		return "loong64"
	case elf.EM_S390:
		return "s390x"
	case elf.EM_MIPS:
		arch := "mips"
		if class == elf.ELFCLASS64 {
			arch = "mips64"
		}
		if data == elf.ELFDATA2LSB {
			arch += "le"
		}
		return arch
	case elf.EM_PPC64:
		if data == elf.ELFDATA2LSB {
			return "ppc64le"
		}
		return "ppc64"
	case elf.EM_RISCV:
		if class == elf.ELFCLASS64 {
			return "riscv64"
		}
	}
	return ""
}
