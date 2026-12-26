---
name: kaniko-layer-hint
description: Add a new kaniko layer or build hint.
---

# Adding a kaniko layer hint

## 1. Register the rule

Add a `hint.Rule` constant in `pkg/hint/hint.go` and emit it through `hint.Report`. `hint.Report` formats the log line, honors `KANIKO_IGNORE_HINTS`, and emits the `kaniko.hint` telemetry event.

## 2. Place and gate the check

Snapshot-time checks live in `pkg/snapshot/hints.go` (invoked from `pkg/executor/build.go`). Instruction-time checks live in `pkg/commands/`.

Gate the check at the call site on `config.FF.LayerHints`, following `docs/coding-guidelines.md`. Add `config.FF.SnapshotFileState` and full snapshot mode to the guard when the check needs per-file state. Follow `docs/principles.md`: read the build filesystem only through `util.FSys` so checks never alter file timestamps.

## 3. Format the message

Follow the examples in `docs/layer-hints.md`. Name what was found (with size, file count, path, or line number when available) and end with a concrete Dockerfile fix. For snapshot hints, pick the advice from `HintSource` when the fix depends on how the files entered the layer.

## 4. Test and document

Add a Dockerfile under `integration/dockerfiles/` and an `outputChecks` entry in `integration/images.go` asserting both the expected `HINT <Rule>: ...` line and a negative case that must not trigger the hint (`kaniko-integration-test`).

Document the rule in `docs/layer-hints.md`, and add an example line when introducing a new snapshot hint shape.
