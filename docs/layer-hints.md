# Layer hints

| Hint | Layer contains |
| --- | --- |
| `SnapshotCacheDir` | package manager or build caches, such as `~/.cache/pip`, `~/.npm`, `~/.m2/repository`, `/var/lib/apt/lists` |
| `SnapshotVCSDir` | `.git`, `.hg` or `.svn` directories |
| `SnapshotUnchanged` | files a `COPY` or `ADD` wrote over identical ones, such as a directory copied back from a stage that shares the base |

| Hint | Reported when |
| --- | --- |
| `RunApkCacheMount` | `RUN --mount=type=cache,target=/var/cache/apk` while `/etc/apk/cache` does not resolve to the mount, so only the package index is cached |
| `WorkdirIgnored` | `WORKDIR` is inside a mount point, an `--ignore-path` or `/kaniko`, so files written there are not added to the image |

With telemetry on, each hint is a `kaniko.hint` event on the command span, see [Telemetry attributes](telemetry.md).
