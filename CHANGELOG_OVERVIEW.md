## What's changed since Google's v1.24.0
### Security
* go stdlib v1.24.3: CVE-2025-0913 CVE-2025-4673 CVE-2025-4674 CVE-2025-22874 CVE-2025-47906 CVE-2025-47907 CVE-2025-47912 CVE-2025-58183 CVE-2025-58185 CVE-2025-58186 CVE-2025-58187 CVE-2025-58188 CVE-2025-58189 CVE-2025-61723 CVE-2025-61724 CVE-2025-61725 CVE-2025-61729 CVE-2025-61727 CVE-2025-61726 CVE-2025-61728 CVE-2025-61730 CVE-2025-68121 CVE-2026-27137 CVE-2026-25679 CVE-2026-27142 CVE-2026-27138 CVE-2026-27139 CVE-2026-32280 CVE-2026-33810 CVE-2026-32281 CVE-2026-32283 CVE-2026-32282 CVE-2026-32289 CVE-2026-32288 CVE-2026-33811 CVE-2026-33814 CVE-2026-39820 CVE-2026-39836 CVE-2026-42499 CVE-2026-39823 CVE-2026-39825 CVE-2026-39826 CVE-2026-42504 CVE-2026-27145 CVE-2026-42507 CVE-2026-39822 CVE-2026-42505 CVE-2026-33818 CVE-2026-46600 CVE-2026-56853 CVE-2026-56858 CVE-2026-56859 CVE-2026-56860 CVE-2026-56862 CVE-2026-56857 CVE-2026-56866 CVE-2026-78659 CVE-2026-78660 CVE-2026-78663 CVE-2026-78667 CVE-2026-78669 CVE-2026-94439 CVE-2026-94440 CVE-2026-94448 CVE-2026-97030 CVE-2026-97031 CVE-2026-97032 CVE-2026-111943 (eMudhra) CVE-2026-97054 CVE-2026-97044 CVE-2026-97047 CVE-2026-97048 CVE-2026-97049 CVE-2026-97050 CVE-2026-97053
* containerd v1.7.27: GHSA-m6hq-p25p-ffr2 GHSA-pwhc-rpq9-4c8w
* containerd-v2 v2.1.1: GHSA-m6hq-p25p-ffr2 GHSA-pwhc-rpq9-4c8w
* selinux v1.12.0: GHSA-cgrx-mc8f-2prm
* remove binary artifacts: by @tlk in https://github.com/mzihlmann/kaniko/pull/54
* golang.org/x/crypto 0.44.0: CVE-2025-47914 CVE-2025-58181 CVE-2026-39827 CVE-2026-39828 CVE-2026-39829 CVE-2026-39830 CVE-2026-39831 CVE-2026-39832 CVE-2026-39833 CVE-2026-39834 CVE-2026-39835 CVE-2026-42508 CVE-2026-46595 CVE-2026-46597 CVE-2026-46598 CVE-2026-56854 CVE-2026-56855 CVE-2026-78662 GO-2026-5932
* golang.org/x/net 0.40.0: CVE-2026-25680 CVE-2026-25681 CVE-2026-27136 CVE-2026-39821 CVE-2026-42502 CVE-2026-42506 CVE-2026-78659 CVE-2026-78660 CVE-2026-78661 CVE-2026-78663 CVE-2026-78669 CVE-2026-97032 CVE-2026-97045 CVE-2026-97044 CVE-2026-97047
* golang.org/x/text 0.25.0: CVE-2026-56852
* github.com/docker/cli v29.4.1: CVE-2025-15558
* github.com/go-git/go-billy/v5 v5.8.0: CVE-2026-44973 CVE-2026-44740
* github.com/go-git/go-git/v5 5.16.0: CVE-2026-25934 CVE-2026-34165 CVE-2026-33762 CVE-2026-41506 CVE-2026-45022 CVE-2026-45571 CVE-2026-45570 GHSA-w5pp-99ch-qj29
* go.opentelemetry.io/otel/sdk 1.39.0: CVE-2026-24051 CVE-2026-39883
* github.com/cloudflare/circl 1.6.1: CVE-2026-1229
* google.golang.org/grpc v1.79.1: CVE-2026-33186 GHSA-hrxh-6v49-42gf
* prevent hijacking via `ONBUILD COPY`: https://github.com/osscontainertools/kaniko/pull/587
* prevent hijacking via `COPY --from=<image>`: https://github.com/osscontainertools/kaniko/pull/586
* github.com/moby/buildkit 0.22.0: CVE-2026-33747 CVE-2026-33748
* github.com/go-jose/go-jose/v4 v4.1.3: CVE-2026-34986
* 🔗 symlink-based path traversal during tar extraction prevented with SecureJoin: by @8none1 in https://github.com/osscontainertools/kaniko/pull/828
* generate integration tar fixtures on the fly instead of storing opaque binaries: https://github.com/osscontainertools/kaniko/pull/844
* prevent Azure token disclosure to lookalike `azurecr.io` hostnames: https://github.com/osscontainertools/kaniko/pull/1004
* `FF_KANIKO_CONFINE_COPY_SOURCE=true` block `COPY` and `ADD` from the kaniko directory: https://github.com/osscontainertools/kaniko/pull/1160
* `FF_KANIKO_SCOPED_REGISTRY_CERTIFICATES=true` scope `--registry-certificate` CAs to their registry: https://github.com/osscontainertools/kaniko/pull/1162
* 🔗 `FF_KANIKO_CONFINE_HARDLINK_TARGET=true` block hardlinks into the kaniko directory: by @stevebeattie in https://github.com/osscontainertools/kaniko/pull/1367
* skip mount relocation into ignored paths: https://github.com/osscontainertools/kaniko/pull/1370
* `FF_KANIKO_VERIFY_LAYER_DIGEST=true` verify layer digests on extraction: https://github.com/osscontainertools/kaniko/pull/1495
* tokens and URL credentials are redacted from logs and errors: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1693
* `GIT_TOKEN_FILE=<path>` and `GIT_PASSWORD_FILE=<path>` read git credentials from a mounted file: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1692
* `FF_KANIKO_CONFINE_CONTEXT_ROOT=true` fail when `--context` or `--context-sub-path` leads through a symlink: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1760
* `FF_KANIKO_CONFINE_COPY_DEST=true` fail when a `COPY` or `ADD` destination leads through a symlink into the kaniko directory: https://github.com/osscontainertools/kaniko/pull/1764

