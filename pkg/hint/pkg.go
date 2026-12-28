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
	"path/filepath"
	"strings"
)

type PkgManager int

const (
	PkgApt PkgManager = iota
	PkgApk
	PkgPacman
	PkgManagerCount
)

type PkgAction struct {
	Update              string
	InstallBeforeUpdate string
}

var (
	pkgStaleAdvice = [PkgManagerCount]string{
		PkgApt:    "so package lists go stale with --cache, run them in the same RUN",
		PkgApk:    "so the package index goes stale with --cache, use apk add --no-cache or run them in the same RUN",
		PkgPacman: "so package databases go stale with --cache, run them in the same RUN",
	}
	aptArgFlags = map[string]bool{
		"-c": true, "-o": true, "-t": true, "-a": true,
		"--config-file": true, "--option": true, "--target-release": true, "--default-release": true, "--host-architecture": true,
	}
	apkArgFlags = map[string]bool{
		"-p": true, "--root": true, "-X": true, "--repository": true,
		"--repositories-file": true, "--keys-dir": true, "--cache-dir": true, "--cache-max-age": true,
		"--arch": true, "--wait": true, "--progress-fd": true,
	}
	pacmanArgFlags = map[string]bool{
		"-b": true, "--dbpath": true, "-r": true, "--root": true,
		"--cachedir": true, "--hookdir": true, "--gpgdir": true, "--logfile": true,
		"--config": true, "--arch": true, "--color": true, "--assume-installed": true,
		"--ignore": true, "--ignoregroup": true, "--overwrite": true, "--print-format": true,
	}
	envArgFlags        = map[string]bool{"-u": true, "-C": true, "-S": true, "--unset": true, "--chdir": true, "--split-string": true}
	shebangEnvArgFlags = map[string]bool{"-u": true, "-C": true}
	sudoArgFlags       = map[string]bool{"-u": true, "-g": true, "-C": true, "-h": true, "-p": true, "-r": true, "-t": true, "-U": true}
	shellPrefixes      = map[string]bool{
		"{": true, "}": true, "!": true, "if": true, "then": true, "elif": true, "else": true,
		"do": true, "while": true, "until": true, "time": true, "exec": true, "command": true,
	}
)

func ReportSeparatePkgUpdate(mgr PkgManager, installCmd, updateCmd string, updateLine int) {
	where := ""
	if updateLine > 0 {
		where = fmt.Sprintf(" on line %d", updateLine)
	}
	Report(RunPackageUpdateSeparate, "%s is in a separate RUN from %s%s, %s", installCmd, updateCmd, where, pkgStaleAdvice[mgr])
}

const maxShellDepth = 4

func AnalyzePkgShell(script string) [PkgManagerCount]PkgAction {
	var actions [PkgManagerCount]PkgAction
	if !analyzePkgShell(script, &actions, 0) {
		return [PkgManagerCount]PkgAction{}
	}
	return actions
}

func AnalyzePkgExec(args []string) [PkgManagerCount]PkgAction {
	var actions [PkgManagerCount]PkgAction
	if !analyzePkgCommand(args, &actions, 0) {
		return [PkgManagerCount]PkgAction{}
	}
	return actions
}

func IsPosixShell(cmd string) bool {
	switch filepath.Base(cmd) {
	case "sh", "bash", "dash", "ash", "zsh", "ksh":
		return true
	}
	return false
}

func HasPosixShebang(script string) bool {
	if !strings.HasPrefix(script, "#!") {
		return true
	}
	line, _, _ := strings.Cut(script[2:], "\n")
	fields := strings.Fields(line)
	if len(fields) > 0 && filepath.Base(fields[0]) == "env" {
		fields = skipFlags(fields[1:], shebangEnvArgFlags)
	}
	if len(fields) == 0 {
		return false
	}
	return IsPosixShell(fields[0])
}

