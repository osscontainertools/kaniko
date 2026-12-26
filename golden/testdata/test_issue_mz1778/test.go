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

package testissuemz1778

import "github.com/osscontainertools/kaniko/golden/types"

var args = []string{"--no-push", "--cache", "--cache-copy-layers", "--target=final", "--target=sibling"}

var cachedKeys = []string{
	"e3f43e68cf376373fd1b21014ac02bae7bbcb5b0c2714c0fa1798b8ad2c75515",
	"cff97f688bb96dbdd5352b8a1618cb05c49653e0243502a076ea57688bb071d3",
	"acd56fe81471062ef075ef9d2dcedf4be9b9989cc46d943b7127d45ef4cc0ea4",
	"350f8d08c768e3fb71e53d14b281278b97c558fc646d38cd5cb98b967b71e1d2",
}

var Tests = types.GoldenTests{
	Name:       "test_issue_mz1778",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args:       args,
			Env:        map[string]string{"FF_KANIKO_RUN_CROSS_STAGE_BIND_MOUNT": "1"},
			CachedKeys: []string{},
			Plan:       "cold",
		},
		{
			Args:       args,
			Env:        map[string]string{"FF_KANIKO_RUN_CROSS_STAGE_BIND_MOUNT": "1"},
			CachedKeys: cachedKeys,
			Plan:       "warm",
		},
		{
			Args:       args,
			Env:        map[string]string{"FF_KANIKO_RUN_CROSS_STAGE_BIND_MOUNT": "1", "FF_KANIKO_SKIP_CACHED_SOURCES": "0"},
			CachedKeys: cachedKeys,
			Plan:       "warm_unskipped",
		},
	},
}
