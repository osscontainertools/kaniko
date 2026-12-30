package testbakevariables

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_bake_variables",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{},
			Plan: "default",
		},
		{
			Args: []string{"--var", "TAG=v1"},
			Plan: "tag",
		},
		{
			Args: []string{"--var", "REGISTRY=mirror.example.com", "--var", "TAG=v1"},
			Plan: "registry",
		},
		{
			Env:  map[string]string{"FF_KANIKO_BAKE_ENV_VARS": "1", "TAG": "v1"},
			Args: []string{},
			Plan: "tag",
		},
		{
			Env:  map[string]string{"FF_KANIKO_BAKE_ENV_VARS": "1", "REGISTRY": "mirror.example.com", "TAG": "v2"},
			Args: []string{"--var", "TAG=v1"},
			Plan: "registry",
		},
	},
}
