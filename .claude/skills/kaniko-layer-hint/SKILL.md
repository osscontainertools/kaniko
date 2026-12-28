---
name: kaniko-layer-hint
description: Add a new kaniko layer or build hint.
---

# Adding a kaniko layer hint

Read the layer hint promises in `docs/principles.md` first, they decide whether the hint can be added at all.

## 1. Register the rule

Add a `hint.Rule` constant in `pkg/hint/hint.go` and emit it through `hint.Report`, which:

- formats the log line
- honors `KANIKO_IGNORE_HINTS`
- emits the `kaniko.hint` telemetry event

## 2. Place and gate the check

Where the check lives:

- Snapshot-time checks: `pkg/snapshot/hints.go` (invoked from `pkg/executor/build.go`)
- Instruction-time checks: `pkg/commands/`

How to gate it:

- Gate the check at the call site on `config.FF.LayerHints`, following `docs/coding-guidelines.md`.
- Add `config.FF.SnapshotFileState` and full snapshot mode to the guard when the check needs per-file state.

## 3. Format the message

- Follow the description and examples in `docs/layer-hints.md`.
- For snapshot hints, pick the advice from `HintSource` when the fix depends on how the files entered the layer.

## 4. Test and document

- Add a Dockerfile under `integration/dockerfiles/` (`kaniko-integration-test`).
- Add an `outputChecks` entry in `integration/images.go` asserting both the expected `HINT <Rule>: ...` line and a negative case that must not trigger the hint.
- Document the rule in `docs/layer-hints.md`.
- Add an example line when introducing a new snapshot hint shape.