### Bugfixes
* cache extract fails on invalid symlinks: https://github.com/mzihlmann/kaniko/pull/3
* cache collision under rename: by @SJrX in https://github.com/mzihlmann/kaniko/pull/62
* skip-unused-stages fails on numeric references: https://github.com/mzihlmann/kaniko/pull/103
* skip-unused-stages fails on capitalized references: https://github.com/mzihlmann/kaniko/pull/104
* pass correct storage account URL to azure blob client: by @okhaliavka in https://github.com/mzihlmann/kaniko/pull/201
* AWS ECR immutable tag update error message: by @Sapr0 in https://github.com/mzihlmann/kaniko/pull/204
* prevent layer overwrites in image resulting in `BLOB_UNKNOWN` error: by @mafredri in https://github.com/mzihlmann/kaniko/pull/230
* Adjust the determination priority of runtime under the Kubernetes cluster with cgroupv2: by @lcgash in https://github.com/mzihlmann/kaniko/pull/235
* parse metaArgs in warmer: https://github.com/osscontainertools/kaniko/pull/256
* warmer tries to load stage references: https://github.com/osscontainertools/kaniko/pull/266 https://github.com/osscontainertools/kaniko/pull/1208
* ignore potentially invalid cached manifest files: by @luxurine in https://github.com/osscontainertools/kaniko/pull/267
* don't reuse interstage dependencies: https://github.com/osscontainertools/kaniko/pull/286
* image-index digests causes warmer cache misses: https://github.com/osscontainertools/kaniko/pull/321
* refs/pull is not a valid branchname: https://github.com/osscontainertools/kaniko/pull/509
* ARG values leak across sibling stages in multi-stage builds: https://github.com/osscontainertools/kaniko/pull/623
* malformed Dockerfile input now errors instead of crashing: https://github.com/osscontainertools/kaniko/pull/733
* malformed base-image config now errors instead of crashing: https://github.com/osscontainertools/kaniko/pull/742
* absolute hardlink targets make `docker load` fail with `invalid hardlink target`: https://github.com/osscontainertools/kaniko/pull/947
* push ignores a credential configured for the exact destination repository: by @WoozyMasta in https://github.com/osscontainertools/kaniko/pull/1014 https://github.com/osscontainertools/kaniko/pull/1046
* `COPY` of a tree that spans a mount point hardlinks unrelated files together: https://github.com/osscontainertools/kaniko/pull/979
* `COPY` of a directory containing a fifo hangs the build: https://github.com/osscontainertools/kaniko/pull/948
* `FF_KANIKO_PRESERVE_MOUNTED_SYMLINKS=true` a bind-mount over a base image symlink breaks every `RUN`: https://github.com/osscontainertools/kaniko/pull/1080 https://github.com/osscontainertools/kaniko/pull/1114 https://github.com/osscontainertools/kaniko/pull/1179 https://github.com/osscontainertools/kaniko/pull/1188
* warmer pulls `scratch` from the registry: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1205
* `FF_KANIKO_ISOLATE_CACHE_PUSH=false` every cache push also writes the build outputs: https://github.com/osscontainertools/kaniko/pull/1223
* `FF_KANIKO_WARMER_BUILD_ARGS=false` warmer lets an `ARG` default win over `--build-arg`: https://github.com/osscontainertools/kaniko/pull/1207
* `ADD` to a relative destination without `WORKDIR` leaves the layer empty: https://github.com/osscontainertools/kaniko/pull/1339
* `COPY --from` ignores predefined and inherited `ARG`s: https://github.com/osscontainertools/kaniko/pull/1376
* `USER` fails on a variable modifier in the group: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1407
* `FF_KANIKO_PROBE_CREDENTIALS=false` `DOCKER_AUTH_CONFIG` shadows the gitlab job token: https://github.com/osscontainertools/kaniko/pull/1396
* `FF_KANIKO_GLOB_CHAR_PATHS=false` `COPY --from` of a directory with glob characters in its name copies nothing: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1425
* `FF_KANIKO_RESUME_BLOB_DOWNLOADS=false` a dropped connection during a layer download fails the build: https://github.com/osscontainertools/kaniko/pull/1478
* `FF_KANIKO_REJECT_FORWARD_STAGE_REFS=false` with `--target`, `COPY --from` a later stage pulls a registry image of the same name: https://github.com/osscontainertools/kaniko/pull/1567
* `FF_KANIKO_REGISTRY_MAP_PATH_PREFIX=false` a mirror like `artifactory.example.com/hub.docker.com` is never used: by @Arakos in https://github.com/osscontainertools/kaniko/pull/1573
* `FF_KANIKO_ADD_RESOLVE_ONCE=false` `ADD` with a wildcard copies the wrong files when a matched name contains `$` or `[`: https://github.com/osscontainertools/kaniko/pull/1558
* `FF_KANIKO_STRICT_WHITEOUTS=false` `COPY --from=<image>` and `RUN --mount=from=<image>` see files the image deleted: https://github.com/osscontainertools/kaniko/pull/1564
* `FF_KANIKO_LITERAL_PATH_PREFIX=false` the `.dockerignore` is ignored when the build context is `/` or its path contains `[`: https://github.com/osscontainertools/kaniko/pull/1565
* a `RUN` that leaves a symlink pointing to itself fails the build: https://github.com/osscontainertools/kaniko/pull/1628
* `FF_KANIKO_EXTRACT_FIFOS=false` named pipes in base images, cached layers and `ADD` tarballs are dropped: by @tonycoder-hub in https://github.com/osscontainertools/kaniko/pull/1649
* a later layer stores files of a cached layer again: https://github.com/osscontainertools/kaniko/pull/1324
* `COPY` to a relative destination fails on a base with a relative `WORKDIR`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1735
* `FF_KANIKO_UNESCAPE_MOUNT_PATHS=false` a multi-stage build deletes files in a volume mounted at a path with a space: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1736
* `FF_KANIKO_TAR_IMPLICIT_DIR_MODE=false` parent directories missing from a tarball inherit the mode of the directory inside them: by @sreecharan-desu in https://github.com/osscontainertools/kaniko/pull/1771
* `FF_KANIKO_STAGE_SKIP_MOUNTS=false` saving a stage root walks `/proc` and `/sys`, which can fail the build: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1750

