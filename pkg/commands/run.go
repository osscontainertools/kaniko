/*
Copyright 2018 Google LLC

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

package commands

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	securejoin "github.com/cyphar/filepath-securejoin"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/osscontainertools/kaniko/pkg/assert"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/timing"
	"github.com/osscontainertools/kaniko/pkg/util"
	otiai10Cpy "github.com/otiai10/copy"
	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/attribute"
)

type RunCommand struct {
	BaseCommand
	cmd         *instructions.RunCommand
	fileContext util.FileContext
	secrets     kConfig.SecretOptions
	shdCache    bool
}

// for testing
var (
	userLookup = util.LookupUser
)

func (r *RunCommand) IsArgsEnvsRequiredInCache() bool {
	return true
}

func (r *RunCommand) ExecuteCommand(config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	return runCommandWithFlags(config, buildArgs, r.cmd, r.fileContext, r.secrets)
}

func runCommandWithFlags(config *v1.Config, buildArgs *dockerfile.BuildArgs, cmdRun *instructions.RunCommand, fileContext util.FileContext, secrets kConfig.SecretOptions) (reterr error) {
	for _, f := range cmdRun.FlagsUsed {
		if f != "mount" {
			logrus.Warnf("#969 kaniko does not support '--%s' flags in RUN statements - relying on unsupported flags can lead to invalid builds", f)
		}
	}
	var secretEnvs []string
	if len(cmdRun.FlagsUsed) > 0 {
		replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
		expand := func(word string) (string, error) {
			return util.ResolveEnvironmentReplacement(word, replacementEnvs, false)
		}
		err := ExpandRunCommand(cmdRun, expand)
		if err != nil {
			return err
		}
		var cacheTargets []string
		for _, m := range instructions.GetMounts(cmdRun) {
			switch {
			// https://docs.docker.com/reference/dockerfile/#run---mounttypecache
			case m.Type == instructions.MountTypeCache:
				cacheId := m.CacheID
				if cacheId == "" {
					cacheId = filepath.Clean(m.Target)
				}
				h := sha256.Sum256([]byte(cacheId))
				targetHash := hex.EncodeToString(h[:])
				cacheDir := filepath.Join(kConfig.KanikoCacheDir, targetHash)
				err = os.MkdirAll(cacheDir, 0o755)
				if err != nil {
					return err
				}
				created, err := ensureDir(m.Target)
				if err != nil {
					return err
				}
				if created != "" {
					defer assignIfNil(&reterr, func() error {
						return removeEmptyDirs(m.Target, created)
					})
				}
				cacheTargets = append(cacheTargets, m.Target)
				err = swapDir(cacheDir, m.Target)
				if err != nil {
					return err
				}
				defer assignIfNil(&reterr, func() error {
					return swapDir(m.Target, cacheDir)
				})
				if kConfig.FF.LayerHints && filepath.Clean(m.Target) == "/var/cache/apk" {
					mount, err := filepath.EvalSymlinks(m.Target)
					if err != nil {
						return err
					}
					apkCache, err := filepath.EvalSymlinks(filepath.Join(kConfig.RootDir, "etc/apk/cache"))
					switch {
					case err != nil && !errors.Is(err, os.ErrNotExist):
						logrus.Warnf("checking apk cache location: %v", err)
					case apkCache != mount:
						hint.Report(hint.RunApkCacheMount, "cache mount at /var/cache/apk only keeps the package index, use RUN --mount=type=cache,target=/etc/apk/cache")
					}
				}
				if m.Mode != nil {
					err = os.Chmod(m.Target, os.FileMode(*m.Mode))
					if err != nil {
						return err
					}
					defer assignIfNil(&reterr, func() error {
						return os.Chmod(m.Target, os.FileMode(0o755))
					})
				}
				if m.UID != nil || m.GID != nil {
					uid := 0
					if m.UID != nil {
						uid = int(*m.UID)
					}
					gid := 0
					if m.GID != nil {
						gid = int(*m.GID)
					}
					err = os.Chown(m.Target, uid, gid)
					if err != nil {
						return err
					}
					defer assignIfNil(&reterr, func() error {
						return os.Chown(m.Target, 0, 0)
					})
				}
			// https://docs.docker.com/reference/dockerfile/#run---mounttypesecret
			case m.Type == instructions.MountTypeSecret:
				secretId := m.CacheID
				if secretId == "" {
					secretId = filepath.Base(m.Target)
					if secretId == "." || secretId == string(filepath.Separator) {
						return fmt.Errorf("failed to produce secretId for: %s", m.Target)
					}
				}
				s, ok := secrets[secretId]
				if !ok {
					if m.Required {
						return fmt.Errorf("secret not defined: %s", secretId)
					} else {
						logrus.Infof("skip mounting %q as it is not available", secretId)
						continue
					}
				}
				var secretData []byte
				if s.Type == "env" {
					val, ok := os.LookupEnv(s.Src)
					if !ok {
						return fmt.Errorf("environment variable for secret %q not set: %s", secretId, s.Src)
					}
					secretData = []byte(val)
				} else {
					secretData, err = os.ReadFile(s.Src)
					if err != nil {
						return fmt.Errorf("failed to read secret file %q for %q: %w", s.Src, secretId, err)
					}
				}
				defer func() {
					// null the memory section that contained the secret
					for i := range secretData {
						secretData[i] = 0
					}
					secretData = nil
				}()
				if m.Env != nil {
					secretEnvs = append(secretEnvs, fmt.Sprintf("%s=%s", *m.Env, string(secretData)))
				}
				if m.Env == nil || m.Target != "" {
					target := m.Target
					if target == "" {
						target = "/run/secrets/" + secretId
					}
					parent := filepath.Dir(target)
					created, err := ensureDir(parent)
					if err != nil {
						return err
					}
					if created != "" {
						defer assignIfNil(&reterr, func() error {
							return removeEmptyDirs(parent, created)
						})
					}
					mode := os.FileMode(0o400)
					if m.Mode != nil {
						mode = os.FileMode(*m.Mode)
					}
					err = os.WriteFile(target, secretData, mode)
					if err != nil {
						return err
					}
					defer assignIfNil(&reterr, func() error {
						return os.Remove(target)
					})
					if m.UID != nil || m.GID != nil {
						uid := 0
						if m.UID != nil {
							uid = int(*m.UID)
						}
						gid := 0
						if m.GID != nil {
							gid = int(*m.GID)
						}
						err = os.Chown(target, uid, gid)
						if err != nil {
							return err
						}
					}
				}
			// https://docs.docker.com/reference/dockerfile/#run---mounttypetmpfs
			case m.Type == instructions.MountTypeTmpfs && kConfig.FF.RunMountTmpfs:
				target := m.Target
				if target == "" {
					return errors.New("tmpfs mount target must be specified")
				}

				_, err := os.Lstat(target)
				if err != nil && !os.IsNotExist(err) {
					return fmt.Errorf("stat tmpfs target %s: %w", target, err)
				}
				targetExisted := err == nil

				if targetExisted {
					h := sha256.Sum256([]byte(target))
					tmpfsDir := filepath.Join(kConfig.KanikoSwapDir, "tmpfs-"+hex.EncodeToString(h[:]))
					err = os.MkdirAll(kConfig.KanikoSwapDir, 0o755)
					if err != nil {
						return fmt.Errorf("creating swap dir for tmpfs: %w", err)
					}
					err = os.MkdirAll(tmpfsDir, 0o755)
					if err != nil {
						return fmt.Errorf("creating tmpfs dir: %w", err)
					}
					defer func() {
						os.RemoveAll(tmpfsDir)
					}()
					err = swapDir(tmpfsDir, target)
					if err != nil {
						return fmt.Errorf("swapping tmpfs target %s: %w", target, err)
					}
					defer assignIfNil(&reterr, func() error {
						return swapDir(target, tmpfsDir)
					})
				} else {
					created, err := ensureDir(target)
					if err != nil {
						return fmt.Errorf("ensuring tmpfs target %s: %w", target, err)
					}
					// Lstat reported target missing, so ensureDir creates at least target itself.
					assert.Assert("run.tmpfs-created", created != "", "ensureDir created nothing for missing tmpfs target %s", target)
					defer assignIfNil(&reterr, func() error {
						err := os.RemoveAll(target)
						if err != nil {
							return err
						}
						return removeEmptyDirs(filepath.Dir(target), created)
					})
				}

			// https://docs.docker.com/reference/dockerfile/#run---mounttypebind
			case m.Type == instructions.MountTypeBind:
				mountFileContext := fileContext
				if m.From != "" && m.From != "context" {
					if !kConfig.FF.RunCrossStageBindMount {
						logrus.Warnf("Kaniko does not support cross-stage bind mounts (from=%s) - skipping", m.From)
						continue
					}
					mountFileContext = util.FileContext{Root: filepath.Join(kConfig.KanikoInterStageDepsDir, m.From)}
				}
				src := filepath.Join(mountFileContext.Root, m.Source)
				if kConfig.FF.RunMountBindResolveSymlink {
					resolvedSrc, resolveErr := securejoin.SecureJoin(filepath.Clean(mountFileContext.Root), m.Source)
					if resolveErr != nil {
						return fmt.Errorf("resolving bind source symlink %s: %w", m.Source, resolveErr)
					}
					// runCmdFilesUsedFromContext rejects excluded sources before any RUN executes
					assert.Assert("run.bind-source-not-excluded", !mountFileContext.ExcludesFile(resolvedSrc), "bind source %s resolves to excluded path %s", m.Source, resolvedSrc)
					src = resolvedSrc
				}
				target := m.Target
				if kConfig.FF.RunMountBindRelative {
					target = ToAbsPath(target, config.WorkingDir)
				}

				_, err := os.Lstat(target)
				if err != nil && !os.IsNotExist(err) {
					return fmt.Errorf("stat bind target %s: %w", target, err)
				}
				targetExisted := err == nil

				if targetExisted {
					h := sha256.Sum256([]byte(target))
					swapPath := filepath.Join(kConfig.KanikoSwapDir, "bind-"+hex.EncodeToString(h[:]))
					err = os.MkdirAll(kConfig.KanikoSwapDir, 0o755)
					if err != nil {
						return fmt.Errorf("creating swap dir: %w", err)
					}
					err = util.MoveDir(target, swapPath)
					if err != nil {
						return fmt.Errorf("saving bind target: %w", err)
					}
					defer assignIfNil(&reterr, func() error {
						return util.MoveDir(swapPath, target)
					})
				}

				parent := filepath.Dir(target)
				created, err := ensureDir(parent)
				if err != nil {
					return err
				}
				if created != "" {
					defer assignIfNil(&reterr, func() error {
						return removeEmptyDirs(parent, created)
					})
				}

				if kConfig.FF.NativeCopy {
					err = util.CopyTree(src, target, mountFileContext, false)
				} else {
					err = otiai10Cpy.Copy(src, target, otiai10Cpy.Options{
						PreserveTimes:     true,
						PreserveOwner:     true,
						PermissionControl: otiai10Cpy.PerservePermission,
						FS:                util.FSys,
						Skip: func(_ os.FileInfo, srcPath, _ string) (bool, error) {
							return mountFileContext.ExcludesFile(srcPath), nil
						},
					})
				}
				if err != nil {
					return fmt.Errorf("copying bind source %s to %s: %w", src, target, err)
				}
				defer assignIfNil(&reterr, func() error {
					return os.RemoveAll(target)
				})
			default:
				logrus.Warnf("Kaniko does not support '--mount=type=%s' flags in RUN statements - relying on unsupported flags can lead to invalid builds", m.Type)
			}
		}
		// After the swaps, so paths resolve as the RUN sees them.
		if kConfig.FF.LayerHints && len(cacheTargets) > 0 {
			reportCacheMountEnvMismatch(cacheTargets, config.WorkingDir, replacementEnvs)
		}
	}
	return runCommandInExec(config, buildArgs, cmdRun, secretEnvs)
}

type cacheMountEnvMismatchVar struct {
	name          string
	mountPatterns []string
}

var cacheMountEnvMismatchVars = []cacheMountEnvMismatchVar{
	{name: "PIP_CACHE_DIR", mountPatterns: []string{"/pip"}},
	{name: "UV_CACHE_DIR", mountPatterns: []string{"/uv"}},
	{name: "GOCACHE", mountPatterns: []string{"/go-build"}},
	{name: "GOMODCACHE", mountPatterns: []string{"/pkg/mod", "/gomodcache", "/gomod"}},
	{name: "CARGO_HOME", mountPatterns: []string{"/.cargo"}},
	{name: "NPM_CONFIG_CACHE", mountPatterns: []string{"/.npm", "/npm"}},
	{name: "npm_config_cache", mountPatterns: []string{"/.npm", "/npm"}},
	{name: "YARN_CACHE_FOLDER", mountPatterns: []string{"/yarn"}},
	{name: "PNPM_STORE_PATH", mountPatterns: []string{"/pnpm"}},
	{name: "BUNDLE_PATH", mountPatterns: []string{"/bundle"}},
	{name: "CCACHE_DIR", mountPatterns: []string{"/ccache"}},
}

func reportCacheMountEnvMismatch(targets []string, workdir string, envs []string) {
	mounts := make([]string, len(targets))
	for i, t := range targets {
		mounts[i] = resolveHintPath(t, workdir)
	}
	for _, v := range cacheMountEnvMismatchVars {
		val, ok := envValue(envs, v.name)
		if !ok || strings.TrimSpace(val) == "" {
			continue
		}
		envPath := resolveHintPath(val, workdir)
		if slices.ContainsFunc(mounts, func(m string) bool { return pathWithin(m, envPath) }) {
			continue
		}
		for i, m := range mounts {
			if !mountRelevantToCacheEnvVar(m, v.mountPatterns) {
				continue
			}
			hint.Report(hint.RunCacheMountMismatch,
				"cache mount at %s may be ineffective because %s=%s points outside the mount target; mount %s or set %s to a path under the mount target",
				filepath.Clean(targets[i]), v.name, val, envPath, v.name)
		}
	}
}

func mountRelevantToCacheEnvVar(mountTarget string, patterns []string) bool {
	mt := filepath.Clean(mountTarget)
	// If this mount clearly belongs to a different known cache tool, skip.
	matchesOther := false
	for _, other := range cacheMountEnvMismatchVars {
		if mountMatchesPatterns(mt, other.mountPatterns) {
			if mountMatchesPatterns(mt, patterns) {
				return true
			}
			matchesOther = true
		}
	}
	if matchesOther {
		return false
	}
	// Generic mount target (e.g. /cache, /root/.cache): allow comparison.
	return true
}

func mountMatchesPatterns(mountTarget string, patterns []string) bool {
	for _, pattern := range patterns {
		p := filepath.Clean(pattern)
		if mountTarget == p || strings.HasSuffix(mountTarget, p) {
			return true
		}
	}
	return false
}

func envValue(envs []string, key string) (string, bool) {
	for _, env := range slices.Backward(envs) {
		k, v, ok := strings.Cut(env, "=")
		if ok && k == key {
			return v, true
		}
	}
	return "", false
}

func resolveHintPath(path, workdir string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	existing := filepath.Clean(ToAbsPath(path, workdir))
	missing := ""
	for {
		resolved, err := filepath.EvalSymlinks(existing)
		switch {
		case err == nil:
			return filepath.Join(resolved, missing)
		case !errors.Is(err, os.ErrNotExist) || existing == "/":
			logrus.Debugf("resolving %s for cache mount hint: %v", path, err)
			return filepath.Join(existing, missing)
		}
		missing = filepath.Join(filepath.Base(existing), missing)
		existing = filepath.Dir(existing)
	}
}

func pathWithin(base, target string) bool {
	base = filepath.Clean(base)
	target = filepath.Clean(target)
	if base == target {
		return true
	}
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func runCommandInExec(config *v1.Config, buildArgs *dockerfile.BuildArgs, cmdRun *instructions.RunCommand, secretEnvs []string) error {
	var newCommand []string
	if cmdRun.PrependShell {
		// This is the default shell on Linux
		var shell []string
		if len(config.Shell) > 0 {
			shell = config.Shell
		} else {
			shell = append(shell, "/bin/sh", "-c")
		}

		cmd := strings.Join(cmdRun.CmdLine, " ")

		// Heredocs
		if kConfig.FF.RunHeredocScript && len(cmdRun.Files) == 1 && parser.MustParseHeredoc(cmd) != nil {
			cmd = cmdRun.Files[0].Data
			if cmdRun.Files[0].Chomp {
				cmd = parser.ChompHeredocContent(cmd)
			}
			// the kernel only honours a shebang on a file it executes
			if strings.HasPrefix(cmd, "#!") {
				f, err := os.CreateTemp(kConfig.KanikoDir, "heredoc-")
				if err != nil {
					return fmt.Errorf("creating heredoc script: %w", err)
				}
				defer os.Remove(f.Name())
				_, err = f.WriteString(cmd)
				if err != nil {
					f.Close()
					return fmt.Errorf("writing heredoc script: %w", err)
				}
				err = f.Close()
				if err != nil {
					return fmt.Errorf("writing heredoc script: %w", err)
				}
				// CreateTemp creates 0600, the script runs as USER
				err = os.Chmod(f.Name(), 0o755)
				if err != nil {
					return fmt.Errorf("making heredoc script executable: %w", err)
				}
				cmd = f.Name()
			}
		} else {
			if len(cmdRun.Files) == 1 && cmd == "<<"+cmdRun.Files[0].Name {
				// 1713: if we encounter a line like 'RUN <<EOF',
				// we implicitly want the file body to be executed as a script
				cmd += " sh"
			}
			var cmdSb245 strings.Builder
			for _, h := range cmdRun.Files {
				cmdSb245.WriteString("\n" + h.Data + h.Name)
			}
			cmd += cmdSb245.String()
		}

		newCommand = append(shell, cmd)
	} else {
		if len(cmdRun.Files) > 0 {
			// https://github.com/GoogleContainerTools/kaniko/issues/1713
			logrus.Warnf("#1713 kaniko does not support heredoc syntax in 'RUN [\"<command>\", ...]' (Exec Form) statements: %v", cmdRun.Files[0].Name)
		}
		newCommand = cmdRun.CmdLine
		// Find and set absolute path of executable by setting PATH temporary
		replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
		for _, v := range replacementEnvs {
			entry := strings.SplitN(v, "=", 2)
			if entry[0] != "PATH" {
				continue
			}
			// Replacement envs must be in KEY=VALUE form.
			assert.Assert("run.path-separator", len(entry) == 2, "replacement env matching \"PATH\" has no '=' separator")
			oldPath := os.Getenv("PATH")
			err := os.Setenv("PATH", entry[1])
			if err != nil {
				return err
			}
			defer os.Setenv("PATH", oldPath)
			path, err := exec.LookPath(newCommand[0])
			if err == nil {
				newCommand[0] = path
			}
		}
	}

	assert.Assert("run.command-nonempty", len(newCommand) > 0, "runCommandInExec: newCommand is empty")
	logrus.Infof("Cmd: %s", newCommand[0])
	logrus.Infof("Args: %s", newCommand[1:])

	if kConfig.FF.RunViaTini {
		newCommand = append([]string{kConfig.TiniExec, "-s", "--"}, newCommand...)
	}

	cmd := exec.Command(newCommand[0], newCommand[1:]...)

	cmd.Dir = setWorkDirIfExists(config.WorkingDir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	u := config.User
	userAndGroup := strings.Split(u, ":")
	userStr, err := util.ResolveEnvironmentReplacement(userAndGroup[0], replacementEnvs, false)
	if err != nil {
		return fmt.Errorf("resolving user %s: %w", userAndGroup[0], err)
	}

	credential := userStr
	if kConfig.FF.RunHonorGroup {
		credential, err = util.ResolveEnvironmentReplacement(u, replacementEnvs, false)
		if err != nil {
			return fmt.Errorf("resolving user %s: %w", u, err)
		}
	}

	// If specified, run the command as a specific user
	if credential != "" {
		cmd.SysProcAttr.Credential, err = util.SyscallCredentials(credential)
		if err != nil {
			return fmt.Errorf("credentials: %w", err)
		}
	}

	env, err := addDefaultHOME(userStr, replacementEnvs)
	if err != nil {
		return fmt.Errorf("adding default HOME variable: %w", err)
	}

	cmd.Env = append(env, secretEnvs...)

	logrus.Infof("Running: %s", cmd.Args)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting command: %w", err)
	}
	assert.Assert("run.process-set", cmd.Process != nil, "cmd.Process must be set after a successful Start()")

	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err != nil {
		return fmt.Errorf("getting group id for process: %w", err)
	}
	err = cmd.Wait()
	ps := cmd.ProcessState
	if ps != nil && timing.TracingEnabled() {
		attrs := []attribute.KeyValue{
			attribute.Int64("kaniko.run.cpu.user_ms", ps.UserTime().Milliseconds()),
			attribute.Int64("kaniko.run.cpu.sys_ms", ps.SystemTime().Milliseconds()),
			attribute.Int("kaniko.run.exit_code", ps.ExitCode()),
		}
		ru, ok := ps.SysUsage().(*syscall.Rusage)
		if ok {
			attrs = append(attrs,
				attribute.Int("kaniko.run.maxrss_kb", int(ru.Maxrss)),
				attribute.Int("kaniko.run.io.inblock", int(ru.Inblock)),
				attribute.Int("kaniko.run.io.oublock", int(ru.Oublock)),
			)
		}
		timing.SetAttributes(attrs...)
	}
	if err != nil {
		return fmt.Errorf("waiting for process to exit: %w", err)
	}

	// it's not an error if there are no grandchildren
	if err := syscall.Kill(-pgid, syscall.SIGKILL); err != nil && err.Error() != "no such process" {
		return err
	}
	return nil
}

// addDefaultHOME adds the default value for HOME if it isn't already set
func addDefaultHOME(u string, envs []string) ([]string, error) {
	for _, env := range envs {
		split := strings.SplitN(env, "=", 2)
		if split[0] == constants.HOME {
			return envs, nil
		}
	}

	// If user isn't set, set default value of HOME
	if u == "" || u == constants.RootUser {
		return append(envs, fmt.Sprintf("%s=%s", constants.HOME, constants.DefaultHOMEValue)), nil
	}

	// If user is set to username, set value of HOME to /home/${user}
	// Otherwise the user is set to uid and HOME is /
	userObj, err := userLookup(u)
	if err != nil {
		return nil, fmt.Errorf("lookup user %v: %w", u, err)
	}

	return append(envs, fmt.Sprintf("%s=%s", constants.HOME, userObj.HomeDir)), nil
}

// String returns some information about the command for the image config
func (r *RunCommand) String() string {
	return r.cmd.String()
}

func (r *RunCommand) CacheKey(replacementEnvs []string) (string, error) {
	return runCacheKey(r.cmd), nil
}

func (r *RunCommand) instruction() *instructions.RunCommand {
	return r.cmd
}

// runCacheKey appends the raw heredoc bodies to the instruction text
func runCacheKey(cmd *instructions.RunCommand) string {
	var key strings.Builder
	s := cmd.String()
	fmt.Fprintf(&key, "%d:%s", len(s), s)
	for _, f := range cmd.Files {
		fmt.Fprintf(&key, "%d:%s%d:%s", len(f.Data), f.Data, len(f.Name), f.Name)
	}
	return key.String()
}

func (c *RunCommand) FilesUsedFromContext(config *v1.Config, buildArgs *dockerfile.BuildArgs) ([]string, error) {
	return runCmdFilesUsedFromContext(config, buildArgs, c.cmd, c.fileContext)
}

func (r *RunCommand) FilesToSnapshot() []string {
	return nil
}

func (r *RunCommand) ProvidesFilesToSnapshot() bool {
	return false
}

// CacheCommand returns true since this command should be cached
func (r *RunCommand) CacheCommand(img v1.Image) DockerCommand {
	return &CachingRunCommand{
		caching:     caching{img: img},
		cmd:         r.cmd,
		fileContext: r.fileContext,
	}
}

func (r *RunCommand) MetadataOnly() bool {
	return false
}

func (r *RunCommand) RequiresUnpackedFS() bool {
	return true
}

func (r *RunCommand) ShouldCacheOutput() bool {
	return r.shdCache
}

type CachingRunCommand struct {
	BaseCommand
	caching
	cmd         *instructions.RunCommand
	fileContext util.FileContext
}

func (cr *CachingRunCommand) IsArgsEnvsRequiredInCache() bool {
	return true
}

func (cr *CachingRunCommand) CacheKey(replacementEnvs []string) (string, error) {
	return runCacheKey(cr.cmd), nil
}

func (cr *CachingRunCommand) instruction() *instructions.RunCommand {
	return cr.cmd
}

func (cr *CachingRunCommand) FilesUsedFromContext(config *v1.Config, buildArgs *dockerfile.BuildArgs) ([]string, error) {
	return runCmdFilesUsedFromContext(config, buildArgs, cr.cmd, cr.fileContext)
}

func (cr *CachingRunCommand) String() string {
	if cr.cmd == nil {
		return "nil command"
	}
	return cr.cmd.String()
}

func (cr *CachingRunCommand) MetadataOnly() bool {
	return false
}

func runCmdFilesUsedFromContext(
	config *v1.Config, buildArgs *dockerfile.BuildArgs, cmd *instructions.RunCommand,
	fileContext util.FileContext,
) ([]string, error) {
	if len(cmd.FlagsUsed) == 0 {
		return []string{}, nil
	}

	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
	expand := func(word string) (string, error) {
		return util.ResolveEnvironmentReplacement(word, replacementEnvs, false)
	}
	if err := ExpandRunCommand(cmd, expand); err != nil {
		return nil, err
	}

	files := []string{}
	for _, m := range instructions.GetMounts(cmd) {
		if m.Type != instructions.MountTypeBind {
			continue
		}
		if m.From != "" && m.From != "context" {
			if !kConfig.FF.RunCrossStageBindMount {
				logrus.Warnf("Kaniko does not support cross-stage bind mounts (from=%s) - skipping", m.From)
			}
			continue
		}
		fullPath := filepath.Join(fileContext.Root, m.Source)
		if kConfig.FF.RunMountBindResolveSymlink {
			resolvedPath, resolveErr := securejoin.SecureJoin(filepath.Clean(fileContext.Root), m.Source)
			if resolveErr != nil {
				return nil, fmt.Errorf("resolving bind source symlink %s: %w", m.Source, resolveErr)
			}
			if fileContext.ExcludesFile(resolvedPath) {
				return nil, fmt.Errorf("bind source %s resolves to excluded path %s", m.Source, resolvedPath)
			}
			fullPath = resolvedPath
		}
		files = append(files, fullPath)
	}

	logrus.Debugf("Using files from context: %v", files)

	return files, nil
}

func MountSources(command DockerCommand) []string {
	var sources []string
	run, ok := command.(runInstruction)
	if ok && kConfig.FF.RunCrossStageBindMount {
		for _, m := range dockerfile.CrossStageMounts(run.instruction()) {
			sources = append(sources, m.From)
		}
	}
	return sources
}

type runInstruction interface {
	instruction() *instructions.RunCommand
}

// buildkit reparses the mounts from the raw flag, so the stage index
// resolved into from= is put back.
func ExpandRunCommand(cmd *instructions.RunCommand, expand instructions.SingleWordExpander) error {
	mounts := instructions.GetMounts(cmd)
	if err := cmd.Expand(expand); err != nil {
		return err
	}
	for i, m := range instructions.GetMounts(cmd) {
		m.From = mounts[i].From
	}
	return nil
}

// todo: this should create the workdir if it doesn't exist, atleast this is what docker does
func setWorkDirIfExists(workdir string) string {
	if _, err := os.Lstat(workdir); err == nil {
		return workdir
	}
	return ""
}

func swapDir(pathA, pathB string) (err error) {
	if pathA == "" || pathB == "" {
		return errors.New("paths must not be empty")
	}
	tmp := filepath.Join(kConfig.KanikoSwapDir, "tmp")

	err = os.MkdirAll(kConfig.KanikoSwapDir, 0o755)
	if err != nil {
		return fmt.Errorf("failed to create swap dir: %w", err)
	}
	_, err = os.Stat(tmp)
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("expected directory %q to not exist (1), but it does", tmp)
	}
	err = util.MoveDir(pathA, tmp)
	if err != nil {
		return fmt.Errorf("failed to rename (1) %s -> %s: %w", pathA, tmp, err)
	}

	err = util.MoveDir(pathB, pathA)
	if err != nil {
		return fmt.Errorf("failed to rename (2) %s -> %s: %w", pathB, pathA, err)
	}

	err = util.MoveDir(tmp, pathB)
	if err != nil {
		return fmt.Errorf("failed to rename (3) %s -> %s: %w", tmp, pathB, err)
	}

	_, err = os.Stat(tmp)
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("expected directory %q to not exist (2), but it does", tmp)
	}
	return nil
}

func ensureDir(target string) (string, error) {
	firstCreated := ""
	curr := target
	for {
		_, err := os.Stat(curr)
		if !os.IsNotExist(err) {
			break
		}
		firstCreated = curr
		curr = filepath.Dir(curr)
	}

	if firstCreated == "" {
		return "", nil
	}

	err := os.MkdirAll(target, 0o755)
	if err != nil {
		return "", err
	}

	return firstCreated, nil
}

func removeEmptyDirs(dir, created string) error {
	for ; dir != filepath.Dir(created); dir = filepath.Dir(dir) {
		err := os.Remove(dir)
		switch {
		case err == nil, os.IsNotExist(err):
		case errors.Is(err, syscall.ENOTEMPTY), errors.Is(err, syscall.EEXIST):
			return nil
		default:
			return err
		}
	}
	return nil
}

func assignIfNil(dst *error, fn func() error) {
	if err := fn(); err != nil && *dst == nil {
		*dst = err
	}
}
