package testissuemz1794

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_issue_mz1794",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"app"},
			Plan: "named_stage",
		},
		{
			Args: []string{"release"},
			Plan: "last_stage",
		},
	},
}

var WarmerTests = types.GoldenTests{
	Name: "test_issue_mz1794",
	Tests: []types.GoldenTest{
		{
			Args: []string{"app"},
			Env:  map[string]string{"FF_KANIKO_WARMER_EXECUTOR_PARITY": "1"},
			Plan: "warm_named_stage",
		},
		{
			Args: []string{"release"},
			Env:  map[string]string{"FF_KANIKO_WARMER_EXECUTOR_PARITY": "1"},
			Plan: "warm_last_stage",
		},
	},
}