### Standardization
* sticky bit gets lost on COPY: https://github.com/mzihlmann/kaniko/pull/45
* COPY with restrictive chmod makes directory inacessible: https://github.com/mzihlmann/kaniko/pull/80
* file permissions: https://github.com/mzihlmann/kaniko/pull/101
* Persist capabilities on COPY: https://github.com/mzihlmann/kaniko/pull/107
* `FF_KANIKO_COPY_AS_ROOT=false` COPY from context should always default to root:root: https://github.com/mzihlmann/kaniko/pull/145 https://github.com/mzihlmann/kaniko/pull/166
* COPY --from preserves mtime: https://github.com/mzihlmann/kaniko/pull/161
* snapshotting preserves atime: https://github.com/mzihlmann/kaniko/pull/178
* skip snapshotting rootdir: https://github.com/mzihlmann/kaniko/pull/183
* predefined build args: by @kit101 in https://github.com/mzihlmann/kaniko/pull/185 https://github.com/osscontainertools/kaniko/pull/277
* add heredoc `<<EOF` syntax support: https://github.com/mzihlmann/kaniko/pull/206 https://github.com/mzihlmann/kaniko/pull/213 https://github.com/mzihlmann/kaniko/pull/214 https://github.com/mzihlmann/kaniko/pull/215
* cache mounts: https://github.com/osscontainertools/kaniko/pull/245 https://github.com/osscontainertools/kaniko/pull/274 https://github.com/osscontainertools/kaniko/pull/284
* skip-unused-stages invalidates numeric references: https://github.com/osscontainertools/kaniko/pull/306
* cache mount option implements additional flags: https://github.com/osscontainertools/kaniko/pull/390
* secret mounts: https://github.com/osscontainertools/kaniko/pull/391 https://github.com/osscontainertools/kaniko/pull/409
* `FF_KANIKO_RUN_VIA_TINI=false` reap zombie processes: https://github.com/osscontainertools/kaniko/pull/211 https://github.com/osscontainertools/kaniko/pull/450
* Skip chown/chmod for paths in ignore list: by @mesaglio in https://github.com/osscontainertools/kaniko/pull/435
* resolve remote `ONBUILD` instructions: https://github.com/osscontainertools/kaniko/pull/354
* `FF_KANIKO_COPY_CHMOD_ON_IMPLICIT_DIRS=false` add buildkit compatibility mode: https://github.com/osscontainertools/kaniko/pull/510 https://github.com/osscontainertools/kaniko/pull/866
* activate dockerfile linter: https://github.com/osscontainertools/kaniko/pull/590
* stop propagating base image annotations: https://github.com/osscontainertools/kaniko/pull/566 https://github.com/osscontainertools/kaniko/pull/605
* skip implicit mkdir in `VOLUME`: https://github.com/osscontainertools/kaniko/pull/638
* preserve hardlinks during `COPY --from`: https://github.com/osscontainertools/kaniko/pull/630
* upstream ENV shadows local ARG: https://github.com/osscontainertools/kaniko/pull/624
* support for `RUN --mount=type=bind`: https://github.com/osscontainertools/kaniko/pull/615
* `FF_KANIKO_REPRODUCIBLE_PRESERVE_BASE_LAYERS=true` `--reproducible` leaves base-image layers untouched so they still match the registry: https://github.com/osscontainertools/kaniko/pull/732
* `FF_KANIKO_SCOPED_DOCKERIGNORE=false` scope `.dockerignore` patterns to the build context: by @vidbregar in https://github.com/osscontainertools/kaniko/pull/763
* `FF_KANIKO_SKIP_WRITE_WHITEOUTS=true` cross-stage `COPY --from` on a cache hit copies whiteout markers as real files and silently deletes targets in later builds: https://github.com/osscontainertools/kaniko/pull/796
* `FF_KANIKO_UNTAR_SKIP_ROOT=true` `ADD` with a tar archive overwrites the destination directory mode and ownership from the archive root entry, unlike Docker: https://github.com/osscontainertools/kaniko/pull/842
* `FF_KANIKO_RUN_HONOR_GROUP=true` honor an explicit group from `USER user:group` in `RUN`, matching Docker: https://github.com/osscontainertools/kaniko/pull/840
* `FF_KANIKO_EXPAND_HEREDOC=true` expand build args and env in unquoted `COPY` and `ADD` heredoc bodies, matching Docker: https://github.com/osscontainertools/kaniko/pull/821
* `FF_KANIKO_CHOWN_ON_IMPLICIT_DIRS=false` chown the parent directories `WORKDIR` creates implicitly to the active user, matching buildkit: https://github.com/osscontainertools/kaniko/pull/867
* `FF_KANIKO_COPY_SKIP_SPECIAL_FILES=true` skip sockets and device files during `COPY`, matching Docker: https://github.com/osscontainertools/kaniko/pull/948
* `FF_KANIKO_ADD_CHECKSUM=true` verify the digest `ADD --checksum` states: https://github.com/osscontainertools/kaniko/pull/1027
* `FF_KANIKO_REPRODUCIBLE_PRESERVE_FORMAT=true` `--reproducible` keeps the requested compression and format: https://github.com/osscontainertools/kaniko/pull/1047
* `FF_KANIKO_UNPACK_ZSTD=true` extract zstd archives in `ADD`: https://github.com/osscontainertools/kaniko/pull/1150
* `FF_KANIKO_UNPACK_XZ=false` extract xz archives in `ADD`: https://github.com/osscontainertools/kaniko/pull/1151
* `FF_KANIKO_ADD_UNPACK=true` honour `ADD --unpack`: https://github.com/osscontainertools/kaniko/pull/1148
* `FF_KANIKO_COPY_LINK=false` honour `COPY --link`: https://github.com/osscontainertools/kaniko/pull/1134
* `FF_KANIKO_RUN_HEREDOC_SCRIPT=false` run a lone `RUN` heredoc body as the script: https://github.com/osscontainertools/kaniko/pull/1216
* `FF_KANIKO_COPY_KEEP_DEST_OWNER=false` `COPY --chown` keeps the owner of an existing destination directory: https://github.com/osscontainertools/kaniko/pull/1257
* `FF_KANIKO_COPY_SUBDIR_MODE=false` directory `COPY` applies the source mode to existing subdirectories: https://github.com/osscontainertools/kaniko/pull/1259
* `FF_KANIKO_LOCAL_UNPACK_REQUIRES_TAR=false` `ADD` copies a non-tar archive as is: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1330
* `FF_KANIKO_ADD_CHOWN_TAR=false` honour `ADD --chown` on extracted archives: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1333
* `FF_KANIKO_RUN_MOUNT_TMPFS=false` support `RUN --mount=type=tmpfs`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1315
* `FF_KANIKO_ADD_FOLLOW_SYMLINK=false` `ADD <url>` follows a destination symlink: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1338 https://github.com/osscontainertools/kaniko/pull/1340
* `FF_KANIKO_RUN_MOUNT_BIND_RELATIVE=false` resolve relative bind mounts against `WORKDIR`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1337
* `FF_KANIKO_RUN_CROSS_STAGE_BIND_MOUNT=false` support `RUN --mount=type=bind,from`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1280
* reject variables in `COPY --from`: https://github.com/osscontainertools/kaniko/pull/1378
* `FF_KANIKO_FROM_PREDEFINED_ARGS=false` resolve `TARGETARCH` in `FROM`: https://github.com/osscontainertools/kaniko/pull/1400
* `FF_KANIKO_ALIGN_HISTORY=false` align image history with layers: https://github.com/osscontainertools/kaniko/pull/1469
* `FF_KANIKO_SKIP_UNSET_BUILD_ARGS=false` `--build-arg NAME` keeps the `ARG` default when `NAME` is not set in the environment: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1551
* `FF_KANIKO_COPY_EXCLUDE=false` support `COPY --exclude` and `ADD --exclude`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1562
* `FF_KANIKO_MAINTAINER=false` support the `MAINTAINER` instruction: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1572
* `FF_KANIKO_GLOBAL_BUILD_ARGS=false` `FROM` keeps empty `--build-arg` values and values containing `=`: https://github.com/osscontainertools/kaniko/pull/1561
* `FF_KANIKO_FROM_LEX_ONCE=false` `FROM` uses a `--build-arg` value as is, without interpreting quotes: https://github.com/osscontainertools/kaniko/pull/1542
* `FF_KANIKO_FROM_PLATFORM=false` support `FROM --platform`: https://github.com/osscontainertools/kaniko/pull/1559
* `FF_KANIKO_COPY_PARENTS=false` support `COPY --parents`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1566 https://github.com/osscontainertools/kaniko/pull/1624
* `FF_KANIKO_SNAPSHOT_VOLUMES=false` keep files written below a `VOLUME` in the image: https://github.com/osscontainertools/kaniko/pull/1625
* `FF_KANIKO_RUN_NETWORK_NONE=false` support `RUN --network=none`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1691
* `FF_KANIKO_ENV_OVERRIDE_ARG=false` `ENV ${NAME}=value` overrides the build arg its name resolves to: https://github.com/osscontainertools/kaniko/pull/1745
* `FF_KANIKO_DOCKERFILE_UNSET=false` support `ENV --unset`, `LABEL --unset` and `VOLUME --unset`: https://github.com/osscontainertools/kaniko/pull/1702
* `FF_KANIKO_FROM_RESET=false` support `FROM --reset`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1746
* `FF_KANIKO_USER_DEFAULT_ROOT_GROUP=false` `USER` with a uid that has no passwd entry runs with group `0`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1747
* `FF_KANIKO_COPY_SYMLINK_OWNER=false` `COPY --chown` also sets the owner of symlinks: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1734 https://github.com/osscontainertools/kaniko/pull/1757
* `FF_KANIKO_ARG_LITERAL_NAME=false` `ARG` keeps its name as written: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1749
* `FF_KANIKO_SNAPSHOT_SKIP_LINK_TARGETS=false` `RUN` stores only the files it changed, not the targets of unchanged symlinks: https://github.com/osscontainertools/kaniko/pull/106
* `FF_KANIKO_COPY_FOLLOW_SYMLINK=false` `COPY` of a symlink source copies what it points to: https://github.com/osscontainertools/kaniko/pull/1748

