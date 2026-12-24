package testissuemz1794

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_issue_mz1794",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"app"},
			Env:  map[string]string{"FF_KANIKO_BAKE_DEFAULT_LAST_STAGE": "0"},
			Plan: "named_stage",
		},
		{
			Args: []string{"app"},
			Plan: "last_stage",
		},
	},
}

var WarmerTests = types.GoldenTests{
	Name: "test_issue_mz1794",
	Tests: []types.GoldenTest{
		{
			Args: []string{"app"},
			Env: map[string]string{
				"FF_KANIKO_BAKE_DEFAULT_LAST_STAGE": "0",
				"FF_KANIKO_WARMER_EXECUTOR_PARITY":  "1",
			},
			Plan: "warm_named_stage",
		},
		{
			Args: []string{"app"},
			Env:  map[string]string{"FF_KANIKO_WARMER_EXECUTOR_PARITY": "1"},
			Plan: "warm_all_stages",
		},
	},
}
