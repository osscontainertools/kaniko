---
name: kaniko-feature-flag
description: Add, graduate, or remove a kaniko feature flag across code, docs, and test harnesses. Use when introducing an FF_KANIKO_* or FF_KANIKO_DEPRECATE_* flag, changing a flag's default, or retiring a deprecated flag.
---

# Managing a kaniko feature flag

A flag lives in four places that must stay in sync: `pkg/config/featureflags.go`, `docs/feature-flags.md`, `integration/images.go` and `golden/golden_test.go`.

## 1. Decide

Read `docs/releases.md`. Take the current version from `VERSION_*` in `Makefile`.

For a new flag, check each candidate name with `git log -S FF_KANIKO_<NAME>` and discard any that was ever used. Then suggest five that passed, one line each with the name and a short argument for it, and let the user pick one.

## 2. Code

Add the field to `FeatureFlags` and register it in `InitFeatureFlags()` in `pkg/config/featureflags.go`, both in alphabetical order. Place the flag check per `docs/coding-guidelines.md`.

## 3. Docs

Add the flag's section to `docs/feature-flags.md` in alphabetical order, following the shape of its neighbours. Add it to, move it between, or remove it from the profiles at the top of that file.

## 4. Tests

- `integration/images.go`: add `FF_KANIKO_<NAME>=1` to `KanikoEnv`. A test that targets the old behaviour opts out in `envsMap`.
- `golden/golden_test.go`: keep `previewEnv` in sync with the Preview profile when the flag changes a build plan, then update affected plans (see `kaniko-golden-test`).

## 5. Verify

Run `make test` and `make golden`.
