package testissueneedsunpack

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_issue_needsunpack",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"--target=a", "--target=b", "-d", "registry.example.com/a:latest", "-d", "registry.example.com/b:latest", "--cache", "--cache-repo", "example.com/cache"},
			Plan: "plan",
		},
	},
}
