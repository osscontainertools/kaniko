---
name: kaniko-golden-test
description: Add or update a kaniko golden test.
---

# Adding or updating a kaniko golden test

Golden tests cover how kaniko plans a build, not what the image contains. Check the Golden Tests section of `docs/testplan.md` to see whether the change touches the plan. If it only changes the image, stop here and write an integration test instead (`kaniko-integration-test`).

## 1. Write the case

Read "Extend the framework, not the test list" in `docs/testplan.md`. A golden case is data: a Dockerfile plus the args, env and cache state it runs with, as `types.GoldenTest` in `golden/types` describes. When a scenario cannot be expressed that way, add a field to `types.GoldenTest` and handle it in `golden/golden_test.go`. Do not write a new `Test` function.

Copy the layout of an existing package such as `golden/testdata/test_issue_mz1658` into `golden/testdata/test_issue_mz<num>/`, and register it in the map in `golden/golden_test.go` for the suite it runs in: `allTests` for the executor, `bakeTests` for bake, `warmerTests` and `warmerBakeTests` for the warmer. Base images under `<host>.example.com` are served by `fakeRegistry`, so the test needs no network.

## 2. Run

Run and update the case as the Golden Tests section of `DEVELOPMENT.md` describes, with `TESTS=test_issue_mz<num>`.

Read every plan that changed. A plan you did not expect to change is a regression in another case, and reviewers judge the change by these diffs. Then run `make golden` without `TESTS`.
