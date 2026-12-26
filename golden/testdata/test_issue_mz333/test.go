package testissuemz333

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_issue_mz333",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"--no-push"},
			Env:  map[string]string{},
			Plan: "plan",
		},
		{
			Args: []string{"--no-push"},
			Env:  map[string]string{"FF_KANIKO_SKIP_UNREAD_SNAPSHOTS": "0"},
			Plan: "snapshots",
		},
		{
			Args: []string{"--no-push", "--digest-file=/tmp/digest"},
			Env:  map[string]string{},
			Plan: "digest_file",
		},
		{
			Args: []string{"--no-push", "--cache", "--cache-repo", "example.com/cache"},
			Env:  map[string]string{},
			Plan: "cache",
		},
		{
			Args: []string{"--no-push", "--cache", "--cache-repo", "example.com/cache", "--no-push-cache"},
			Env:  map[string]string{},
			Plan: "no_push_cache",
		},
		{
			Args:       []string{"--no-push", "--cache", "--cache-repo", "example.com/cache", "--no-push-cache"},
			Env:        map[string]string{},
			CachedKeys: []string{"81b7170b0f89295152391f3442796c8f1b7b39128446f8d091b3585636efb7e8"},
			Plan:       "no_push_cache_hit",
		},
	},
}
