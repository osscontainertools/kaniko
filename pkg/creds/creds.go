/*
Copyright 2022 Google LLC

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

package creds

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	gitlab "github.com/ePirat/docker-credential-gitlabci/pkg/credhelper"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

// dockerAuthConfigChecked ensures the DOCKER_AUTH_CONFIG validation below
// runs (and warns) at most once per process.
var dockerAuthConfigChecked sync.Once

// validateDockerAuthConfig mirrors the vendored docker/cli env-config
// rules (configfile.parseEnvConfig): a strict decode where each `auths`
// entry may carry only `auth` (plus the AuthConfig identity fields the
// decoder accepts), `auth` must be present and base64-decode to
// `user:password`. docker/cli re-parses the variable on every credential
// lookup and prints failures straight to stderr, bypassing kaniko's
// logger — so an unusable value is reported once here, through logrus,
// and then unset for this process so the vendored code goes quiet (#1678:
// the common GitLab Runner username/password form produced one raw line
// per lookup key, on every lookup, even in --log-format=json).
func validateDockerAuthConfig() {
	raw, ok := os.LookupEnv("DOCKER_AUTH_CONFIG")
	if !ok {
		return
	}
	if err := parseDockerAuthConfig(raw); err != nil {
		logrus.Warnf("DOCKER_AUTH_CONFIG is unusable and will be skipped: %v", err)
		_ = os.Unsetenv("DOCKER_AUTH_CONFIG")
	}
}

// envAuthEntry mirrors vendored docker/cli's configEnvAuth exactly:
// the env store accepts ONLY `auth` per entry (file.go:80-82).
type envAuthEntry struct {
	Auth string `json:"auth"`
}

type envAuthConfig struct {
	AuthConfigs map[string]envAuthEntry `json:"auths"`
}

func parseDockerAuthConfig(raw string) error {
	var cfg envAuthConfig
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.DisallowUnknownFields()
	// JSON whitespace rules, not strings.TrimSpace: only space/tab/CR/LF
	// count as blank. A lone U+00A0 is NOT JSON whitespace — the decoder
	// rejects it here (and docker/cli rejects it per lookup), so it must
	// take the warn-and-unset path rather than silently stay set.
	if err := dec.Decode(&cfg); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	if dec.More() {
		return fmt.Errorf("DOCKER_AUTH_CONFIG does not support more than one JSON object")
	}
	for addr, entry := range cfg.AuthConfigs {
		if entry.Auth == "" {
			return fmt.Errorf("missing key `auth` for %s (only `auth` is accepted; username/password are not)", addr)
		}
		decoded, err := base64.StdEncoding.DecodeString(entry.Auth)
		if err != nil {
			return fmt.Errorf("invalid `auth` for %s: %w", addr, err)
		}
		// Mirror vendored decodeAuth: `auth` must decode to user:password.
		user, _, found := strings.Cut(string(decoded), ":")
		if !found || user == "" {
			return fmt.Errorf("invalid `auth` for %s: decoded value is not user:password", addr)
		}
	}
	return nil
}

// The names must match the hardlinks created in deploy/Dockerfile.
var Helpers = map[string]func() int{}

var googleKeychain, ecrKeychain, acrKeychain func() authn.Keychain

// GetKeychain returns a keychain for accessing container registries.
func GetKeychain(opts *config.RegistryOptions) authn.Keychain {
	keychains := sourceKeychains(opts)
	if config.FF.ProbeCredentials {
		return pinnedKeychain{opts: opts, keychains: keychains}
	}
	return authn.NewMultiKeychain(keychains...)
}

func sourceKeychains(opts *config.RegistryOptions) []authn.Keychain {
	var helpers []string
	var prios []string

	// #1678: validate once, warn once, skip cleanly — only a usable
	// DOCKER_AUTH_CONFIG is announced (or left set for docker/cli to read).
	dockerAuthConfigChecked.Do(validateDockerAuthConfig)
	if _, ok := os.LookupEnv("DOCKER_AUTH_CONFIG"); ok {
		prios = append(prios, "env:DOCKER_AUTH_CONFIG")
	}

	cf := util.DockerConfLocation()
	_, err := os.Lstat(cf)
	if err == nil {
		prios = append(prios, "file:"+cf)
	}

	if len(opts.CredentialHelpers) == 0 {
		helpers = []string{"env", "google", "ecr", "acr", "gitlab"}
	} else {
		helpers = opts.CredentialHelpers
	}
	prios = append(prios, helpers...)

	var defaultKeychain authn.Keychain = authn.DefaultKeychain
	if config.FF.PathScopedRegistryAuth {
		defaultKeychain = PathScopedKeychain
	}
	keychains := []authn.Keychain{defaultKeychain}
	for _, source := range helpers {
		switch source {
		case "":
			logrus.Info("all credential helpers disabled")
		case "env":
			keychains = append(keychains,
				authn.NewKeychainFromHelper(EnvCredentialsHelper),
			)
		case "google":
			if googleKeychain != nil {
				keychains = append(keychains, googleKeychain())
			}
		case "ecr":
			if ecrKeychain != nil {
				keychains = append(keychains, ecrKeychain())
			}
		case "acr":
			if acrKeychain != nil {
				keychains = append(keychains, acrKeychain())
			}
		case "gitlab":
			keychains = append(keychains,
				authn.NewKeychainFromHelper(
					gitlab.NewGitLabCredentialsHelper(),
				),
			)
		default:
			logrus.Warnf("Unknown cred-source %q, skipping.", source)
		}
	}

	logrus.Infof("credential providers by priority: [%s]", strings.Join(prios, ", "))
	return keychains
}
