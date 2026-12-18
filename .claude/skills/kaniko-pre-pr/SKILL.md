---
name: kaniko-pre-pr
description: Check a kaniko branch against the project's principles, coding guidelines, test policy and contribution conventions, and run the CI checks locally, before opening or reviewing a pull request.
---

# kaniko pre-PR checklist

Review the branch diff (`git diff main...HEAD`), then run the checks.

## 1. Review the diff

Read each doc and apply it to the new and modified lines:

- `docs/principles.md`
- `docs/coding-guidelines.md`
- `docs/releases.md` for whether the change needs a feature flag (`kaniko-feature-flag`)
- the testing section of `DEVELOPMENT.md` and `docs/testplan.md` for which test the change needs (`kaniko-integration-test`, `kaniko-golden-test`)

## 2. Run the CI checks

```bash
make test
make golden
go vet ./pkg/... ./cmd/...   # slim build, no tags
```

`make test` includes the license headers and lint. If `.github/workflows/` changed, also run `gh actions-lock --no-fix`.

Never run `out/executor` directly on the host.

## 3. Commits and PR

Follow `CONTRIBUTING.md` for commit subjects and bodies, and fill in `.github/pull_request_template.md`.
