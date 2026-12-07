# Layer hints

| Hint | Layer contains |
| --- | --- |
| `SnapshotCacheDir` | package manager or build caches, such as `~/.cache/pip`, `~/.npm`, `~/.m2/repository`, `/var/lib/apt/lists`, and generated output, such as `target`, `__pycache__`, `.pytest_cache` |
| `SnapshotVCSDir` | `.git`, `.hg` or `.svn` directories |
| `SnapshotUnchanged` | files a `COPY` or `ADD` wrote over identical ones, such as a directory copied back from a stage that shares the base |

Each `SnapshotCacheDir` hint names the fix that fits the directory: download caches suggest `RUN --mount=type=cache`, generated output suggests removing it in the same `RUN` or building it in a separate stage, and `__pycache__` suggests `ARG PYTHONDONTWRITEBYTECODE=1`. A remote `ADD <url>` never gets `.dockerignore` advice.

| Hint | Reported when |
| --- | --- |
| `RunApkCacheMount` | `RUN --mount=type=cache,target=/var/cache/apk` while `/etc/apk/cache` does not resolve to the mount, so only the package index is cached |
| `WorkdirIgnored` | `WORKDIR` is inside a mount point, an `--ignore-path` or `/kaniko`, so files written there are not added to the image |

With telemetry on, each hint is a `kaniko.hint` event on the command span, see [Telemetry attributes](telemetry.md).
