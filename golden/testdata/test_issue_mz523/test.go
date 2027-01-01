package testissuemz523

import "github.com/osscontainertools/kaniko/golden/types"

var Tests = types.GoldenTests{
	Name:       "test_issue_mz523",
	Dockerfile: "Dockerfile",
	Tests: []types.GoldenTest{
		{
			Args: []string{"--no-push"},
			Plan: "normal",
		},
		{
			Args: []string{"--no-push"},
			Env: map[string]string{
				"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1",
			},
			Plan: "nocleanup",
		},
	},
}

var FinalTests = types.GoldenTests{
	Name:       "test_issue_mz523",
	Dockerfile: "Dockerfile_final",
	Tests: []types.GoldenTest{
		{
			Args: []string{"--no-push", "--target=side", "--target=final"},
			Env: map[string]string{
				"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1",
			},
			Plan: "final",
		},
	},
}

var CopyTests = types.GoldenTests{
	Name:       "test_issue_mz523",
	Dockerfile: "Dockerfile_copy",
	Tests: []types.GoldenTest{
		{
			Args: []string{"--no-push"},
			Plan: "copy_normal",
		},
		{
			Args: []string{"--no-push"},
			Env: map[string]string{
				"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1",
			},
			Plan: "copy",
		},
	},
}

var MetaTests = types.GoldenTests{
	Name:       "test_issue_mz523",
	Dockerfile: "Dockerfile_meta",
	Tests: []types.GoldenTest{
		{
			Args: []string{"--no-push"},
			Env: map[string]string{
				"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1",
			},
			Plan: "meta",
		},
	},
}

var VolumeTests = types.GoldenTests{
	Name:       "test_issue_mz523",
	Dockerfile: "Dockerfile_volume",
	Tests: []types.GoldenTest{
		{
			Args: []string{"--no-push"},
			Env: map[string]string{
				"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1",
			},
			Plan: "volume",
		},
		{
			Args: []string{"--no-push"},
			Env: map[string]string{
				"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1",
				"FF_KANIKO_SNAPSHOT_VOLUMES":        "1",
			},
			Plan: "volume_snapshot",
		},
	},
}

var SingleTests = types.GoldenTests{
	Name:       "test_issue_mz523",
	Dockerfile: "Dockerfile_single",
	Tests: []types.GoldenTest{
		{
			Args: []string{"-d", "example.com/img:latest", "--single-snapshot"},
			Env: map[string]string{
				"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1",
			},
			Plan: "single",
		},
	},
}

// a child that does not touch the filesystem leaves the snapshot to its base
var SingleMetaTests = types.GoldenTests{
	Name:       "test_issue_mz523",
	Dockerfile: "Dockerfile_meta",
	Tests: []types.GoldenTest{
		{
			Args: []string{"-d", "example.com/img:latest", "--single-snapshot"},
			Env: map[string]string{
				"FF_KANIKO_SKIP_INTERSTAGE_CLEANUP": "1",
			},
			Plan: "single_meta",
		},
	},
}
