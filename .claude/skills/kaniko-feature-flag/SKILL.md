---
name: kaniko-feature-flag
description: Introduce a new kaniko feature flag.
---

# Introducing a new kaniko feature flag

Check in `docs/releases.md` whether the change needs a flag at all. If it does not, stop here.

## 1. Name

A flag that removes existing behaviour is named `FF_KANIKO_DEPRECATE_*`, see `docs/releases.md`. Check each candidate name with `git log -S FF_KANIKO_<NAME>` and discard any that was ever used. Then suggest five that passed, one line each with the name and a short argument for it, and let the user pick one. Follow the naming style of the flags in `docs/feature-flags.md`.

## 2. Graduation window

`docs/releases.md` decides whether the flag defaults to `false` or `true`. `VERSION_*` in `Makefile` is the last release. The flag ships in the next patch release after it.

- Default `false`: `Becomes default in` the next minor, `v1.<MINOR+1>.0`.
- Default `true`: `Will be deprecated in` the minor that `docs/releases.md` gives for the patch the flag ships in.

## 3. `docs/feature-flags.md` entry

Insert it in alphabetical order and follow the template. These are user-facing docs, not a specification.

```markdown
## Flag `FF_KANIKO_<NAME>`

<What kaniko does with the flag off, as the user sees it.>
Set this flag to `true` to <what changes>.
Defaults to `false`.
Becomes default in `v1.<MINOR+1>.0`.
```
