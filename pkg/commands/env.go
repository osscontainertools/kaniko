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
	"math"
	"regexp"
	"slices"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	kConfig "github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
)

// tokenFormats capture the random part of credentials, which must also pass minTokenEntropy.
var tokenFormats = []*regexp.Regexp{
	regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9+.-]*://[^\s:/@]*:([^\s/@$][^\s/@]*)@`),
	regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----([A-Za-z0-9+/=\s\\]{32,})-----END`),
	regexp.MustCompile(`\bgh[pousr]_([A-Za-z0-9]{36})\b`),
	regexp.MustCompile(`\bgithub_pat_([A-Za-z0-9_]{82})\b`),
	regexp.MustCompile(`\bglpat-([A-Za-z0-9_-]{20,})`),
	regexp.MustCompile(`\bnpm_([A-Za-z0-9]{36})\b`),
	regexp.MustCompile(`\bpypi-AgE([A-Za-z0-9_-]{50,})`),
	regexp.MustCompile(`\bxox[bp]-([0-9A-Za-z-]{20,})`),
	regexp.MustCompile(`\bsk-ant-([A-Za-z0-9_-]{32,})`),
	regexp.MustCompile(`\bsk-proj-([A-Za-z0-9_-]{32,})`),
}

const minTokenEntropy = 3.0

func shannonEntropy(s string) float64 {
	counts := map[rune]int{}
	for _, r := range s {
		counts[r]++
	}
	n := float64(len(s))
	h := 0.0
	for _, c := range counts {
		p := float64(c) / n
		h -= p * math.Log2(p)
	}
	return h
}

type EnvCommand struct {
	BaseCommand
	cmd *instructions.EnvCommand
}

func (e *EnvCommand) ExecuteCommand(config *v1.Config, buildArgs *dockerfile.BuildArgs) error {
	newEnvs := e.cmd.Env
	replacementEnvs := buildArgs.ReplacementEnvs(config.Env)
	err := util.UpdateConfigEnv(newEnvs, config, replacementEnvs)
	if err != nil {
		return err
	}
	if kConfig.FF.LayerHints {
		for _, keyVal := range newEnvs {
			key, err := util.ResolveEnvironmentReplacement(keyVal.Key, replacementEnvs, false)
			if err != nil {
				return err
			}
			value, err := util.ResolveEnvironmentReplacement(keyVal.Value, replacementEnvs, false)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(tokenFormats, func(re *regexp.Regexp) bool {
				return slices.ContainsFunc(re.FindAllStringSubmatch(value, -1), func(m []string) bool {
					return shannonEntropy(m[1]) >= minTokenEntropy
				})
			}) {
				hint.Report(hint.EnvSecret, "%s holds a token and is stored in the image config, use RUN --mount=type=secret,env=%s", key, key)
			}
		}
	}
	// 3344: An ENV declared after an ARG of the same name overrides it.
	for _, keyVal := range newEnvs {
		buildArgs.RemoveArg(keyVal.Key)
	}
	return nil
}

// String returns some information about the command for the image config history
func (e *EnvCommand) String() string {
	return e.cmd.String()
}
