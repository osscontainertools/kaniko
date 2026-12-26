---
name: kaniko-dockerfile-feature
description: Implement a Dockerfile instruction or flag modifier in kaniko.
---

# Implementing a Dockerfile feature

## 1. Check the spec and parser

Read the [Dockerfile specification](https://docs.docker.com/reference/dockerfile/) and `docs/principles.md` ("The spec is the reference"). Check how `github.com/moby/buildkit/frontend/dockerfile/instructions` exposes the syntax in `pkg/dockerfile/dockerfile.go`.

If the syntax sits behind an experimental buildkit parser build tag (like `dfunset` or `dfreset`), add that tag to `GO_TAGS` and `out/executor-slim` in `Makefile`, `.golangci.yaml`, `scripts/test.sh`, and `scripts/golden.sh`.

## 2. Gate behind a feature flag

Check `docs/releases.md` and introduce the flag with `kaniko-feature-flag`. Place flag checks at the call site per `docs/coding-guidelines.md`, and verify the slim build still passes `go vet ./pkg/... ./cmd/...`.

## 3. Implement across the pipeline

Implement command execution in `pkg/commands/` or stage handling in `pkg/executor/build.go` and `pkg/config/stage.go`, following `docs/principles.md` and `docs/coding-guidelines.md`. Check each surface the feature can affect:

- **Cache keys**: respect "Behavior fixes do not invalidate caches" in `docs/principles.md`. Only fold new syntax into cache keys when it is used (or when the flag enables it).
- **Build modes**: check interactions with multi-stage builds, `COPY --from`, `RUN --mount`, `--single-snapshot`, and `--dryrun`.
- **Warmer parity**: if the feature affects `FROM`, stage resolution, `ARG`, or `ADD` sources, update `pkg/warmer/` as well.

## 4. Test

Add an integration test (`kaniko-integration-test`) for image output and edge cases. Add a golden test (`kaniko-golden-test`) only when the change cannot be seen in the image, for example a skipped stage or a changed cache key.
