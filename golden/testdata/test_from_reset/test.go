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

package testfromreset

import "github.com/osscontainertools/kaniko/golden/types"

var seeded = []string{
	"7220f6f92bde8a6058e353533d43c05f3e6f3740a248955eca4af223ce4d843b",
	"ff06ff094b4760d0b8a0196c4e0bad1c302dba0722ad00d9cf890b334148dc67",
	"9f12d873fcd265779ee751d99fc1f7a8ef35bbc6d054bd43be7f51bec47dde62",
}

var Tests = types.GoldenTests{
	Name:       "test_from_reset",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"-d", "example.com/img:latest", "--cache", "--cache-repo", "example.com/cache"},
			Plan: "cold",
		},
		{
			Args:       []string{"-d", "example.com/img:latest", "--cache", "--cache-repo", "example.com/cache"},
			CachedKeys: seeded,
			Plan:       "warm",
		},
	},
}
