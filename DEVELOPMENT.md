# Development

This doc explains the development workflow so you can get started
[contributing](CONTRIBUTING.md) to Kaniko!

## Local first

Every CI check runs locally with the same command. A workflow only calls a make target or a script from this repository, and each tool it needs is pinned in the repository, so a failing check reproduces with that one command. Release steps that push images are the exception.

## Getting started

You will need [Docker](https://docs.docker.com/install/) installed. You will need a golang development environment, either from using the provided [devcontainer](.devcontainer/Dockerfile) or install [Go 1.27+](https://go.dev/dl/). 

First you will need to setup your GitHub account and create a fork:

1. Create [a GitHub account](https://github.com/join)
1. Setup GitHub access either:
    - [via HTTPS OAuth](https://github.com/settings/tokens) and [cache credentials](https://docs.github.com/en/get-started/git-basics/why-is-git-always-asking-for-my-credentials)
    - [via SSH](https://help.github.com/articles/connecting-to-github-with-ssh/)
1. [Create and checkout a repo fork](#checkout-your-fork)

Once you have those, you can iterate on kaniko:

1. [Build kaniko](#building-kaniko)
1. [Test your changes](#testing-your-changes)
1. [Verifying kaniko builds](#verifying-kaniko-builds)
1. [Run kaniko tests](#testing-kaniko)

When you're ready, you can [create a PR](#creating-a-pr)!

## Repository structure

```
cmd/
  executor/       # kaniko executor entry point
  warmer/         # cache warmer entry point
pkg/
  commands/       # Dockerfile command implementations (COPY, RUN, ADD, …)
  executor/       # core build logic (build.go is the heart of the build loop)
  snapshot/       # filesystem snapshotting
  filesystem/     # path resolution
  dockerfile/     # Dockerfile parsing
  buildcontext/   # build context sources (local, GCS, S3, git, …)
  image/          # image pulling and pushing
  cache/          # cache lookup (remote layer cache and warmer-primed base images)
  warmer/         # warmer implementation, populates the local base image cache
  util/           # shared utilities
deploy/           # Dockerfiles for the published kaniko images
integration/      # integration tests and test Dockerfiles
golden/           # golden tests and their snapshots
examples/         # example Kubernetes manifests
docs/             # documentation
```

If you are fixing a Dockerfile command bug, start in `pkg/commands/`. If you are working on snapshotting or layer output, start in `pkg/snapshot/`. For the overall build flow, start in `pkg/executor/build.go`.

## Checkout your fork

To check out this repository:

1. Create your own [fork of this
  repo](https://help.github.com/articles/fork-a-repo/)
2. Clone it to your machine:

  ```shell
  # HTTPS method
  git clone https://github.com/${YOUR_GITHUB_USERNAME}/kaniko.git
  cd kaniko
  git remote add upstream https://github.com/osscontainertools/kaniko.git
  git remote set-url --push upstream no_push

  # SSH method
  git clone git@github.com:${YOUR_GITHUB_USERNAME}/kaniko.git
  cd kaniko
  git remote add upstream git@github.com:osscontainertools/kaniko.git
  git remote set-url --push upstream no_push
  ```

_Adding the `upstream` remote sets you up nicely for regularly [syncing your
fork](https://help.github.com/articles/syncing-a-fork/)._

## Building kaniko

Build the kaniko executor binary with:

```shell
make
```

Note that the resulting binary cannot and should not be run directly on your host machine. As part of a normal build, kaniko performs destructive filesystem operations that are safe only inside a container. See [Running kaniko](README.md#running-kaniko) for how to run it.

## Testing your changes

After `make`, the executor binary is at `out/executor`. Mount it into the debug image to run your local build:

```shell
# Build only, no push, useful for quick iteration
docker run --rm \
  -v $(pwd)/out/executor:/kaniko/executor \
  -v $(pwd)/integration:/workspace \
  ghcr.io/osscontainertools/kaniko:debug \
  --context /workspace \
  --dockerfile /workspace/dockerfiles/Dockerfile_test_issue_new \
  --no-push

# Build and push to a local registry
docker run --network=host --rm \
  -v $(pwd)/out/executor:/kaniko/executor \
  -v $(pwd)/integration:/workspace \
  ghcr.io/osscontainertools/kaniko:debug \
  --context /workspace \
  --dockerfile /workspace/dockerfiles/Dockerfile_test_issue_new \
  --destination localhost:5000/test
```

Swap in any Dockerfile from `integration/dockerfiles/` or write your own.

## Verifying kaniko builds

Images built with kaniko should be no different from images built elsewhere.
While you iterate on kaniko, you can verify images built with kaniko by:

1. Build the image using another system, such as `docker build`
2. Use [`diffoci`](https://github.com/mzihlmann/diffoci) to diff the images

## Testing kaniko

kaniko has [unit tests](#unit-tests), [golden tests](#golden-tests), and [integration tests](#integration-tests).

The tests require a Linux machine.

**What to add when contributing:** every change that affects the output of a build should be covered by a new integration test Dockerfile. Changes that affect the build plan but not the output (flow optimizations, caching logic) should be covered by a golden test. Unit tests are useful for development and debugging, but we do not add new ones: they verify that code behaves the same as before in specific scenarios, not that it is correct.

> The value of a test is inversely proportional to the number of mocks it involves.

### Unit Tests

The unit tests live with the code they test and can be run with:

```shell
make test
```

### Golden Tests

Golden tests verify the build plan kaniko computes for a given Dockerfile (the sequence of stages, steps, and cache keys it would execute) without actually building anything. See [testplan.md](docs/testplan.md) for more detail on what they cover.

Run them with:

```shell
make golden
```

If your change intentionally affects how kaniko plans a build, update the golden files:

```shell
UPDATE=1 make golden
```

To run a specific subset:

```shell
TESTS=<pattern> make golden
```

### Lint Checks

CI runs golangci-lint with [`.golangci.yaml`](./.golangci.yaml). To run the same version locally:

```shell
make lint
```

To fix formatting issues:

```shell
make fmt
```

To check the license headers:

```shell
make boilerplate
```

### Integration tests

Currently the integration tests that live in [`integration`](./integration) can be run against a real registry or a local registry.

These tests will be kicked off by [reviewers](#reviews) for submitted PRs using GitHub Actions.

In either case, you will need the following tools:

* [`diffoci`](https://github.com/mzihlmann/diffoci), which `scripts/integration-test.sh` builds from `tools/go.mod`

#### Registry

To run integration tests against a real registry, you will need:

* An image repo which you have write access to
* A docker account and a `~/.docker/config.json` with login credentials whenever the target repository requires authentication, for example to avoid Docker Hub rate-limiting during tests.

Override the target via the `IMAGE_REPO` environment variable:

```shell
export IMAGE_REPO="YOUR-REGISTRY/YOUR-REPO"
```

Then you can launch integration tests as follows:

```shell
make integration-test
```

You can also run individual test suites:

```shell
make integration-test-layers
make integration-test-run
make integration-test-k8s
make integration-test-misc
```

#### Local integration tests

`make integration-test` starts local registries on `localhost:5000` and `127.0.0.2:5001` and pushes to `localhost:5000` unless `IMAGE_REPO` is set.

```shell
make integration-test
```

`make integration-test-k8s` additionally needs a cluster:

```shell
make k3s-setup
```

The devcontainer runs its own Docker daemon, so it starts as a privileged container. It starts the local registries every time it starts.

VS Code forwards your git credentials into the devcontainer. With SSH, load your key with `ssh-add` before pushing from inside it.

#### Running integration tests for a specific dockerfile

In order to test only specific dockerfiles during local integration testing, you can specify a pattern to match against inside the integration/dockerfiles directory.

```shell
DOCKERFILE_PATTERN="Dockerfile_test_add*" make integration-test-run
```

This will only run dockerfiles that match the pattern `Dockerfile_test_add*`


## Creating a PR

When you have changes you would like to propose to kaniko, you will need to:

1. Ensure the commit message(s) follow the style described in [CONTRIBUTING.md](CONTRIBUTING.md#commit-messages)
1. If your change introduces new behavior, wrap it in a feature flag. See [docs/releases.md](docs/releases.md) for when this is required
1. Run the checks CI runs on every PR: `make test`, `make golden` and `go vet ./pkg/... ./cmd/...`, which vets the slim build without build tags. If you changed `.github/workflows/`, also run `gh actions-lock --no-fix`, with the extension installed as in [lint.yaml](.github/workflows/lint.yaml)
1. [Create a pull request](https://help.github.com/articles/creating-a-pull-request-from-a-fork/)

### Reviews

Each PR must be reviewed by a maintainer. Maintainers will trigger [the integration tests](#integration-tests) in CI, which must pass for the PR to be submitted.
