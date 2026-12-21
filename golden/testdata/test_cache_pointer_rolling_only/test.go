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

package testcachepointerrollingonly

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_cache_pointer_rolling_only",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"-d", "example.com/img:latest", "--cache", "--cache-repo", "example.com/cache", "--cache-copy-layers"},
			Plan: "rolling",
		},
		{
			Args: []string{"-d", "example.com/img:latest", "--cache", "--cache-repo", "example.com/cache", "--cache-copy-layers"},
			Env:  map[string]string{"FF_KANIKO_ROLLING_CACHE_KEY": "0"},
			Plan: "non_rolling",
		},
	},
}
