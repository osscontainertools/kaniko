---
name: kaniko-cli-option
description: Add a kaniko CLI flag or environment variable option.
---

# Adding a kaniko CLI option

## 1. Choose CLI flag vs environment variable

- Match the convention of the area you are extending.
- `docs/principles.md` decides how credentials are passed.
- `docs/releases.md` decides whether the option needs a feature flag (`kaniko-feature-flag`).

## 2. Wire the option

Add the field to `KanikoOptions`, `RegistryOptions`, `CacheOptions`, or `WarmerOptions` in `pkg/config/options.go`.

Register the flag for each command that should accept it:

| Command | Register in |
| --- | --- |
| executor and `bake` | `AddSharedBuildFlags` in `cmd/executor/cmd/root.go` |
| executor only | `AddKanikoOptionsFlags` in `cmd/executor/cmd/root.go` |
| executor, `bake` and `push` | `AddRegistryOptionsFlags` in `cmd/executor/cmd/root.go` |
| warmer, registry options included | `AddSharedWarmerFlags` or `AddWarmerFlags` in `cmd/warmer/cmd/root.go` |

Validate the value for each of those commands:

- executor and `bake`: `ValidateFlags`
- `bake` with several targets: `ValidateBakeBuild` in `cmd/executor/cmd/bake.go`
- `push`: `cmd/executor/cmd/push.go`, which does not call `ValidateFlags`

Then check the option against `docs/principles.md`, in particular if it reads a file or has an effect under `--dryrun`.

## 3. Document and test

- When the option has a CLI flag, add a user-facing `` ## Flag `--<name>` `` entry to `docs/cli.md` with its default, any env var alias, and any gating `FF_KANIKO_*` flag.
- Document environment-only options in the matching area doc (`README.md`, `docs/registries.md`, `docs/telemetry.md`, or `docs/bakefile.md`) instead of adding a CLI flag entry.
- Add an integration test (`kaniko-integration-test`) or golden test (`kaniko-golden-test`) as `docs/testplan.md` specifies.
