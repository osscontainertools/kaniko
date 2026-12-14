package testbakefunctions

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_bake_functions",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{},
			Plan: "default",
		},
		{
			Args: []string{"--var", "BRANCH=Feature/Signup"},
			Plan: "branch",
		},
	},
}
