# Building Several Images From One Dockerfile

`executor bake <bakefile> [target...]` builds several images from one multi-stage Dockerfile in a single invocation.

The bakefile says which stage each image is built from, where it is pushed and which layer caches it uses. Each target is built on its own, as if `executor` ran once per target. The context and dockerfile come from the usual flags unless the target sets its own. Build args come from the bakefile. Registry settings come from the usual flags and are shared by every target. With several targets, every distinct context is copied into the kaniko directory before the first build.

It is the analogue of a `docker-bake.hcl`, expressed in kaniko's commands rather than buildx's. A `docker-bake.hcl` will not parse, see [Relationship to docker-bake.hcl](#relationship-to-docker-bakehcl).

```shell
executor bake /workspace/kaniko-bake.hcl --context /workspace --dockerfile Dockerfile
```

## The Bakefile

```hcl
target "app" {
  target      = "app"
  destination = ["registry.example.com/app:latest", "registry.example.com/app:v1"]
}

target "tools" {
  target      = "tools"
  destination = ["registry.example.com/tools:latest"]
}
```

`target "<name>"` declares one image. The name is what you pass on the command line and what `--set` refers to.

`target` inside the block is the Dockerfile stage to build. Without it, the stage named after the block is built. With [`FF_KANIKO_BAKE_DEFAULT_LAST_STAGE`](feature-flags.md#flag-ff_kaniko_bake_default_last_stage) set to `true`, the last stage is built instead.

`test_target` is a test-only Dockerfile stage written as `FROM <target> AS <test-target>` to run against the built target before pushing, like [`--test-target`](cli.md#flag---test-target). Requires `target` to be set. If the test stage fails, the build fails and the image is not pushed.

`destination` is a list of references to push the image to. These are the same values [`--destination`](cli.md#flag---destination) takes.

`cache_from` and `cache_to` are lists of layer caches the target reads from and pushes to. They take the same values as [`--cache-from`](cli.md#flag---cache-from) and [`--cache-to`](cli.md#flag---cache-to), which `bake` does not accept as flags. A target without either uses `--cache-repo`, or `<destination>/cache` with `--cache`.

```hcl
target "app" {
  destination = ["registry.example.com/app:latest"]
  cache_from  = ["registry.example.com/app/cache/feature", "registry.example.com/app/cache/main"]
  cache_to    = ["registry.example.com/app/cache/feature"]
}
```

`build_arg` is a map of `ARG` values for the target. These are the values [`--build-arg`](../README.md#flag---build-arg) takes, which `bake` does not accept as a flag.

```hcl
target "app" {
  destination = ["registry.example.com/app:latest"]
  build_arg   = { VERSION = "1.2", VARIANT = "slim" }
}
```

A target can also set its own `context` and `dockerfile`:

```hcl
target "app" {
  context    = "services/app"
  dockerfile = "Dockerfile"
  target     = "app"
  destination = ["registry.example.com/app:latest"]
}
```

- `context`: Path to the build context for this target. Relative paths are resolved relative to the working directory.
- `context_sub_path`: Sub path within the target's context, like [`--context-sub-path`](cli.md#flag---context-sub-path).
- `dockerfile`: Path to the Dockerfile for this target. Relative paths are resolved relative to the target's context, or without one to the working directory.

## Variables

```hcl
variable "REGISTRY" {
  default = "registry.example.com"
}

variable "TAG" {
  default = "latest"
}

target "app" {
  destination = ["${REGISTRY}/app:${TAG}"]
  build_arg   = { VERSION = TAG }
}
```

`variable "<name>"` declares a value that targets and other defaults refer to by its bare name. A variable without a `default` is the empty string.

`--var <name>=<value>` sets a variable:

```shell
executor bake /workspace/kaniko-bake.hcl \
  --var TAG=$CI_COMMIT_SHA \
  --context /workspace
```

The value takes the type of the default, so a variable with `default = 3` only accepts numbers. A variable whose default is a list or map cannot be set. Environment variables are not read.

## Functions

```hcl
variable "BRANCH" {
  default = "main"
}

target "app" {
  destination = [format("registry.example.com/app:%s", lower(replace(BRANCH, "/", "-")))]
}
```

Targets and variable defaults can call the functions of a `docker-bake.hcl`, under the same names, except `bcrypt`, `cidrhost`, `cidrnetmask`, `cidrsubnet`, `cidrsubnets`, `homedir`, `rsadecrypt`, `semvercmp`, `timestamp` and `uuidv4`.

## Matrix

```hcl
target "app" {
  name   = "app-${variant}"
  matrix = { variant = ["slim", "full"] }
  destination = ["registry.example.com/app:${variant}"]
  build_arg   = { VARIANT = variant }
}
```

`matrix` builds one instance of the target for every combination of its lists. Each key is a variable in the instance. `name` gives each instance its own name, which `--set` and `--print` use. An instance name must not be the label of another block.

Naming the block builds all its instances, naming an instance builds only that one:

```shell
executor bake /workspace/kaniko-bake.hcl app --context /workspace
executor bake /workspace/kaniko-bake.hcl app-slim --context /workspace
```

## Choosing Targets

With no target named on the command line, the `default` group is built, or every target in the file if there is none:

```shell
executor bake /workspace/kaniko-bake.hcl --context /workspace
```

Name targets to build only those:

```shell
executor bake /workspace/kaniko-bake.hcl app tools --context /workspace
```

A group names targets, matrix targets and other groups to build together:

```hcl
group "default" {
  targets = ["release"]
}

group "release" {
  targets = ["app", "tools"]
}
```

```shell
executor bake /workspace/kaniko-bake.hcl release --context /workspace
```

## Overriding Target Attributes

`--set <target>.<field>=<value>` replaces a target's field:

```shell
executor bake /workspace/kaniko-bake.hcl \
  --set app.destination=$CI_REGISTRY_IMAGE/app:$CI_COMMIT_SHA \
  --set tools.destination=$CI_REGISTRY_IMAGE/tools:$CI_COMMIT_SHA \
  --context /workspace
```

`context`, `context_sub_path`, `dockerfile` and `test_target` can also be overridden with `--set`. Relative paths resolve the same way as in the bakefile:

```shell
executor bake /workspace/kaniko-bake.hcl \
  --set app.context=/custom/context \
  --set app.dockerfile=/custom/context/Dockerfile \
  --context /workspace
```

Set it repeatedly to override several targets, or to give one target several references.

`--set <target>.cache_from=<repo>` and `--set <target>.cache_to=<repo>` replace a target's caches the same way.

`--set <target>.build_arg.<name>=<value>` sets one build arg and keeps the others:

```shell
executor bake /workspace/kaniko-bake.hcl \
  --set app.build_arg.COMMIT=$CI_COMMIT_SHA \
  --context /workspace
```

## Printing the Resolved Targets

`--print` prints the selected targets as JSON after `--var` and `--set` are applied, then exits without building. Fields a target does not set are left out and come from the flags:

```shell
executor bake /workspace/kaniko-bake.hcl app --print \
  --set app.context=/custom/context \
  --set app.destination=registry.example.com/app:dev
```

```json
{
  "target": {
    "app": {
      "context": "/custom/context",
      "target": "app",
      "destination": [
        "registry.example.com/app:dev"
      ]
    }
  }
}
```

## Flags That Write One File

These flags write to a single path and cannot be used when building more than one target:

- `--digest-file`
- `--image-name-with-digest-file`
- `--image-name-tag-with-digest-file`
- `--tar-path`
- `--oci-layout-path`

Name a single target to use them.

## Relationship to docker-bake.hcl

kaniko uses its own names. An image reference is a `destination`, not a `tag`. Variables are overridden with `--var`, not environment variables. Some functions, `function` blocks, `inherits` and attestations are not supported.

A buildx bakefile fails with the construct it does not understand named:

```text
kaniko-bake.hcl:4,3-7: Unsupported argument; "tags" is a docker-bake.hcl key, use destination.
```

## Warmer

```shell
warmer bake /workspace/kaniko-bake.hcl app --cache-dir=/cache
executor bake /workspace/kaniko-bake.hcl app --cache-dir=/cache
```

`warmer bake` warms the base images of every stage in each target's dockerfile into `--cache-dir`. It reads `context`, `dockerfile` and `build_arg`, and ignores `target`, `test_target`, `destination`, `cache_from` and `cache_to` unless `FF_KANIKO_WARMER_EXECUTOR_PARITY=true` is set, in which case `target` and `test_target` select the stages to warm. A target with a remote `context` needs a `dockerfile` that is a local path or URL. `--var`, `--set` and `--print` work as in `executor bake`.
