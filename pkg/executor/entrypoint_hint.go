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
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	securejoin "github.com/cyphar/filepath-securejoin"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

// Container runtimes set this PATH when the image config has none.
const defaultSearchPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

const maxELFInterpreterSize = 4096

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

var errIgnored = errors.New("path is ignored")

type entrypointCheck struct {
	path    []string
	workdir string
	shell   []string
}

func reportEntrypointHints(cfg v1.Config) {
	shell := cfg.Shell
	if len(shell) == 0 {
		shell = []string{"/bin/sh", "-c"}
	}
	path := defaultSearchPath
	for _, kv := range cfg.Env {
		v, ok := strings.CutPrefix(kv, "PATH=")
		if ok {
			path = v
		}
	}
	c := entrypointCheck{path: filepath.SplitList(path), workdir: cfg.WorkingDir, shell: shell}
	switch {
	case len(cfg.Entrypoint) > 0:
		c.check("ENTRYPOINT", cfg.Entrypoint)
	case len(cfg.Cmd) > 0:
		c.check("CMD", cfg.Cmd)
	}
	if cfg.Healthcheck != nil && len(cfg.Healthcheck.Test) > 1 {
		switch cfg.Healthcheck.Test[0] {
		case "CMD":
			c.check("HEALTHCHECK", cfg.Healthcheck.Test[1:])
		case "CMD-SHELL":
			c.check("HEALTHCHECK", append(slices.Clip(shell), cfg.Healthcheck.Test[1]))
		}
	}
}

func (c entrypointCheck) check(instruction string, argv []string) {
	if argv[0] == "" {
		return
	}
	shellForm := len(argv) == len(c.shell)+1 && slices.Equal(argv[:len(c.shell)], c.shell)
	runnable := c.checkCommand(instruction, argv[0], shellForm, false)
	if runnable && shellForm {
		word := scriptCommand(argv[len(c.shell)])
		if word != "" {
			c.checkCommand(instruction, word, false, true)
		}
	}
}

func (c entrypointCheck) checkCommand(instruction, name string, shellForm, viaShell bool) bool {
	file, fi, err := c.lookup(name)
	switch {
	case missing(err) && shellForm:
		hint.Report(hint.EntrypointNotRunnable, "%s uses the shell form, but %s does not exist in the image, use the exec form", instruction, name)
		return false
	case missing(err) && strings.Contains(name, "/"):
		hint.Report(hint.EntrypointNotRunnable, "%s %s does not exist in the image, add it to the final stage", instruction, name)
		return false
	case missing(err):
		hint.Report(hint.EntrypointNotRunnable, "%s %s is not found in PATH, add it to the final stage", instruction, name)
		return false
	case err != nil:
		logrus.Debugf("Checking %s %s for hints: %v", instruction, name, err)
		return false
	case !fi.Mode().IsRegular():
		hint.Report(hint.EntrypointNotRunnable, "%s %s is not a regular file, point it at an executable", instruction, name)
		return false
	case fi.Mode().Perm()&0o111 == 0:
		hint.Report(hint.EntrypointNotRunnable, "%s %s is not executable, use COPY --chmod=755 or chmod +x", instruction, name)
		return false
	default:
		return c.checkFormat(instruction, name, file, viaShell)
	}
}

func (c entrypointCheck) lookup(name string) (string, fs.FileInfo, error) {
	switch {
	case filepath.IsAbs(name):
		return resolveInRoot(name)
	case strings.Contains(name, "/"):
		return resolveInRoot(appendPath(c.workdir, name))
	}
	var nonExecutableFile string
	var nonExecutableInfo fs.FileInfo
	for _, dir := range c.path {
		if !filepath.IsAbs(dir) {
			dir = appendPath(c.workdir, dir)
		}
		file, fi, err := resolveInRoot(appendPath(dir, name))
		switch {
		case missing(err):
			continue
		case errors.Is(err, errIgnored):
			continue
		case err != nil:
			return "", nil, err
		case fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0:
			return file, fi, nil
		case fi.Mode().IsRegular() && nonExecutableInfo == nil:
			nonExecutableFile, nonExecutableInfo = file, fi
		}
	}
	if nonExecutableInfo != nil {
		return nonExecutableFile, nonExecutableInfo, nil
	}
	return "", nil, fs.ErrNotExist
}