### Caching
* sourceImage's CreatedAt timestamp should not be included in cache key: https://github.com/mzihlmann/kaniko/pull/1
* ignore labels on base image for cache: https://github.com/mzihlmann/kaniko/pull/2
* intermediate images should not be labelled: https://github.com/mzihlmann/kaniko/pull/4
* Fix caching for empty RUN: https://github.com/mzihlmann/kaniko/pull/19
* WORKDIR learned to cache its potential output layer: https://github.com/mzihlmann/kaniko/pull/22 https://github.com/mzihlmann/kaniko/pull/23
* ADD learned to cache its output layer: https://github.com/mzihlmann/kaniko/pull/24
* whiteout annotations to prevent cache misses through `--annotation`: https://github.com/mzihlmann/kaniko/pull/209
* `FF_KANIKO_CACHE_PROBE_AFTER_MISS=false` keep probing the cache after a layer miss: by @iahsanGill in https://github.com/osscontainertools/kaniko/pull/703
* coordinate concurrent warmers on a shared cache volume: by @iahsanGill in https://github.com/osscontainertools/kaniko/pull/705 https://github.com/osscontainertools/kaniko/pull/706
* `FF_KANIKO_SKIP_RELABEL_RECOMPRESS=true` skip re-gzip when relabeling a cached layer to a different media type: https://github.com/osscontainertools/kaniko/pull/778
* `FF_KANIKO_RESOLVE_CACHE_KEY=true` `COPY`, `ADD`, and `WORKDIR` layer cache keys now reflect build args and env referenced in the instruction, including `COPY`, `ADD`, and `RUN` heredoc bodies: https://github.com/osscontainertools/kaniko/pull/792 https://github.com/osscontainertools/kaniko/pull/801 https://github.com/osscontainertools/kaniko/pull/837 https://github.com/osscontainertools/kaniko/pull/823 https://github.com/osscontainertools/kaniko/pull/825
* `FF_KANIKO_INFER_CROSS_STAGE_CACHE_KEY=true` infer the cross-stage `COPY --from` cache key instead of hashing the copied files, so it hits without unpacking the source stage: https://github.com/osscontainertools/kaniko/pull/618 https://github.com/osscontainertools/kaniko/pull/741 https://github.com/osscontainertools/kaniko/pull/767
* `FF_KANIKO_ROLLING_CACHE_KEY=true` fold composite cache-key parts into a rolling hash so distinct key sequences can no longer collide and serve the wrong layer: https://github.com/osscontainertools/kaniko/pull/875
* `FF_KANIKO_HASH_DIR_FRAMING=true` length-prefix directory paths and file hashes in the cache key so distinct directory trees can no longer collide: by @JSap0914 in https://github.com/osscontainertools/kaniko/pull/912
* `FF_KANIKO_DEPRECATE_LAYERLESS_CACHE_ENTRIES=true` reject cache entries written without a layer: https://github.com/osscontainertools/kaniko/pull/1032
* `FF_KANIKO_PLATFORM_CACHE_KEY=true` add the target platform to the cache key: https://github.com/osscontainertools/kaniko/pull/1029
* `FF_KANIKO_CACHE_IMAGE_INDEX=false` warmer caches the image index of index-pinned bases: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1225
* `FF_KANIKO_FORMAT_INDEPENDENT_CACHE_KEY=false` keep `--image-format` out of cache keys: https://github.com/osscontainertools/kaniko/pull/1276
* `FF_KANIKO_CACHE_COPY_FROM=false` warmer caches `COPY --from=<image>`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1334
* `FF_KANIKO_SNAPSHOT_TRACK_CACHED_LAYERS=false` stop storing cached files twice: https://github.com/osscontainertools/kaniko/pull/1383
* `FF_KANIKO_WARMER_EXECUTOR_PARITY=false` warmer also caches the images of `ONBUILD` and `RUN --mount=from=<image>`: https://github.com/osscontainertools/kaniko/pull/1545
* `FF_KANIKO_CACHE_ADD_SOURCES=false` warmer caches `ADD --checksum` downloads for the executor: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1462
* `FF_KANIKO_IGNORE_CACHE_DIR=false` a `--cache-dir` that is not a mount is kept between stages: https://github.com/osscontainertools/kaniko/pull/1543
* `FF_KANIKO_COPY_FROM_SKIP_DOCKERIGNORE=false` `COPY --from` serves a stale cached layer when the `.dockerignore` is an allowlist: https://github.com/osscontainertools/kaniko/pull/1631
* `FF_KANIKO_SHARED_LAYER_CACHE=false` a cached layer that several stages share is loaded once: https://github.com/osscontainertools/kaniko/pull/1658

