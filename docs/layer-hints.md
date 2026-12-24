# Layer hints

| Hint | Layer contains |
| --- | --- |
| `SnapshotCacheDir` | package manager or build caches, such as `~/.cache/pip`, `~/.npm`, `~/.m2/repository`, `/var/lib/apt/lists`, or wherever a variable such as `PIP_CACHE_DIR`, `GOCACHE` or `CARGO_HOME` moves them, and generated output, such as `__pycache__`, `.pytest_cache` |
| `SnapshotVCSDir` | `.git`, `.hg` or `.svn` directories |
| `SnapshotSensitiveFile` | credential files such as `~/.netrc`, `~/.aws/credentials`, `~/.ssh/id_rsa` or `~/.git-credentials` |
| `SnapshotUnchanged` | files a `COPY` or `ADD` wrote over identical ones, such as a directory copied back from a stage that shares the base |
| `SnapshotRemovedLater` | files an earlier layer of the stage added, which this layer deletes, so they still take space in the image |
| `SnapshotMetadataRewrite` | files a `RUN` re-tarred in full because only their ownership/permissions changed, such as `chown -R`/`chmod -R` after a `COPY` |

A hint names the directory and its size, or the file, and ends with a fix for how the files got into the layer:

```
HINT SnapshotCacheDir: 2.1MB in 412 files under 97 __pycache__ directories in /usr/local/lib/python3.13/site-packages, set ARG PYTHONDONTWRITEBYTECODE=1
HINT SnapshotCacheDir: 48MB in 1204 files under /root/.cache/pip, use RUN --mount=type=cache or remove it in the same RUN
HINT SnapshotVCSDir: 3.2MB in 85 files under /app/.git, exclude it in .dockerignore
HINT SnapshotSensitiveFile: /root/.aws/credentials, use RUN --mount=type=secret or remove it in the same RUN
HINT SnapshotRemovedLater: 31MB in /tmp/app.deb added on line 4 is deleted again and still takes space in the image, use RUN --mount=type=bind if only one RUN needs it, or exclude it in .dockerignore
HINT SnapshotRemovedLater: 38MB in /tmp/agent.tar.gz downloaded on line 7 is deleted again and still takes space in the image, use ADD --unpack or download it in the RUN that uses it
HINT SnapshotMetadataRewrite: 2.1MB in 412 files under /app added on line 3 had their metadata (mode/owner) rewritten, use COPY --chown and --chmod
```

| Hint | Reported when |
| --- | --- |
| `RunApkCacheMount` | `RUN --mount=type=cache,target=/var/cache/apk` while `/etc/apk/cache` does not resolve to the mount, so only the package index is cached |
| `WorkdirIgnored` | `WORKDIR` is inside a mount point, an `--ignore-path` or `/kaniko`, so files written there are not added to the image |
| `EnvSecret` | `ENV` sets a value that contains a random-looking token in a known format, such as `ghp_`, `glpat-` or `npm_` tokens, the password in a `scheme://user:password@host` URL, or a PEM private key, so the token is stored in the image config |
| `EnvBuildOnly` | `ENV` sets a variable that only affects the build, such as `DEBIAN_FRONTEND`, `PIP_NO_CACHE_DIR` or `NPM_CONFIG_LOGLEVEL`, or a proxy variable such as `HTTP_PROXY`, which is a predefined ARG, so it is stored in the image config and set in every container run from the image |
| `ArgSecret` | `ARG` resolves, from its default or a `--build-arg`, to a value that contains such a token. docker stores ARG values in the image history, and so does kaniko for a literal default when `--single-snapshot` makes the ARG the snapshotted command |

`SnapshotMetadataRewrite` needs the full snapshot mode and [`FF_KANIKO_SNAPSHOT_FILE_STATE`](feature-flags.md#flag-ff_kaniko_snapshot_file_state). Files from the base image are skipped, because a `RUN` is the only way to change them.

With [`FF_KANIKO_LAYER_HINT_IMAGE_PATHS`](feature-flags.md#flag-ff_kaniko_layer_hint_image_paths), kaniko also checks the completed final image, including its base and cached layers:

| Hint | Reported when |
| --- | --- |
| `DanglingSymlink` | a symlink points to a missing path, such as a copied virtual environment's `bin/python` pointing to an interpreter absent from the final image |
| `BrokenShebang` | an executable script names a missing absolute interpreter in its `#!` line, such as a virtual environment script still pointing to its old location |

These checks do not resolve commands passed to `/usr/bin/env` or paths under `/dev`, `/proc`, `/sys`, or `/run`, which can be supplied at runtime. The image extractor skips relative links that traverse above the image root, so those links are not checked and references to them may be reported as missing. Scanning the image reads its layers and can add build time. Like other hints, they can be disabled with `KANIKO_IGNORE_HINTS`, or all hints with `FF_KANIKO_LAYER_HINTS=false`.

With telemetry on, each hint is a `kaniko.hint` event on the command or stage span, see [Telemetry attributes](telemetry.md).
