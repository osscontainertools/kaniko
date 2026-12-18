name: kaniko-pre-pr
description: Verify a kaniko branch against project principles, Go style guidelines, slim-build compilation, linters, tests, and PR/commit conventions before opening or reviewing a pull request.
---

# kaniko pre-PR checklist

Run this check on the branch diff (`git diff main...HEAD`) before creating a PR or during code review.

## 1. Check `docs/principles.md` invariants

- **Unprivileged single root:** No reliance on chroot, namespaces, overlayfs, or extra Linux capabilities.
- **Avoid effects, don't revert them:** Never mutate filesystem state and restore owners, modes, or timestamps afterwards.
- **Invisible on the target filesystem:** Every read of the target filesystem goes through `util.FSys` (`O_NOATIME`), never `os.Open` / `os.ReadFile` / `filepath.WalkDir` directly (the build context is an input and is exempt).
- **Kaniko-owned state:** Internal files, staging, and saved stages stay under `config.KanikoDir` (`/kaniko` by default), never `/tmp` or elsewhere on root.
- **Single binary:** Never invoke external binaries for kaniko's own work; only `RUN` steps spawn subprocesses.
- **Cache key preservation:** Behavior fixes must not invalidate existing users' cache keys.
- **`--dryrun` is plan-only:** `--dryrun` must not contact registries to verify pushes or check whether builds would succeed.

## 2. Check `docs/coding-guidelines.md` style

Apply these checks to **new and modified lines** (existing untouched lines keep their shape):

- **Every error is handled:** Every error has a visible branch at the call site; never mask errors with `if err == nil && ...`.
- **Split init `if`s:** Write `x, err := f()` on one line and `if err != nil` on the next.
- **Tagless `switch`:** Choose between alternative sources with a tagless `switch`, not a chain of early-return `if` blocks.
- **An `if` goes up:** Feature flag checks, nil guards, and option checks wrap the call at the caller rather than opening the callee with an early return.
- **A `for` goes down:** Pass slices/batches into helpers so setup happens once per batch rather than once per item in a loop.
- **Justified comments only:** Keep comments only when code is genuinely surprising or coupled to another location that must stay in sync. Remove comments referencing deleted/previous code.

## 3. Check cross-file & test requirements

- **Feature flags:** If `pkg/config/featureflags.go` changed, verify `docs/feature-flags.md` and `integration/images.go` (`KanikoEnv`) were updated (use `kaniko-feature-flag`).
- **Right test layer (`DEVELOPMENT.md`, `docs/testplan.md`):**
  - Output/image behavior change -> integration test Dockerfile (`kaniko-integration-test`).
  - Build plan / caching logic change -> golden test (`kaniko-golden-test`).
  - Do not add unit tests solely to pad coverage; mocks do not prove image correctness.
- **License headers:** Any new `.go`, `.sh`, `.py`, `Dockerfile`, or `Makefile` outside `testdata/` and `dockerfiles/` needs the header from `hack/boilerplate/`.

## 4. Run full local CI checks

Run every check CI runs (do not skip the slim-build `go vet`, which catches missing code under `!git` / `!otel` / cloud build tags):

```bash
make test
make golden
go vet ./pkg/... ./cmd/...
```

If `.github/workflows/` changed and `gh actions-lock` is installed:

```bash
gh actions-lock --no-fix
```

Never run `out/executor` directly on the host machine.

## 5. Check commits and PR metadata (`CONTRIBUTING.md`)

- **Commit subject prefix:** `mzNNN:` (`osscontainertools/kaniko`), `cgNNN:` (`chainguard-dev/kaniko`), or `NNN:` (original `GoogleContainerTools/kaniko`).
- **Bugfix commit body:** Include a paragraph explaining the incorrect behavior and why the fix resolves it.
- **PR description (`.github/pull_request_template.md`):** Reference `Fixes #NNN` and fill out the Submitter Checklist and Release Notes if user-facing.