### Performance
* squash stages together, speeding up build: https://github.com/mzihlmann/kaniko/pull/141 https://github.com/osscontainertools/kaniko/pull/283
* use ocilayout instead of tarballs during stage transitions: https://github.com/mzihlmann/kaniko/pull/303
* recompute whether a stage must be saved: https://github.com/osscontainertools/kaniko/pull/335
* port digest optimization to warmer: https://github.com/osscontainertools/kaniko/pull/325
* `FF_KANIKO_DISABLE_HTTP2=false` stop forcing http/2.0: https://github.com/osscontainertools/kaniko/pull/340
* ocilayout warmer: https://github.com/osscontainertools/kaniko/pull/307
* `FF_KANIKO_PRECOMPILE_DOCKERIGNORE=true` compile `.dockerignore` patterns once per build instead of once per file: https://github.com/osscontainertools/kaniko/pull/887
* `FF_KANIKO_SKIP_CACHED_STAGES=true` drop stages whose consumers all hit the cache: https://github.com/osscontainertools/kaniko/pull/871 https://github.com/osscontainertools/kaniko/pull/964
* `FF_KANIKO_SHARED_BASE_CACHE=true` download a shared base image once instead of once per stage or `COPY --from`: https://github.com/osscontainertools/kaniko/pull/937 https://github.com/osscontainertools/kaniko/pull/949 https://github.com/osscontainertools/kaniko/pull/993
* `FF_KANIKO_CROSS_REPO_MOUNT=true` mount layers the destination registry already holds: https://github.com/osscontainertools/kaniko/pull/990
* `FF_KANIKO_CACHE_HASH_BLAKE3=true` hash cache-key inputs with blake3 instead of md5: by @BobDu in https://github.com/osscontainertools/kaniko/pull/1042
* `FF_KANIKO_POOL_REGISTRY_CONNECTIONS=true` share one connection pool per registry: https://github.com/osscontainertools/kaniko/pull/972
* `CopyDir` repeats stat and utimensat calls for every file: https://github.com/osscontainertools/kaniko/pull/1049
* `FF_KANIKO_DEFER_CACHE_PUSH=false` push cache layers in the background: https://github.com/osscontainertools/kaniko/pull/1163
* `FF_KANIKO_PEEK_ARCHIVE_HEADER=true` `ADD` detect compression from the header alone: https://github.com/osscontainertools/kaniko/pull/1171
* `FF_KANIKO_IMAGE_STAGES=true` skip unpacking the rootfs for fully cached stages: https://github.com/osscontainertools/kaniko/pull/1144
* reuse pooled copy buffers: https://github.com/osscontainertools/kaniko/pull/1313 https://github.com/osscontainertools/kaniko/pull/1314
* `FF_KANIKO_PARALLEL_HASH=false` hash snapshot files in parallel: by @tran4774 in https://github.com/osscontainertools/kaniko/pull/1251
* `FF_KANIKO_PARALLEL_GUNZIP=false` decompress base layers ahead of extraction: https://github.com/osscontainertools/kaniko/pull/1377
* warmer fetches each base once: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1432
* `FF_KANIKO_REPRODUCIBLE_SKIP_BASE_REWRITE=false` `--reproducible` rewrites only the layers above the base: https://github.com/osscontainertools/kaniko/pull/1470
* `FF_KANIKO_NEW_RUN_DELETES=false` faster first `RUN` of a stage with `--use-new-run`: https://github.com/osscontainertools/kaniko/pull/1591
* `FF_KANIKO_SHALLOW_SUBMODULES=false` `--git=depth` also applies to submodules: https://github.com/osscontainertools/kaniko/pull/1627
* snapshot file hashes take half the memory: https://github.com/osscontainertools/kaniko/pull/1664
* `FF_KANIKO_INHERIT_COMPRESSION=false` layers inherit zstd compression from the base image: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1653
* `FF_KANIKO_SNAPSHOT_FILE_STATE=false` faster change detection after `RUN`: https://github.com/osscontainertools/kaniko/pull/1665
* `FF_KANIKO_SKIP_UNREAD_LAYER_CACHE=false` `--compressed-caching` keeps only layers that are read again in memory: https://github.com/osscontainertools/kaniko/pull/1755
* `FF_KANIKO_REUSE_SNAPSHOT_LAYER=false` the cache push reuses the layer compressed for the image: https://github.com/osscontainertools/kaniko/pull/1756

