# Kaniko Agent Guide

Read the repository docs before making changes. They are the source of truth and reviewers enforce them:

- `DEVELOPMENT.md`: repository layout, building, running inside Docker, tests, and PR checks.
- `CONTRIBUTING.md`: commit message prefixes (`mzNNN`, `cgNNN`, `NNN`) and coding standards.
- `docs/principles.md`: non-negotiable architectural constraints and user promises.
- `docs/coding-guidelines.md`: Go style, comment rules, and performance idioms for new lines.
- `docs/releases.md`: release cadence and when a change requires a feature flag.
- `docs/testplan.md`: when to add an integration test vs a golden test ("extend the framework, not the test list").

## Non-negotiable rules

- **Never run `out/executor` on the host.** Kaniko mutates the root filesystem. Run it only inside `docker run`, as `DEVELOPMENT.md` describes.
- **Read the build rootfs through `util.FSys` (`O_NOATIME`), not `os.*`.** Rootfs writes (such as extraction via `os.Create`) are fine, and all kaniko state stays under `config.KanikoDir`.
- **Keep `vendor/` and the slim build working.** Builds use `-mod=vendor`. Run `make test`, `make golden`, and `go vet ./pkg/... ./cmd/...` (which vets the slim build without `GO_TAGS`) before opening a PR. If you edit `.github/workflows/`, also run `gh actions-lock --no-fix`.

## Skills

Use the matching skill under `.claude/skills/` when a task falls in its area:

| Skill | When to use |
| --- | --- |
| `kaniko-repro-bug` | Reproducing and diagnosing a bug or `diffoci` mismatch |
| `kaniko-feature-flag` | Naming, scheduling, and documenting a new `FF_KANIKO_*` flag |
| `kaniko-dockerfile-feature` | Implementing a Dockerfile instruction or flag modifier |
| `kaniko-layer-hint` | Adding a layer or build hint |
| `kaniko-cli-option` | Adding a CLI flag or environment variable option |
| `kaniko-integration-test` | Writing and running an integration test Dockerfile |
| `kaniko-golden-test` | Adding or updating a golden test plan |
| `kaniko-perf-validation` | Benchmarking a performance PR and formatting the PR comment |
| `kaniko-pre-pr` | Reviewing a branch diff and running CI checks before opening a PR |
