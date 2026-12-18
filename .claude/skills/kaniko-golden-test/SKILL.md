---
name: kaniko-golden-test
description: Write, update, and run kaniko golden build-plan tests under golden/. Use when changing build planning, stage dependency ordering, cache-key computation, --dryrun output, bake target planning, or warmer planning.
---

# Writing and updating kaniko golden tests

Golden tests snapshot the `--dryrun` build plan. Read the Golden Tests sections of `DEVELOPMENT.md` and `docs/testplan.md` for when to add one. Changes to image contents need an integration test instead (`kaniko-integration-test`).

## 1. Pick the suite

`golden/golden_test.go` registers test packages in one of four maps:

- `allTests` (`TestRun`): executor plans.
- `bakeTests` (`TestBake`, `TestBakePrint`): `kaniko-bake.hcl` plans and print output.
- `warmerTests` (`TestWarmer`): warmer plans.
- `warmerBakeTests` (`TestWarmerBake`): warmer with a bakefile.

## 2. Scaffold

Copy the layout of an existing package such as `golden/testdata/test_issue_mz1658` into `golden/testdata/test_issue_mz<num>/`: a `Dockerfile`, a `test.go` exporting `Tests`, and `plans/`. The fields available on a test case are in `golden/types`.

Use `<host>.example.com/...` for base images: `fakeRegistry` in `golden/golden_test.go` serves those in memory. Register the package in the matching map.

## 3. Run

```bash
TESTS=test_issue_mz<num> make golden           # run
UPDATE=1 TESTS=test_issue_mz<num> make golden  # write plans
```

`TESTS` only filters `TestRun`. For the other suites, run `go test` directly with `-run '^TestWarmer$/^test_issue_mz<num>$'` and pass `--update` to write plans, with `KANIKO_DIR=/kaniko` set as in `scripts/golden.sh`.

Read every changed plan before committing, then run `make golden`.