### Usability
* if target stage is unspecified we now implicitly target the last stage: https://github.com/mzihlmann/kaniko/pull/27
* kaniko learned `--preserve-context` to preserve the build-context across multi-stage builds: https://github.com/mzihlmann/kaniko/pull/28
* kaniko learned `--materialize` forcing the filesystem into a well-defined state after the build: https://github.com/mzihlmann/kaniko/pull/29
* deprecate force-build-metadata: https://github.com/mzihlmann/kaniko/pull/99
* make skip-unused-stages the default: https://github.com/mzihlmann/kaniko/pull/100
* kaniko learned `--credential-helpers` to select credential helpers: https://github.com/mzihlmann/kaniko/pull/135
* 🔗 Annotation flag: by @markusthoemmes in https://github.com/mzihlmann/kaniko/pull/98
* relative OCILayoutPath: by @EladAviczer in https://github.com/mzihlmann/kaniko/pull/187
* new cli option `--pre-cleanup` to clean the filesystem prior to build, allowing customized kaniko images to work properly: https://github.com/mzihlmann/kaniko/pull/196
* add git depth option: https://github.com/mzihlmann/kaniko/pull/203
* add docs for azure chinacloud: https://github.com/mzihlmann/kaniko/pull/216
* add env credential helper: https://github.com/mzihlmann/kaniko/pull/236 https://github.com/mzihlmann/kaniko/pull/249
* allow skip push cache: https://github.com/osscontainertools/kaniko/pull/268
* organize kaniko dir: https://github.com/osscontainertools/kaniko/pull/285
* fix harbor authentication: https://github.com/osscontainertools/kaniko/pull/369
* new subcommand `executor login` to authenticate with a registry: by @brandon1024 in https://github.com/osscontainertools/kaniko/pull/407
* cleanup kaniko workspace on failure too: https://github.com/osscontainertools/kaniko/pull/453 https://github.com/osscontainertools/kaniko/pull/532
* multitarget builds - part 1: https://github.com/osscontainertools/kaniko/pull/485
* `FF_KANIKO_OCI_SCRATCH_BASE=false` oci scratch base image: https://github.com/osscontainertools/kaniko/pull/612
* `executor push` subcommand pushes a pre-built tarball or OCI layout without a separate `crane` binary: https://github.com/osscontainertools/kaniko/pull/737
* keep read-only bind mounts (e.g. NVIDIA GPU driver artifacts) in place during extraction: https://github.com/osscontainertools/kaniko/pull/754
* deprecate the `--preserve-context` inter-stage restore: https://github.com/osscontainertools/kaniko/pull/710
* `COPY` and `ADD` `--chmod` now accepts symbolic notation (e.g. `go=u`, `u=rwX,go=rX`) in addition to octal: https://github.com/osscontainertools/kaniko/pull/800
* `--image-format=docker|oci` pins the output manifest media type instead of inheriting it from the base image: https://github.com/osscontainertools/kaniko/pull/850
* `FF_KANIKO_PATH_SCOPED_REGISTRY_AUTH=true` match an `auths` entry by repository namespace: by @WoozyMasta in https://github.com/osscontainertools/kaniko/pull/1002
* `FF_KANIKO_LAYER_HINTS=true` kaniko now hints at common mistakes: https://github.com/osscontainertools/kaniko/pull/1121
* warmer `--dryrun` prints which bases it would fetch: https://github.com/osscontainertools/kaniko/pull/1206
* `--predefined-annotations` sets the OCI source, revision, version and base image annotations: https://github.com/osscontainertools/kaniko/pull/1227
* `--provenance` attaches a SLSA provenance attestation: https://github.com/osscontainertools/kaniko/pull/1230
* `FF_KANIKO_NATIVE_INIT=false` kaniko acts as its own init process: https://github.com/osscontainertools/kaniko/pull/1222
* `--cache-from` and `--cache-to`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1346
* `--require-digest` rejects unpinned bases: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1362
* `--require-add-checksum` rejects remote `ADD` without `--checksum`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1375
* `FF_KANIKO_WARMER_FAIL_ON_ERROR=false` warmer fails when any base fails to warm: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1433
* warmer `--target` caches only the images that target needs: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1550