func appendPath(base, path string) string {
	separator := string(filepath.Separator)
	base = strings.TrimRight(base, separator)
	path = strings.TrimLeft(path, separator)
	return base + separator + path
}

func (c entrypointCheck) checkFormat(instruction, name, file string, viaShell bool) bool {
	f, err := util.FSys.Open(file)
	if err != nil {
		logrus.Debugf("Checking %s %s for hints: %v", instruction, name, err)
		return false
	}
	defer func() {
		err := f.Close()
		if err != nil {
			logrus.Debugf("Closing %s: %v", file, err)
		}
	}()
	// The kernel reads at most this much of a #! line.
	head := make([]byte, 256)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		logrus.Debugf("Checking %s %s for hints: %v", instruction, name, err)
		return false
	}
	head = head[:n]
	switch {
	case bytes.HasPrefix(head, []byte("#!")):
		return c.checkShebang(instruction, name, head[2:])
	case bytes.HasPrefix(head, []byte(elf.ELFMAG)):
		return checkELF(instruction, name, f)
	case viaShell:
		if bytes.IndexByte(head, 0) == -1 {
			hasNUL, err := hasNULByte(f)
			if err != nil {
				logrus.Debugf("Checking %s %s for hints: %v", instruction, name, err)
				return false
			}
			if !hasNUL {
				return true
			}
		}
		fallthrough
	default:
		hint.Report(hint.EntrypointNotRunnable, "%s %s is neither an ELF binary nor a script with a #! line, add a #! line", instruction, name)
		return false
	}
}

func hasNULByte(r io.Reader) (bool, error) {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if bytes.IndexByte(buf[:n], 0) >= 0 {
			return true, nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return false, nil
			}
			return false, err
		}
	}
}

func (c entrypointCheck) checkShebang(instruction, name string, head []byte) bool {
	line, _, found := bytes.Cut(head, []byte("\n"))
	if !found {
		logrus.Debugf("Checking %s %s for hints: #! line is longer than %d bytes", instruction, name, len(head))
		return false
	}
	if bytes.HasSuffix(line, []byte("\r")) {
		hint.Report(hint.EntrypointNotRunnable, "%s %s has Windows line endings in its #! line, convert it to LF line endings", instruction, name)
		return false
	}
	shebang := strings.TrimSpace(string(line))
	fields := strings.Fields(shebang)
	if len(fields) == 0 || !filepath.IsAbs(fields[0]) {
		return true
	}
	interpreter := fields[0]
	_, fi, err := resolveInRoot(interpreter)
	switch {
	case missing(err):
		hint.Report(hint.EntrypointNotRunnable, "%s %s needs %s, which does not exist in the image, add it to the final stage or change the #! line", instruction, name, interpreter)
		return false
	case err != nil:
		logrus.Debugf("Checking %s %s for hints: %v", instruction, name, err)
		return false
	case !fi.Mode().IsRegular():
		hint.Report(hint.EntrypointNotRunnable, "%s %s needs %s, which is not a regular file, point it at an executable", instruction, name, interpreter)
		return false
	case fi.Mode().Perm()&0o111 == 0:
		hint.Report(hint.EntrypointNotRunnable, "%s %s needs %s, which is not executable, use COPY --chmod=755 or chmod +x", instruction, name, interpreter)
		return false
	}
	optionalArg := strings.TrimSpace(strings.TrimPrefix(shebang, interpreter))
	if filepath.Base(interpreter) == "env" && optionalArg != "" && !strings.HasPrefix(optionalArg, "-") {
		_, fi, err := c.lookup(optionalArg)
		switch {
		case missing(err):
			hint.Report(hint.EntrypointNotRunnable, "%s %s needs %s, which is not found in PATH, add it to the final stage or change the #! line", instruction, name, optionalArg)
			return false
		case err != nil:
			logrus.Debugf("Checking %s %s for hints: %v", instruction, name, err)
			return false
		case !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0:
			hint.Report(hint.EntrypointNotRunnable, "%s %s needs %s, which is not executable, use COPY --chmod=755 or chmod +x", instruction, name, optionalArg)
			return false
		}
	}
	return true
}

