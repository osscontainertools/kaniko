---
name: kaniko-repro-bug
description: Reproduce and diagnose a kaniko bug or diffoci mismatch before fixing it.
---

# Reproducing a kaniko bug

Read `docs/principles.md` ("The spec is the reference") and check the [Dockerfile specification](https://docs.docker.com/reference/dockerfile/) for the expected behavior. Confirm whether the bug happens on default behavior or only under the `Preview` or `BuildKit compatibility` profiles in `docs/feature-flags.md`.

## 1. Run a minimal repro

Never run `out/executor` on the host. Build the Linux binary with `GOOS=linux make out/executor`, start the local registries with `make local-registries`, and run `out/executor` inside `docker run` as "Testing your changes" in `DEVELOPMENT.md` shows. Use `--no-push` when reproducing a build error or log message, or push to `localhost:5000/<name>` when inspecting the resulting image.

Reduce the Dockerfile to the fewest stages and instructions that still trigger the bug.

## 2. Compare against docker

When the bug is an image mismatch, build the same Dockerfile with `docker build`, push it to `localhost:5000`, and diff the two images with `diffoci` from `tools/go.mod`:

```bash
DIFFOCI="$(go -C tools tool -n diffoci)"
"$DIFFOCI" diff --pull=always --semantic localhost:5000/docker-repro localhost:5000/kaniko-repro
```

Add `--extra-ignore-file-content` only when intentionally excluding file content differences, and drop `--semantic` when checking image history or media types. Use `crane config` to inspect image config fields, and `crane manifest` followed by `crane blob` to inspect original layer tar headers, whiteouts, or ownership directly (do not use `crane export`, which flattens the image).

## 3. Locate the cause

Use "Repository structure" in `DEVELOPMENT.md` to start in the right package (`pkg/commands/` for instruction behavior, `pkg/snapshot/` for layer contents and whiteouts, `pkg/filesystem/` for path resolution, `pkg/executor/build.go` for stage flow, `pkg/cache/` for cache hits and keys). Run with `--verbosity=debug` or `--dryrun` when the failure is in planning or cache lookup.

When the bug is a regression or the cause is not clear from the code, bisect to find the introducing commit (which also gives the version to cite in the test comment from `kaniko-integration-test`). For default behavior, narrow the range first against published release images (`ghcr.io/osscontainertools/kaniko:vX.Y.Z`) before building older commits. When the bug only triggers behind a feature flag, bound the range with `git log -S FF_KANIKO_<NAME>`. A `git bisect run` script must build with `GOOS=linux make out/executor` (exiting `125` on build failure) and run the binary inside `docker run`, never on the host. Use the build exit code or `diffoci diff --pull=always` as the verdict for build failures and image mismatches, or check the build output (such as cache-lookup output from `--verbosity=debug` or the `--dryrun` plan) for cache-hit and planning regressions where both builds succeed and produce identical images.

## 4. Turn the repro into a test

Add a new integration test Dockerfile (`kaniko-integration-test`) that reproduces the regression, as `docs/testplan.md` requires for every bug fix. Add a golden test (`kaniko-golden-test`) as well when the build plan also needs coverage. Confirm the test fails on `main` before writing the fix, and check `docs/releases.md` for whether the fix needs a feature flag (`kaniko-feature-flag`).