### Bake
* experimental support for bakefile via `kaniko bake`: https://github.com/osscontainertools/kaniko/pull/773
* bake per-target `cache_from` and `cache_to`: https://github.com/osscontainertools/kaniko/pull/1350
* bake per-target `context` and `dockerfile`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1345
* `bake --print` shows the resolved targets: https://github.com/osscontainertools/kaniko/pull/1392
* `warmer bake` warms the bases of every target: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1399
* bake per-target `build_arg`: https://github.com/osscontainertools/kaniko/pull/1420
* bake `variable` blocks: https://github.com/osscontainertools/kaniko/pull/1616
* bake functions like `lower` and `replace`: https://github.com/osscontainertools/kaniko/pull/1618
* bake `group` blocks: https://github.com/osscontainertools/kaniko/pull/1620

### Telemetry
* opt-in OpenTelemetry tracing via `KANIKO_TELEMETRY_ENDPOINT`, one trace per build: by @babs in https://github.com/osscontainertools/kaniko/pull/902 https://github.com/osscontainertools/kaniko/pull/951 https://github.com/osscontainertools/kaniko/pull/913 https://github.com/osscontainertools/kaniko/pull/931 https://github.com/osscontainertools/kaniko/pull/1019
* `KANIKO_TELEMETRY_OMIT_DOCKERFILE=false` keep the Dockerfile source out of the trace: by @babs in https://github.com/osscontainertools/kaniko/pull/913
* report registry socket and request counts on the build span: https://github.com/osscontainertools/kaniko/pull/971
* record the rendered build plan on the trace: https://github.com/osscontainertools/kaniko/pull/1022
* `KANIKO_TELEMETRY_BUILD_ID` overrides the build id kaniko derives from the Dockerfile: https://github.com/osscontainertools/kaniko/pull/1033
* `KANIKO_TELEMETRY_TOKEN_EXCHANGE_ENDPOINT` exchanges a CI identity token for a collector token: https://github.com/osscontainertools/kaniko/pull/1071
* read CI attributes from github and gitlab predefined variables: https://github.com/osscontainertools/kaniko/pull/1072
* `kaniko.build_id` derives from the CI job instead of the Dockerfile: https://github.com/osscontainertools/kaniko/pull/1072
* report the `.dockerignore`: https://github.com/osscontainertools/kaniko/pull/1117
* report `kaniko.cache.eligible`: https://github.com/osscontainertools/kaniko/pull/1147
* `KANIKO_TELEMETRY_OMIT_DOCKERFILE=true` now also redacts `RUN`, `ENV` and `ARG`: https://github.com/osscontainertools/kaniko/pull/1119
* report layer size and digest: https://github.com/osscontainertools/kaniko/pull/1120
* trace the push, planning and the `--reproducible` rewrite: https://github.com/osscontainertools/kaniko/pull/1217
* trace fetching the build context: https://github.com/osscontainertools/kaniko/pull/1343
* background telemetry export: https://github.com/osscontainertools/kaniko/pull/1344
* report file, CPU, memory and registry traffic counters on spans: by @tran4774 in https://github.com/osscontainertools/kaniko/pull/1617 https://github.com/osscontainertools/kaniko/pull/1623
* an instruction that fails before it runs gets its span and log: https://github.com/osscontainertools/kaniko/pull/1728
* `KANIKO_TELEMETRY_ENDPOINT=file://<path>` writes the trace to a file: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1758
* report cache hits and per-registry traffic on spans: by @tran4774 in https://github.com/osscontainertools/kaniko/pull/1766

