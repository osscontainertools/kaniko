---
name: kaniko-cli-option
description: Add a kaniko CLI flag or environment variable option.
---

# Adding a kaniko CLI option

## 1. Choose CLI flag vs environment variable

Match the convention of the area you are extending. Credentials and tokens must not travel in CLI arguments or pod specs, so prefer an environment variable or a `*_FILE` twin (as with `GIT_TOKEN_FILE` and `GIT_PASSWORD_FILE`).

If the option changes default behavior when unset, gate that change behind a feature flag (`kaniko-feature-flag`).

## 2. Wire the option

- Add the field to `KanikoOptions`, `RegistryOptions`, `CacheOptions`, or `WarmerOptions` in `pkg/config/options.go`.
- Register executor flags in `cmd/executor/cmd/root.go`: use `AddSharedBuildFlags` when `bake` should also accept the flag, `AddKanikoOptionsFlags` for single-build flags, or `AddRegistryOptionsFlags` for registry flags. Validate it in `ValidateFlags`, check `ValidateBakeBuild` in `cmd/executor/cmd/bake.go` if multi-target builds need a restriction, and for options added through `AddRegistryOptionsFlags`, validate them on every command that accepts them (including `push` in `cmd/executor/cmd/push.go`, which does not call `ValidateFlags`).
- Register warmer flags in `AddSharedWarmerFlags` or `AddWarmerFlags` in `cmd/warmer/cmd/root.go`.
- If the option reads a file, follow `docs/principles.md`: honor `config.KanikoDir`, keep secret or host files out of the built image, and read through `util.FSys` when reading from the build filesystem. External input files, such as mounted credentials, do not need `util.FSys`.
- Keep optional build-tag features (`otel`, `git`, `google`, `aws`, `azure`) compilable without `GO_TAGS` so `out/executor-slim` and `go vet ./pkg/... ./cmd/...` pass.
- Check `--dryrun` in `docs/principles.md`: the option must not make `--dryrun` contact registries or mutate the filesystem.

## 3. Document and test

When the option has a CLI flag, add a user-facing `` ## Flag `--<name>` `` entry in alphabetical order in `docs/cli.md` with its default, any env var alias, and any gating `FF_KANIKO_*` flag. Document environment-only options in the matching area doc (`README.md`, `docs/registries.md`, `docs/telemetry.md`, or `docs/bakefile.md`) instead of adding a CLI flag entry.

Add an integration test (`kaniko-integration-test`) or golden test (`kaniko-golden-test`) as `docs/testplan.md` specifies.
