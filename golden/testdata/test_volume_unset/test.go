package testvolumeunset

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_volume_unset",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"-d", "example.com/img:latest", "--cache", "--cache-repo", "example.com/cache"},
			Plan: "cold",
		},
	},
}
