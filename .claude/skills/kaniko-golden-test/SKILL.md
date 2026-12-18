name: kaniko-golden-test
description: Write, update, and run kaniko golden build-plan tests under golden/. Use when changing build planning, stage dependency ordering, cache-key computation, --dryrun output, bake target planning, or warmer planning.
---

# Writing and updating kaniko golden tests

Golden tests verify the build plan kaniko computes (`--dryrun` output) without building images or hitting live registries. Per `DEVELOPMENT.md` and `docs/testplan.md`, changes to planning, caching logic, or optimizations require a golden test (changes to produced image contents belong in `kaniko-integration-test`). Note that `make test` explicitly skips `golden`, so run `make golden` separately.

## 1. Choose the test suite

Check `golden/golden_test.go` for the matching harness:

- **`allTests` (`TestRun`):** Standard Dockerfile executor planning (`--dryrun`). Subtests automatically apply `previewEnv` before `test.Env` and re-run `config.InitFeatureFlags()`.
- **`bakeTests` (`TestBake` & `TestBakePrint`):** Bakefile (`kaniko-bake.hcl`) planning and JSON print output under `plans/` and `prints/`.
- **`warmerTests` (`TestWarmer`):** Cache warmer planning (`warmer.Out`) using `fakeRemoteImage` and `LocalSource` / `AddSourceLookup` fakes.
- **`warmerBakeTests` (`TestWarmerBake`):** Cache warmer with `kaniko-bake.hcl`.

## 2. Scaffold `golden/testdata/test_issue_mz<num>/`

Match existing packages such as `golden/testdata/test_issue_mz1658`:

- `Dockerfile` (and `kaniko-bake.hcl` if testing bake): Keep stages minimal and pin base images by digest (`busybox@sha256:...`). Lead with a short comment `# mz<num>: ...`.
- `test.go`: Define `package testissuemz<num>` exporting `var Tests = types.GoldenTests{...}` (from `github.com/osscontainertools/kaniko/golden/types`).
  - Use `*.example.com/...` (subdomain required, matching `.example.com` suffix) for fake base images so `fakeRegistry` in `golden/golden_test.go` serves deterministic in-memory images without network calls, and `example.com/...` for `-d` / `--cache-repo` targets.
  - Simulate cache hits with `CachedKeys`, `CachedAddKeys`, `CachedKeysByRepo`, and `CacheMediaType` in `types.GoldenTest`.
  - Use `Env` to toggle `FF_KANIKO_*` flags on/off (for example `map[string]string{"FF_KANIKO_<NAME>": "0"}` to compare unflagged vs flagged plans).
- `plans/`: Store one expected plan file per `GoldenTest.Plan` (plus `prints/<plan>.json` for `bakeTests`).

## 3. Register in `golden/golden_test.go`

- Import `"github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz<num>"` with the `testissuemz<num>` alias.
- Add `"test_issue_mz<num>": {testissuemz<num>.Tests}` to `allTests` (or `bakeTests`, `warmerTests`, `warmerBakeTests`).

## 4. Run and update safely

Run the targeted golden test first:

```bash
TESTS=test_issue_mz<num> make golden
```

To generate or update plans only for your test (never blindly run `UPDATE=1 make golden` across the whole repo without inspecting every changed plan):

```bash
UPDATE=1 TESTS=test_issue_mz<num> make golden
```

Note: `TESTS=<pattern>` in `scripts/golden.sh` passes `-run TestRun/${TESTS}`, which targets `TestRun`. For `TestBake`, `TestBakePrint`, `TestWarmer`, or `TestWarmerBake`, run directly:

```bash
KANIKO_DIR=/kaniko go test -race -v ./golden/golden_test.go -run '^TestWarmer$/^test_issue_mz<num>$'
# Add --update to rewrite plans for non-TestRun suites
```

Always inspect the generated `plans/*` diff line by line to confirm cache keys, stage ordering, and mounted layers reflect the intended plan, then run the full suite:

```bash
make golden
```
