package testissuemz1658

import "github.com/osscontainertools/kaniko/golden/types"

// every layer key the cold build uploads
var seeded = []string{
	"ed6de4645dcd3dec6b4dcb2d74dfb311d377364aa5969a5888c92315f5c6eb60",
	"ba660c9ec6c2faec5f8d465a8fff75c230c30a325c4192fa5f7f715793907bc0",
	"890a5269aa6ee90019da8883542833d3830ed44eeb36e11fcdede57809dd6e35",
	"777656aeb0d85eaa0036b3f918c971fa0736cd4c1ff25daf9aa02304e3f98098",
}

var Tests = types.GoldenTests{
	Name:       "test_issue_mz1658",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"-d", "example.com/img:latest", "--cache", "--cache-repo", "example.com/cache", "--cache-copy-layers"},
			Plan: "cold",
		},
		{
			Args:       []string{"-d", "example.com/img:latest", "--cache", "--cache-repo", "example.com/cache", "--cache-copy-layers"},
			CachedKeys: seeded,
			Plan:       "warm",
		},
		{
			Args: []string{"-d", "example.com/img:latest", "--cache", "--cache-repo", "example.com/cache", "--cache-copy-layers"},
			Env:  map[string]string{"FF_KANIKO_SHARED_LAYER_CACHE": "0"},
			Plan: "unshared",
		},
	},
}
