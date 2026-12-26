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
	},
}
