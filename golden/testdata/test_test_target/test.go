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

package testtesttarget

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_test_target",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"--target=app", "--test-target=test", "--destination=registry.example.com/app:latest"},
			Plan: "plain",
		},
		{
			Args: []string{"--target=app", "--test-target=test", "--destination=registry.example.com/app:latest", "--cache", "--cache-repo=cache.example.com/cache", "--cache-copy-layers"},
			Plan: "cold_cache",
		},
		{
			Args: []string{"--target=app", "--test-target=test", "--destination=registry.example.com/app:latest", "--cache", "--cache-repo=cache.example.com/cache", "--cache-copy-layers"},
			CachedKeys: []string{
				"e1393b48b654824f403aa4d8f8020d8c3e12c2faf94f85393c74d75f866c2213",
				"889249eb8bbe4271c6f8211b6f18e87f62fbf3c7e2718d2d8e5e1543f39e50ed",
				"7ee347534c646e33ef71025b7199b996383d4fbe2e1671501d35726e4adf1a9e",
				"79f977cbe4d92ed5f723b9291aee4303dde1e1609c14e395a58ac31d6fb3b139",
			},
			Plan: "warm_cache",
		},
	},
}

var DirectTests = types.GoldenTests{
	Name:       "test_test_target_direct",
	Dockerfile: "Dockerfile_direct",
	Tests: []types.GoldenTest{
		{
			Args: []string{"--target=app", "--test-target=test", "--destination=registry.example.com/app:latest"},
			Env:  map[string]string{"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1"},
			Plan: "reuse_fs",
		},
		{
			Args: []string{"--target=app", "--test-target=test", "--destination=base.example.com/app:latest"},
			Env:  map[string]string{"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1"},
			Plan: "reuse_fs_same_registry",
		},
		{
			Args: []string{"--target=app", "--test-target=test", "--no-push"},
			Env:  map[string]string{"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1"},
			Plan: "reuse_fs_no_push",
		},
	},
}
