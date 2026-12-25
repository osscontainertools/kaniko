# Layer hints

| Hint | Layer contains |
| --- | --- |
| `SnapshotCacheDir` | package manager or build caches, such as `~/.cache/pip`, `~/.npm`, `~/.m2/repository`, `/var/lib/apt/lists`, or wherever a variable such as `PIP_CACHE_DIR`, `GOCACHE` or `CARGO_HOME` moves them, and generated output, such as `__pycache__`, `.pytest_cache` |
| `SnapshotVCSDir` | `.git`, `.hg` or `.svn` directories |
| `SnapshotSensitiveFile` | credential files such as `~/.netrc`, `~/.aws/credentials`, `~/.ssh/id_rsa` or `~/.git-credentials` |
| `SnapshotUnchanged` | files a `COPY` or `ADD` wrote over identical ones, such as a directory copied back from a stage that shares the base |
| `SnapshotRemovedLater` | files an earlier layer of the stage added, which this layer deletes, so they still take space in the image |
| `SnapshotMetadataRewrite` | files a `RUN` re-tarred in full because only their ownership/permissions changed, such as `chown -R`/`chmod -R` after a `COPY` |
| `SnapshotNonReproducible` | files from a `RUN` that record when they were built while `--reproducible` is set, such as timestamp-based `.pyc` files, gzip files and `dpkg`/`apt` logs |
| `ForeignArch` | programs built for a different CPU architecture than the image, such as a host binary or an `amd64` download in an `arm64` image |
| `ElfLoaderMissing` | programs whose ELF loader is missing from the image, such as a dynamically linked glibc binary copied into alpine or scratch |
| `EntrypointNotRunnable` | programs `ENTRYPOINT`, `CMD` or `HEALTHCHECK` cannot start, such as a missing or non-executable file or a script whose interpreter is missing |
| `DanglingSymlink` | symlinks from a `COPY --from` that point nowhere, such as a copied virtualenv's `bin/python` whose interpreter is missing |
| `BrokenShebang` | executable scripts from a `COPY --from` whose `#!` interpreter does not exist, such as a virtualenv script moved from where it was created |

A hint names the directory and its size, or the file, and ends with a fix for how the files got into the layer:

```
HINT SnapshotCacheDir: 2.1MB in 412 files under 97 __pycache__ directories in /usr/local/lib/python3.13/site-packages, set ARG PYTHONDONTWRITEBYTECODE=1
HINT SnapshotCacheDir: 48MB in 1204 files under /root/.cache/pip, use RUN --mount=type=cache or remove it in the same RUN
HINT SnapshotVCSDir: 3.2MB in 85 files under /app/.git, exclude it in .dockerignore
HINT SnapshotSensitiveFile: /root/.aws/credentials, use RUN --mount=type=secret or remove it in the same RUN
HINT SnapshotRemovedLater: 31MB in /tmp/app.deb added on line 4 is deleted again and still takes space in the image, use RUN --mount=type=bind if only one RUN needs it, or exclude it in .dockerignore
HINT SnapshotRemovedLater: 38MB in /tmp/agent.tar.gz downloaded on line 7 is deleted again and still takes space in the image, use ADD --unpack or download it in the RUN that uses it
HINT SnapshotMetadataRewrite: 2.1MB in 412 files under /app added on line 3 had their metadata (mode/owner) rewritten, use COPY --chown and --chmod
HINT SnapshotNonReproducible: /usr/lib/python3/site-packages/app.pyc and 41 more record the build time, set ARG PYTHONDONTWRITEBYTECODE=1 and SOURCE_DATE_EPOCH=0
HINT ForeignArch: /usr/local/bin/tool is built for amd64, but the stage targets arm64, use the arm64 build or cross-compile for arm64
HINT ForeignArch: /app/server and 3 more are built for amd64, but the stage targets arm64, use the arm64 build or cross-compile for arm64
HINT ElfLoaderMissing: /app/server needs /lib64/ld-linux-x86-64.so.2, which is missing from the image; use a compatible base image or build a static binary
HINT EntrypointNotRunnable: ENTRYPOINT /start.sh needs /bin/bash, which does not exist in the image, add it to the final stage or change the #! line
```