func checkELF(instruction, name string, f fs.File) bool {
	r, ok := f.(io.ReaderAt)
	if !ok {
		logrus.Debugf("Checking %s %s for hints: %T does not support ReadAt", instruction, name, f)
		return false
	}
	ef, err := elf.NewFile(r)
	if err != nil {
		logrus.Debugf("Checking %s %s for hints: %v", instruction, name, err)
		return false
	}
	for _, p := range ef.Progs {
		if p.Type != elf.PT_INTERP {
			continue
		}
		if p.Filesz > maxELFInterpreterSize {
			logrus.Debugf("Checking %s %s for hints: ELF interpreter segment is larger than %d bytes", instruction, name, maxELFInterpreterSize)
			return false
		}
		data, err := io.ReadAll(io.LimitReader(p.Open(), maxELFInterpreterSize+1))
		if err != nil {
			logrus.Debugf("Checking %s %s for hints: %v", instruction, name, err)
			return false
		}
		if len(data) > maxELFInterpreterSize {
			logrus.Debugf("Checking %s %s for hints: ELF interpreter segment exceeds %d bytes", instruction, name, maxELFInterpreterSize)
			return false
		}
		interpreter := string(bytes.TrimRight(data, "\x00"))
		_, fi, err := resolveInRoot(interpreter)
		switch {
		case missing(err):
			hint.Report(hint.EntrypointNotRunnable, "%s %s needs the ELF interpreter %s, which does not exist in the image, link it statically, for Go with CGO_ENABLED=0, or use a base image that has it", instruction, name, interpreter)
			return false
		case err != nil:
			logrus.Debugf("Checking %s %s for hints: %v", instruction, name, err)
			return false
		case !fi.Mode().IsRegular():
			hint.Report(hint.EntrypointNotRunnable, "%s %s needs the ELF interpreter %s, which is not a regular file, point it at an executable", instruction, name, interpreter)
			return false
		case fi.Mode().Perm()&0o111 == 0:
			hint.Report(hint.EntrypointNotRunnable, "%s %s needs the ELF interpreter %s, which is not executable, use COPY --chmod=755 or chmod +x", instruction, name, interpreter)
			return false
		}
	}
	return true
}

// scriptCommand returns the program a shell form script starts with, or "" when the shell runs it itself or the word is not a literal.
func scriptCommand(script string) string {
	fields := strings.Fields(script)
	if len(fields) > 1 && fields[0] == "exec" {
		fields = fields[1:]
	}
	if len(fields) == 0 || shellBuiltins[fields[0]] || !plainWord.MatchString(fields[0]) {
		return ""
	}
	return fields[0]
}

// Paths on the ignore list, such as the kaniko directory and mounts, are not in the image,
// and reading them could log what the build has no access to.
func resolveInRoot(p string) (string, fs.FileInfo, error) {
	file, err := securejoin.SecureJoin(config.RootDir, p)
	if err != nil {
		return "", nil, err
	}
	if util.CheckIgnoreList(file) {
		return "", nil, fmt.Errorf("%s: %w", file, errIgnored)
	}
	fi, err := fs.Stat(util.FSys, file)
	return file, fi, err
}

// A file in place of a directory on the path also means nothing exists there.
func missing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
