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

package testprunebuildplan

import "github.com/osscontainertools/kaniko/golden/types"

var warmKeys = []string{
	"7aa628a904c0722399124b99368ec7f8b88850734724237ae2702ff592d06ee4",
	"dd9647108adb6325b0b7c1fc0ce4a4147bb14dc44f15341fa28b6591a720419c",
	"c7006e517c4536d7b405e77d890804df1b867f2bbde56aa5291de10900c44657",
	"b70726fd86a0635c7551290f83c7fc49f4651560742343ab7e70489dc1b5529c",
	"0fcae0b6b2469366e901c75502964ac151ff02743a3842c32df885538940fd51",
}

var onbuildRemote = map[string][]string{
	"onbuild-base:1": {
		"COPY --from=base /a /from_onbuild_stage",
		"COPY --from=registry.example.com/ext-onbuild:1 /tool /tool",
	},
}

var onbuildWarmKeys = []string{
	"7aa628a904c0722399124b99368ec7f8b88850734724237ae2702ff592d06ee4",
	"dd9647108adb6325b0b7c1fc0ce4a4147bb14dc44f15341fa28b6591a720419c",
	"2a3c1762be3e846b91d5c68cc77d608419f623f036df3c6a356624d2126bd292",
	"2263539c7e0cc29bab0c5a9a6955a6e24fdd18c44e250ee63787df1260badce1",
}

var OnBuildTests = types.GoldenTests{
	Name:       "test_prune_build_plan_onbuild",
	Dockerfile: "Dockerfile.onbuild",
	Tests: []types.GoldenTest{
		{
			Args:          []string{"--no-push", "--cache", "--cache-from", "example.com/cache", "--cache-copy-layers", "--target=final", "--target=sibling", "--target=consumer"},
			Env:           map[string]string{"FF_KANIKO_PRUNE_BUILD_PLAN": "0"},
			RemoteOnBuild: onbuildRemote,
			Plan:          "onbuild_cold_legacy",
		},
		{
			Args:          []string{"--no-push", "--cache", "--cache-from", "example.com/cache", "--cache-copy-layers", "--target=final", "--target=sibling", "--target=consumer"},
			RemoteOnBuild: onbuildRemote,
			Plan:          "onbuild_cold_pruned",
		},
		{
			Args:          []string{"--no-push", "--cache", "--cache-from", "example.com/cache", "--cache-copy-layers", "--target=final", "--target=sibling", "--target=consumer"},
			CachedKeys:    onbuildWarmKeys,
			Env:           map[string]string{"FF_KANIKO_PRUNE_BUILD_PLAN": "0"},
			RemoteOnBuild: onbuildRemote,
			Plan:          "onbuild_warm_legacy",
		},
		{
			Args:          []string{"--no-push", "--cache", "--cache-from", "example.com/cache", "--cache-copy-layers", "--target=final", "--target=sibling", "--target=consumer"},
			CachedKeys:    onbuildWarmKeys,
			RemoteOnBuild: onbuildRemote,
			Plan:          "onbuild_warm_pruned",
		},
	},
}

var Tests = types.GoldenTests{
	Name:       "test_prune_build_plan",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"--no-push", "--cache", "--cache-from", "example.com/cache", "--cache-copy-layers", "--target=final", "--target=shared_consumer", "--target=sibling"},
			Env:  map[string]string{"FF_KANIKO_PRUNE_BUILD_PLAN": "0"},
			Plan: "cold_readonly_legacy",
		},
		{
			Args: []string{"--no-push", "--cache", "--cache-from", "example.com/cache", "--cache-copy-layers", "--target=final", "--target=shared_consumer", "--target=sibling"},
			Plan: "cold_readonly_pruned",
		},
		{
			Args:       []string{"--no-push", "--cache", "--cache-from", "example.com/cache", "--cache-copy-layers", "--target=final", "--target=shared_consumer", "--target=sibling"},
			CachedKeys: warmKeys,
			Env:        map[string]string{"FF_KANIKO_PRUNE_BUILD_PLAN": "0"},
			Plan:       "warm_legacy",
		},
		{
			Args:       []string{"--no-push", "--cache", "--cache-from", "example.com/cache", "--cache-copy-layers", "--target=final", "--target=shared_consumer", "--target=sibling"},
			CachedKeys: warmKeys,
			Plan:       "warm_pruned",
		},
	},
}
