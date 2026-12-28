---
name: kaniko-repro-bug
description: Reproduce and diagnose a kaniko bug or diffoci mismatch before fixing it.
---

# Reproducing a kaniko bug

Before you start:

- Read `docs/principles.md` ("The spec is the reference").
- Check the [Dockerfile specification](https://docs.docker.com/reference/dockerfile/) for the expected behavior.
- Confirm whether the bug happens on default behavior or only under the `Preview` or `BuildKit compatibility` profiles in `docs/feature-flags.md`.

## 1. Run a minimal repro

Never run `out/executor` on the host.

1. Build the Linux binary with `GOOS=linux make out/executor`.
2. Start the local registries with `make local-registries`.
3. Run `out/executor` inside `docker run` as "Testing your changes" in `DEVELOPMENT.md` shows.

Then:

- Use `--no-push` when reproducing a build error or log message.
- Push to `localhost:5000/<name>` when inspecting the resulting image.
- Reduce the Dockerfile to the fewest stages and instructions that still trigger the bug.

## 2. Compare against docker

When the bug is an image mismatch, build the same Dockerfile with `docker build`, push it to `localhost:5000`, and diff the two images with `diffoci` from `tools/go.mod`:

```bash
DIFFOCI="$(go -C tools tool -n diffoci)"
"$DIFFOCI" diff --pull=always --semantic localhost:5000/docker-repro localhost:5000/kaniko-repro
```

- Add `--extra-ignore-file-content` only when intentionally excluding file content differences.
- Drop `--semantic` when checking image history or media types.
- Use `crane config` to inspect image config fields.
- Use `crane manifest` followed by `crane blob` to inspect original layer tar headers, whiteouts, or ownership directly. Do not use `crane export`, which flattens the image.

## 3. Locate the cause

- Use "Repository structure" in `DEVELOPMENT.md` to start in the right package.
- Run with `--verbosity=debug` or `--dryrun` when the failure is in planning or cache lookup.

When the bug is a regression or the cause is not clear from the code, bisect to find the introducing commit. It also gives the version to cite in the test comment from `kaniko-integration-test`.

1. Narrow the range:
   - default behavior: try the published release images (`ghcr.io/osscontainertools/kaniko:vX.Y.Z`) before building older commits
   - behind a feature flag: start from `git log -S FF_KANIKO_<NAME>`
2. In the `git bisect run` script, build with `GOOS=linux make out/executor`, exit `125` if the build fails, and run the binary inside `docker run`.
3. Pick what decides good or bad:
   - build failure: the build exit code
   - image mismatch: `diffoci diff --pull=always`
   - cache hits or planning, where the images are identical: the `--verbosity=debug` or `--dryrun` output

## 4. Turn the repro into a test

- Add a new integration test Dockerfile (`kaniko-integration-test`) that reproduces the regression, as `docs/testplan.md` requires for every bug fix.
- Add a golden test (`kaniko-golden-test`) as well when the build plan also needs coverage.
- Confirm the test fails on `main` before writing the fix.
- Check `docs/releases.md` for whether the fix needs a feature flag (`kaniko-feature-flag`).
