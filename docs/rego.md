# Rego input policies

Kaniko can evaluate a Rego policy for build inputs. Enable this feature with
`FF_KANIKO_INPUT_POLICY=true`.

Input policy enforcement is only available in the `executor:alpine-ci` image,
which bundles [Conftest](https://github.com/open-policy-agent/conftest).
Other executor images skip enforcement and log a warning when a policy file is
present. Policy denies and policy evaluation failures fail the build.

Dry-run builds skip input-policy enforcement.

Context policies are evaluated after the context has been fetched and unpacked,
and image policies after image metadata has been retrieved. They therefore do
not prevent those network requests. Remote `ADD` sources are checked before
Dockerfile commands execute, and each redirect is checked before it is followed.
Context types other than Git and HTTP(S) are presented as local inputs.

On `linux/riscv64`, the `executor:alpine-ci` image does not bundle Conftest,
because an upstream binary is unavailable; policy enforcement is skipped with
a warning.

## Policy discovery

Kaniko looks for a policy next to the resolved Dockerfile. For example:

```text
Dockerfile
Dockerfile.rego
```

Use Rego v1 syntax and declare the policy in the `docker` package. Conftest
evaluates the policy in that namespace.

```rego
package docker

deny contains msg if {
	msg := "input denied by policy"
}
```

Both Conftest `deny` and `violation` rules are supported.

## Input schema

Each input is evaluated as a separate JSON object. Only the fields belonging to
the current input are populated.

### Local context

```rego
input.local
```

`input.local` is `true` for a local build context.

### Image input

```json
{
  "image": {
    "ref": "docker.io/library/alpine:latest",
    "resolvedRef": "docker.io/library/alpine@sha256:...",
    "isCanonical": false,
    "digest": "sha256:...",
    "checksum": "sha256:...",
    "host": "docker.io",
    "repo": "library/alpine",
    "fullRepo": "docker.io/library/alpine",
    "tag": "latest",
    "platform": "",
    "os": "linux",
    "arch": "amd64",
    "hasProvenance": false,
    "attestations": [],
    "signatures": []
  }
}
```

| Field | Description |
| --- | --- |
| `ref` | Reference used by the Dockerfile |
| `resolvedRef` | Registry, repository, and digest reference |
| `isCanonical` | Whether the reference is digest-pinned |
| `digest`, `checksum` | Resolved image digest |
| `host` | Registry host |
| `repo` | Repository path without the registry |
| `fullRepo` | Registry and repository name |
| `tag` | Tag when the reference is tag-based |
| `platform` | Requested custom platform |
| `os` | Resolved image operating system |
| `arch` | Resolved image architecture |
| `hasProvenance` | Currently always `false`; provenance is not inspected |
| `attestations`, `signatures` | Currently empty; attestations and signatures are not inspected |

### Git context

```json
{
  "git": {
    "url": "https://github.com/example/project.git",
    "remote": "https://github.com/example/project.git",
    "schema": "https",
    "host": "github.com",
    "ref": "main",
    "commit": "",
    "checksum": "",
    "commitChecksum": "",
    "isTag": false,
    "isBranch": true,
    "isCommitRef": false,
    "tagName": "",
    "branch": "main",
    "isAnnotatedTag": false,
    "signedTag": false,
    "signedCommit": false
  }
}
```

| Field | Description |
| --- | --- |
| `url`, `remote` | Sanitized HTTP(S) remote URL |
| `schema` | Git transport scheme |
| `host` | Git host |
| `ref` | Requested branch, tag, or commit reference |
| `commit`, `checksum`, `commitChecksum` | Revision when available, otherwise the explicit commit in the context URL or an empty string |
| `isTag` | Whether the reference is a tag |
| `isBranch` | Whether the reference is a branch |
| `isCommitRef` | Whether the reference is a commit |
| `tagName`, `branch` | Tag or branch parsed from the reference |
| `isAnnotatedTag`, `signedTag`, `signedCommit` | Currently always `false`; tag and signature verification is not performed |

### HTTP input

HTTP inputs represent HTTP(S) build contexts and remote `ADD` sources,
including redirect targets.

```json
{
  "http": {
    "url": "https://example.com/path/archive.tar.gz",
    "schema": "https",
    "host": "example.com",
    "path": "/path/archive.tar.gz",
    "filename": "archive.tar.gz",
    "checksum": "",
    "mediaType": "",
    "hasAuth": false
  }
}
```

URL user credentials are removed from `url`. `host` and `path` never include
user credentials, and `hasAuth` records whether user credentials were supplied.
Query parameters remain in `url` and `path`.

## Example policies

### Allow only a local context and approved HTTP hosts

```rego
package docker

default allow := false

allow if {
	input.local
}

allow if {
	input.http.host == "127.0.0.1"
}

deny contains msg if {
	not allow
	msg := "input denied by policy"
}
```

### Require digest-pinned base images

```rego
package docker

deny contains msg if {
	input.image
	not input.image.isCanonical
	msg := sprintf("base image must be digest-pinned: %s", [input.image.ref])
}
```

### Allow only an approved repository

```rego
package docker

approved_repositories := {
	"docker.io/library/alpine",
	"docker.io/library/busybox",
}

deny contains msg if {
	input.image
	not approved_repositories[input.image.fullRepo]
	msg := sprintf("base image repository is not approved: %s", [input.image.fullRepo])
}
```

### Deny HTTP inputs

```rego
package docker

deny contains msg if {
	input.http
	msg := sprintf("remote ADD or HTTP context is not allowed: %s", [input.http.url])
}
```
