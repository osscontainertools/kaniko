# Layer hints

| Hint | Layer contains |
| --- | --- |
| `SnapshotCacheDir` | package manager or build caches, such as `~/.cache/pip`, `~/.npm`, `~/.m2/repository`, `/var/lib/apt/lists` |
| `SnapshotVCSDir` | `.git`, `.hg` or `.svn` directories |
| `SnapshotUnchanged` | files a `COPY` or `ADD` wrote over identical ones, such as a directory copied back from a stage that shares the base |

With telemetry on, each hint is a `kaniko.hint` event on the command span, see [Telemetry attributes](telemetry.md).
