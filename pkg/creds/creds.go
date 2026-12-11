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

	if os.Getenv("DOCKER_AUTH_CONFIG") != "" && !DockerAuthConfigUnusable() {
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

// DockerAuthConfigUnusable reports a DOCKER_AUTH_CONFIG that docker/cli rejects. docker/cli
// parses it on every credential lookup and prints the error to stderr, so it is checked once
// here and skipped. It stays in the environment, a --secret may still read it.
var DockerAuthConfigUnusable = sync.OnceValue(dockerAuthConfigUnusable)

func dockerAuthConfigUnusable() bool {
	raw := os.Getenv("DOCKER_AUTH_CONFIG")
	if raw == "" {
		return false
	}
	err := checkDockerAuthConfig(raw)
	if err != nil {
		logrus.Warnf("DOCKER_AUTH_CONFIG is skipped, docker/cli accepts only an \"auth\" field per registry: %v", err)
		return true
	}
	return false
}

// checkDockerAuthConfig applies the rules of parseEnvConfig and decodeAuth in
// github.com/docker/cli/cli/config/configfile and has to follow them.
func checkDockerAuthConfig(raw string) error {
	var env struct {
		AuthConfigs map[string]struct {
			Auth string `json:"auth"`
		} `json:"auths"`
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&env)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if decoder.More() {
		return errors.New("more than one JSON object")
	}
	for addr, entry := range env.AuthConfigs {
		if entry.Auth == "" {
			return fmt.Errorf("missing key `auth` for %s", addr)
		}
		decoded, err := base64.StdEncoding.DecodeString(entry.Auth)
		if err != nil {
			return fmt.Errorf("`auth` for %s: %w", addr, err)
		}
		user, _, ok := strings.Cut(string(decoded), ":")
		if !ok || user == "" {
			return fmt.Errorf("`auth` for %s is not base64 of user:password", addr)
		}
	}
	return nil
}
