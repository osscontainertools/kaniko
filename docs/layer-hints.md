# Layer hints

| Hint | Layer contains |
| --- | --- |
| `SnapshotCacheDir` | package manager or build caches, such as `~/.cache/pip`, `~/.npm`, `~/.m2/repository`, `/var/lib/apt/lists` |
| `SnapshotVCSDir` | `.git`, `.hg` or `.svn` directories |

| Hint | Reported when |
| --- | --- |
| `RunApkCacheMount` | `RUN --mount=type=cache,target=/var/cache/apk` without `/etc/apk/cache` in the image, so only the package index is cached |
| `WorkdirIgnored` | `WORKDIR` is inside a mount point, an `--ignore-path` or `/kaniko`, so files written there are not added to the image |

With telemetry on, each hint is a `kaniko.hint` event on the command span, see [Telemetry attributes](telemetry.md).