func analyzePkgCommand(words []string, actions *[PkgManagerCount]PkgAction, depth int) bool {
	words = unwrapCommand(words)
	if len(words) == 0 {
		return true
	}
	cmd := filepath.Base(words[0])
	switch {
	case IsPosixShell(cmd):
		nested, ok := shellDashC(words[1:])
		if ok {
			return analyzePkgShell(nested, actions, depth+1)
		}
	case cmd == "apt-get" || cmd == "apt":
		analyzeApt(cmd, words[1:], &actions[PkgApt])
	case cmd == "apk":
		analyzeApk(words[1:], &actions[PkgApk])
	case cmd == "pacman":
		analyzePacman(words[1:], &actions[PkgPacman])
	}
	return true
}

func analyzeApt(cmd string, args []string, a *PkgAction) {
	rest := skipFlags(args, aptArgFlags)
	if len(rest) == 0 {
		return
	}
	switch rest[0] {
	case "update":
		a.Update = cmd + " update"
	case "install":
		if a.Update == "" && a.InstallBeforeUpdate == "" {
			a.InstallBeforeUpdate = cmd + " install"
		}
	}
}

func analyzeApk(args []string, a *PkgAction) {
	sub := ""
	hasNoCache := false
	hasUpdateCache := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			if sub == "" && i+1 < len(args) {
				sub = args[i+1]
			}
			i = len(args)
		case arg == "--no-cache":
			hasNoCache = true
		case arg == "--update" || arg == "--update-cache":
			hasUpdateCache = true
		case apkArgFlags[arg] || (sub == "add" && (arg == "-t" || arg == "--virtual")):
			i++
		case strings.HasPrefix(arg, "--"):
			continue
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			if strings.ContainsRune(arg[1:], 'U') {
				hasUpdateCache = true
			}
		case sub == "":
			sub = arg
		}
	}
	switch {
	case sub == "update":
		a.Update = "apk update"
	case sub == "add" && hasNoCache:
		return
	case sub == "add" && hasUpdateCache:
		a.Update = "apk add -U"
	case sub == "add":
		if a.Update == "" && a.InstallBeforeUpdate == "" {
			a.InstallBeforeUpdate = "apk add"
		}
	}
}

func analyzePacman(args []string, a *PkgAction) {
	hasSync := false
	hasRefresh := false
	hasNonInstall := false
	hasPkg := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			if i+1 < len(args) {
				hasPkg = true
			}
			i = len(args)
		case arg == "--sync":
			hasSync = true
		case arg == "--refresh":
			hasRefresh = true
		case arg == "--clean" || arg == "--groups" || arg == "--info" || arg == "--list" || arg == "--search" || arg == "--print":
			hasNonInstall = true
		case pacmanArgFlags[arg]:
			i++
		case strings.HasPrefix(arg, "--"):
			continue
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			for j := 1; j < len(arg); j++ {
				switch arg[j] {
				case 'S':
					hasSync = true
				case 'y':
					hasRefresh = true
				case 'c', 'g', 'i', 'l', 's', 'p':
					hasNonInstall = true
				case 'b', 'r':
					if j == len(arg)-1 {
						i++
					}
				}
			}
		default:
			hasPkg = true
		}
	}
	switch {
	case !hasSync:
		return
	case hasRefresh:
		a.Update = "pacman -Sy"
	case hasPkg && !hasNonInstall:
		if a.Update == "" && a.InstallBeforeUpdate == "" {
			a.InstallBeforeUpdate = "pacman -S"
		}
	}
}

func unwrapCommand(words []string) []string {
	for len(words) > 0 {
		w := words[0]
		switch {
		case shellPrefixes[w] || isEnvAssignment(w):
			words = words[1:]
		case filepath.Base(w) == "env":
			words = skipFlags(words[1:], envArgFlags)
		case filepath.Base(w) == "sudo":
			words = skipFlags(words[1:], sudoArgFlags)
		default:
			return words
		}
	}
	return nil
}

func skipFlags(words []string, argFlags map[string]bool) []string {
	for i := 0; i < len(words); i++ {
		a := words[i]
		switch {
		case a == "--":
			return words[i+1:]
		case argFlags[a]:
			i++
		case strings.HasPrefix(a, "-"):
			continue
		default:
			return words[i:]
		}
	}
	return nil
}

