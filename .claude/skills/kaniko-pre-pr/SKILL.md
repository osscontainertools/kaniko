---
name: kaniko-pre-pr
description: Check a kaniko change before opening a pull request.
---

# Checking a kaniko change before a pull request

This walks through "Creating a PR" in `DEVELOPMENT.md` on the branch diff against the PR target, `git fetch upstream && git diff upstream/main...HEAD`. A stale local `main` would hide commits the PR contains.

## 1. Review the diff

Check the new and changed lines against the standards in `CONTRIBUTING.md` and the docs it links. Reviewers apply the same docs, so whatever they would flag is cheaper to fix now.

- Feature flag: `docs/releases.md` decides whether the change needs one (`kaniko-feature-flag`).
- Tests: "What to add when contributing" in `DEVELOPMENT.md` decides which test the change needs (`kaniko-integration-test`, `kaniko-golden-test`).

## 2. Run the checks

Run the checks listed in "Creating a PR" in `DEVELOPMENT.md`. CI runs the same ones on every PR, so a failure here is a failure there.

## 3. Commits and PR

Write the commit messages as `CONTRIBUTING.md` describes, and fill in `.github/pull_request_template.md`.
