# Layer hints

| Hint | Layer contains |
| --- | --- |
| `SnapshotCacheDir` | package manager or build caches, such as `~/.cache/pip`, `~/.npm`, `~/.m2/repository`, `/var/lib/apt/lists`, and generated output, such as `__pycache__`, `.pytest_cache` |
| `SnapshotVCSDir` | `.git`, `.hg` or `.svn` directories |
| `SnapshotSensitiveFile` | credential files such as `~/.netrc`, `~/.aws/credentials`, `~/.ssh/id_rsa` or `~/.git-credentials` |
| `SnapshotUnchanged` | files a `COPY` or `ADD` wrote over identical ones, such as a directory copied back from a stage that shares the base |
| `SnapshotRemovedLater` | files an earlier layer of the stage added, which this layer deletes, so they still take space in the image |

A hint names the directory and its size, or the file, and ends with a fix for how the files got into the layer:

```
HINT SnapshotCacheDir: 2.1MB in 412 files under 97 __pycache__ directories in /usr/local/lib/python3.13/site-packages, set ARG PYTHONDONTWRITEBYTECODE=1
HINT SnapshotCacheDir: 48MB in 1204 files under /root/.cache/pip, use RUN --mount=type=cache or remove it in the same RUN
HINT SnapshotVCSDir: 3.2MB in 85 files under /app/.git, exclude it in .dockerignore
HINT SnapshotSensitiveFile: /root/.aws/credentials, use RUN --mount=type=secret or remove it in the same RUN
HINT SnapshotRemovedLater: 31MB in /tmp/app.deb added on line 4 is deleted again and still takes space in the image, use RUN --mount=type=bind if only one RUN needs it, or exclude it in .dockerignore
HINT SnapshotRemovedLater: 38MB in /tmp/agent.tar.gz downloaded on line 7 is deleted again and still takes space in the image, use ADD --unpack or download it in the RUN that uses it
```

| Hint | Reported when |
| --- | --- |
| `RunApkCacheMount` | `RUN --mount=type=cache,target=/var/cache/apk` while `/etc/apk/cache` does not resolve to the mount, so only the package index is cached |
| `RunCacheMountMismatch` | `RUN --mount=type=cache,target=...` but a known tool cache env var (for example `PIP_CACHE_DIR`, `GOCACHE`, `GOMODCACHE`, `CARGO_HOME`, `NPM_CONFIG_CACHE`, `UV_CACHE_DIR`) resolves to a path outside the mount target, so the mount may not cache what the tool uses. Point the env var under the mount target, or mount the path the tool actually uses. |
| `WorkdirIgnored` | `WORKDIR` is inside a mount point, an `--ignore-path` or `/kaniko`, so files written there are not added to the image |
| `EnvSecret` | `ENV` sets a value that contains a random-looking token in a known format, such as `ghp_`, `glpat-` or `npm_` tokens, the password in a `scheme://user:password@host` URL, or a PEM private key, so the token is stored in the image config |
| `ArgSecret` | `ARG` resolves, from its default or a `--build-arg`, to a value that contains such a token. docker stores ARG values in the image history, and so does kaniko for a literal default when `--single-snapshot` makes the ARG the snapshotted command |

With telemetry on, each hint is a `kaniko.hint` event on the command span, see [Telemetry attributes](telemetry.md).
