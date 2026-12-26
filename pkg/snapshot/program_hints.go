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
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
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
	// Container runtimes set this PATH when the image config has none.
	path := "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	for _, env := range cfg.Env {
		value, ok := strings.CutPrefix(env, "PATH=")
		if ok {
			path = value
		}
	}
	dirs := []string{}
	allSearched := true
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) || util.CheckIgnoreList(dir) {
			allSearched = false
			continue
		}
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				allSearched = false
				logrus.Debugf("Resolving %s for program hints: %v", dir, err)
			}
			continue
		}
		if util.CheckIgnoreList(resolved) {
			allSearched = false
		} else if !slices.Contains(dirs, resolved) {
			dirs = append(dirs, resolved)
		}
	}
	reportNotRunnable(cfg, dirs, allSearched)
	var healthcheck []string
	if cfg.Healthcheck != nil && len(cfg.Healthcheck.Test) > 0 && cfg.Healthcheck.Test[0] == "CMD" {
		healthcheck = cfg.Healthcheck.Test[1:]
	}
	programs := []string{}
	for _, command := range [][]string{cfg.Entrypoint, cfg.Cmd, healthcheck} {
		if len(command) == 0 || command[0] == "" {
			continue
		}
		file, fi, err := lookupProgram(command[0], cfg.WorkingDir, dirs)
		if err == nil && modeProblem(fi) == "" {
			programs = append(programs, file)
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
					logrus.Debugf("Resolving %s for program hints: %v", file, err)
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
			if loader != "" {
				byLoader[loader] = append(byLoader[loader], file)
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
		interpreter, err := securejoin.SecureJoin(config.RootDir, loader)
		if err != nil {
			logrus.Debugf("Resolving ELF loader %s: %v", loader, err)
			continue
		}
		info, err := os.Stat(interpreter)
		excluded := util.HasFilepathPrefix(interpreter, config.KanikoDir, false)
		missing := excluded || errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || (err == nil && !info.Mode().IsRegular())
		if !missing {
			if err != nil {
				logrus.Debugf("Checking ELF loader %s: %v", loader, err)
			}
			continue
		}
		needing := byLoader[loader]
		if len(needing) == 1 {
			hint.Report(hint.ElfLoaderMissing, "%s needs %s, which is missing from the image; use a compatible base image or build a static binary", needing[0], loader)
			continue
		}
		hint.Report(hint.ElfLoaderMissing, "%s and %d more need %s, which is missing from the image; use a compatible base image or build a static binary", needing[0], len(needing)-1, loader)
	}
}

var errIgnored = errors.New("path is ignored")

func lookupProgram(name, workdir string, dirs []string) (string, fs.FileInfo, error) {
	candidates := []string{}
	switch {
	case filepath.IsAbs(name):
		candidates = append(candidates, name)
	case strings.Contains(name, "/"):
		candidates = append(candidates, filepath.Join("/", workdir, name))
	default:
		for _, dir := range dirs {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}
	bare := !strings.Contains(name, "/")
	var file string
	var info fs.FileInfo
	failure := fs.ErrNotExist
	for _, candidate := range candidates {
		resolved, err := filepath.EvalSymlinks(candidate)
		var fi fs.FileInfo
		switch {
		case err != nil:
		case util.CheckIgnoreList(resolved):
			err = errIgnored
		default:
			fi, err = os.Stat(resolved)
		}
		switch {
		case err != nil:
			if !isMissing(err) || !bare {
				failure = err
			}
		case !bare || modeProblem(fi) == "":
			return candidate, fi, nil
		case fi.Mode().IsRegular() && info == nil:
			file, info = candidate, fi
		}
	}
	if info != nil {
		return file, info, nil
	}
	return "", nil, failure
}

func isMissing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

func modeProblem(fi fs.FileInfo) string {
	switch {
	case !fi.Mode().IsRegular():
		return "is not a regular file, point it at an executable"
	case fi.Mode().Perm()&0o111 == 0:
		return "is not executable, use COPY --chmod=755 or chmod +x"
	}
	return ""
}

var shellBuiltins = map[string]bool{
	".": true, "alias": true, "bg": true, "break": true, "case": true, "cd": true, "command": true,
	"continue": true, "declare": true, "echo": true, "eval": true, "exec": true, "exit": true,
	"export": true, "false": true, "fg": true, "for": true, "function": true, "getopts": true,
	"hash": true, "if": true, "jobs": true, "kill": true, "let": true, "local": true, "printf": true,
	"pwd": true, "read": true, "readonly": true, "return": true, "set": true, "shift": true,
	"source": true, "test": true, "time": true, "times": true, "trap": true, "true": true,
	"type": true, "typeset": true, "ulimit": true, "umask": true, "unalias": true, "unset": true,
	"until": true, "wait": true, "while": true,
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./][A-Za-z0-9_./+-]*$`)

func reportNotRunnable(cfg v1.Config, dirs []string, allSearched bool) {
	shell := cfg.Shell
	if len(shell) == 0 {
		shell = []string{"/bin/sh", "-c"}
	}
	commands := map[string][]string{"ENTRYPOINT": cfg.Entrypoint}
	if len(cfg.Entrypoint) == 0 {
		commands = map[string][]string{"CMD": cfg.Cmd}
	}
	if cfg.Healthcheck != nil && len(cfg.Healthcheck.Test) > 1 {
		switch cfg.Healthcheck.Test[0] {
		case "CMD":
			commands["HEALTHCHECK"] = cfg.Healthcheck.Test[1:]
		case "CMD-SHELL":
			commands["HEALTHCHECK"] = append(slices.Clip(shell), cfg.Healthcheck.Test[1])
		}
	}
	for _, instruction := range slices.Sorted(maps.Keys(commands)) {
		argv := commands[instruction]
		if len(argv) == 0 || argv[0] == "" {
			continue
		}
		names := []string{argv[0]}
		shellForm := len(argv) == len(shell)+1 && slices.Equal(argv[:len(shell)], shell)
		if shellForm {
			words := strings.Fields(argv[len(shell)])
			if len(words) > 1 && words[0] == "exec" {
				words = words[1:]
			}
			if len(words) > 0 && !shellBuiltins[words[0]] && plainWord.MatchString(words[0]) {
				names = append(names, words[0])
			}
		}
		for i, name := range names {
			file, fi, err := lookupProgram(name, cfg.WorkingDir, dirs)
			problem := ""
			switch {
			case isMissing(err) && !strings.Contains(name, "/") && !allSearched:
			case isMissing(err) && shellForm && i == 0:
				problem = fmt.Sprintf("uses the shell form, but %s does not exist in the image, use the exec form", name)
			case isMissing(err) && strings.Contains(name, "/"):
				problem = name + " does not exist in the image, add it to the final stage"
			case isMissing(err):
				problem = name + " is not found in PATH, add it to the final stage"
			case err != nil:
				logrus.Debugf("Checking %s %s for program hints: %v", instruction, name, err)
			case modeProblem(fi) != "":
				problem = name + " " + modeProblem(fi)
			default:
				detail := fileProblem(file, i > 0, cfg.WorkingDir, dirs, allSearched)
				if detail != "" {
					problem = name + " " + detail
				}
			}
			if problem != "" {
				hint.Report(hint.EntrypointNotRunnable, "%s %s", instruction, problem)
			}
			if problem != "" || err != nil {
				break
			}
		}
	}
}

func fileProblem(file string, viaShell bool, workdir string, dirs []string, allSearched bool) string {
	f, err := util.FSys.Open(file)
	if err != nil {
		logrus.Debugf("Opening %s for program hints: %v", file, err)
		return ""
	}
	defer func() {
		err := f.Close()
		if err != nil {
			logrus.Debugf("Closing %s after checking it for program hints: %v", file, err)
		}
	}()
	// The kernel reads at most this much of a #! line.
	var buf [256]byte
	n, err := io.ReadFull(f, buf[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		logrus.Debugf("Reading %s for program hints: %v", file, err)
		return ""
	}
	head := string(buf[:n])
	shebang, ok := strings.CutPrefix(head, "#!")
	if !ok {
		if viaShell || strings.HasPrefix(head, elf.ELFMAG) {
			return ""
		}
		return "is neither an ELF binary nor a script with a #! line, add a #! line"
	}
	line, _, terminated := strings.Cut(shebang, "\n")
	if !terminated && n == len(buf) {
		return ""
	}
	if strings.HasSuffix(line, "\r") {
		return "has Windows line endings in its #! line, convert it to LF line endings"
	}
	line = strings.TrimSpace(line)
	fields := strings.Fields(line)
	if len(fields) == 0 || !filepath.IsAbs(fields[0]) {
		return ""
	}
	interpreter := fields[0]
	_, fi, err := lookupProgram(interpreter, workdir, dirs)
	switch {
	case isMissing(err):
		return fmt.Sprintf("needs %s, which does not exist in the image, add it to the final stage or change the #! line", interpreter)
	case err != nil:
		logrus.Debugf("Checking interpreter %s of %s for program hints: %v", interpreter, file, err)
		return ""
	case modeProblem(fi) != "":
		return fmt.Sprintf("needs %s, which %s", interpreter, modeProblem(fi))
	}
	name := strings.TrimSpace(strings.TrimPrefix(line, interpreter))
	if filepath.Base(interpreter) != "env" || name == "" || strings.HasPrefix(name, "-") {
		return ""
	}
	_, fi, err = lookupProgram(name, workdir, dirs)
	switch {
	case isMissing(err) && allSearched:
		return fmt.Sprintf("needs %s, which is not found in PATH, add it to the final stage or change the #! line", name)
	case err != nil:
		logrus.Debugf("Checking %s needed by %s for program hints: %v", name, file, err)
		return ""
	case modeProblem(fi) != "":
		return fmt.Sprintf("needs %s, which %s", name, modeProblem(fi))
	}
	return ""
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
