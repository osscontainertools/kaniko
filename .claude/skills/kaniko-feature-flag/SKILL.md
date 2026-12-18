---
name: kaniko-feature-flag
description: Suggest names for a new kaniko feature flag. Use when a change needs a new FF_KANIKO_* or FF_KANIKO_DEPRECATE_* flag and it has no name yet.
---

# Suggesting a new kaniko feature flag

1. Read `docs/releases.md` for the prefix to use, and the flag names in `docs/feature-flags.md` for the naming style.
2. Check each candidate name with `git log -S FF_KANIKO_<NAME>` and discard any that was ever used.
3. Suggest five names that passed, one line each with the name and a short argument for it, and let the user pick one.
