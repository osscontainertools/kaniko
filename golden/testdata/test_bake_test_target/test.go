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

package testbaketesttarget

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_bake_test_target",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{},
			Plan: "all",
		},
		{
			Args: []string{"--set", "worker.test_target=worker-test"},
			Env: map[string]string{
				"FF_KANIKO_BAKE_SINGLE_PASS":        "1",
				"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1",
			},
			Plan: "single_pass",
		},
	},
}

var WarmerTests = types.GoldenTests{
	Name:       "test_bake_test_target",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"app"},
			Env:  map[string]string{"FF_KANIKO_WARMER_EXECUTOR_PARITY": "1"},
			Plan: "warmer_app",
		},
	},
}