func isEnvAssignment(w string) bool {
	name, _, ok := strings.Cut(w, "=")
	if !ok || name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if !isLetter && (i == 0 || !isDigit) {
			return false
		}
	}
	return true
}

func shellDashC(args []string) (string, bool) {
	hasC := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			if hasC && i+1 < len(args) {
				return args[i+1], true
			}
			return "", false
		case len(a) < 2 || (a[0] != '-' && a[0] != '+'):
			if hasC {
				return a, true
			}
			return "", false
		case strings.HasPrefix(a, "--"):
			continue
		default:
			for j := 1; j < len(a); j++ {
				switch a[j] {
				case 'c':
					if a[0] == '-' {
						hasC = true
					}
				case 'o':
					i++
				}
			}
		}
	}
	return "", false
}

// analyzePkgShell returns false if the script may not run its commands as written:
// heredocs, functions, if and case.
func analyzePkgShell(s string, actions *[PkgManagerCount]PkgAction, depth int) bool {
	if depth >= maxShellDepth {
		return false
	}
	var cmd []string
	var word strings.Builder
	hasWord := false
	skipNextWord := false
	substDepth := 0

	flushWord := func() {
		if !hasWord {
			return
		}
		if skipNextWord {
			skipNextWord = false
		} else {
			cmd = append(cmd, word.String())
		}
		word.Reset()
		hasWord = false
	}
	flushCmd := func() bool {
		flushWord()
		for _, w := range cmd {
			if w == "if" || w == "case" || w == "function" {
				return false
			}
			if !shellPrefixes[w] {
				break
			}
		}
		readable := analyzePkgCommand(cmd, actions, depth)
		cmd = cmd[:0]
		skipNextWord = false
		return readable
	}

	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\'':
			hasWord = true
			i++
			for i < len(s) && s[i] != '\'' {
				word.WriteByte(s[i])
				i++
			}
			if i < len(s) {
				i++
			}
		case c == '"':
			hasWord = true
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' && i+1 < len(s) {
					next := s[i+1]
					switch next {
					case '\n':
						i += 2
						continue
					case '"', '\\', '$', '`':
						word.WriteByte(next)
						i += 2
						continue
					}
				}
				word.WriteByte(s[i])
				i++
			}
			if i < len(s) {
				i++
			}
		case c == '\\':
			switch {
			case i+1 >= len(s):
				i++
			case s[i+1] == '\n':
				i += 2
			case s[i+1] == '\r' && i+2 < len(s) && s[i+2] == '\n':
				i += 3
			default:
				word.WriteByte(s[i+1])
				hasWord = true
				i += 2
			}
		case substDepth > 0:
			switch c {
			case '(':
				substDepth++
			case ')':
				substDepth--
			}
			word.WriteByte(c)
			i++
		case c == '$' && i+1 < len(s) && s[i+1] == '(':
			hasWord = true
			substDepth = 1
			word.WriteString("$(")
			i += 2
		case c == ' ' || c == '\t' || c == '\r':
			flushWord()
			i++
		case c == '#' && !hasWord:
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '&' && i+1 < len(s) && s[i+1] == '>':
			flushWord()
			i += 2
			if i < len(s) && s[i] == '>' {
				i++
			}
			skipNextWord = true
		case c == '>' || c == '<':
			if strings.HasPrefix(s[i:], "<<") && !strings.HasPrefix(s[i:], "<<<") {
				return false
			}
			if hasWord && word.Len() > 0 && strings.Trim(word.String(), "0123456789") == "" {
				word.Reset()
				hasWord = false
			} else {
				flushWord()
			}
			i++
			if i < len(s) && strings.ContainsRune("><&|", rune(s[i])) {
				i++
				if c == '<' && i < len(s) && s[i] == '<' {
					i++
				}
			}
			skipNextWord = true
		case c == ';' || c == '&' || c == '|' || c == '\n' || c == '(' || c == ')':
			if c == '(' && strings.HasPrefix(strings.TrimLeft(s[i+1:], " \t"), ")") {
				return false
			}
			if !flushCmd() {
				return false
			}
			i++
		default:
			word.WriteByte(c)
			hasWord = true
			i++
		}
	}
	return flushCmd()
}
