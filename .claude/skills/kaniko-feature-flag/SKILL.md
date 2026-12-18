---
name: kaniko-feature-flag
description: Introduce a new kaniko feature flag: suggest its name, pick its graduation window, and write its docs/feature-flags.md entry. Use when a change needs a new FF_KANIKO_* or FF_KANIKO_DEPRECATE_* flag.
---

# Introducing a new kaniko feature flag

Read `docs/releases.md` first.

## 1. Name

Check each candidate name with `git log -S FF_KANIKO_<NAME>` and discard any that was ever used. Then suggest five that passed, one line each with the name and a short argument for it, and let the user pick one. Follow the naming style of the flags in `docs/feature-flags.md`.

## 2. Graduation window

`VERSION_*` in `Makefile` is the last release. The flag ships in the next patch release after it.

- Default `false`: `Becomes default in` the next minor, `v1.<MINOR+1>.0`.
- Default `true`: `Will be deprecated in` the minor that `docs/releases.md` gives for the patch the flag ships in.

## 3. `docs/feature-flags.md` entry

Insert it in alphabetical order, in the shape of its neighbours:

```markdown
## Flag `FF_KANIKO_<NAME>`

<What kaniko does with the flag off, as the user sees it.>
Set this flag to `true` to <what changes>.
Defaults to `false`.
Becomes default in `v1.<MINOR+1>.0`.
```

Describe behaviour a user can observe, not the implementation. Compare against the Dockerfile spec or docker, never another builder.
