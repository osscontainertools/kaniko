name: kaniko-feature-flag
description: Add, graduate, or remove a kaniko feature flag across code, docs, and test harnesses. Use when introducing an FF_KANIKO_* or FF_KANIKO_DEPRECATE_* flag, changing a flag's default, or retiring a deprecated flag.
---

# Managing a kaniko feature flag

Every behavior change in kaniko follows the lifecycle in `docs/releases.md` and must stay synchronized across `pkg/config/featureflags.go`, `docs/feature-flags.md`, `integration/images.go`, and `golden/golden_test.go`.

## 1. Decide whether a flag is needed

Consult `docs/releases.md` and `docs/principles.md`:

- **Needs a flag (`false` by default):** Any change that alters whether a build succeeds, what image it produces, cache keys, or performance, including bugfixes and spec-compliance fixes that existing workflows might rely on.
- **Security / severe regression greyzone (`true` by default):** Only when waiting for the next minor release harms most users, while still leaving an escape hatch. Check `docs/releases.md` for the exact deprecation minor (`next minor` if introduced in `.0`–`.2`, `minor + 2` otherwise).
- **No flag needed:** Fixes where kaniko crashed, errored out, or produced corrupt images so no working workflow could depend on the old behavior.
- **Removing old behavior:** Prefix with `FF_KANIKO_DEPRECATE_` (`true` removes the legacy behavior).
- **Never reuse retired flag names.** Check `git log -S FF_KANIKO_<NAME>` before picking a name.

## 2. Determine the target version

Read `VERSION_MAJOR`, `VERSION_MINOR`, `VERSION_BUILD` in `Makefile`.

- Patch releases (`v1.X.Y`) ship default-`false` flags.
- `Becomes default in` / `Will be deprecated in` target `v1.(MINOR+1).0` (or `v1.(MINOR+2).0` for greyzone default-`true` flags added in `.3+`).

## 3. Wire `pkg/config/featureflags.go`

- Add a `bool` field in alphabetical order to `type FeatureFlags struct`.
- Initialize it in alphabetical order in `InitFeatureFlags()` via `featureFlag("FF_KANIKO_<NAME>", <default>)`. `InitFeatureFlags()` asserts both uniqueness and field completeness at init time.
- Wrap call sites with the flag rather than checking `config.FF.<Field>` inside the called function (`docs/coding-guidelines.md`: "Feature flag checks and nil guards wrap the call, not the body of the called function").

## 4. Document in `docs/feature-flags.md`

- Add a `## Flag \`FF_KANIKO_<NAME>\`` section in alphabetical order:
  - Describe the problem/old behavior when off, what setting it to `true` does, `Defaults to \`false\`.` (or `true`), and `Becomes default in \`v1.X.0\`.` (or `Will be deprecated in \`v1.X.0\`.`).
  - Keep prose user-facing: describe what kaniko does without comparing against other builders (`docs/principles.md`).
- Update `## Profiles`:
  - Add new default-`false` flags scheduled for the next minor to `### Preview` (sorted alphabetically), or to `### BuildKit compatibility` if it is a spec-compliance flag intentionally kept off by default.
  - When graduating a flag to default `true`, remove it from `### Preview` (and `### BuildKit compatibility` if moved to default), and update its section to `Defaults to \`true\`.` / `Will be deprecated in \`v1.X.0\`.`.

## 5. Wire test suites

- **`integration/images.go`:**
  - Add `"FF_KANIKO_<NAME>=1"` in alphabetical order to `KanikoEnv` so the integration suite runs with the flag enabled.
  - If an existing test intentionally tests legacy behavior, add `"FF_KANIKO_<NAME>=0"` to `envsMap[name]` with a short comment explaining why.
- **`golden/golden_test.go`:**
  - Keep `previewEnv` synced with `### Preview` in `docs/feature-flags.md` when the flag affects planning, stage resolution, caching, or warmer behavior.
  - If changing a default or `previewEnv` alters existing build plans, review and update affected snapshots via `UPDATE=1 TESTS=<pattern> make golden`.

## 6. Verify

Run:

```bash
make test
make golden
go vet ./pkg/... ./cmd/...
```

Check `git diff` across `pkg/config/featureflags.go`, `docs/feature-flags.md`, `integration/images.go`, and `golden/golden_test.go` to confirm alphabetical ordering and profile parity.