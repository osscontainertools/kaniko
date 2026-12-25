# Layer hints

| Hint | Layer contains |
| --- | --- |
| `SnapshotCacheDir` | package manager or build caches, such as `~/.cache/pip`, `~/.npm`, `~/.m2/repository`, `/var/lib/apt/lists`, or wherever a variable such as `PIP_CACHE_DIR`, `GOCACHE` or `CARGO_HOME` moves them, and generated output, such as `__pycache__`, `.pytest_cache` |
| `SnapshotVCSDir` | `.git`, `.hg` or `.svn` directories |
| `SnapshotSensitiveFile` | credential files such as `~/.netrc`, `~/.aws/credentials`, `~/.ssh/id_rsa` or `~/.git-credentials` |
| `SnapshotUnchanged` | files a `COPY` or `ADD` wrote over identical ones, such as a directory copied back from a stage that shares the base |
| `SnapshotRemovedLater` | files an earlier layer of the stage added, which this layer deletes, so they still take space in the image |
| `SnapshotMetadataRewrite` | files a `RUN` re-tarred in full because only their ownership/permissions changed, such as `chown -R`/`chmod -R` after a `COPY` |
| `ForeignArch` | executable ELF files built for a different CPU architecture than the selected Linux output stage, such as a host binary or an `amd64` download in an `arm64` image |

A hint names the directory and its size, or the file, and ends with a fix for how the files got into the layer:

```
HINT SnapshotCacheDir: 2.1MB in 412 files under 97 __pycache__ directories in /usr/local/lib/python3.13/site-packages, set ARG PYTHONDONTWRITEBYTECODE=1
HINT SnapshotCacheDir: 48MB in 1204 files under /root/.cache/pip, use RUN --mount=type=cache or remove it in the same RUN
HINT SnapshotVCSDir: 3.2MB in 85 files under /app/.git, exclude it in .dockerignore
HINT SnapshotSensitiveFile: /root/.aws/credentials, use RUN --mount=type=secret or remove it in the same RUN
HINT SnapshotRemovedLater: 31MB in /tmp/app.deb added on line 4 is deleted again and still takes space in the image, use RUN --mount=type=bind if only one RUN needs it, or exclude it in .dockerignore
HINT SnapshotRemovedLater: 38MB in /tmp/agent.tar.gz downloaded on line 7 is deleted again and still takes space in the image, use ADD --unpack or download it in the RUN that uses it
HINT SnapshotMetadataRewrite: 2.1MB in 412 files under /app added on line 3 had their metadata (mode/owner) rewritten, use COPY --chown and --chmod
HINT ForeignArch: /usr/local/bin/tool is built for amd64, but the stage targets arm64, use the arm64 build or cross-compile for arm64
HINT ForeignArch: 279 files under /rootfs are built for amd64, but the stage targets arm64, use the arm64 build or cross-compile for arm64
```

| Hint | Reported when |
| --- | --- |
| `RunApkCacheMount` | `RUN --mount=type=cache,target=/var/cache/apk` while `/etc/apk/cache` does not resolve to the mount, so only the package index is cached |
| `WorkdirIgnored` | `WORKDIR` is inside a mount point, an `--ignore-path` or `/kaniko`, so files written there are not added to the image |
| `EnvSecret` | `ENV` sets a value that contains a random-looking token in a known format, such as `ghp_`, `glpat-` or `npm_` tokens, the password in a `scheme://user:password@host` URL, or a PEM private key, so the token is stored in the image config |
| `EnvBuildOnly` | `ENV` sets a variable that only affects the build, such as `DEBIAN_FRONTEND`, `PIP_NO_CACHE_DIR` or `NPM_CONFIG_LOGLEVEL`, or a proxy variable such as `HTTP_PROXY`, which is a predefined ARG, so it is stored in the image config and set in every container run from the image |
| `ArgSecret` | `ARG` resolves, from its default or a `--build-arg`, to a value that contains such a token. docker stores ARG values in the image history, and so does kaniko for a literal default when `--single-snapshot` makes the ARG the snapshotted command |

`SnapshotMetadataRewrite` needs the full snapshot mode and [`FF_KANIKO_SNAPSHOT_FILE_STATE`](feature-flags.md#flag-ff_kaniko_snapshot_file_state). Files from the base image are skipped, because a `RUN` is the only way to change them.

`ForeignArch` requires [`FF_KANIKO_LAYER_HINTS_FOREIGN_ARCH`](feature-flags.md#flag-ff_kaniko_layer_hints_foreign_arch). It inspects the executable regular files that kaniko writes to a new layer of the selected output stage. With `--single-snapshot` that can include files restored from cached layers. A hint may be reported for a file removed in a later layer. It identifies ELF architectures from the first 20 bytes, but does not distinguish CPU variants or inspect scripts and other executable formats.

With telemetry on, each hint is a `kaniko.hint` event on the command span, see [Telemetry attributes](telemetry.md).