| Hint | Reported when |
| --- | --- |
| `RunApkCacheMount` | `RUN --mount=type=cache,target=/var/cache/apk` while `/etc/apk/cache` does not resolve to the mount, so only the package index is cached |
| `RunSecret` | `RUN` contains a literal token in a known format, such as a credential in a URL, so it can be stored in the image history. Use `RUN --mount=type=secret` instead. Tokens introduced only through variable expansion are not checked |
| `WorkdirIgnored` | `WORKDIR` is inside a mount point, an `--ignore-path` or `/kaniko`, so files written there are not added to the image |
| `EnvSecret` | `ENV` sets a value that contains a random-looking token in a known format, such as `ghp_`, `glpat-` or `npm_` tokens, the password in a `scheme://user:password@host` URL, or a PEM private key, so the token is stored in the image config |
| `EnvBuildOnly` | `ENV` sets a variable that only affects the build, such as `DEBIAN_FRONTEND`, `PIP_NO_CACHE_DIR` or `NPM_CONFIG_LOGLEVEL`, or a proxy variable such as `HTTP_PROXY`, which is a predefined ARG, so it is stored in the image config and set in every container run from the image |
| `ArgSecret` | `ARG` resolves, from its default or a `--build-arg`, to a value that contains such a token. docker stores ARG values in the image history, and so does kaniko for a literal default when `--single-snapshot` makes the ARG the snapshotted command |
| `UserUnknown` | the final image config names a user not present in the image's `/etc/passwd` |
| `GroupUnknown` | the final image config names a group not present in the image's `/etc/group` |

`SnapshotMetadataRewrite` needs the full snapshot mode and [`FF_KANIKO_SNAPSHOT_FILE_STATE`](feature-flags.md#flag-ff_kaniko_snapshot_file_state). Files from the base image are skipped, because a `RUN` is the only way to change them.

The user and group checks run on the image being output, after all its commands have run, and only when kaniko unpacked that stage's filesystem, for example for a `RUN`. Numeric IDs do not require entries. These checks only inspect the image's account files; external identity services or runtime mounts may provide names that are absent from them.

`ForeignArch` and `ElfLoaderMissing` check the programs on `PATH` and the ones `ENTRYPOINT`, `CMD` and `HEALTHCHECK` start, including those from the base image.
Foreign binaries that are there on purpose, such as `qemu-*`, `tool-linux-amd64` or files in a sysroot, are not reported.

`DanglingSymlink` and `BrokenShebang` report only links and scripts that point outside what the `COPY` copied.

`ForeignArch`, `ElfLoaderMissing`, `EntrypointNotRunnable`, `DanglingSymlink` and `BrokenShebang` need the stage's filesystem, so they are not reported when the whole stage comes from the cache without being unpacked.

With telemetry on, each hint is a `kaniko.hint` event on the command span, or on the stage span for `ForeignArch`, `ElfLoaderMissing`, `EntrypointNotRunnable`, `DanglingSymlink`, `BrokenShebang`, `UserUnknown` and `GroupUnknown`, see [Telemetry attributes](telemetry.md).

## Failing a build on hints

Set `KANIKO_FAIL_ON_HINTS` to a comma-separated list of hint names to fail the build when any of them is reported. Names are case-sensitive, and whitespace around them is ignored. For example:

```sh
KANIKO_FAIL_ON_HINTS=SnapshotSensitiveFile,EnvSecret,ArgSecret
```

Unknown names fail the build. A name in both `KANIKO_FAIL_ON_HINTS` and `KANIKO_IGNORE_HINTS` is reported and fails the build. Hint reporting must be enabled (`FF_KANIKO_LAYER_HINTS=true`, the default).

Only hints produced during the build are enforced. Cached layers and skipped stages are not inspected; use `--cache=false` when enforcing hints on newly built layers. Base images are not inspected for snapshot hints. Hints are heuristics, not a complete scan of the image. Some hints require particular snapshot modes or feature flags, as noted above. A dry run does not execute commands or enforce hints. A failure prevents publishing the current image, but cannot undo images or cache layers already pushed earlier in the build.