### Packaging
* bootstrap image: https://github.com/mzihlmann/kaniko/pull/59
* riscv image: https://github.com/mzihlmann/kaniko/pull/220
* `kaniko-alpine` image (`martizih/kaniko:alpine`): https://github.com/osscontainertools/kaniko/pull/647 https://github.com/osscontainertools/kaniko/pull/659
* strip debug symbols from the credential helper binaries: https://github.com/osscontainertools/kaniko/pull/1031
* add 32-bit platform support: by @donbowman in https://github.com/osscontainertools/kaniko/pull/1136 https://github.com/osscontainertools/kaniko/pull/1137 https://github.com/osscontainertools/kaniko/pull/1140
* add OCI labels and an SBOM to kaniko images: https://github.com/osscontainertools/kaniko/pull/1169 https://github.com/osscontainertools/kaniko/pull/1246 https://github.com/osscontainertools/kaniko/pull/1304
* make the kaniko images reproducible: https://github.com/osscontainertools/kaniko/pull/1231 https://github.com/osscontainertools/kaniko/pull/1269
* ship licenses in the images: https://github.com/osscontainertools/kaniko/pull/1247
* ship credential helpers as hardlinks to the executor: https://github.com/osscontainertools/kaniko/pull/1224
* `slim` image drops the cloud SDKs, go-git and OpenTelemetry: https://github.com/osscontainertools/kaniko/pull/1279 https://github.com/osscontainertools/kaniko/pull/1265
* `slim-fips` image: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1402
* build the kaniko images with SLSA L3: https://github.com/osscontainertools/kaniko/pull/1431 https://github.com/osscontainertools/kaniko/pull/1477 https://github.com/osscontainertools/kaniko/pull/1481
* kaniko images build only from digest-pinned bases and checksummed downloads: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1540

### Shoutout & Thanks
* 🔗 cleanup jobs: by @cpanato in https://github.com/mzihlmann/kaniko/pull/55
* 🔗 update ENV syntax in Dockerfile: by @babs in https://github.com/mzihlmann/kaniko/pull/60
* 🔗 update docs: by @mosabua @cpanato in https://github.com/mzihlmann/kaniko/pull/136
* 🔗 group dependabot updates for go and github actions: by @cpanato in https://github.com/mzihlmann/kaniko/pull/162
* remove deprecated github.com/containerd/containerd/platforms: by @BobDu in https://github.com/osscontainertools/kaniko/pull/252
* move github.com/docker/docker/api -> github.com/moby/moby/api: by @BobDu in https://github.com/osscontainertools/kaniko/pull/258
* 🔗 fix code scanning alert 1: by @cpanato in https://github.com/osscontainertools/kaniko/pull/272
* update docs: by @6543 in https://github.com/osscontainertools/kaniko/pull/300
* cleanup unused release script: by @BobDu in https://github.com/osscontainertools/kaniko/pull/347
* publish images to ghcr: by @babs in https://github.com/osscontainertools/kaniko/pull/329 https://github.com/osscontainertools/kaniko/pull/353
* ci: rework, use GHCR as primary, separate dev builds from release: by @babs in https://github.com/osscontainertools/kaniko/pull/368 https://github.com/osscontainertools/kaniko/pull/371
* replace github.com/pkg/errors with stdlib errors: by @BobDu in https://github.com/osscontainertools/kaniko/pull/370
* chore(ci): run staticcheck: by @nejch in https://github.com/osscontainertools/kaniko/pull/445
* dockerfile: don't use +x for chmod: by @Bixilon in https://github.com/osscontainertools/kaniko/pull/458

for a more detailed view you can refer to our [Changelog](./CHANGELOG.md) or [release notes](https://github.com/osscontainertools/kaniko/releases)

🔗 indicates a change is in sync with chainguard's fork https://github.com/chainguard-dev/kaniko