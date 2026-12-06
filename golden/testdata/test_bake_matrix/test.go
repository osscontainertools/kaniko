package testbakematrix

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_bake_matrix",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"app"},
			Plan: "app",
		},
		{
			Args: []string{"app-slim"},
			Plan: "app_slim",
		},
		{
			Args: []string{},
			Plan: "all",
		},
		{
			Args: []string{"app", "--var", "TAG=v1", "--set", "app-full.destination=registry.example.com/app:override"},
			Plan: "app_override",
		},
	},
}
