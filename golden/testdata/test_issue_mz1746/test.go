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

package testissuemz1746

import "github.com/osscontainertools/kaniko/golden/types"

var seeded = []string{
	"287ef1a150e9b2546e11dd3be09b8f184d3f71b3915f6c40a2c9e9245854b986",
	"c6e06def8c229a3fa40fcb7060dc0f908d8b19335c3f2d915f7a1cb9ed7512b6",
	"23fc54831c76a70af21b830bcd7526fe6116479755931a32c7798c3b69b3a8dd",
	"d9a038106693bc82a4765c855ca1f937ac91843985d59c4d79363f6a384c9c62",
	"091f003605060c1616bcfb4112be97fc110f2542c3604088bfdb6714263e4df1",
	"7de11d5142ef14dcf3dbd70481bdd15a56869f232a2fe328b2e2aa22cc46f541",
	"1d6b8562031882d0703311c7cf47554c8c83cc2f9ce6509d8d3b82d8a3f96d73",
	"324bda813331079ebd9529eea98b2f9f8753526950724024e4a2b09fec8455f2",
}

var Tests = types.GoldenTests{
	Name:       "test_issue_mz1746",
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
