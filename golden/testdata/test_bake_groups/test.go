package testbakegroups

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_bake_groups",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{},
			Plan: "default",
		},
		{
			Args: []string{"release"},
			Plan: "release",
		},
		{
			Args: []string{"debug", "release", "app"},
			Plan: "mixed",
		},
	},
}
