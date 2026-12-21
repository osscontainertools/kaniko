# v1.29.4 Release 2026-12-21

## Community Update
@tonycoder-hub made their first contribution in https://github.com/osscontainertools/kaniko/pull/1649.
@helmipradita made their first contribution in https://github.com/osscontainertools/kaniko/pull/1752.
@sreecharan-desu made their first contribution in https://github.com/osscontainertools/kaniko/pull/1771.

A special shoutout to @gary-wall, who landed 21 changes this release. Most notably `FROM --reset`, `RUN --network=none` and redacted credentials in logs.

Also many thanks to @philou-078 and @jgt-relyens for reporting issues fixed in this release.

We maintain kaniko integrations for GitLab CI and GitHub Actions.

[GitLab components](https://gitlab.com/explore/catalog/osscontainertools/components/kaniko):
* `build` and `build-multiarch`, with one native runner per architecture
* `bake` and `bake-multiarch` for several images from one bakefile
* cosign signatures, keyless on gitlab.com, and signed SBOMs
* SLSA provenance
* build traces to Firn

[GitHub action](https://github.com/marketplace/actions/kaniko-oss-container-tools):
* single and multi-arch images, emulated or with one runner per platform
* `bake` for several images from one bakefile
* cosign signatures, keyless or with a key, and signed SBOMs
* SLSA provenance
* build traces to Firn

[Firn](https://firnlayers.com) is our build telemetry service for kaniko. It automatically finds problems in your builds and suggests fixes. You can use it for free.

## What's Changed
### Security
* go stdlib v1.27.4: CVE-2026-97044 CVE-2026-97047 CVE-2026-97048 CVE-2026-97049 CVE-2026-97050 CVE-2026-97053
* golang.org/x/net v0.63.0: CVE-2026-97044 CVE-2026-97047
* tokens and URL credentials are redacted from logs and errors: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1693
* `GIT_TOKEN_FILE=<path>` and `GIT_PASSWORD_FILE=<path>` read git credentials from a mounted file: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1692
* `FF_KANIKO_CONFINE_CONTEXT_ROOT=true` fail when `--context` or `--context-sub-path` leads through a symlink: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1760
* `FF_KANIKO_CONFINE_COPY_DEST=true` fail when a `COPY` or `ADD` destination leads through a symlink into the kaniko directory: https://github.com/osscontainertools/kaniko/pull/1764

### Bugfixes
* `FF_KANIKO_EXTRACT_FIFOS=false` named pipes in base images, cached layers and `ADD` tarballs are dropped: by @tonycoder-hub in https://github.com/osscontainertools/kaniko/pull/1649
* an unusable `DOCKER_AUTH_CONFIG` prints an error on every credential lookup: https://github.com/osscontainertools/kaniko/pull/1689
* a later layer stores files of a cached layer again: https://github.com/osscontainertools/kaniko/pull/1324
* push fails with `layers from manifest don't match image configuration` on a base with a mislabeled config media type: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1722
* `COPY` to a relative destination fails on a base with a relative `WORKDIR`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1735
* `FF_KANIKO_UNESCAPE_MOUNT_PATHS=false` a multi-stage build deletes files in a volume mounted at a path with a space: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1736
* `COPY --parents` creates the kept parent directories with mode 755: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1721
* paths below a mounted symlink are relocated even when they are ignored: https://github.com/osscontainertools/kaniko/pull/1769 by @helmipradita in https://github.com/osscontainertools/kaniko/pull/1752
* `FF_KANIKO_TAR_IMPLICIT_DIR_MODE=false` parent directories missing from a tarball inherit the mode of the directory inside them: by @sreecharan-desu in https://github.com/osscontainertools/kaniko/pull/1771
* `FF_KANIKO_STAGE_SKIP_MOUNTS=false` saving a stage root walks `/proc` and `/sys`, which can fail the build: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1750

### Standardization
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
* `FF_KANIKO_SHARED_LAYER_CACHE=false` a cached layer that several stages share is loaded once: https://github.com/osscontainertools/kaniko/pull/1658

### Performance
* snapshot file hashes take half the memory: https://github.com/osscontainertools/kaniko/pull/1664
* `FF_KANIKO_INHERIT_COMPRESSION=false` layers inherit zstd compression from the base image: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1653
* `FF_KANIKO_SNAPSHOT_FILE_STATE=false` faster change detection after `RUN`: https://github.com/osscontainertools/kaniko/pull/1665
* `FF_KANIKO_SKIP_UNREAD_LAYER_CACHE=false` `--compressed-caching` keeps only layers that are read again in memory: https://github.com/osscontainertools/kaniko/pull/1755
* `FF_KANIKO_REUSE_SNAPSHOT_LAYER=false` the cache push reuses the layer compressed for the image: https://github.com/osscontainertools/kaniko/pull/1756

### Usability
* hint at more cache and build output directories, with advice per tool: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1650
* hint at credential files in a layer: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1655
* hint at tokens in `ENV`: https://github.com/osscontainertools/kaniko/pull/1657
* hint at files a later layer deletes: https://github.com/osscontainertools/kaniko/pull/1654
* hint when a `RUN` only changes ownership or permissions of large files: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1659
* hint when env vars redirect a tool away from its cache mount: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1666
* hint at `ENV` settings that only affect the build: https://github.com/osscontainertools/kaniko/pull/1701

### Telemetry
* token exchange follows RFC 8693: https://github.com/osscontainertools/kaniko/pull/1694
* an instruction that fails before it runs gets its span and log: https://github.com/osscontainertools/kaniko/pull/1728
* `KANIKO_TELEMETRY_ENDPOINT=file://<path>` writes the trace to a file: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1758
* report cache hits and per-registry traffic on spans: by @tran4774 in https://github.com/osscontainertools/kaniko/pull/1766

### Maintenance
* build(deps): bump github.com/zeebo/blake3 from 0.2.4 to 0.3.0: https://github.com/osscontainertools/kaniko/pull/1651
* build(deps): bump go.etcd.io/bbolt from 1.5.0 to 1.5.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1652
* build(deps): bump ghcr.io/devcontainers/features/docker-in-docker from 4.1.3 to 4.1.4: https://github.com/osscontainertools/kaniko/pull/1660
* build(deps): bump golang from 1.27.4 to 1.27.5: https://github.com/osscontainertools/kaniko/pull/1661 https://github.com/osscontainertools/kaniko/pull/1699 https://github.com/osscontainertools/kaniko/pull/1761
* build(deps): bump github.com/docker/docker-credential-helpers from 0.9.13 to 0.9.14 in /tools: https://github.com/osscontainertools/kaniko/pull/1662
* build(deps): bump github.com/golangci/golangci-lint/v2 from 2.15.0 to 2.16.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1662
* build(deps): bump github.com/mattn/go-runewidth from 0.0.31 to 0.0.33 in /tools: https://github.com/osscontainertools/kaniko/pull/1662 https://github.com/osscontainertools/kaniko/pull/1700
* build(deps): bump github.com/timakin/bodyclose from 0.0.0-20260723120731-857993a2939c to 0.0.0-20261107224203-8bb60b19bea4 in /tools: https://github.com/osscontainertools/kaniko/pull/1662
* build(deps): bump golang.org/x/arch from 0.33.0 to 0.34.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1662
* build(deps): bump golang.org/x/net from 0.63.0 to 0.65.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1662 https://github.com/osscontainertools/kaniko/pull/1667
* build(deps): bump golang.org/x/sys from 0.50.0 to 0.51.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1662
* build(deps): bump google.golang.org/grpc from 1.85.0 to 1.86.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1662 https://github.com/osscontainertools/kaniko/pull/1683
* build(deps): bump mvdan.cc/unparam from 0.0.0-20260823230713-2fa3d841b0c8 to 0.0.0-20261102141913-394cd0a56cd5 in /tools: https://github.com/osscontainertools/kaniko/pull/1662
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/azcore from 1.24.0 to 1.24.1: https://github.com/osscontainertools/kaniko/pull/1663
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/internal from 1.13.0 to 1.13.1: https://github.com/osscontainertools/kaniko/pull/1663
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.49.0 to 1.51.1: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream from 1.7.29 to 1.8.1: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1733 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.33.26 to 1.34.2: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1668 https://github.com/osscontainertools/kaniko/pull/1690 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/credentials from 1.21.7 to 1.22.2: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1668 https://github.com/osscontainertools/kaniko/pull/1690 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds from 1.20.12 to 1.20.16: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.6.2 to 0.6.9: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1668 https://github.com/osscontainertools/kaniko/pull/1690 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1733 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/configsources from 1.5.15 to 1.5.19: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 from 2.8.15 to 2.8.19: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/v4a from 1.5.15 to 1.5.19: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecr from 1.70.1 to 1.72.2: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1688 https://github.com/osscontainertools/kaniko/pull/1717 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecrpublic from 1.48.1 to 1.50.2: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1671 https://github.com/osscontainertools/kaniko/pull/1733 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding from 1.13.27 to 1.13.31: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/checksum from 1.11.16 to 1.11.20: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1733 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/presigned-url from 1.14.15 to 1.14.19: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/s3shared from 1.20.15 to 1.21.1: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1733 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.117.1 to 1.119.2: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1668 https://github.com/osscontainertools/kaniko/pull/1690 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1733 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/signin from 1.14.3 to 1.16.2: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1668 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sso from 1.39.8 to 1.41.2: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1668 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ssooidc from 1.44.8 to 1.46.2: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1668 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sts from 1.54.0 to 1.57.2: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1668 https://github.com/osscontainertools/kaniko/pull/1690 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/aws/smithy-go from 1.28.13 to 1.31.2: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1697 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1712 https://github.com/osscontainertools/kaniko/pull/1733 https://github.com/osscontainertools/kaniko/pull/1742
* build(deps): bump github.com/docker/docker-credential-helpers from 0.9.13 to 0.9.14: https://github.com/osscontainertools/kaniko/pull/1663
* build(deps): bump google.golang.org/grpc from 1.85.0 to 1.86.0: https://github.com/osscontainertools/kaniko/pull/1663 https://github.com/osscontainertools/kaniko/pull/1687
* build(deps): bump github.com/kunwardeep/paralleltest from 1.0.16 to 1.1.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1667 https://github.com/osscontainertools/kaniko/pull/1724
* build(deps): bump github.com/moby/sys/mountinfo from 0.7.4 to 0.8.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1667
* build(deps): bump golang.org/x/mod from 0.43.0 to 0.44.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1667
* build(deps): bump golang.org/x/text from 0.44.0 to 0.45.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1667
* build(deps): bump golang.org/x/tools from 0.53.0 to 0.54.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1667
* build(deps): bump github.com/moby/moby/api from 1.57.0 to 1.57.1: https://github.com/osscontainertools/kaniko/pull/1668
* build(deps): bump golang.org/x/crypto from 0.60.0 to 0.62.0: https://github.com/osscontainertools/kaniko/pull/1673 https://github.com/osscontainertools/kaniko/pull/1720
* build(deps): bump golang.org/x/net from 0.63.0 to 0.65.0: https://github.com/osscontainertools/kaniko/pull/1673 https://github.com/osscontainertools/kaniko/pull/1674
* build(deps): bump golang.org/x/sys from 0.50.0 to 0.51.0: https://github.com/osscontainertools/kaniko/pull/1673
* build(deps): bump golang.org/x/text from 0.44.0 to 0.45.0: https://github.com/osscontainertools/kaniko/pull/1673
* build(deps): bump golang.org/x/mod from 0.43.0 to 0.44.0: https://github.com/osscontainertools/kaniko/pull/1674
* build(deps): bump golang.org/x/tools from 0.53.0 to 0.54.0: https://github.com/osscontainertools/kaniko/pull/1674
* build(deps): bump go.opentelemetry.io/proto/otlp from 1.11.1 to 1.12.0: https://github.com/osscontainertools/kaniko/pull/1677
* build(deps): bump google.golang.org/genproto/googleapis/api from 0.0.0-20261202194610-22e8acf14972 to 0.0.0-20261214173527-5f09e1c32006: https://github.com/osscontainertools/kaniko/pull/1677 https://github.com/osscontainertools/kaniko/pull/1743
* build(deps): bump google.golang.org/genproto/googleapis/rpc from 0.0.0-20261202194610-22e8acf14972 to 0.0.0-20261208174415-ec42e8b014cb: https://github.com/osscontainertools/kaniko/pull/1677
* build(deps): bump github.com/docker/cli from 29.10.1+incompatible to 29.10.2+incompatible in /tools: https://github.com/osscontainertools/kaniko/pull/1683
* build(deps): bump google.golang.org/api from 0.317.0 to 0.319.0: https://github.com/osscontainertools/kaniko/pull/1685 https://github.com/osscontainertools/kaniko/pull/1708
* build(deps): bump github.com/moby/sys/sequential from 0.7.0 to 0.8.0: https://github.com/osscontainertools/kaniko/pull/1686
* build(deps): bump cloud.google.com/go/auth from 0.24.5 to 0.24.8: https://github.com/osscontainertools/kaniko/pull/1690 https://github.com/osscontainertools/kaniko/pull/1707 https://github.com/osscontainertools/kaniko/pull/1732
* build(deps): bump github.com/docker/cli from 29.10.1+incompatible to 29.10.2+incompatible: https://github.com/osscontainertools/kaniko/pull/1690
* build(deps): bump github.com/moby/buildkit from 0.35.1 to 0.35.2: https://github.com/osscontainertools/kaniko/pull/1690
* build(deps): bump github.com/klauspost/compress from 1.20.5 to 1.21.0: https://github.com/osscontainertools/kaniko/pull/1696
* build(deps): bump github.com/klauspost/pgzip from 1.3.0 to 1.3.1: https://github.com/osscontainertools/kaniko/pull/1696
* build(deps): bump github.com/klauspost/compress from 1.20.5 to 1.21.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1700
* build(deps): bump github.com/urfave/cli/v3 from 3.14.0 to 3.16.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1700 https://github.com/osscontainertools/kaniko/pull/1740
* build(deps): bump docker/setup-docker-action from 5.7.0 to 5.8.0: https://github.com/osscontainertools/kaniko/pull/1704
* build(deps): bump busybox from 80e38f9 to d08c8fa: https://github.com/osscontainertools/kaniko/pull/1705
* build(deps): bump dev.gaijin.team/go/exhaustruct/v5 from 5.2.0 to 5.3.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1706
* build(deps): bump github.com/charmbracelet/x/ansi from 0.12.0 to 0.12.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1706
* build(deps): bump github.com/stretchr/objx from 0.8.0 to 0.9.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1706
* build(deps): bump alpine from 3.25.0 to 3.25.1: https://github.com/osscontainertools/kaniko/pull/1723
* build(deps): bump github.com/hashicorp/hcl/v2 from 2.25.0 to 2.26.0: https://github.com/osscontainertools/kaniko/pull/1726
* build(deps): bump github.com/go-git/go-git/v5 from 5.19.4 to 5.19.5: https://github.com/osscontainertools/kaniko/pull/1732
* build(deps): bump github.com/zclconf/go-cty from 1.20.0 to 1.20.1: https://github.com/osscontainertools/kaniko/pull/1732
* build(deps): bump github.com/dlclark/regexp2/v2 from 2.14.0 to 2.15.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1737
* build(deps): bump github.com/grpc-ecosystem/grpc-gateway/v2 from 2.34.0 to 2.35.0: https://github.com/osscontainertools/kaniko/pull/1743
* build(deps): bump step-security/harden-runner from 2.24.0 to 2.24.1: https://github.com/osscontainertools/kaniko/pull/1762
* build(deps): bump github.com/go-delve/delve from 1.27.2 to 1.28.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1763
* build(deps): bump github.com/go-viper/mapstructure/v2 from 2.5.0 to 2.6.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1763
* build(deps): bump github.com/nunnatsa/ginkgolinter from 0.24.0 to 0.25.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1763
* build(deps): bump github.com/osscontainertools/docker-credential-acr from 1.0.3 to 1.0.4: https://github.com/osscontainertools/kaniko/pull/1767
* build(deps): bump github.com/securego/gosec/v2 from 2.30.0 to 2.31.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1775
* build(deps): bump github.com/sourcegraph/go-diff from 0.11.0 to 0.12.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1775
* build(deps): bump github.com/spf13/cast from 1.10.0 to 1.11.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1775
* build(deps): bump google.golang.org/genproto/googleapis/rpc from 0.0.0-20261110000943-09e21b237f2c to 0.0.0-20261214173527-5f09e1c32006 in /tools: https://github.com/osscontainertools/kaniko/pull/1775

### Fork Related
* update the integration versions in the README: https://github.com/osscontainertools/kaniko/pull/1643
* dependabot config: https://github.com/osscontainertools/kaniko/pull/1714 https://github.com/osscontainertools/kaniko/pull/1730
* local git server for integration tests: https://github.com/osscontainertools/kaniko/pull/1716
* test improvements: https://github.com/osscontainertools/kaniko/pull/1727
* agent skills for feature flags, golden tests and PR checks: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1744
* build the OSS Scanner from the repo: https://github.com/osscontainertools/kaniko/pull/1770


# v1.29.3 Release 2026-12-06

## Community Update
@Arakos made their first contribution in https://github.com/osscontainertools/kaniko/pull/1573.

A special shoutout to @gary-wall, who landed 10 changes this release. Most notably `COPY --parents`, `COPY --exclude` and remote `ADD` sources from the warmer cache.

Also many thanks to @bardweasel and @hanbyeol for reporting issues fixed in this release.

We maintain kaniko integrations for GitLab CI and GitHub Actions.

[GitLab components](https://gitlab.com/explore/catalog/osscontainertools/components/kaniko):
* `build` and `build-multiarch`, with one native runner per architecture
* `bake` and `bake-multiarch` for several images from one bakefile
* cosign signatures, keyless on gitlab.com, and signed SBOMs
* SLSA provenance
* build traces to Firn

[GitHub action](https://github.com/marketplace/actions/kaniko-oss-container-tools):
* single and multi-arch images, emulated or with one runner per platform
* `bake` for several images from one bakefile
* cosign signatures, keyless or with a key, and signed SBOMs
* SLSA provenance
* build traces to Firn

[Firn](https://firnlayers.com) is our build telemetry service for kaniko. It automatically finds problems in your builds and suggests fixes. You can use it for free.

## What's Changed
### Bugfixes
* `FF_KANIKO_REJECT_FORWARD_STAGE_REFS=false` with `--target`, `COPY --from` a later stage pulls a registry image of the same name: https://github.com/osscontainertools/kaniko/pull/1567
* `FF_KANIKO_REGISTRY_MAP_PATH_PREFIX=false` a mirror like `artifactory.example.com/hub.docker.com` is never used: by @Arakos in https://github.com/osscontainertools/kaniko/pull/1573
* `FF_KANIKO_ADD_RESOLVE_ONCE=false` `ADD` with a wildcard copies the wrong files when a matched name contains `$` or `[`: https://github.com/osscontainertools/kaniko/pull/1558
* `FF_KANIKO_STRICT_WHITEOUTS=false` `COPY --from=<image>` and `RUN --mount=from=<image>` see files the image deleted: https://github.com/osscontainertools/kaniko/pull/1564
* `FF_KANIKO_LITERAL_PATH_PREFIX=false` the `.dockerignore` is ignored when the build context is `/` or its path contains `[`: https://github.com/osscontainertools/kaniko/pull/1565
* a `--build-arg` value with quotes fails `FROM` with `could not parse reference`: https://github.com/osscontainertools/kaniko/pull/1542
* `COPY --chmod` and `ADD --chmod` subtract the umask on parent directories they create: https://github.com/osscontainertools/kaniko/pull/1629
* a `RUN` that leaves a symlink pointing to itself fails the build: https://github.com/osscontainertools/kaniko/pull/1628

### Standardization
* `FF_KANIKO_SKIP_UNSET_BUILD_ARGS=false` `--build-arg NAME` keeps the `ARG` default when `NAME` is not set in the environment: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1551
* `FF_KANIKO_COPY_EXCLUDE=false` support `COPY --exclude` and `ADD --exclude`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1562
* `FF_KANIKO_MAINTAINER=false` support the `MAINTAINER` instruction: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1572
* `FF_KANIKO_GLOBAL_BUILD_ARGS=false` `FROM` keeps empty `--build-arg` values and values containing `=`: https://github.com/osscontainertools/kaniko/pull/1561
* `FF_KANIKO_FROM_LEX_ONCE=false` `FROM` uses a `--build-arg` value as is, without interpreting quotes: https://github.com/osscontainertools/kaniko/pull/1542
* `FF_KANIKO_FROM_PLATFORM=false` support `FROM --platform`: https://github.com/osscontainertools/kaniko/pull/1559
* `FF_KANIKO_COPY_PARENTS=false` support `COPY --parents`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1566 https://github.com/osscontainertools/kaniko/pull/1624
* `FF_KANIKO_SNAPSHOT_VOLUMES=false` keep files written below a `VOLUME` in the image: https://github.com/osscontainertools/kaniko/pull/1625

### Caching
* `FF_KANIKO_WARMER_EXECUTOR_PARITY=false` warmer also caches the images of `ONBUILD` and `RUN --mount=from=<image>`: https://github.com/osscontainertools/kaniko/pull/1545
* `FF_KANIKO_CACHE_ADD_SOURCES=false` warmer caches `ADD --checksum` downloads for the executor: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1462
* `FF_KANIKO_IGNORE_CACHE_DIR=false` a `--cache-dir` that is not a mount is kept between stages: https://github.com/osscontainertools/kaniko/pull/1543
* `FF_KANIKO_COPY_FROM_SKIP_DOCKERIGNORE=false` `COPY --from` serves a stale cached layer when the `.dockerignore` is an allowlist: https://github.com/osscontainertools/kaniko/pull/1631

### Performance
* `FF_KANIKO_FAST_SECUREJOIN=false` faster `SecureJoin` during layer extraction: https://github.com/osscontainertools/kaniko/pull/1285
* `FF_KANIKO_NEW_RUN_DELETES=false` faster first `RUN` of a stage with `--use-new-run`: https://github.com/osscontainertools/kaniko/pull/1591
* `FF_KANIKO_SHALLOW_SUBMODULES=false` `--git=depth` also applies to submodules: https://github.com/osscontainertools/kaniko/pull/1627
* `--image-format` no longer uploads base layers again on push: https://github.com/osscontainertools/kaniko/pull/1626

### Usability
* warmer `--target` caches only the images that target needs: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1550
* hint when `COPY` writes files identical to the ones already there: https://github.com/osscontainertools/kaniko/pull/1622
* hint that apk keeps packages only in `/etc/apk/cache`: https://github.com/osscontainertools/kaniko/pull/1621
* hint when `WORKDIR` lies inside a mount or `--ignore-path`: https://github.com/osscontainertools/kaniko/pull/1621

### Bake
* bake `variable` blocks: https://github.com/osscontainertools/kaniko/pull/1616
* bake functions like `lower` and `replace`: https://github.com/osscontainertools/kaniko/pull/1618
* bake `group` blocks: https://github.com/osscontainertools/kaniko/pull/1620
* bake rejects a matrix instance named like another block: https://github.com/osscontainertools/kaniko/pull/1619

### Telemetry
* report file, CPU, memory and registry traffic counters on spans: by @tran4774 in https://github.com/osscontainertools/kaniko/pull/1617 https://github.com/osscontainertools/kaniko/pull/1623

### Packaging
* kaniko images build only from digest-pinned bases and checksummed downloads: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1540

### Maintenance
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.48.0 to 1.49.0: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.33.21 to 1.33.26: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584 https://github.com/osscontainertools/kaniko/pull/1580
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.5.11 to 0.6.2: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1580
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.116.0 to 1.117.1: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/docker/cli from 29.10.0+incompatible to 29.10.1+incompatible: https://github.com/osscontainertools/kaniko/pull/1546
* build(deps): bump cloud.google.com/go/auth from 0.24.4 to 0.24.5: https://github.com/osscontainertools/kaniko/pull/1546
* build(deps): bump github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream from 1.7.27 to 1.7.29: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571
* build(deps): bump github.com/aws/aws-sdk-go-v2/credentials from 1.21.3 to 1.21.7: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds from 1.20.9 to 1.20.12: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/configsources from 1.5.12 to 1.5.15: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 from 2.8.12 to 2.8.15: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/v4a from 1.5.12 to 1.5.15: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecr from 1.69.0 to 1.70.1: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1578
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecrpublic from 1.47.12 to 1.48.1: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1577
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding from 1.13.25 to 1.13.27: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/checksum from 1.11.13 to 1.11.16: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/presigned-url from 1.14.12 to 1.14.15: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/s3shared from 1.20.12 to 1.20.15: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/signin from 1.14.0 to 1.14.3: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sso from 1.39.5 to 1.39.8: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ssooidc from 1.44.5 to 1.44.8: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sts from 1.53.0 to 1.54.0: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1571 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/aws/smithy-go from 1.28.9 to 1.28.13: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1552 https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/moby/sys/user from 0.5.0 to 0.5.1: https://github.com/osscontainertools/kaniko/pull/1546
* build(deps): bump google.golang.org/api from 0.316.0 to 0.317.0: https://github.com/osscontainertools/kaniko/pull/1546
* build(deps): bump google.golang.org/genproto/googleapis/rpc from 0.0.0-20261104224025-d1e00e9f33ab to 0.0.0-20261202194610-22e8acf14972: https://github.com/osscontainertools/kaniko/pull/1546 https://github.com/osscontainertools/kaniko/pull/1590 https://github.com/osscontainertools/kaniko/pull/1599
* build(deps): bump sigstore/cosign-installer from 4.1.3 to 4.1.4: https://github.com/osscontainertools/kaniko/pull/1536
* build(deps): bump golang: https://github.com/osscontainertools/kaniko/pull/1534 https://github.com/osscontainertools/kaniko/pull/1553 https://github.com/osscontainertools/kaniko/pull/1574
* build(deps): bump github.com/ulikunitz/xz from 0.5.17 to 0.5.18: https://github.com/osscontainertools/kaniko/pull/1571
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.8.3 to 1.8.4: https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/go-git/go-git/v5 from 5.19.3 to 5.19.4: https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/googleapis/enterprise-certificate-proxy from 0.3.25 to 0.3.26: https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/pjbgf/sha1cd from 0.7.0 to 0.8.0: https://github.com/osscontainertools/kaniko/pull/1584
* build(deps): bump github.com/golang-jwt/jwt/v5 from 5.3.1 to 5.4.0: https://github.com/osscontainertools/kaniko/pull/1581
* build(deps): bump step-security/harden-runner from 2.23.0 to 2.24.0: https://github.com/osscontainertools/kaniko/pull/1588
* build(deps): bump github.com/gobwas/glob from 0.2.3 to 1.1.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1585 https://github.com/osscontainertools/kaniko/pull/1614
* build(deps): bump github.com/OpenPeeDeeP/depguard/v2 from 2.2.1 to 2.3.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1585
* build(deps): bump github.com/ghostiam/protogetter from 1.0.1 to 1.0.2 in /tools: https://github.com/osscontainertools/kaniko/pull/1585
* build(deps): bump github.com/manuelarte/funcorder from 0.6.0 to 0.6.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1585
* build(deps): bump github.com/moby/sys/mountinfo from 0.7.3 to 0.7.4 in /tools: https://github.com/osscontainertools/kaniko/pull/1585
* build(deps): bump github.com/containerd/containerd/v2 from 2.4.2 to 2.4.3 in /tools: https://github.com/osscontainertools/kaniko/pull/1589
* build(deps): bump github.com/GoogleCloudPlatform/docker-credential-gcr/v2 from 2.2.2 to 2.2.3: https://github.com/osscontainertools/kaniko/pull/1590
* build(deps): bump github.com/googleapis/gax-go/v2 from 2.27.0 to 2.27.1: https://github.com/osscontainertools/kaniko/pull/1590
* build(deps): bump google.golang.org/genproto/googleapis/api from 0.0.0-20261110000943-09e21b237f2c to 0.0.0-20261202194610-22e8acf14972: https://github.com/osscontainertools/kaniko/pull/1590 https://github.com/osscontainertools/kaniko/pull/1599
* build(deps): bump go.opentelemetry.io/otel from 1.47.0 to 1.48.0: https://github.com/osscontainertools/kaniko/pull/1599 https://github.com/osscontainertools/kaniko/pull/1614
* build(deps): bump go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp from 1.47.0 to 1.48.0: https://github.com/osscontainertools/kaniko/pull/1599
* build(deps): bump go.opentelemetry.io/otel/sdk from 1.47.0 to 1.48.0: https://github.com/osscontainertools/kaniko/pull/1599
* build(deps): bump go.opentelemetry.io/otel/trace from 1.47.0 to 1.48.0: https://github.com/osscontainertools/kaniko/pull/1599
* build(deps): bump alpine from 3.24.4 to 3.25.0: https://github.com/osscontainertools/kaniko/pull/1598
* build(deps): bump github.com/breml/errchkjson from 0.4.2 to 0.5.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1614
* build(deps): bump github.com/charmbracelet/x/ansi from 0.11.10 to 0.12.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1614
* build(deps): bump github.com/dlclark/regexp2/v2 from 2.13.2 to 2.14.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1614
* build(deps): bump github.com/ldez/usetesting from 0.5.0 to 0.5.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1614
* build(deps): bump github.com/nishanths/exhaustive from 0.17.1 to 0.18.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1614
* build(deps): bump github.com/nishanths/predeclared from 0.3.1 to 0.4.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1614
* build(deps): bump github.com/sourcegraph/go-diff from 0.10.0 to 0.11.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1614
* build(deps): bump github.com/spf13/afero from 1.15.0 to 1.16.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1614
* build(deps): bump github.com/osscontainertools/docker-credential-acr from 1.0.2 to 1.0.3: https://github.com/osscontainertools/kaniko/pull/1633
* build(deps): bump golang.org/x/crypto from 0.59.0 to 0.60.0: https://github.com/osscontainertools/kaniko/pull/1633
* build(deps): bump go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp from 0.72.0 to 0.73.0: https://github.com/osscontainertools/kaniko/pull/1636 https://github.com/osscontainertools/kaniko/pull/1635

### Fork Related
* update docs: https://github.com/osscontainertools/kaniko/pull/1532 https://github.com/osscontainertools/kaniko/pull/1556 https://github.com/osscontainertools/kaniko/pull/1615 https://github.com/osscontainertools/kaniko/pull/1630
* carry the base image env on the stage: https://github.com/osscontainertools/kaniko/pull/1586
* group all tool bumps: https://github.com/osscontainertools/kaniko/pull/1613
* lower the go directive to 1.26.8: https://github.com/osscontainertools/kaniko/pull/1632
* test improvements: https://github.com/osscontainertools/kaniko/pull/1637 https://github.com/osscontainertools/kaniko/pull/1638
* warmer tests for `RUN --mount=from=<image>`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1547

### Refactorings
* share url and registry logic between warmer and executor: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1436 https://github.com/osscontainertools/kaniko/pull/1549
* share `ADD` and `COPY` source resolution: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1555


# v1.29.2 Release 2026-11-22

## Update Notice
> ⚠️ With `--image-fs-extract-retry` set, kaniko downloads each base image completely into its local store before extracting it, instead of streaming its layers. Builds on large base images take longer and use more disk. To keep streaming, drop `--image-fs-extract-retry` and set `FF_KANIKO_RESUME_BLOB_DOWNLOADS=true`, which continues a dropped layer download. Without `FF_KANIKO_SHARED_BASE_CACHE`, kaniko ignores `--image-fs-extract-retry`.

## Community Update
@ehfd made their first contribution in https://github.com/osscontainertools/kaniko/pull/1463. @ehfd builds on large images and suggested many optimizations around pulling base images or skipping the pull altogether.

If you also run non-standard workloads, please [tell us](https://github.com/osscontainertools/kaniko/issues/new/choose) or write to hello@osscontainertools.org so we can optimize kaniko for your use case too.

## What's Changed
### Security
* go stdlib v1.27.3: CVE-2026-97054
* golang.org/x/crypto v0.58.0: GO-2026-5932
* `FF_KANIKO_VERIFY_LAYER_DIGEST=true` verify layer digests on extraction: https://github.com/osscontainertools/kaniko/pull/1495

### Bugfixes
* `USER` fails on a variable modifier in the group: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1407
* `FF_KANIKO_RUN_MOUNT_BIND_RESOLVE_SYMLINK=false` `RUN` bind mount of a symlink source mounts the link: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1408
* `FF_KANIKO_PROBE_CREDENTIALS=false` `DOCKER_AUTH_CONFIG` shadows the gitlab job token: https://github.com/osscontainertools/kaniko/pull/1396
* `FF_KANIKO_GLOB_CHAR_PATHS=false` `COPY --from` of a directory with glob characters in its name copies nothing: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1425
* `FF_KANIKO_RESUME_BLOB_DOWNLOADS=false` a dropped connection during a layer download fails the build: https://github.com/osscontainertools/kaniko/pull/1478

### Standardization
* `FF_KANIKO_FROM_PREDEFINED_ARGS=false` resolve `TARGETARCH` in `FROM`: https://github.com/osscontainertools/kaniko/pull/1400
* `FF_KANIKO_ALIGN_HISTORY=false` align image history with layers: https://github.com/osscontainertools/kaniko/pull/1469

### Performance
* `FF_KANIKO_PARALLEL_GUNZIP=false` decompress base layers ahead of extraction: https://github.com/osscontainertools/kaniko/pull/1377
* warmer fetches each base once: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1432
* skip storing a base that the push mounts: by @ehfd in https://github.com/osscontainertools/kaniko/pull/1463
* a full cache hit skips downloading a shared base: https://github.com/osscontainertools/kaniko/pull/1479
* `FF_KANIKO_REPRODUCIBLE_SKIP_BASE_REWRITE=false` `--reproducible` rewrites only the layers above the base: https://github.com/osscontainertools/kaniko/pull/1470

### Usability
* `FF_KANIKO_WARMER_FAIL_ON_ERROR=false` warmer fails when any base fails to warm: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1433

### Bake
* `bake --print` shows the resolved targets: https://github.com/osscontainertools/kaniko/pull/1392
* `warmer bake` warms the bases of every target: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1399
* `executor bake` rejects more than one target: https://github.com/osscontainertools/kaniko/pull/1417
* `bake` builds a repeated target twice: https://github.com/osscontainertools/kaniko/pull/1419
* bakefile errors suggest the misspelled key: https://github.com/osscontainertools/kaniko/pull/1421
* bake per-target `build_arg`: https://github.com/osscontainertools/kaniko/pull/1420
* bake resolves `context` and `dockerfile` from the working directory: https://github.com/osscontainertools/kaniko/pull/1418

### Packaging
* `slim-fips` image: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1402
* build the kaniko images with SLSA L3: https://github.com/osscontainertools/kaniko/pull/1431 https://github.com/osscontainertools/kaniko/pull/1477 https://github.com/osscontainertools/kaniko/pull/1481

### Maintenance
* build(deps): bump golang.org/x/oauth2 from 0.37.0 to 0.38.0: https://github.com/osscontainertools/kaniko/pull/1389
* build(deps): bump golang.org/x/sys from 0.49.0 to 0.50.0: https://github.com/osscontainertools/kaniko/pull/1390
* build(deps): bump golang.org/x/sync from 0.24.0 to 0.25.0: https://github.com/osscontainertools/kaniko/pull/1391
* build(deps): bump github.com/klauspost/compress from 1.20.3 to 1.20.5: https://github.com/osscontainertools/kaniko/pull/1388 https://github.com/osscontainertools/kaniko/pull/1468
* build(deps): bump golang from 1.27.3 to 1.27.4: https://github.com/osscontainertools/kaniko/pull/1397 https://github.com/osscontainertools/kaniko/pull/1403 https://github.com/osscontainertools/kaniko/pull/1434 https://github.com/osscontainertools/kaniko/pull/1447
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.33.16 to 1.33.21: https://github.com/osscontainertools/kaniko/pull/1398 https://github.com/osscontainertools/kaniko/pull/1442 https://github.com/osscontainertools/kaniko/pull/1461 https://github.com/osscontainertools/kaniko/pull/1468
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.5.5 to 0.5.11: https://github.com/osscontainertools/kaniko/pull/1398 https://github.com/osscontainertools/kaniko/pull/1442 https://github.com/osscontainertools/kaniko/pull/1461 https://github.com/osscontainertools/kaniko/pull/1468
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.114.9 to 1.116.0: https://github.com/osscontainertools/kaniko/pull/1398 https://github.com/osscontainertools/kaniko/pull/1442 https://github.com/osscontainertools/kaniko/pull/1461
* build(deps): bump github.com/docker/docker-credential-helpers from 0.9.12 to 0.9.13: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump cloud.google.com/go/auth from 0.24.3 to 0.24.4: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream from 1.7.26 to 1.7.27: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/credentials from 1.20.16 to 1.21.3: https://github.com/osscontainertools/kaniko/pull/1398 https://github.com/osscontainertools/kaniko/pull/1442 https://github.com/osscontainertools/kaniko/pull/1461 https://github.com/osscontainertools/kaniko/pull/1468
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds from 1.20.8 to 1.20.9: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/configsources from 1.5.11 to 1.5.12: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 from 2.8.11 to 2.8.12: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/v4a from 1.5.11 to 1.5.12: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecr from 1.67.5 to 1.69.0: https://github.com/osscontainertools/kaniko/pull/1398 https://github.com/osscontainertools/kaniko/pull/1441 https://github.com/osscontainertools/kaniko/pull/1454
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecrpublic from 1.47.11 to 1.47.12: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding from 1.13.24 to 1.13.25: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/checksum from 1.11.12 to 1.11.13: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/presigned-url from 1.14.11 to 1.14.12: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/s3shared from 1.20.11 to 1.20.12: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/signin from 1.12.4 to 1.14.0: https://github.com/osscontainertools/kaniko/pull/1398 https://github.com/osscontainertools/kaniko/pull/1461
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sso from 1.39.4 to 1.39.5: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ssooidc from 1.44.4 to 1.44.5: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sts from 1.51.9 to 1.53.0: https://github.com/osscontainertools/kaniko/pull/1398 https://github.com/osscontainertools/kaniko/pull/1468
* build(deps): bump github.com/aws/smithy-go from 1.28.8 to 1.28.9: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.47.8 to 1.48.0: https://github.com/osscontainertools/kaniko/pull/1398
* build(deps): bump golang.org/x/text from 0.43.0 to 0.44.0: https://github.com/osscontainertools/kaniko/pull/1395
* build(deps): bump google.golang.org/api from 0.311.0 to 0.316.0: https://github.com/osscontainertools/kaniko/pull/1406 https://github.com/osscontainertools/kaniko/pull/1415 https://github.com/osscontainertools/kaniko/pull/1426 https://github.com/osscontainertools/kaniko/pull/1455
* build(deps): bump google.golang.org/genproto/googleapis/rpc from 0.0.0-20261026165753-2ffab32bce7e to 0.0.0-20261104224025-d1e00e9f33ab: https://github.com/osscontainertools/kaniko/pull/1406
* build(deps): bump github.com/moby/buildkit from 0.34.2 to 0.35.1: https://github.com/osscontainertools/kaniko/pull/1404 https://github.com/osscontainertools/kaniko/pull/1468
* build(deps): bump golang.org/x/crypto from 0.58.0 to 0.59.0: https://github.com/osscontainertools/kaniko/pull/1405
* build(deps): bump docker engine from 29.9.2 to 29.9.3: https://github.com/osscontainertools/kaniko/pull/1411
* build(deps): bump AdityaGarg8/remove-unwanted-software from 5 to 5.1: https://github.com/osscontainertools/kaniko/pull/1410
* build(deps): bump anchore/grype from 0.121.0 to 0.121.3: https://github.com/osscontainertools/kaniko/pull/1412
* build(deps): bump mzihlmann/diffoci from 75c35f4 to d2b263e: https://github.com/osscontainertools/kaniko/pull/1414
* build(deps): bump runners from ubuntu-24.04 to ubuntu-26.04: https://github.com/osscontainertools/kaniko/pull/1409 https://github.com/osscontainertools/kaniko/pull/1497
* build(deps): bump github.com/moby/moby/api from 1.56.1 to 1.57.0: https://github.com/osscontainertools/kaniko/pull/1416
* build(deps): bump k3s-io/k3s from v1.37.1+k3s1 to v1.37.2+k3s1: https://github.com/osscontainertools/kaniko/pull/1413
* build(deps): bump github.com/awslabs/amazon-ecr-credential-helper/ecr-login from 0.12.0 to 0.13.0: https://github.com/osscontainertools/kaniko/pull/1440
* build(deps): bump github.com/grpc-ecosystem/grpc-gateway/v2 from 2.33.0 to 2.34.0: https://github.com/osscontainertools/kaniko/pull/1439
* build(deps): bump google.golang.org/genproto/googleapis/api from 0.0.0-20261026165753-2ffab32bce7e to 0.0.0-20261110000943-09e21b237f2c: https://github.com/osscontainertools/kaniko/pull/1439
* build(deps): bump actions/setup-go from 7.0.0 to 7.1.0: https://github.com/osscontainertools/kaniko/pull/1437
* build(deps): bump github.com/docker/cli from 29.9.3 to 29.10.0: https://github.com/osscontainertools/kaniko/pull/1435
* build(deps): bump github.com/sergi/go-diff from 1.4.0 to 1.4.5: https://github.com/osscontainertools/kaniko/pull/1442
* build(deps): bump github.com/Microsoft/hcsshim from 0.15.0-rc.4 to 0.15.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1448
* build(deps): bump github.com/timonwong/loggercheck from 0.13.0 to 0.13.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1449
* build(deps): bump github.com/containerd/containerd/v2 from 2.4.1 to 2.4.2 in /tools: https://github.com/osscontainertools/kaniko/pull/1450
* build(deps): bump step-security/harden-runner from 2.22.4 to 2.23.0: https://github.com/osscontainertools/kaniko/pull/1451
* build(deps): bump github.com/derekparker/trie/v3 from 3.2.0 to 3.2.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1453
* build(deps): bump golang.org/x/net from 0.62.0 to 0.63.0: https://github.com/osscontainertools/kaniko/pull/1456
* build(deps): bump codeberg.org/polyfloyd/go-errorlint from 1.9.0 to 1.9.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1458
* build(deps): bump github.com/dlclark/regexp2/v2 from 2.2.1 to 2.13.2 in /tools: https://github.com/osscontainertools/kaniko/pull/1457 https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/mattn/go-runewidth from 0.0.24 to 0.0.31 in /tools: https://github.com/osscontainertools/kaniko/pull/1459
* build(deps): bump golang.org/x/sys from 0.49.0 to 0.50.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1460
* build(deps): bump github.com/mattn/go-isatty from 0.0.22 to 0.0.24 in /tools: https://github.com/osscontainertools/kaniko/pull/1467
* build(deps): bump go.yaml.in/yaml/v3 from 3.0.5 to 3.0.6 in /tools: https://github.com/osscontainertools/kaniko/pull/1465
* build(deps): bump github.com/gofrs/flock from 0.13.1 to 0.13.2 in /tools: https://github.com/osscontainertools/kaniko/pull/1464
* build(deps): bump github.com/moby/sys/mountinfo from 0.7.2 to 0.7.3 in /tools: https://github.com/osscontainertools/kaniko/pull/1466
* build(deps): bump github.com/nishanths/predeclared from 0.3.0 to 0.3.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1472
* build(deps): bump github.com/GoogleCloudPlatform/docker-credential-gcr/v2 from 2.2.1 to 2.2.2: https://github.com/osscontainertools/kaniko/pull/1473
* build(deps): bump go.opentelemetry.io/auto/sdk from 1.2.1 to 1.2.2: https://github.com/osscontainertools/kaniko/pull/1473
* build(deps): bump github.com/charmbracelet/x/ansi from 0.11.8 to 0.11.10 in /tools: https://github.com/osscontainertools/kaniko/pull/1476
* build(deps): bump github.com/magiconair/properties from 1.8.6 to 1.18.13 in /tools: https://github.com/osscontainertools/kaniko/pull/1474
* build(deps): bump go toolchain from 1.27.3 to 1.27.4: https://github.com/osscontainertools/kaniko/pull/1485
* build(deps): bump github.com/spf13/cast from 1.5.0 to 1.10.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1487
* build(deps): bump golang.org/x/tools from 0.52.1-0.20261106145633-d407941a339a to 0.53.0: https://github.com/osscontainertools/kaniko/pull/1489
* build(deps): bump golang.org/x/tools from 0.52.0 to 0.53.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1488
* build(deps): bump github.com/subosito/gotenv from 1.4.1 to 1.6.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1486
* build(deps): bump github.com/osscontainertools/docker-credential-acr from 1.0.1 to 1.0.2: https://github.com/osscontainertools/kaniko/pull/1491
* build(deps): bump github.com/spf13/viper from 1.12.0 to 1.21.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1493
* build(deps): bump github.com/zclconf/go-cty from 1.19.0 to 1.20.0: https://github.com/osscontainertools/kaniko/pull/1490
* build(deps): bump github.com/daixiang0/gci from 0.13.7 to 0.14.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1496
* build(deps): bump google.golang.org/grpc from 1.84.0 to 1.85.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1494
* build(deps): bump github.com/spf13/pflag from 1.0.10 to 1.1.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1492
* build(deps): bump github.com/raeperd/recvcheck from 0.3.1 to 0.3.2 in /tools: https://github.com/osscontainertools/kaniko/pull/1499 https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump go.uber.org/zap from 1.27.0 to 1.28.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/nishanths/exhaustive from 0.15.0 to 0.17.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/stretchr/objx from 0.5.3 to 0.8.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump charm.land/lipgloss/v2 from 2.0.6 to 2.1.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/prometheus/client_golang from 1.24.1 to 1.25.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/securego/gosec/v2 from 2.29.0 to 2.30.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/breml/errchkjson from 0.4.1 to 0.4.2 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/urfave/cli/v3 from 3.11.0 to 3.14.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump go.uber.org/multierr from 1.10.0 to 1.11.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump go.opentelemetry.io/auto/sdk from 1.2.1 to 1.2.2 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/golangci/golines from 0.16.0 to 0.16.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/klauspost/compress from 1.20.0 to 1.20.5 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump dev.gaijin.team/go/golib from 0.8.1 to 0.9.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/docker/cli from 29.7.2 to 29.10.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/xo/terminfo from 1.0.0 to 1.3.1 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/prometheus/client_model from 0.6.2 to 0.6.3 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump golang.org/x/arch from 0.28.0 to 0.33.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/ldez/structtags from 0.6.1 to 0.6.2 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/prometheus/common from 0.70.1 to 0.74.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/containerd/ttrpc from 1.2.9 to 1.2.10 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp from 0.71.0 to 0.72.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/docker/docker-credential-helpers from 0.9.3 to 0.9.13 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/sourcegraph/go-diff from 0.9.0 to 0.10.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/moby/sys/user from 0.4.1 to 0.5.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/prometheus/procfs from 0.21.1 to 0.23.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529
* build(deps): bump github.com/sagikazarmark/locafero from 0.11.0 to 0.12.0 in /tools: https://github.com/osscontainertools/kaniko/pull/1529

### Fork Related
* test and build tooling: https://github.com/osscontainertools/kaniko/pull/1422 https://github.com/osscontainertools/kaniko/pull/1429 https://github.com/osscontainertools/kaniko/pull/1424 https://github.com/osscontainertools/kaniko/pull/1423
* ci improvements: https://github.com/osscontainertools/kaniko/pull/1444
* warmer resolves base images with the executor's Dockerfile parser: https://github.com/osscontainertools/kaniko/pull/1401
* update docs: https://github.com/osscontainertools/kaniko/pull/1430 https://github.com/osscontainertools/kaniko/pull/1445
* 🔗 fix the acr `credsStore` example: by @8none1 in https://github.com/osscontainertools/kaniko/pull/1443
* security contact email: https://github.com/osscontainertools/kaniko/pull/1446
* devcontainer support: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1428
* dependabot config: https://github.com/osscontainertools/kaniko/pull/1501 https://github.com/osscontainertools/kaniko/pull/1528


# v1.29.1 Release 2026-11-08

## Community Update
@mvdberge made their first contribution in https://github.com/osscontainertools/kaniko/pull/1316. They traced unreadable `node_modules` entries in a real image to spurious whiteouts that every release since v1.27.0 writes into later stages, and mapped the cached-layer variant fixed in https://github.com/osscontainertools/kaniko/pull/1383.

@tran4774 made their first contribution in https://github.com/osscontainertools/kaniko/pull/1251. They put substantial work into making kaniko faster, from build metrics to cached file hashes. Parallel snapshot hashing behind `FF_KANIKO_PARALLEL_HASH` is the first piece to land.

A special shoutout to @gary-wall, who landed 13 changes this release. Most notably cross-stage bind mounts and `--cache-from`/`--cache-to` separation.

## What's Changed
### Security
* golang.org/x/net v0.61.0: CVE-2026-78661 CVE-2026-97045
* 🔗 `FF_KANIKO_CONFINE_HARDLINK_TARGET=true` block hardlinks into the kaniko directory: by @stevebeattie in https://github.com/osscontainertools/kaniko/pull/1367
* skip mount relocation into ignored paths: https://github.com/osscontainertools/kaniko/pull/1370

### Bugfixes
* a later stage whites out the files of an earlier stage: by @mvdberge in https://github.com/osscontainertools/kaniko/pull/1316
* cross-stage `COPY` ignores an `ENV` shadowing an `ARG`: by @Dodothereal in https://github.com/osscontainertools/kaniko/pull/1323
* `RUN --mount` deletes output next to the mount: https://github.com/osscontainertools/kaniko/pull/1336
* `ADD` to a relative destination without `WORKDIR` leaves the layer empty: https://github.com/osscontainertools/kaniko/pull/1339
* `bake --dryrun` deletes the filesystem between targets: https://github.com/osscontainertools/kaniko/pull/1364
* `--reproducible` keeps build-time mtimes of a local base stage: https://github.com/osscontainertools/kaniko/pull/1368
* `COPY --from` ignores predefined and inherited `ARG`s: https://github.com/osscontainertools/kaniko/pull/1376

### Standardization
* `FF_KANIKO_LOCAL_UNPACK_REQUIRES_TAR=false` `ADD` copies a non-tar archive as is: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1330
* `FF_KANIKO_ADD_CHOWN_TAR=false` honour `ADD --chown` on extracted archives: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1333
* `FF_KANIKO_RUN_MOUNT_TMPFS=false` support `RUN --mount=type=tmpfs`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1315
* `FF_KANIKO_ADD_FOLLOW_SYMLINK=false` `ADD <url>` follows a destination symlink: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1338 https://github.com/osscontainertools/kaniko/pull/1340
* `FF_KANIKO_RUN_MOUNT_BIND_RELATIVE=false` resolve relative bind mounts against `WORKDIR`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1337
* `FF_KANIKO_RUN_CROSS_STAGE_BIND_MOUNT=false` support `RUN --mount=type=bind,from`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1280
* reject variables in `COPY --from`: https://github.com/osscontainertools/kaniko/pull/1378

### Caching
* `FF_KANIKO_CACHE_COPY_FROM=false` warmer caches `COPY --from=<image>`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1334
* `FF_KANIKO_SNAPSHOT_TRACK_CACHED_LAYERS=false` stop storing cached files twice: https://github.com/osscontainertools/kaniko/pull/1383

### Performance
* reuse pooled copy buffers: https://github.com/osscontainertools/kaniko/pull/1313 https://github.com/osscontainertools/kaniko/pull/1314
* `FF_KANIKO_PARALLEL_HASH=false` hash snapshot files in parallel: by @tran4774 in https://github.com/osscontainertools/kaniko/pull/1251

### Usability
* `--cache-from` and `--cache-to`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1346
* bake per-target `cache_from` and `cache_to`: https://github.com/osscontainertools/kaniko/pull/1350
* `--require-digest` rejects unpinned bases: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1362
* bake per-target `context` and `dockerfile`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1345
* `--require-add-checksum` rejects remote `ADD` without `--checksum`: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1375

### Telemetry
* trace fetching the build context: https://github.com/osscontainertools/kaniko/pull/1343
* background telemetry export: https://github.com/osscontainertools/kaniko/pull/1344

### Packaging
* list every source file in the image SBOMs: https://github.com/osscontainertools/kaniko/pull/1304

### Maintenance
* build(deps): bump golang: https://github.com/osscontainertools/kaniko/pull/1307 https://github.com/osscontainertools/kaniko/pull/1317 https://github.com/osscontainertools/kaniko/pull/1325 https://github.com/osscontainertools/kaniko/pull/1355 https://github.com/osscontainertools/kaniko/pull/1380
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.33.10 to 1.33.16: https://github.com/osscontainertools/kaniko/pull/1308 https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1335 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/credentials from 1.20.10 to 1.20.16: https://github.com/osscontainertools/kaniko/pull/1308 https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1335 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/signin from 1.10.5 to 1.12.4: https://github.com/osscontainertools/kaniko/pull/1308 https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1335 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump google.golang.org/api from 0.308.0 to 0.311.0: https://github.com/osscontainertools/kaniko/pull/1309 https://github.com/osscontainertools/kaniko/pull/1328 https://github.com/osscontainertools/kaniko/pull/1358
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecr from 1.66.6 to 1.67.5: https://github.com/osscontainertools/kaniko/pull/1311 https://github.com/osscontainertools/kaniko/pull/1319 https://github.com/osscontainertools/kaniko/pull/1335 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump google.golang.org/grpc from 1.84.0 to 1.85.0: https://github.com/osscontainertools/kaniko/pull/1312
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.47.4 to 1.47.8: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream from 1.7.24 to 1.7.26: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds from 1.20.4 to 1.20.8: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.4.19 to 0.5.5: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1335 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/configsources from 1.5.7 to 1.5.11: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 from 2.8.7 to 2.8.11: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/v4a from 1.5.7 to 1.5.11: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding from 1.13.22 to 1.13.24: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/checksum from 1.11.8 to 1.11.12: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/presigned-url from 1.14.7 to 1.14.11: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/s3shared from 1.20.7 to 1.20.11: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.114.5 to 1.114.9: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sso from 1.38.5 to 1.39.4: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1335 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ssooidc from 1.43.5 to 1.44.4: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1335 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sts from 1.51.5 to 1.51.9: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/aws/smithy-go from 1.28.6 to 1.28.8: https://github.com/osscontainertools/kaniko/pull/1310 https://github.com/osscontainertools/kaniko/pull/1352
* build(deps): bump step-security/harden-runner from 2.22.2 to 2.22.4: https://github.com/osscontainertools/kaniko/pull/1318 https://github.com/osscontainertools/kaniko/pull/1381
* build(deps): bump github.com/grpc-ecosystem/grpc-gateway/v2 from 2.32.0 to 2.33.0: https://github.com/osscontainertools/kaniko/pull/1321
* build(deps): bump google.golang.org/genproto/googleapis/api from 0.0.0-20261012220534-4341edf3f941 to 0.0.0-20261026165753-2ffab32bce7e: https://github.com/osscontainertools/kaniko/pull/1321
* build(deps): bump github.com/moby/sys/user from 0.4.1 to 0.5.0: https://github.com/osscontainertools/kaniko/pull/1322
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecrpublic from 1.47.6 to 1.47.11: https://github.com/osscontainertools/kaniko/pull/1319 https://github.com/osscontainertools/kaniko/pull/1335 https://github.com/osscontainertools/kaniko/pull/1361 https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump golang.org/x/net from 0.61.0 to 0.62.0: https://github.com/osscontainertools/kaniko/pull/1320
* build(deps): bump busybox: https://github.com/osscontainertools/kaniko/pull/1326 https://github.com/osscontainertools/kaniko/pull/1331
* build(deps): bump cloud.google.com/go/auth from 0.24.1 to 0.24.3: https://github.com/osscontainertools/kaniko/pull/1327 https://github.com/osscontainertools/kaniko/pull/1361
* build(deps): bump cloud.google.com/go/auth/oauth2adapt from 0.3.0 to 0.3.1: https://github.com/osscontainertools/kaniko/pull/1327
* build(deps): bump twuni/docker-registry.helm from v2.2.2 to v3.0.0: https://github.com/osscontainertools/kaniko/pull/1287
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.8.2 to 1.8.3: https://github.com/osscontainertools/kaniko/pull/1347
* build(deps): bump github.com/moby/buildkit from 0.34.1 to 0.34.2: https://github.com/osscontainertools/kaniko/pull/1347
* build(deps): bump github.com/klauspost/cpuid/v2 from 2.4.1 to 2.4.2: https://github.com/osscontainertools/kaniko/pull/1347
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/azcore from 1.23.3 to 1.24.0: https://github.com/osscontainertools/kaniko/pull/1348
* build(deps): bump github.com/docker/cli from 29.9.2 to 29.9.3: https://github.com/osscontainertools/kaniko/pull/1352
* build(deps): bump docker/login-action from 4.7.0 to 4.8.0: https://github.com/osscontainertools/kaniko/pull/1356
* build(deps): bump sigstore/cosign-installer from 4.1.2 to 4.1.3: https://github.com/osscontainertools/kaniko/pull/1356
* build(deps): bump docker/setup-docker-action from 5.6.0 to 5.7.0: https://github.com/osscontainertools/kaniko/pull/1356
* build(deps): bump github.com/googleapis/enterprise-certificate-proxy from 0.3.24 to 0.3.25: https://github.com/osscontainertools/kaniko/pull/1361
* build(deps): bump alpine from 3.24.3 to 3.24.4: https://github.com/osscontainertools/kaniko/pull/1360 https://github.com/osscontainertools/kaniko/pull/1384
* build(deps): bump google.golang.org/genproto/googleapis/rpc from 0.0.0-20261019180522-ce908d29299b to 0.0.0-20261026165753-2ffab32bce7e: https://github.com/osscontainertools/kaniko/pull/1358
* build(deps): bump github.com/osscontainertools/docker-credential-acr from 1.0.0 to 1.0.1: https://github.com/osscontainertools/kaniko/pull/1382
* build(deps): bump github.com/spf13/pflag from 1.0.10 to 1.1.0: https://github.com/osscontainertools/kaniko/pull/1382

### Fork Related
* update docs: https://github.com/osscontainertools/kaniko/pull/1303
* race detector in integration tests: https://github.com/osscontainertools/kaniko/pull/1305 https://github.com/osscontainertools/kaniko/pull/1351 https://github.com/osscontainertools/kaniko/pull/1366
* test improvements: https://github.com/osscontainertools/kaniko/pull/1300 https://github.com/osscontainertools/kaniko/pull/1302 https://github.com/osscontainertools/kaniko/pull/1341 https://github.com/osscontainertools/kaniko/pull/1342
* coderabbit config: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1359
* failing tests check the error message: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1379


# v1.29.0 Release 2026-10-25
## Update Notice
> ⚠️ The `slim` image no longer authenticates to GCR/GAR, ECR and ACR, and drops the `gs://`, `s3://` and azure build contexts, git build contexts and OpenTelemetry export. If you use any of them, switch to `latest`, which is now about the same size as `slim` used to be.

In this Release we activated these feature-flags:
* [FF_KANIKO_ADD_CHECKSUM](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_add_checksum)
* [FF_KANIKO_ADD_UNPACK](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_add_unpack)
* [FF_KANIKO_CACHE_HASH_BLAKE3](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_cache_hash_blake3)
* [FF_KANIKO_CACHE_LOOKAHEAD](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_cache_lookahead)
* [FF_KANIKO_COPY_SKIP_SPECIAL_FILES](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_copy_skip_special_files)
* [FF_KANIKO_CROSS_REPO_MOUNT](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_cross_repo_mount)
* [FF_KANIKO_DEPRECATE_LAYERLESS_CACHE_ENTRIES](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_deprecate_layerless_cache_entries)
* [FF_KANIKO_EXPAND_HEREDOC](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_expand_heredoc)
* [FF_KANIKO_HASH_DIR_FRAMING](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_hash_dir_framing)
* [FF_KANIKO_IMAGE_STAGES](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_image_stages)
* [FF_KANIKO_INFER_CROSS_STAGE_CACHE_KEY](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_infer_cross_stage_cache_key)
* [FF_KANIKO_LAYER_HINTS](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_layer_hints)
* [FF_KANIKO_NATIVE_COPY](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_native_copy)
* [FF_KANIKO_PATH_SCOPED_REGISTRY_AUTH](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_path_scoped_registry_auth)
* [FF_KANIKO_PEEK_ARCHIVE_HEADER](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_peek_archive_header)
* [FF_KANIKO_PLATFORM_CACHE_KEY](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_platform_cache_key)
* [FF_KANIKO_POOL_REGISTRY_CONNECTIONS](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_pool_registry_connections)
* [FF_KANIKO_PRECOMPILE_DOCKERIGNORE](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_precompile_dockerignore)
* [FF_KANIKO_PRESERVE_MOUNTED_SYMLINKS](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_preserve_mounted_symlinks)
* [FF_KANIKO_REPRODUCIBLE_PRESERVE_BASE_LAYERS](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_reproducible_preserve_base_layers)
* [FF_KANIKO_REPRODUCIBLE_PRESERVE_FORMAT](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_reproducible_preserve_format)
* [FF_KANIKO_RESOLVE_CACHE_KEY](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_resolve_cache_key)
* [FF_KANIKO_ROLLING_CACHE_KEY](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_rolling_cache_key)
* [FF_KANIKO_RUN_HONOR_GROUP](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_run_honor_group)
* [FF_KANIKO_SHARED_BASE_CACHE](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_shared_base_cache)
* [FF_KANIKO_SKIP_CACHED_STAGES](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_skip_cached_stages)
* [FF_KANIKO_SKIP_RELABEL_RECOMPRESS](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_skip_relabel_recompress)
* [FF_KANIKO_SKIP_WRITE_WHITEOUTS](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_skip_write_whiteouts)
* [FF_KANIKO_UNPACK_ZSTD](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_unpack_zstd)
* [FF_KANIKO_UNTAR_SKIP_ROOT](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_untar_skip_root)

> ⚠️ Several of these flags change how cache keys are computed. Existing cache entries are invalidated, so the first build after upgrading is a full rebuild that repopulates the cache.

> ⚠️ `--reproducible` now leaves base layers untouched and keeps the requested image format, so the digest of a reproducible build changes once. A reproducible build from an OCI base is now pushed as OCI instead of docker, pass `--image-format=docker` to keep the old format.

`FF_KANIKO_ADD_CHECKSUM` verifies `ADD --checksum`. A wrong checksum used to pass silently and now fails the build, so update it to the digest of the download.

`FF_KANIKO_EXPAND_HEREDOC` expands variables in unquoted `COPY` and `ADD` heredoc bodies. If a body needs a literal `$`, quote the delimiter:
```dockerfile
COPY <<'EOF' /etc/motd
costs $5
EOF
```

`FF_KANIKO_PATH_SCOPED_REGISTRY_AUTH` matches an `auths` entry against the repository namespace, so one entry for `registry.example.com/org-a` covers every repository below it and you can merge your per-repository entries. It is no longer sent to sibling namespaces like `registry.example.com/org-b`, which now need their own entry.

`FF_KANIKO_SHARED_BASE_CACHE` keeps downloaded bases in `/kaniko/bases` after the build, `--cleanup` does not remove them. If you reuse an executor for many builds, clean that directory yourself.

You can roll-back any of those changes by overriding them in the environment ie.
```yaml
job:
  variables:
    FF_KANIKO_PLATFORM_CACHE_KEY: "0"
    FF_KANIKO_CROSS_REPO_MOUNT: "0"
```
Please also notify us by [filing a new issue](https://github.com/osscontainertools/kaniko/issues/new/choose).

We further removed these feature-flags:
* `FF_KANIKO_RUN_MOUNT_BIND`
* `FF_KANIKO_NO_PROPAGATE_ANNOTATIONS`
* `FF_KANIKO_VOLUME_SKIP_MKDIR`
* `FF_KANIKO_PRESERVE_HARDLINKS`
* `FF_KANIKO_BUILDKIT_ARG_ENV_PRECEDENCE`
* `FF_KANIKO_PRESERVE_MOUNTED_PATHS`
* `FF_KANIKO_DEPRECATE_INTER_STAGE_RESTORE`
* `FF_KANIKO_SECUREJOIN_EXTRACTION`
* `FF_KANIKO_WARMER_CACHE_LOCK`
* `FF_KANIKO_CLEAN_KANIKO_DIR`
* `FF_KANIKO_RELATIVE_LINK_TARGETS`
* `FF_KANIKO_OCI_WARMER`
* `FF_KANIKO_IGNORE_CACHED_MANIFEST`

Their behavior is now unconditional, they have no effect and can be removed.

> ⚠️ The warmer only reads and writes the OCI layout now. Tarballs left in a warmer cache from before `v1.28.0` are no longer used, re-run the warmer to populate the cache.

## Community Update
@gary-wall made their first contribution in https://github.com/osscontainertools/kaniko/pull/1205. The warmer now also caches the image index, so builds from a base pinned by index digest work air-gapped.

@gary-wall also joined us as a maintainer, welcome aboard!

Also many thanks to @philou-078 and @hanbyeol for reporting issues fixed in this release.

To get an overview over our feature flags you can check the schedule on https://osscontainertools.org/kaniko/flags/

## What's Changed
### Security
* go stdlib v1.26.9: CVE-2026-111943 (eMudhra)

### Bugfixes
* warmer pulls `scratch` from the registry: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1205
* `FF_KANIKO_ISOLATE_CACHE_PUSH=false` every cache push also writes the build outputs: https://github.com/osscontainertools/kaniko/pull/1223
* warmer leaves nested `ARG` defaults unexpanded: https://github.com/osscontainertools/kaniko/pull/1209
* `FF_KANIKO_WARMER_BUILD_ARGS=false` warmer lets an `ARG` default win over `--build-arg`: https://github.com/osscontainertools/kaniko/pull/1207
* warmer pulls stage references that differ in case: https://github.com/osscontainertools/kaniko/pull/1208
* `FF_KANIKO_WARMER_PREDEFINED_ARGS=false` warmer leaves `TARGETARCH` empty in `FROM`: https://github.com/osscontainertools/kaniko/pull/1210

### Standardization
* `FF_KANIKO_RUN_HEREDOC_SCRIPT=false` run a lone `RUN` heredoc body as the script: https://github.com/osscontainertools/kaniko/pull/1216
* `FF_KANIKO_COPY_KEEP_DEST_OWNER=false` `COPY --chown` keeps the owner of an existing destination directory: https://github.com/osscontainertools/kaniko/pull/1257
* `FF_KANIKO_COPY_SUBDIR_MODE=false` directory `COPY` applies the source mode to existing subdirectories: https://github.com/osscontainertools/kaniko/pull/1259

### Caching
* `FF_KANIKO_CACHE_IMAGE_INDEX=false` warmer caches the image index of index-pinned bases: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1225
* `FF_KANIKO_FORMAT_INDEPENDENT_CACHE_KEY=false` keep `--image-format` out of cache keys: https://github.com/osscontainertools/kaniko/pull/1276

### Performance
* relabel cached layers without downloading them: https://github.com/osscontainertools/kaniko/pull/1275

### Usability
* warmer `--dryrun` prints which bases it would fetch: https://github.com/osscontainertools/kaniko/pull/1206
* graduate feature flags for v1.29.0 release: https://github.com/osscontainertools/kaniko/pull/870 https://github.com/osscontainertools/kaniko/pull/1235
* `--predefined-annotations` sets the OCI source, revision, version and base image annotations: https://github.com/osscontainertools/kaniko/pull/1227
* `--provenance` attaches a SLSA provenance attestation: https://github.com/osscontainertools/kaniko/pull/1230
* `FF_KANIKO_NATIVE_INIT=false` kaniko acts as its own init process: https://github.com/osscontainertools/kaniko/pull/1222

### Telemetry
* trace the push, planning and the `--reproducible` rewrite: https://github.com/osscontainertools/kaniko/pull/1217

### Packaging
* make the kaniko images reproducible: https://github.com/osscontainertools/kaniko/pull/1231
* ship licenses in the images: https://github.com/osscontainertools/kaniko/pull/1247
* ship credential helpers as hardlinks to the executor: https://github.com/osscontainertools/kaniko/pull/1224
* add busybox and tini sources to the SBOM: https://github.com/osscontainertools/kaniko/pull/1246
* reproducible go build of executor and warmer: by @gary-wall in https://github.com/osscontainertools/kaniko/pull/1269
* `slim` image drops the cloud SDKs, go-git and OpenTelemetry: https://github.com/osscontainertools/kaniko/pull/1279 https://github.com/osscontainertools/kaniko/pull/1265

### Maintenance
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecr from 1.66.3 to 1.66.6: https://github.com/osscontainertools/kaniko/pull/1215 https://github.com/osscontainertools/kaniko/pull/1255 https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecrpublic from 1.47.3 to 1.47.6: https://github.com/osscontainertools/kaniko/pull/1215 https://github.com/osscontainertools/kaniko/pull/1255 https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/klauspost/compress from 1.20.1 to 1.20.3: https://github.com/osscontainertools/kaniko/pull/1226
* build(deps): bump github.com/klauspost/cpuid/v2 from 2.4.0 to 2.4.1: https://github.com/osscontainertools/kaniko/pull/1228
* build(deps): bump google.golang.org/api from 0.301.0 to 0.308.0: https://github.com/osscontainertools/kaniko/pull/1229 https://github.com/osscontainertools/kaniko/pull/1245 https://github.com/osscontainertools/kaniko/pull/1256 https://github.com/osscontainertools/kaniko/pull/1264 https://github.com/osscontainertools/kaniko/pull/1283
* build(deps): bump go from 1.26.9 to 1.27.3: https://github.com/osscontainertools/kaniko/pull/1034 https://github.com/osscontainertools/kaniko/pull/1271
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/azidentity from 1.14.1 to 1.15.0: https://github.com/osscontainertools/kaniko/pull/1244
* build(deps): bump github.com/grpc-ecosystem/grpc-gateway/v2 from 2.31.0 to 2.32.0: https://github.com/osscontainertools/kaniko/pull/1243
* build(deps): bump github.com/docker/cli from 29.9.0 to 29.9.2: https://github.com/osscontainertools/kaniko/pull/1242 https://github.com/osscontainertools/kaniko/pull/1255
* build(deps): bump github.com/Microsoft/go-winio from 0.6.3 to 0.6.4: https://github.com/osscontainertools/kaniko/pull/1242
* build(deps): bump github.com/moby/buildkit from 0.34.0 to 0.34.1: https://github.com/osscontainertools/kaniko/pull/1249
* build(deps): bump step-security/harden-runner from 2.22.1 to 2.22.2: https://github.com/osscontainertools/kaniko/pull/1253
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.4.16 to 0.4.19: https://github.com/osscontainertools/kaniko/pull/1255 https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump anchore/grype from 0.111.1 to 0.121.0: https://github.com/osscontainertools/kaniko/pull/1261
* build(deps): bump k3s-io/k3s from v1.36.2+k3s1 to v1.37.1+k3s1: https://github.com/osscontainertools/kaniko/pull/1262 https://github.com/osscontainertools/kaniko/pull/1286
* build(deps): bump docker engine from 29.7.0 to 29.9.2: https://github.com/osscontainertools/kaniko/pull/1260
* build(deps): bump alpine from 3.24.2 to 3.24.3: https://github.com/osscontainertools/kaniko/pull/1270
* build(deps): bump docker/login-action from 4.6.0 to 4.7.0: https://github.com/osscontainertools/kaniko/pull/1272
* build(deps): bump docker/setup-docker-action from 5.5.0 to 5.6.0: https://github.com/osscontainertools/kaniko/pull/1272
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.47.3 to 1.47.4: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.33.9 to 1.33.10: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.114.3 to 1.114.5: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/docker/docker-credential-helpers from 0.9.10 to 0.9.12: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream from 1.7.22 to 1.7.24: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/credentials from 1.20.9 to 1.20.10: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds from 1.20.3 to 1.20.4: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/configsources from 1.5.6 to 1.5.7: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 from 2.8.6 to 2.8.7: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/v4a from 1.5.6 to 1.5.7: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding from 1.13.21 to 1.13.22: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/checksum from 1.11.7 to 1.11.8: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/presigned-url from 1.14.6 to 1.14.7: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/s3shared from 1.20.6 to 1.20.7: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/signin from 1.10.4 to 1.10.5: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sso from 1.38.4 to 1.38.5: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ssooidc from 1.43.4 to 1.43.5: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sts from 1.51.4 to 1.51.5: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/aws/smithy-go from 1.28.5 to 1.28.6: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/googleapis/enterprise-certificate-proxy from 0.3.23 to 0.3.24: https://github.com/osscontainertools/kaniko/pull/1274
* build(deps): bump github.com/ProtonMail/go-crypto from 1.4.1 to 1.5.2: https://github.com/osscontainertools/kaniko/pull/1184
* build(deps): bump github.com/googleapis/gax-go/v2 from 2.26.2 to 2.27.0: https://github.com/osscontainertools/kaniko/pull/1282
* build(deps): bump github.com/dimchansky/utfbom from 1.1.1 to 1.2.0: https://github.com/osscontainertools/kaniko/pull/1281
* build(deps): bump github.com/osscontainertools/docker-credential-acr from 0.9.2 to 1.0.0: https://github.com/osscontainertools/kaniko/pull/1284
* build(deps): bump registry from 2 to 3: https://github.com/osscontainertools/kaniko/pull/1288
* build(deps): bump google/cloud-sdk from 256.0.0-alpine to 590.0.1-alpine: https://github.com/osscontainertools/kaniko/pull/1297
* build(deps): bump ubi from ubi8 8.2 to ubi9 9.8: https://github.com/osscontainertools/kaniko/pull/1295
* build(deps): bump rabbitmq from 3.7.11 to 4.4.0: https://github.com/osscontainertools/kaniko/pull/1296

### Fork Related
* drop unused dependencies and upstream leftovers: https://github.com/osscontainertools/kaniko/pull/1237 https://github.com/osscontainertools/kaniko/pull/1239 https://github.com/osscontainertools/kaniko/pull/1240 https://github.com/osscontainertools/kaniko/pull/1278
* test improvements: https://github.com/osscontainertools/kaniko/pull/1238 https://github.com/osscontainertools/kaniko/pull/1273 https://github.com/osscontainertools/kaniko/pull/1289 https://github.com/osscontainertools/kaniko/pull/1290 https://github.com/osscontainertools/kaniko/pull/1293 https://github.com/osscontainertools/kaniko/pull/1292 https://github.com/osscontainertools/kaniko/pull/1299 https://github.com/osscontainertools/kaniko/pull/1294 https://github.com/osscontainertools/kaniko/pull/1298 https://github.com/osscontainertools/kaniko/pull/1291
* `--dryrun` plan prints `STREAM` for `FROM scratch`: https://github.com/osscontainertools/kaniko/pull/1211
* `KANIKO_NO_PUSH=true` without `--destination` fails flag validation: https://github.com/osscontainertools/kaniko/pull/1232
* disable the dependabot cooldown: https://github.com/osscontainertools/kaniko/pull/1267
* add @gary-wall to maintainers: https://github.com/osscontainertools/kaniko/pull/1277


# v1.28.6 Release 2026-10-11

## Community Update
@donbowman made their first contribution in https://github.com/osscontainertools/kaniko/pull/1136 and brought `linux/arm/v7` to the published images, so kaniko now runs on 32-bit ARM devices.

Also many thanks to @7schroet and @peterlustig78 for reporting issues fixed in this release.

Follow along on https://osscontainertools.org, where we post news and write about how kaniko is built, most recently on why we use feature flags: https://osscontainertools.org/blog/featureflags/

## What's Changed
### Security
* go stdlib v1.26.8: CVE-2026-56857 CVE-2026-56866 CVE-2026-78659 CVE-2026-78660 CVE-2026-78663 CVE-2026-78667 CVE-2026-78669 CVE-2026-94439 CVE-2026-94440 CVE-2026-94448 CVE-2026-97030 CVE-2026-97031 CVE-2026-97032
* golang.org/x/crypto v0.55.0: CVE-2026-56855 CVE-2026-78662
* golang.org/x/net v0.58.0: CVE-2026-78659 CVE-2026-78660 CVE-2026-78663 CVE-2026-78669 CVE-2026-97032
* `FF_KANIKO_CONFINE_COPY_SOURCE=true` block `COPY` and `ADD` from the kaniko directory: https://github.com/osscontainertools/kaniko/pull/1160
* `FF_KANIKO_SCOPED_REGISTRY_CERTIFICATES=true` scope `--registry-certificate` CAs to their registry: https://github.com/osscontainertools/kaniko/pull/1162

### Bugfixes
* a bind-mount over a base image symlink fails with `Resource busy`: https://github.com/osscontainertools/kaniko/pull/1114 https://github.com/osscontainertools/kaniko/pull/1179 https://github.com/osscontainertools/kaniko/pull/1188
* `ADD` from a URL ignores `FF_KANIKO_COPY_AS_ROOT`: https://github.com/osscontainertools/kaniko/pull/1146

### Standardization
* `FF_KANIKO_UNPACK_ZSTD=false` extract zstd archives in `ADD`: https://github.com/osscontainertools/kaniko/pull/1150
* `FF_KANIKO_UNPACK_XZ=false` extract xz archives in `ADD`: https://github.com/osscontainertools/kaniko/pull/1151
* `FF_KANIKO_ADD_UNPACK=false` honour `ADD --unpack`: https://github.com/osscontainertools/kaniko/pull/1148
* `FF_KANIKO_COPY_LINK=false` honour `COPY --link`: https://github.com/osscontainertools/kaniko/pull/1134 https://github.com/osscontainertools/kaniko/pull/1202 https://github.com/osscontainertools/kaniko/pull/1203

### Performance
* mount relabeled cache layers instead of uploading them: https://github.com/osscontainertools/kaniko/pull/1125
* `FF_KANIKO_DEFER_CACHE_PUSH=false` push cache layers in the background: https://github.com/osscontainertools/kaniko/pull/1163
* `FF_KANIKO_PEEK_ARCHIVE_HEADER=false` `ADD` detect compression from the header alone: https://github.com/osscontainertools/kaniko/pull/1171
* `FF_KANIKO_IMAGE_STAGES=false` skip unpacking the rootfs for fully cached stages: https://github.com/osscontainertools/kaniko/pull/1144

### Usability
* `FF_KANIKO_LAYER_HINTS=false` kaniko now hints at common mistakes: https://github.com/osscontainertools/kaniko/pull/1121

### Telemetry
* report the `.dockerignore`: https://github.com/osscontainertools/kaniko/pull/1117
* report `kaniko.cache.eligible`: https://github.com/osscontainertools/kaniko/pull/1147
* `KANIKO_TELEMETRY_OMIT_DOCKERFILE=true` now also redacts `RUN`, `ENV` and `ARG`: https://github.com/osscontainertools/kaniko/pull/1119
* report layer size and digest: https://github.com/osscontainertools/kaniko/pull/1120

### Packaging
* add 32-bit platform support: by @donbowman in https://github.com/osscontainertools/kaniko/pull/1136 https://github.com/osscontainertools/kaniko/pull/1137 https://github.com/osscontainertools/kaniko/pull/1140
* add OCI labels and an SBOM to kaniko images: https://github.com/osscontainertools/kaniko/pull/1169

### Maintenance
* build(deps): bump alpine in /deploy from 3.24.1 to 3.24.2: https://github.com/osscontainertools/kaniko/pull/1115
* build(deps): bump debian in /deploy: https://github.com/osscontainertools/kaniko/pull/1116 https://github.com/osscontainertools/kaniko/pull/1164
* build(deps): bump google.golang.org/api from 0.298.0 to 0.301.0: https://github.com/osscontainertools/kaniko/pull/1124 https://github.com/osscontainertools/kaniko/pull/1156 https://github.com/osscontainertools/kaniko/pull/1194
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.4.7 to 0.4.16: https://github.com/osscontainertools/kaniko/pull/1123 https://github.com/osscontainertools/kaniko/pull/1132 https://github.com/osscontainertools/kaniko/pull/1142 https://github.com/osscontainertools/kaniko/pull/1153 https://github.com/osscontainertools/kaniko/pull/1166 https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.113.1 to 1.114.3: https://github.com/osscontainertools/kaniko/pull/1123 https://github.com/osscontainertools/kaniko/pull/1132 https://github.com/osscontainertools/kaniko/pull/1153 https://github.com/osscontainertools/kaniko/pull/1166 https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.47.0 to 1.47.3: https://github.com/osscontainertools/kaniko/pull/1132 https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.33.5 to 1.33.9: https://github.com/osscontainertools/kaniko/pull/1132 https://github.com/osscontainertools/kaniko/pull/1166 https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump busybox in /deploy: https://github.com/osscontainertools/kaniko/pull/1131
* build(deps): bump github.com/docker/cli from 29.8.1 to 29.9.0: https://github.com/osscontainertools/kaniko/pull/1141 https://github.com/osscontainertools/kaniko/pull/1189
* build(deps): bump go.opentelemetry.io/otel from 1.46.0 to 1.47.0: https://github.com/osscontainertools/kaniko/pull/1155
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.8.1 to 1.8.2: https://github.com/osscontainertools/kaniko/pull/1153
* build(deps): bump github.com/go-git/go-billy/v5 from 5.9.1 to 5.9.2: https://github.com/osscontainertools/kaniko/pull/1153
* build(deps): bump github.com/moby/buildkit from 0.33.0 to 0.34.0: https://github.com/osscontainertools/kaniko/pull/1153 https://github.com/osscontainertools/kaniko/pull/1199
* build(deps): bump github.com/moby/moby/api from 1.56.0 to 1.56.1: https://github.com/osscontainertools/kaniko/pull/1153
* build(deps): bump go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp from 1.46.0 to 1.47.0: https://github.com/osscontainertools/kaniko/pull/1157
* build(deps): bump github.com/go-git/go-git/v5 from 5.19.2 to 5.19.3: https://github.com/osscontainertools/kaniko/pull/1159
* build(deps): bump step-security/harden-runner from 2.21.1 to 2.22.1: https://github.com/osscontainertools/kaniko/pull/1161 https://github.com/osscontainertools/kaniko/pull/1170
* build(deps): bump golang.org/x/sync from 0.23.0 to 0.24.0: https://github.com/osscontainertools/kaniko/pull/1165
* build(deps): bump github.com/klauspost/compress from 1.19.2 to 1.20.1: https://github.com/osscontainertools/kaniko/pull/1168
* build(deps): bump golang.org/x/sys from 0.48.0 to 0.49.0: https://github.com/osscontainertools/kaniko/pull/1167
* build(deps): bump go from 1.26.8 to 1.26.9: https://github.com/osscontainertools/kaniko/pull/1180
* build(deps): bump github.com/grpc-ecosystem/grpc-gateway/v2 from 2.30.0 to 2.31.0: https://github.com/osscontainertools/kaniko/pull/1186
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/azcore from 1.23.2 to 1.23.3: https://github.com/osscontainertools/kaniko/pull/1183
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/internal from 1.12.0 to 1.13.0: https://github.com/osscontainertools/kaniko/pull/1183
* build(deps): bump github.com/aws/smithy-go from 1.28.1 to 1.28.5: https://github.com/osscontainertools/kaniko/pull/1183 https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/cloudflare/circl from 1.6.3 to 1.6.5: https://github.com/osscontainertools/kaniko/pull/1183
* build(deps): bump github.com/google/s2a-go from 0.1.10 to 0.1.11: https://github.com/osscontainertools/kaniko/pull/1183
* build(deps): bump github.com/googleapis/enterprise-certificate-proxy from 0.3.22 to 0.3.23: https://github.com/osscontainertools/kaniko/pull/1183
* build(deps): bump github.com/moby/sys/userns from 0.2.0 to 0.2.1: https://github.com/osscontainertools/kaniko/pull/1183
* build(deps): bump github.com/skeema/knownhosts from 1.3.1 to 1.3.3: https://github.com/osscontainertools/kaniko/pull/1183
* build(deps): bump github.com/zeebo/assert from 1.3.0 to 1.3.1: https://github.com/osscontainertools/kaniko/pull/1183
* build(deps): bump go.opentelemetry.io/proto/otlp from 1.11.0 to 1.11.1: https://github.com/osscontainertools/kaniko/pull/1183
* build(deps): bump github.com/AzureAD/microsoft-authentication-library-for-go from 1.8.0 to 1.10.1: https://github.com/osscontainertools/kaniko/pull/1185
* build(deps): bump github.com/kevinburke/ssh_config from 1.2.0 to 1.6.0: https://github.com/osscontainertools/kaniko/pull/1187
* build(deps): bump github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream from 1.7.20 to 1.7.22: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/credentials from 1.20.7 to 1.20.9: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds from 1.20.1 to 1.20.3: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/configsources from 1.5.4 to 1.5.6: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 from 2.8.4 to 2.8.6: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/internal/v4a from 1.5.4 to 1.5.6: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding from 1.13.19 to 1.13.21: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/checksum from 1.11.5 to 1.11.7: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/presigned-url from 1.14.4 to 1.14.6: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/internal/s3shared from 1.20.4 to 1.20.6: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/signin from 1.10.2 to 1.10.4: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sso from 1.38.2 to 1.38.4: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ssooidc from 1.43.2 to 1.43.4: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/sts from 1.51.2 to 1.51.4: https://github.com/osscontainertools/kaniko/pull/1190
* build(deps): bump github.com/Microsoft/go-winio from 0.6.3-0.20251027160822-ad3df93bed29 to 0.6.3: https://github.com/osscontainertools/kaniko/pull/1191
* build(deps): bump github.com/containerd/log from 0.1.0 to 0.2.0: https://github.com/osscontainertools/kaniko/pull/1193
* build(deps): bump cloud.google.com/go/auth from 0.24.0 to 0.24.1: https://github.com/osscontainertools/kaniko/pull/1189
* build(deps): bump github.com/docker/docker-credential-helpers from 0.9.9 to 0.9.10: https://github.com/osscontainertools/kaniko/pull/1189
* build(deps): bump golang.org/x/crypto from 0.57.0 to 0.58.0: https://github.com/osscontainertools/kaniko/pull/1189
* build(deps): bump golang.org/x/net from 0.59.0 to 0.61.0: https://github.com/osscontainertools/kaniko/pull/1189
* build(deps): bump golang.org/x/text from 0.42.0 to 0.43.0: https://github.com/osscontainertools/kaniko/pull/1189
* build(deps): bump go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp from 0.71.0 to 0.72.0: https://github.com/osscontainertools/kaniko/pull/1196
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecr from 1.55.3 to 1.66.3: https://github.com/osscontainertools/kaniko/pull/1195 https://github.com/osscontainertools/kaniko/pull/1204
* build(deps): bump github.com/osscontainertools/docker-credential-acr from 0.9.1 to 0.9.2: https://github.com/osscontainertools/kaniko/pull/1197
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/ecrpublic from 1.38.10 to 1.47.3: https://github.com/osscontainertools/kaniko/pull/1192 https://github.com/osscontainertools/kaniko/pull/1204
* build(deps): bump github.com/sergi/go-diff from 1.3.2-0.20230802210424-5b0b94c5c0d3 to 1.4.0: https://github.com/osscontainertools/kaniko/pull/1200

### Fork Related
* update docs: https://github.com/osscontainertools/kaniko/pull/1118 https://github.com/osscontainertools/kaniko/pull/1127 https://github.com/osscontainertools/kaniko/pull/1135
* fix MOUNT and UPLOAD in the `--dryrun` plan: https://github.com/osscontainertools/kaniko/pull/1129
* fix the k3s version pin in CI: https://github.com/osscontainertools/kaniko/pull/1182
* bump indirect dependencies with dependabot: https://github.com/osscontainertools/kaniko/pull/1181

### Refactorings
* hoist cached layer extraction into build: https://github.com/osscontainertools/kaniko/pull/1143
* replace the -1 owner sentinel with nil: https://github.com/osscontainertools/kaniko/pull/1139


# v1.28.5 Release 2026-09-20

## Community Update
Many thanks to @WoozyMasta, @pstoeckle, @7schroet, and @MikeMoore63 for reporting issues fixed in this release.

## What's Changed
### Bugfixes
* `KANIKO_DIR` relocation deletes the directory instead of moving it: https://github.com/osscontainertools/kaniko/pull/1099
* `--compression-level` below 1 is ignored: https://github.com/osscontainertools/kaniko/pull/1100
* `FF_KANIKO_PRESERVE_MOUNTED_SYMLINKS=false` a bind-mount over a base image symlink breaks every `RUN`: https://github.com/osscontainertools/kaniko/pull/1080
* a base image mixing OCI and docker media types panics the build: https://github.com/osscontainertools/kaniko/pull/1079

### Standardization
* `FF_KANIKO_REPRODUCIBLE_PRESERVE_FORMAT=false` `--reproducible` keeps the requested compression and format: https://github.com/osscontainertools/kaniko/pull/1047

### Performance
* `FF_KANIKO_CACHE_HASH_BLAKE3=false` hash cache-key inputs with blake3 instead of md5: by @BobDu in https://github.com/osscontainertools/kaniko/pull/1042
* `FF_KANIKO_POOL_REGISTRY_CONNECTIONS=false` share one connection pool per registry: https://github.com/osscontainertools/kaniko/pull/972
* `CopyDir` repeats stat and utimensat calls for every file: https://github.com/osscontainertools/kaniko/pull/1049

### Usability
* experimental support for bakefile via `kaniko bake`: https://github.com/osscontainertools/kaniko/pull/773

### Telemetry
* `KANIKO_TELEMETRY_TOKEN_EXCHANGE_ENDPOINT` exchanges a CI identity token for a collector token: https://github.com/osscontainertools/kaniko/pull/1071
* read CI attributes from github and gitlab predefined variables: https://github.com/osscontainertools/kaniko/pull/1072
* `kaniko.build_id` derives from the CI job instead of the Dockerfile: https://github.com/osscontainertools/kaniko/pull/1072

### Maintenance
* build(deps): bump step-security/harden-runner from 2.21.0 to 2.21.1: https://github.com/osscontainertools/kaniko/pull/1063
* build(deps): bump google.golang.org/api from 0.294.0 to 0.298.0: https://github.com/osscontainertools/kaniko/pull/1062 https://github.com/osscontainertools/kaniko/pull/1077 https://github.com/osscontainertools/kaniko/pull/1097
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.33.1 to 1.33.5: https://github.com/osscontainertools/kaniko/pull/1068 https://github.com/osscontainertools/kaniko/pull/1081 https://github.com/osscontainertools/kaniko/pull/1090 https://github.com/osscontainertools/kaniko/pull/1101
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.4.1 to 0.4.7: https://github.com/osscontainertools/kaniko/pull/1068 https://github.com/osscontainertools/kaniko/pull/1081 https://github.com/osscontainertools/kaniko/pull/1090 https://github.com/osscontainertools/kaniko/pull/1092 https://github.com/osscontainertools/kaniko/pull/1101
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.109.1 to 1.113.1: https://github.com/osscontainertools/kaniko/pull/1068 https://github.com/osscontainertools/kaniko/pull/1081 https://github.com/osscontainertools/kaniko/pull/1090 https://github.com/osscontainertools/kaniko/pull/1092
* build(deps): bump github.com/docker/cli from 29.7.2+incompatible to 29.8.1+incompatible: https://github.com/osscontainertools/kaniko/pull/1075 https://github.com/osscontainertools/kaniko/pull/1102
* build(deps): bump docker/setup-qemu-action from 4.2.0 to 4.4.0: https://github.com/osscontainertools/kaniko/pull/1067 https://github.com/osscontainertools/kaniko/pull/1105
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.45.1 to 1.47.0: https://github.com/osscontainertools/kaniko/pull/1081 https://github.com/osscontainertools/kaniko/pull/1089
* build(deps): bump github.com/google/go-containerregistry from 0.22.0 to 0.22.1: https://github.com/osscontainertools/kaniko/pull/1081
* build(deps): bump github.com/moby/moby/api from 1.55.0 to 1.56.0: https://github.com/osscontainertools/kaniko/pull/1076
* build(deps): bump github.com/moby/buildkit from 0.32.2 to 0.33.0: https://github.com/osscontainertools/kaniko/pull/1070
* build(deps): bump golang.org/x/sys from 0.47.0 to 0.48.0: https://github.com/osscontainertools/kaniko/pull/1085
* build(deps): bump golang.org/x/sync from 0.22.0 to 0.23.0: https://github.com/osscontainertools/kaniko/pull/1083
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.8.0 to 1.8.1: https://github.com/osscontainertools/kaniko/pull/1092
* build(deps): bump go from 1.26.7 to 1.26.8: https://github.com/osscontainertools/kaniko/pull/1095
* build(deps): bump codecov/codecov-action from 7.0.0 to 7.1.1: https://github.com/osscontainertools/kaniko/pull/1096 https://github.com/osscontainertools/kaniko/pull/1105
* build(deps): bump docker/build-push-action from 7.3.0 to 7.4.0: https://github.com/osscontainertools/kaniko/pull/1105
* build(deps): bump docker/setup-buildx-action from 4.3.0 to 4.4.1: https://github.com/osscontainertools/kaniko/pull/1105
* build(deps): bump docker/setup-docker-action from 5.4.0 to 5.5.0: https://github.com/osscontainertools/kaniko/pull/1105
* build(deps): bump github.com/osscontainertools/docker-credential-acr from 0.9.0 to 0.9.1: https://github.com/osscontainertools/kaniko/pull/1106

### Fork Related
* replace the EOL bullseye fixture for 2049 with a synthetic repro: https://github.com/osscontainertools/kaniko/pull/1078
* inline the media type classification: https://github.com/osscontainertools/kaniko/pull/1082
* bump diffoci to containerd v2: https://github.com/osscontainertools/kaniko/pull/1094
* narrow azblob imports to blob and sas: https://github.com/osscontainertools/kaniko/pull/1091
* read the GCS build context over the JSON API: https://github.com/osscontainertools/kaniko/pull/1093
* compare integration images in the registry: https://github.com/osscontainertools/kaniko/pull/1087
* pin the bake golden base image by digest: https://github.com/osscontainertools/kaniko/pull/1104


# v1.28.4 Release 2026-08-31

## Community Update
@WoozyMasta made their first contribution in https://github.com/osscontainertools/kaniko/pull/1014, and drove namespace aware registry auth across three PRs this cycle. A Quay robot account scoped to one organisation is now enough, where before you needed a credential per repository.

An extraordinary thank you to @0hlov3 for reviewing 9 PRs this cycle, and for the issues fixed along the way.

## What's Changed
### Security
* go stdlib v1.26.5: CVE-2026-33818 CVE-2026-39821 CVE-2026-46600 CVE-2026-56853 CVE-2026-56858 CVE-2026-56859 CVE-2026-56860 CVE-2026-56862
* golang.org/x/crypto v0.54.0: CVE-2026-56854

### Bugfixes
* push ignores a credential configured for the exact destination repository: by @WoozyMasta in https://github.com/osscontainertools/kaniko/pull/1014 https://github.com/osscontainertools/kaniko/pull/1046
* an unauthorized cross-repository mount fails the push instead of uploading the blob: by @WoozyMasta in https://github.com/osscontainertools/kaniko/pull/1013
* `COPY` of a tree that spans a mount point hardlinks unrelated files together: https://github.com/osscontainertools/kaniko/pull/979
* `COPY` of a directory containing a fifo hangs the build: https://github.com/osscontainertools/kaniko/pull/948

### Standardization
* `FF_KANIKO_COPY_SKIP_SPECIAL_FILES=false` skip sockets and device files during `COPY`: https://github.com/osscontainertools/kaniko/pull/948
* `FF_KANIKO_ADD_CHECKSUM=false` verify the digest `ADD --checksum` states: https://github.com/osscontainertools/kaniko/pull/1027

### Caching
* `FF_KANIKO_DEPRECATE_LAYERLESS_CACHE_ENTRIES=false` reject cache entries written without a layer: https://github.com/osscontainertools/kaniko/pull/1032
* `FF_KANIKO_PLATFORM_CACHE_KEY=false` add the target platform to the cache key: https://github.com/osscontainertools/kaniko/pull/1029

### Performance
* the redo hasher formats a debug line for every file even when debug logging is off: by @BobDu in https://github.com/osscontainertools/kaniko/pull/1044
* a base read back from the shared base store uploads every layer instead of mounting it: https://github.com/osscontainertools/kaniko/pull/993

### Usability
* `FF_KANIKO_PATH_SCOPED_REGISTRY_AUTH=false` match an `auths` entry by repository namespace: by @WoozyMasta in https://github.com/osscontainertools/kaniko/pull/1002

### Telemetry
* record the rendered build plan on the trace: https://github.com/osscontainertools/kaniko/pull/1022
* associate every span with the stage and command it belongs to: https://github.com/osscontainertools/kaniko/pull/1019
* `KANIKO_TELEMETRY_BUILD_ID` overrides the build id kaniko derives from the Dockerfile: https://github.com/osscontainertools/kaniko/pull/1033

### Packaging
* strip debug symbols from the credential helper binaries: https://github.com/osscontainertools/kaniko/pull/1031

### Maintenance
* build(deps): bump step-security/harden-runner from 2.20.1 to 2.21.0: https://github.com/osscontainertools/kaniko/pull/1012
* build(deps): bump github.com/sirupsen/logrus from 1.9.4 to 1.10.2: https://github.com/osscontainertools/kaniko/pull/1011 https://github.com/osscontainertools/kaniko/pull/1035 https://github.com/osscontainertools/kaniko/pull/1050
* build(deps): bump google.golang.org/api from 0.292.0 to 0.294.0: https://github.com/osscontainertools/kaniko/pull/1010 https://github.com/osscontainertools/kaniko/pull/1054
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.43.5 to 1.45.1: https://github.com/osscontainertools/kaniko/pull/1015 https://github.com/osscontainertools/kaniko/pull/1035 https://github.com/osscontainertools/kaniko/pull/1057
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.36 to 1.33.1: https://github.com/osscontainertools/kaniko/pull/1015 https://github.com/osscontainertools/kaniko/pull/1035 https://github.com/osscontainertools/kaniko/pull/1057
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.3.12 to 0.4.1: https://github.com/osscontainertools/kaniko/pull/1015 https://github.com/osscontainertools/kaniko/pull/1035 https://github.com/osscontainertools/kaniko/pull/1057
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.107.1 to 1.109.1: https://github.com/osscontainertools/kaniko/pull/1015 https://github.com/osscontainertools/kaniko/pull/1035 https://github.com/osscontainertools/kaniko/pull/1057
* build(deps): bump golang in /deploy: https://github.com/osscontainertools/kaniko/pull/1009 https://github.com/osscontainertools/kaniko/pull/1039
* build(deps): bump github.com/containerd/platforms from 1.0.0-rc.4 to 1.0.0-rc.5: https://github.com/osscontainertools/kaniko/pull/1017
* build(deps): bump docker/setup-buildx-action from 4.2.0 to 4.3.0: https://github.com/osscontainertools/kaniko/pull/1020
* build(deps): bump cloud.google.com/go/storage from 1.64.0 to 1.66.0: https://github.com/osscontainertools/kaniko/pull/1036 https://github.com/osscontainertools/kaniko/pull/1052
* build(deps): bump github.com/google/go-containerregistry from 0.21.9 to 0.22.0: https://github.com/osscontainertools/kaniko/pull/1040
* build(deps): bump debian in /deploy: https://github.com/osscontainertools/kaniko/pull/1045
* build(deps): bump github.com/docker/docker-credential-helpers from 0.9.8 to 0.9.9: https://github.com/osscontainertools/kaniko/pull/1050
* build(deps): bump go.opentelemetry.io/otel from 1.45.0 to 1.46.0: https://github.com/osscontainertools/kaniko/pull/1056
* build(deps): bump go.opentelemetry.io/otel/sdk from 1.45.0 to 1.46.0: https://github.com/osscontainertools/kaniko/pull/1056
* build(deps): bump go.opentelemetry.io/otel/trace from 1.45.0 to 1.46.0: https://github.com/osscontainertools/kaniko/pull/1056
* build(deps): bump go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp from 1.45.0 to 1.46.0: https://github.com/osscontainertools/kaniko/pull/1056
* build(deps): bump github.com/osscontainertools/docker-credential-acr from 0.8.0 to 0.9.0: https://github.com/osscontainertools/kaniko/pull/1059

### Fork Related
* integration test improvements: https://github.com/osscontainertools/kaniko/pull/1016 https://github.com/osscontainertools/kaniko/pull/1021 https://github.com/osscontainertools/kaniko/pull/1024 https://github.com/osscontainertools/kaniko/pull/1037
* let the nightly image scan fail instead of filing an issue: https://github.com/osscontainertools/kaniko/pull/1006


# v1.28.3 Release 2026-08-13

## What's Changed
### Security
* prevent Azure token disclosure to lookalike `azurecr.io` hostnames: https://github.com/osscontainertools/kaniko/pull/1004

### Bugfixes
* `--single-snapshot` on a stage ending in `MAINTAINER` pushes an image without its layers: https://github.com/osscontainertools/kaniko/pull/1000
* `--dryrun` panics when a destination is set: https://github.com/osscontainertools/kaniko/pull/999

### Performance
* `FF_KANIKO_CROSS_REPO_MOUNT=false` mount layers the destination registry already holds: https://github.com/osscontainertools/kaniko/pull/990
* `FF_KANIKO_SHARED_BASE_CACHE=false` read `COPY --from=<image>` through the shared base store: https://github.com/osscontainertools/kaniko/pull/949

### Telemetry
* `KANIKO_TELEMETRY_OMIT_DOCKERFILE=false` keep the Dockerfile source out of the trace: by @babs in https://github.com/osscontainertools/kaniko/pull/913
* report registry socket and request counts on the build span: https://github.com/osscontainertools/kaniko/pull/971
* nest trace spans under the command they belong to: https://github.com/osscontainertools/kaniko/pull/931

### Maintenance
* build(deps): bump github.com/moby/go-archive from 0.2.1 to 0.3.3: https://github.com/osscontainertools/kaniko/pull/976 https://github.com/osscontainertools/kaniko/pull/977 https://github.com/osscontainertools/kaniko/pull/995
* build(deps): bump github.com/docker/cli from 29.6.2+incompatible to 29.7.2+incompatible: https://github.com/osscontainertools/kaniko/pull/975 https://github.com/osscontainertools/kaniko/pull/977 https://github.com/osscontainertools/kaniko/pull/995
* build(deps): bump busybox in /deploy: https://github.com/osscontainertools/kaniko/pull/974
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.43.2 to 1.43.5: https://github.com/osscontainertools/kaniko/pull/977 https://github.com/osscontainertools/kaniko/pull/995 https://github.com/osscontainertools/kaniko/pull/1003
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.33 to 1.32.36: https://github.com/osscontainertools/kaniko/pull/977 https://github.com/osscontainertools/kaniko/pull/995 https://github.com/osscontainertools/kaniko/pull/1003
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.3.7 to 0.3.12: https://github.com/osscontainertools/kaniko/pull/977 https://github.com/osscontainertools/kaniko/pull/984 https://github.com/osscontainertools/kaniko/pull/995 https://github.com/osscontainertools/kaniko/pull/1003
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.106.2 to 1.107.1: https://github.com/osscontainertools/kaniko/pull/977 https://github.com/osscontainertools/kaniko/pull/984 https://github.com/osscontainertools/kaniko/pull/995 https://github.com/osscontainertools/kaniko/pull/1003
* build(deps): bump github.com/google/go-containerregistry from 0.21.7 to 0.21.9: https://github.com/osscontainertools/kaniko/pull/977 https://github.com/osscontainertools/kaniko/pull/995
* build(deps): bump debian in /deploy: https://github.com/osscontainertools/kaniko/pull/982
* build(deps): bump github.com/moby/buildkit from 0.32.0 to 0.32.2: https://github.com/osscontainertools/kaniko/pull/981 https://github.com/osscontainertools/kaniko/pull/984
* build(deps): bump step-security/harden-runner from 2.20.0 to 2.20.1: https://github.com/osscontainertools/kaniko/pull/983
* build(deps): bump github.com/GoogleCloudPlatform/docker-credential-gcr/v2 from 2.1.32 to 2.2.1: https://github.com/osscontainertools/kaniko/pull/986 https://github.com/osscontainertools/kaniko/pull/995
* build(deps): bump go.opentelemetry.io/otel from 1.44.0 to 1.45.0: https://github.com/osscontainertools/kaniko/pull/988
* build(deps): bump go.opentelemetry.io/otel/sdk from 1.44.0 to 1.45.0: https://github.com/osscontainertools/kaniko/pull/985
* build(deps): bump golang in /deploy: https://github.com/osscontainertools/kaniko/pull/994
* build(deps): bump google.golang.org/api from 0.291.0 to 0.292.0: https://github.com/osscontainertools/kaniko/pull/997
* build(deps): bump go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp from 1.44.0 to 1.45.0: https://github.com/osscontainertools/kaniko/pull/996 https://github.com/osscontainertools/kaniko/pull/1001

### Fork Related
* doc changes: https://github.com/osscontainertools/kaniko/pull/967 https://github.com/osscontainertools/kaniko/pull/968
* remove the `BENCHMARK_FILE` output in favor of otel traces: https://github.com/osscontainertools/kaniko/pull/969
* integration test improvements: https://github.com/osscontainertools/kaniko/pull/917 https://github.com/osscontainertools/kaniko/pull/980


# v1.28.2 Release 2026-08-01

## Community Update
:loudspeaker: Join our community over on [#kaniko:matrix.org](https://app.element.io/#/room/#kaniko:matrix.org)
It's an open space for Q&A, announcements and technical discussions.
See you there :wave:

Many thanks to @ArneTR for reporting an issue fixed in this release.

## What's Changed
### Security
* google.golang.org/grpc v1.82.0: GHSA-hrxh-6v49-42gf

### Bugfixes
* `FF_KANIKO_RELATIVE_LINK_TARGETS=true` absolute hardlink targets make `docker load` fail with `invalid hardlink target`: https://github.com/osscontainertools/kaniko/pull/947

### Standardization
* `FF_KANIKO_CHOWN_ON_IMPLICIT_DIRS=false` chown the parent directories `WORKDIR` creates implicitly to the active user: https://github.com/osscontainertools/kaniko/pull/867

### Performance
* `FF_KANIKO_SKIP_CACHED_STAGES=false` drop stages whose consumers all hit the cache: https://github.com/osscontainertools/kaniko/pull/871 https://github.com/osscontainertools/kaniko/pull/964
* `FF_KANIKO_SHARED_BASE_CACHE=false` download a shared base image once instead of once per stage: https://github.com/osscontainertools/kaniko/pull/937

### Telemetry
* opt-in OpenTelemetry tracing via `KANIKO_TELEMETRY_ENDPOINT`, one trace per build: by @babs in https://github.com/osscontainertools/kaniko/pull/902 https://github.com/osscontainertools/kaniko/pull/951

### Maintenance
* build(deps): bump actions/checkout from 7.0.0 to 7.0.1: https://github.com/osscontainertools/kaniko/pull/934
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.3.3 to 0.3.7: https://github.com/osscontainertools/kaniko/pull/933 https://github.com/osscontainertools/kaniko/pull/939 https://github.com/osscontainertools/kaniko/pull/953 https://github.com/osscontainertools/kaniko/pull/955
* build(deps): bump golang in /deploy: https://github.com/osscontainertools/kaniko/pull/932
* build(deps): bump cloud.google.com/go/storage from 1.63.1 to 1.64.0: https://github.com/osscontainertools/kaniko/pull/935
* build(deps): bump docker/login-action from 4.4.0 to 4.6.0: https://github.com/osscontainertools/kaniko/pull/941 https://github.com/osscontainertools/kaniko/pull/944 https://github.com/osscontainertools/kaniko/pull/950 https://github.com/osscontainertools/kaniko/pull/952
* build(deps): bump docker/setup-docker-action from 5.3.0 to 5.4.0: https://github.com/osscontainertools/kaniko/pull/941
* build(deps): bump google.golang.org/grpc from 1.82.0 to 1.82.1: https://github.com/osscontainertools/kaniko/pull/942
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.42.1 to 1.43.2: https://github.com/osscontainertools/kaniko/pull/939 https://github.com/osscontainertools/kaniko/pull/953 https://github.com/osscontainertools/kaniko/pull/955
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.30 to 1.32.33: https://github.com/osscontainertools/kaniko/pull/939 https://github.com/osscontainertools/kaniko/pull/953 https://github.com/osscontainertools/kaniko/pull/955
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.105.2 to 1.106.2: https://github.com/osscontainertools/kaniko/pull/939 https://github.com/osscontainertools/kaniko/pull/953 https://github.com/osscontainertools/kaniko/pull/955
* build(deps): bump google.golang.org/api from 0.289.0 to 0.291.0: https://github.com/osscontainertools/kaniko/pull/946 https://github.com/osscontainertools/kaniko/pull/954
* build(deps): bump github.com/go-git/go-billy/v5 from 5.9.0 to 5.9.1: https://github.com/osscontainertools/kaniko/pull/945
* build(deps): bump github.com/moby/go-archive from 0.2.0 to 0.2.1: https://github.com/osscontainertools/kaniko/pull/945
* build(deps): bump github.com/go-git/go-git/v5 from 5.19.1 to 5.19.2: https://github.com/osscontainertools/kaniko/pull/953
* build(deps): bump github.com/moby/buildkit from 0.31.2 to 0.32.0: https://github.com/osscontainertools/kaniko/pull/956
* build(deps): bump busybox in /deploy: https://github.com/osscontainertools/kaniko/pull/965

### Fork Related
* integration test improvements: https://github.com/osscontainertools/kaniko/pull/943 https://github.com/osscontainertools/kaniko/pull/963
* doc changes: https://github.com/osscontainertools/kaniko/pull/957 https://github.com/osscontainertools/kaniko/pull/962


# v1.28.1 Release 2026-07-18

## Community Update
@JSap0914 made their first contribution in https://github.com/osscontainertools/kaniko/pull/912
@Dodothereal made their first contribution in https://github.com/osscontainertools/kaniko/pull/926

Also many thanks to @bootc, @pstoeckle, @7schroet, and @henryfoster for reporting issues fixed in this release.

We thank our sponsor **[Siemens](https://opensource.siemens.com)** for sponsoring kaniko with a generous grant, and especially the team behind [Open Source @ Siemens](https://opensource.siemens.com) for consistently championing open source.

We are also grateful to **[@bootc](https://github.com/bootc)** for joining as an individual sponsor.

## What's Changed
### Security
* go stdlib v1.26.4: CVE-2026-39822 CVE-2026-42505
* golang.org/x/text v0.38.0: CVE-2026-56852
* generate integration tar fixtures on the fly so the repo stores no opaque binary archives that could hide unreviewed content: https://github.com/osscontainertools/kaniko/pull/844

### Bugfixes
* inconsistent feature flag defaults crash a build, fixed by consolidating flags into a central registry: https://github.com/osscontainertools/kaniko/pull/853 https://github.com/osscontainertools/kaniko/pull/854 https://github.com/osscontainertools/kaniko/pull/918
* cross-stage `COPY --from` trips the cache-key assertion when the source stage has uncached run layers under `--cache-run-layers=false`: https://github.com/osscontainertools/kaniko/pull/899
* `--reproducible` with preserved base layers produces a manifest that mixes Docker and OCI media types, which strict readers reject: https://github.com/osscontainertools/kaniko/pull/858
* `RUN --mount=type=bind` under `--use-new-run` fails the cached rebuild with `lstat: no such file or directory`: https://github.com/osscontainertools/kaniko/pull/900
* repeatedly copying a relative symlink to the same destination corrupts the target and later fails with `too many links`: by @Dodothereal in https://github.com/osscontainertools/kaniko/pull/926

### Standardization
* `FF_KANIKO_RUN_HONOR_GROUP=false` honor an explicit group from `USER user:group` in `RUN`: https://github.com/osscontainertools/kaniko/pull/840
* `FF_KANIKO_EXPAND_HEREDOC=false` expand build args and env in unquoted `COPY` and `ADD` heredoc bodies: https://github.com/osscontainertools/kaniko/pull/821
* `FF_KANIKO_COPY_CHMOD_ON_IMPLICIT_DIRS=false` apply `COPY --chmod` to implicitly created parent directories too: https://github.com/osscontainertools/kaniko/pull/866

### Caching
* `FF_KANIKO_ROLLING_CACHE_KEY=false` fold composite cache-key parts into a rolling hash so distinct key sequences can no longer collide: https://github.com/osscontainertools/kaniko/pull/875
* `COPY`, `ADD`, and `RUN` heredoc bodies were not keyed, so changing only a heredoc body reused a stale cached layer: https://github.com/osscontainertools/kaniko/pull/823 https://github.com/osscontainertools/kaniko/pull/825
* `FF_KANIKO_HASH_DIR_FRAMING=false` length-prefix directory paths and file hashes in the cache key so distinct directory trees can no longer collide: by @JSap0914 in https://github.com/osscontainertools/kaniko/pull/912

### Performance
* `FF_KANIKO_PRECOMPILE_DOCKERIGNORE=false` compile `.dockerignore` patterns once per build instead of once per file: https://github.com/osscontainertools/kaniko/pull/887

### Usability
* `--image-format=docker|oci` sets the output image format explicitly instead of letting it silently follow the base image: https://github.com/osscontainertools/kaniko/pull/850

### Maintenance
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.25 to 1.32.30: https://github.com/osscontainertools/kaniko/pull/857 https://github.com/osscontainertools/kaniko/pull/862 https://github.com/osscontainertools/kaniko/pull/886 https://github.com/osscontainertools/kaniko/pull/895 https://github.com/osscontainertools/kaniko/pull/907
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.2.11 to 0.3.3: https://github.com/osscontainertools/kaniko/pull/857 https://github.com/osscontainertools/kaniko/pull/862 https://github.com/osscontainertools/kaniko/pull/886 https://github.com/osscontainertools/kaniko/pull/895 https://github.com/osscontainertools/kaniko/pull/907 https://github.com/osscontainertools/kaniko/pull/924
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.104.0 to 1.105.2: https://github.com/osscontainertools/kaniko/pull/857 https://github.com/osscontainertools/kaniko/pull/862 https://github.com/osscontainertools/kaniko/pull/886 https://github.com/osscontainertools/kaniko/pull/907 https://github.com/osscontainertools/kaniko/pull/924
* build(deps): bump golang in /deploy: https://github.com/osscontainertools/kaniko/pull/856 https://github.com/osscontainertools/kaniko/pull/893 https://github.com/osscontainertools/kaniko/pull/905 https://github.com/osscontainertools/kaniko/pull/910 https://github.com/osscontainertools/kaniko/pull/914
* build(deps): bump docker/setup-qemu-action from 4.1.0 to 4.2.0: https://github.com/osscontainertools/kaniko/pull/860
* build(deps): bump docker/build-push-action from 7.2.0 to 7.3.0: https://github.com/osscontainertools/kaniko/pull/860
* build(deps): bump docker/setup-docker-action from 5.2.0 to 5.3.0: https://github.com/osscontainertools/kaniko/pull/860
* build(deps): bump google.golang.org/api from 0.286.0 to 0.289.0: https://github.com/osscontainertools/kaniko/pull/859 https://github.com/osscontainertools/kaniko/pull/889 https://github.com/osscontainertools/kaniko/pull/898 https://github.com/osscontainertools/kaniko/pull/925
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.42.0 to 1.42.1: https://github.com/osscontainertools/kaniko/pull/862
* build(deps): bump docker/setup-buildx-action from 4.1.0 to 4.2.0: https://github.com/osscontainertools/kaniko/pull/861
* build(deps): bump docker/login-action from 4.2.0 to 4.4.0: https://github.com/osscontainertools/kaniko/pull/861 https://github.com/osscontainertools/kaniko/pull/865
* build(deps): bump step-security/harden-runner from 2.19.4 to 2.20.0: https://github.com/osscontainertools/kaniko/pull/885
* build(deps): bump golang.org/x/sys from 0.46.0 to 0.47.0: https://github.com/osscontainertools/kaniko/pull/891
* build(deps): bump golang.org/x/sync from 0.21.0 to 0.22.0: https://github.com/osscontainertools/kaniko/pull/890
* build(deps): bump cloud.google.com/go/storage from 1.63.0 to 1.63.1: https://github.com/osscontainertools/kaniko/pull/903
* build(deps): bump debian in /deploy: https://github.com/osscontainertools/kaniko/pull/906
* build(deps): bump github.com/moby/buildkit from 0.31.1 to 0.31.2: https://github.com/osscontainertools/kaniko/pull/915
* build(deps): bump actions/setup-go from 6.5.0 to 7.0.0: https://github.com/osscontainertools/kaniko/pull/916
* build(deps): bump github.com/docker/cli from 29.6.1 to 29.6.2: https://github.com/osscontainertools/kaniko/pull/924

### Fork Related
* doc changes: https://github.com/osscontainertools/kaniko/pull/855 https://github.com/osscontainertools/kaniko/pull/877 https://github.com/osscontainertools/kaniko/pull/909 https://github.com/osscontainertools/kaniko/pull/908 https://github.com/osscontainertools/kaniko/pull/929
* use KanikoEnv in all integration executor invocations: https://github.com/osscontainertools/kaniko/pull/808
* stop ignoring layer-length mismatch in integration tests: https://github.com/osscontainertools/kaniko/pull/847
* unpin `FF_KANIKO_NO_PROPAGATE_ANNOTATIONS` in the golden suite and rotate cache keys: https://github.com/osscontainertools/kaniko/pull/874
* limit integration test parallelism to 8: https://github.com/osscontainertools/kaniko/pull/919

### Refactorings
* remove dead code: https://github.com/osscontainertools/kaniko/pull/901 https://github.com/osscontainertools/kaniko/pull/709
* linter: https://github.com/osscontainertools/kaniko/pull/833 https://github.com/osscontainertools/kaniko/pull/832 https://github.com/osscontainertools/kaniko/pull/831


# v1.28.0 Release 2026-06-28
## Update Notice
In this Release we activated these feature-flags:
* [FF_KANIKO_RUN_MOUNT_BIND](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_run_mount_bind)
* [FF_KANIKO_VOLUME_SKIP_MKDIR](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_volume_skip_mkdir)
* [FF_KANIKO_BUILDKIT_ARG_ENV_PRECEDENCE](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_buildkit_arg_env_precedence)
* [FF_KANIKO_PRESERVE_HARDLINKS](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_preserve_hardlinks)
* [FF_KANIKO_DEPRECATE_INTER_STAGE_RESTORE](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_deprecate_inter_stage_restore)
* [FF_KANIKO_NO_PROPAGATE_ANNOTATIONS](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_no_propagate_annotations)
* [FF_KANIKO_PRESERVE_MOUNTED_PATHS](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_preserve_mounted_paths)
* [FF_KANIKO_OCI_WARMER](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_oci_warmer)
* [FF_KANIKO_WARMER_CACHE_LOCK](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_warmer_cache_lock)

> ⚠️ Some of these flags change how cache keys are computed. In particular `FF_KANIKO_NO_PROPAGATE_ANNOTATIONS` shifts every base-image-derived key, and `FF_KANIKO_BUILDKIT_ARG_ENV_PRECEDENCE` changes keys for builds with `ARG`/`ENV`. Existing cache entries are invalidated, so the first build after upgrading is a full rebuild that repopulates the cache.

> ⚠️ `FF_KANIKO_OCI_WARMER` switches the warmer to an OCI layout, so an existing warmer cache can no longer be used and can be deleted.

`FF_KANIKO_RUN_MOUNT_BIND` lets you mount a file from the build context into a `RUN` step instead of `COPY`-ing it in, so it never lands in a layer:
```dockerfile
RUN --mount=type=bind,source=requirements.txt,target=requirements.txt \
  uv pip install -r requirements.txt
```

> ℹ️ Cross-stage bind mounts `from=<stage>` are not yet supported.

`FF_KANIKO_VOLUME_SKIP_MKDIR` stops kaniko from creating the directory declared by `VOLUME`, matching docker. Creating it gave the directory a fresh `mtime` on every run, which broke cache hits in downstream stages, so until now a `VOLUME` was silently invalidating your cache. If a later step relies on the directory existing, create it yourself with `RUN`, or `WORKDIR` if your base image has no shell:
```dockerfile
VOLUME /data
WORKDIR /data
```

`FF_KANIKO_BUILDKIT_ARG_ENV_PRECEDENCE` resolves an `ARG` and `ENV` of the same name by declaration order, matching BuildKit. An `ARG` declared after an `ENV` (including one inherited from a base image) now wins, where kaniko previously let the `ENV` win unconditionally:
```dockerfile
FROM alpine AS base
ENV HELLO=upstream

FROM base AS child
ARG HELLO
RUN echo $HELLO   # now prints the --build-arg value, not "upstream"
```
If you relied on the old behaviour, move the `ENV` after the `ARG` so it keeps overriding.

`FF_KANIKO_PRESERVE_HARDLINKS` keeps hardlinks intact when you `COPY --from=<image>` a remote image instead of expanding each into an independent file, which can significantly shrink images that rely on hardlinks (e.g. `git` installs where many binaries share one inode). No migration needed, the output is smaller for the same input.

> ℹ️ Hardlinks from other build stages are not yet preserved, only from remote images.

`FF_KANIKO_DEPRECATE_INTER_STAGE_RESTORE` disables the inter-stage restore that `--preserve-context` performed between stages. Its original purpose, smuggling secrets across stages, is now served by `RUN --mount=type=secret`:
```dockerfile
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
  uv pip install -r requirements.txt
```

`FF_KANIKO_NO_PROPAGATE_ANNOTATIONS` stops copying the base image's OCI manifest annotations onto your built image, matching docker. Building `FROM ubuntu:24.04` previously inherited ubuntu's annotations, so your image falsely advertised itself as ubuntu:
```json
"org.opencontainers.image.url": "https://hub.docker.com/_/ubuntu",
"org.opencontainers.image.source": "https://git.launchpad.net/cloud-images/+oci/ubuntu-base",
"org.opencontainers.image.version": "24.04"
```

`FF_KANIKO_PRESERVE_MOUNTED_PATHS` lets you run kaniko on a pod that requests an NVIDIA GPU. The GPU operator bind-mounts driver artifacts read-only into the build container, and kaniko used to fail with `device or resource busy` when a base layer shipped a directory along one of those mount paths. It now leaves the mount in place.

`FF_KANIKO_OCI_WARMER` stores the warmer cache as an OCI layout, so a build from warmer cache now produces the same image as building straight from the registry. The old tarball format forced every image to the docker mediatype. The flag is passed to both the warmer and the executor. `FF_KANIKO_WARMER_CACHE_LOCK` lets you run several warmers against one shared cache volume without them racing or re-downloading the same image.

You can roll-back those changes by overriding them in the environment ie.
```yaml
job:
  variables:
    FF_KANIKO_RUN_MOUNT_BIND: "0"
    FF_KANIKO_NO_PROPAGATE_ANNOTATIONS: "0"
    FF_KANIKO_VOLUME_SKIP_MKDIR: "0"
    FF_KANIKO_PRESERVE_HARDLINKS: "0"
    FF_KANIKO_BUILDKIT_ARG_ENV_PRECEDENCE: "0"
    FF_KANIKO_PRESERVE_MOUNTED_PATHS: "0"
    FF_KANIKO_DEPRECATE_INTER_STAGE_RESTORE: "0"
    FF_KANIKO_OCI_WARMER: "0"
    FF_KANIKO_WARMER_CACHE_LOCK: "0"
```
Please also notify us by [filing a new issue](https://github.com/osscontainertools/kaniko/issues/new/choose).

We further removed these feature-flags:
* `FF_KANIKO_SQUASH_STAGES`
* `FF_KANIKO_OCI_STAGES`
* `FF_KANIKO_RUN_MOUNT_SECRET`

Their behavior is now unconditional, they have no effect and can be removed.

## Community Update
Many thanks to @FrancisQuaisr, @bootc, and @E314c for reporting issues fixed in this release.

## What's Changed
### Security
* 🔗 `FF_KANIKO_SECUREJOIN_EXTRACTION=true` symlink-based path traversal during tar extraction prevented with SecureJoin: by @8none1 in https://github.com/osscontainertools/kaniko/pull/828

### Bugfixes
* cache lookahead trips the cache-key assertion when a stage is `FROM` a base that sets `ENV`: https://github.com/osscontainertools/kaniko/pull/783
* cache lookahead trips the cache-hit assertion when the cache changes between the precompute and build passes: https://github.com/osscontainertools/kaniko/pull/788
* cache lookahead trips the cache-key assertion when a stage includes a cross-stage `COPY --from` that cannot be precomputed: https://github.com/osscontainertools/kaniko/pull/790
* `VOLUME` with `--cache` trips the `without-fs` assertion: https://github.com/osscontainertools/kaniko/pull/795

### Standardization
* `FF_KANIKO_SKIP_WRITE_WHITEOUTS=false` cross-stage `COPY --from` on a cache hit copies whiteout markers as real files and silently deletes targets in later builds: https://github.com/osscontainertools/kaniko/pull/796
* `FF_KANIKO_UNTAR_SKIP_ROOT=false` `ADD` with a tar archive overwrites the destination directory mode and ownership from the archive root entry: https://github.com/osscontainertools/kaniko/pull/842
* `COPY` and `ADD` `--chmod` now accepts symbolic notation (e.g. `go=u`, `u=rwX,go=rX`) in addition to octal: https://github.com/osscontainertools/kaniko/pull/800

### Caching
* `FF_KANIKO_INFER_CROSS_STAGE_CACHE_KEY=false` cross-stage COPY cache key is now consumed during build, completing the inference chain: https://github.com/osscontainertools/kaniko/pull/767
* `FF_KANIKO_RESOLVE_CACHE_KEY=false` `COPY`, `ADD`, and `WORKDIR` layer cache keys now reflect build args and env referenced in the instruction so a variable change invalidates the right entries: https://github.com/osscontainertools/kaniko/pull/792 https://github.com/osscontainertools/kaniko/pull/801 https://github.com/osscontainertools/kaniko/pull/837

### Performance
* `FF_KANIKO_SKIP_RELABEL_RECOMPRESS=false` skip re-gzip when relabeling a cached layer to a different media type: https://github.com/osscontainertools/kaniko/pull/778

### Maintenance
* build(deps): bump golang.org/x/sync from 0.20.0 to 0.21.0: https://github.com/osscontainertools/kaniko/pull/771
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.2.7 to 0.2.11: https://github.com/osscontainertools/kaniko/pull/769 https://github.com/osscontainertools/kaniko/pull/776 https://github.com/osscontainertools/kaniko/pull/786 https://github.com/osscontainertools/kaniko/pull/803
* build(deps): bump codecov/codecov-action from 6.0.1 to 7.0.0: https://github.com/osscontainertools/kaniko/pull/768
* build(deps): bump golang.org/x/sys from 0.45.0 to 0.46.0: https://github.com/osscontainertools/kaniko/pull/770
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.23 to 1.32.25: https://github.com/osscontainertools/kaniko/pull/776 https://github.com/osscontainertools/kaniko/pull/786
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.103.2 to 1.104.0: https://github.com/osscontainertools/kaniko/pull/776 https://github.com/osscontainertools/kaniko/pull/803
* build(deps): bump github.com/docker/docker-credential-helpers from 0.9.7 to 0.9.8: https://github.com/osscontainertools/kaniko/pull/776
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.41.12 to 1.42.0: https://github.com/osscontainertools/kaniko/pull/776 https://github.com/osscontainertools/kaniko/pull/786 https://github.com/osscontainertools/kaniko/pull/803
* build(deps): bump golang in /deploy: https://github.com/osscontainertools/kaniko/pull/779 https://github.com/osscontainertools/kaniko/pull/785 https://github.com/osscontainertools/kaniko/pull/797 https://github.com/osscontainertools/kaniko/pull/818
* build(deps): bump alpine in /deploy from 3.23.4 to 3.24.1: https://github.com/osscontainertools/kaniko/pull/780 https://github.com/osscontainertools/kaniko/pull/799
* build(deps): bump google.golang.org/api from 0.283.0 to 0.286.0: https://github.com/osscontainertools/kaniko/pull/781 https://github.com/osscontainertools/kaniko/pull/804 https://github.com/osscontainertools/kaniko/pull/815
* build(deps): bump debian in /deploy: https://github.com/osscontainertools/kaniko/pull/784 https://github.com/osscontainertools/kaniko/pull/819
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.7.0 to 1.8.0: https://github.com/osscontainertools/kaniko/pull/794
* build(deps): bump github.com/google/go-containerregistry from 0.21.6 to 0.21.7: https://github.com/osscontainertools/kaniko/pull/805
* build(deps): bump github.com/moby/buildkit from 0.30.0 to 0.31.1: https://github.com/osscontainertools/kaniko/pull/807 https://github.com/osscontainertools/kaniko/pull/826
* build(deps): bump actions/checkout from 6.0.3 to 7.0.0: https://github.com/osscontainertools/kaniko/pull/806
* build(deps): bump github.com/docker/cli from 29.5.3 to 29.6.1: https://github.com/osscontainertools/kaniko/pull/810 https://github.com/osscontainertools/kaniko/pull/838
* build(deps): bump github.com/moby/moby/api from 1.54.2 to 1.55.0: https://github.com/osscontainertools/kaniko/pull/809
* build(deps): bump actions/setup-go from 6.4.0 to 6.5.0: https://github.com/osscontainertools/kaniko/pull/820
* build(deps): bump cloud.google.com/go/storage from 1.62.3 to 1.63.0: https://github.com/osscontainertools/kaniko/pull/829
* build(deps): bump github.com/cyphar/filepath-securejoin from 0.6.1 to 0.7.0: https://github.com/osscontainertools/kaniko/pull/830
* bump docker to 29.5.2 and k3s to v1.36.2 in integration tests: https://github.com/osscontainertools/kaniko/pull/827
* build(deps): bump imjasonh/setup-crane from 0.6 to 0.7: https://github.com/osscontainertools/kaniko/pull/845

### Usability
* graduate feature flags for v1.28.0 release: https://github.com/osscontainertools/kaniko/pull/802 https://github.com/osscontainertools/kaniko/pull/811


# v1.27.6 Release 2026-06-05

## Community Update
@vidbregar made their first contribution in https://github.com/osscontainertools/kaniko/pull/763

Also many thanks to @cmellazchy, @pstoeckle, @nphantasm, and @YevheniiSemendiak for reporting issues fixed in this release.

An extraordinary thank you to @0hlov3 for reviewing 11 PRs this cycle.

## What's Changed
### Security
* github.com/go-git/go-git/v5 v5.19.0: CVE-2026-45571 CVE-2026-45570 GHSA-w5pp-99ch-qj29
* go stdlib v1.26.3: CVE-2026-42504 CVE-2026-27145 CVE-2026-42507
* golang.org/x/crypto v0.51.0: CVE-2026-39827 CVE-2026-39828 CVE-2026-39829 CVE-2026-39830 CVE-2026-39831 CVE-2026-39832 CVE-2026-39833 CVE-2026-39834 CVE-2026-39835 CVE-2026-42508 CVE-2026-46595 CVE-2026-46597 CVE-2026-46598
* golang.org/x/net v0.54.0: CVE-2026-25680 CVE-2026-25681 CVE-2026-27136 CVE-2026-39821 CVE-2026-42502 CVE-2026-42506

### Bugfixes
* malformed Dockerfile input now errors instead of crashing: https://github.com/osscontainertools/kaniko/pull/733
* malformed base-image config now errors instead of crashing: https://github.com/osscontainertools/kaniko/pull/742
* `--custom-platform` mangles a variant into `linux/arm/v7/v7`: https://github.com/osscontainertools/kaniko/pull/746

### Standardization
* `FF_KANIKO_REPRODUCIBLE_PRESERVE_BASE_LAYERS=false` `--reproducible` leaves base-image layers untouched so they still match the registry: https://github.com/osscontainertools/kaniko/pull/732
* `FF_KANIKO_SCOPED_DOCKERIGNORE=false` scope `.dockerignore` patterns to the build context: by @vidbregar in https://github.com/osscontainertools/kaniko/pull/763

### Caching
* `FF_KANIKO_WARMER_CACHE_LOCK=false` coordinate concurrent warmers on a shared cache volume: by @iahsanGill in https://github.com/osscontainertools/kaniko/pull/705 https://github.com/osscontainertools/kaniko/pull/706

### Usability
* `FF_KANIKO_PRESERVE_MOUNTED_PATHS=false` keep read-only bind mounts (e.g. NVIDIA GPU driver artifacts) in place during extraction: https://github.com/osscontainertools/kaniko/pull/754
* `executor push` subcommand pushes a pre-built tarball or OCI layout without a separate `crane` binary: https://github.com/osscontainertools/kaniko/pull/737
* `FF_KANIKO_DEPRECATE_INTER_STAGE_RESTORE=false` deprecate the `--preserve-context` inter-stage restore: https://github.com/osscontainertools/kaniko/pull/710

### Maintenance
* build(deps): bump codecov/codecov-action from 6.0.0 to 6.0.1: https://github.com/osscontainertools/kaniko/pull/711
* build(deps): bump debian in /deploy: https://github.com/osscontainertools/kaniko/pull/714 https://github.com/osscontainertools/kaniko/pull/716
* build(deps): bump golang in /deploy: https://github.com/osscontainertools/kaniko/pull/715 https://github.com/osscontainertools/kaniko/pull/738 https://github.com/osscontainertools/kaniko/pull/755
* build(deps): bump github.com/go-git/go-git/v5 from 5.19.0 to 5.19.1: https://github.com/osscontainertools/kaniko/pull/713
* build(deps): bump step-security/harden-runner from 2.19.3 to 2.19.4: https://github.com/osscontainertools/kaniko/pull/718
* build(deps): bump docker/build-push-action from 7.1.0 to 7.2.0: https://github.com/osscontainertools/kaniko/pull/718
* build(deps): bump cloud.google.com/go/storage from 1.62.1 to 1.62.3: https://github.com/osscontainertools/kaniko/pull/717 https://github.com/osscontainertools/kaniko/pull/759
* build(deps): bump github.com/docker/cli from 29.5.0 to 29.5.3: https://github.com/osscontainertools/kaniko/pull/717 https://github.com/osscontainertools/kaniko/pull/757
* build(deps): bump google.golang.org/api from 0.279.0 to 0.283.0: https://github.com/osscontainertools/kaniko/pull/722 https://github.com/osscontainertools/kaniko/pull/751
* build(deps): bump golang.org/x/sys from 0.44.0 to 0.45.0: https://github.com/osscontainertools/kaniko/pull/723
* build(deps): bump docker/login-action from 4.1.0 to 4.2.0: https://github.com/osscontainertools/kaniko/pull/730
* build(deps): bump docker/setup-buildx-action from 4.0.0 to 4.1.0: https://github.com/osscontainertools/kaniko/pull/735
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.17 to 1.32.23: https://github.com/osscontainertools/kaniko/pull/736 https://github.com/osscontainertools/kaniko/pull/744 https://github.com/osscontainertools/kaniko/pull/759 https://github.com/osscontainertools/kaniko/pull/761
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.1.21 to 0.2.7: https://github.com/osscontainertools/kaniko/pull/736 https://github.com/osscontainertools/kaniko/pull/750 https://github.com/osscontainertools/kaniko/pull/759 https://github.com/osscontainertools/kaniko/pull/761 https://github.com/osscontainertools/kaniko/pull/764
* build(deps): bump busybox in /deploy: https://github.com/osscontainertools/kaniko/pull/734 https://github.com/osscontainertools/kaniko/pull/739
* build(deps): bump docker/setup-qemu-action from 4.0.0 to 4.1.0: https://github.com/osscontainertools/kaniko/pull/743
* build(deps): bump docker/setup-docker-action from 5.1.0 to 5.2.0: https://github.com/osscontainertools/kaniko/pull/743
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.41.7 to 1.41.12: https://github.com/osscontainertools/kaniko/pull/744 https://github.com/osscontainertools/kaniko/pull/759 https://github.com/osscontainertools/kaniko/pull/761
* build(deps): bump actions/checkout from 6.0.2 to 6.0.3: https://github.com/osscontainertools/kaniko/pull/747
* build(deps): bump imjasonh/setup-crane from 0.5 to 0.6: https://github.com/osscontainertools/kaniko/pull/747
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.101.0 to 1.103.2: https://github.com/osscontainertools/kaniko/pull/761
* build(deps): bump github.com/google/go-containerregistry from 0.21.5 to 0.21.6: https://github.com/osscontainertools/kaniko/pull/719
* build(deps): bump golang.org/x/crypto from 0.51.0 to 0.52.0: https://github.com/osscontainertools/kaniko/pull/766

### Fork Related
* `FF_KANIKO_INFER_CROSS_STAGE_CACHE_KEY=false` infer the cross-stage cache key for `COPY --from=<external image>` from its manifest digest: https://github.com/osscontainertools/kaniko/pull/741
* `FF_KANIKO_CACHE_LOOKAHEAD=false` render the dryrun plan after cache lookahead so it shows cache hits/misses: https://github.com/osscontainertools/kaniko/pull/674

### Refactorings
* remove dead code: https://github.com/osscontainertools/kaniko/pull/707


# v1.27.5 Release 2026-05-15

## Community Update
@iahsanGill made their first contribution in https://github.com/osscontainertools/kaniko/pull/703

Also many thanks to @mosauter, @phoenix-frozen, and @cmellazchy for reporting issues fixed in this release.

## What's Changed
### Security
* github.com/docker/cli v29.4.1: CVE-2025-15558
* github.com/go-git/go-billy/v5 v5.8.0: CVE-2026-44973 CVE-2026-44740
* github.com/go-git/go-git/v5 v5.18.0: CVE-2026-45022
* go stdlib v1.26.2: CVE-2026-33811 CVE-2026-33814 CVE-2026-39820 CVE-2026-39836 CVE-2026-42499 CVE-2026-39823 CVE-2026-39825 CVE-2026-39826

### Bugfixes
* `kaniko-alpine` push fails with `UNAUTHORIZED` and TLS verification fails after pre-cleanup: https://github.com/osscontainertools/kaniko/pull/678
* COPY instructions silently skip files in the ignore list with no output at the default log level: https://github.com/osscontainertools/kaniko/pull/663

### Caching
* `FF_KANIKO_CACHE_PROBE_AFTER_MISS=false` keep probing the cache after a layer miss: by @iahsanGill in https://github.com/osscontainertools/kaniko/pull/703

### Maintenance
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.1.19 to 0.1.21: https://github.com/osscontainertools/kaniko/pull/670 https://github.com/osscontainertools/kaniko/pull/687
* build(deps): bump github.com/docker/cli from 29.4.1 to 29.5.0: https://github.com/osscontainertools/kaniko/pull/670 https://github.com/osscontainertools/kaniko/pull/687 https://github.com/osscontainertools/kaniko/pull/701
* build(deps): bump step-security/harden-runner from 2.19.0 to 2.19.3: https://github.com/osscontainertools/kaniko/pull/675 https://github.com/osscontainertools/kaniko/pull/699 https://github.com/osscontainertools/kaniko/pull/702
* build(deps): bump google.golang.org/api from 0.277.0 to 0.279.0: https://github.com/osscontainertools/kaniko/pull/681 https://github.com/osscontainertools/kaniko/pull/696
* build(deps): bump debian in /deploy: https://github.com/osscontainertools/kaniko/pull/683 https://github.com/osscontainertools/kaniko/pull/691
* build(deps): bump golang in /deploy: https://github.com/osscontainertools/kaniko/pull/682 https://github.com/osscontainertools/kaniko/pull/688 https://github.com/osscontainertools/kaniko/pull/692 https://github.com/osscontainertools/kaniko/pull/695 https://github.com/osscontainertools/kaniko/pull/698
* build(deps): bump github.com/go-git/go-billy/v5 from 5.8.0 to 5.9.0: https://github.com/osscontainertools/kaniko/pull/684
* build(deps): bump github.com/go-git/go-git/v5 from 5.18.0 to 5.19.0: https://github.com/osscontainertools/kaniko/pull/685
* build(deps): bump sigstore/cosign-installer from 4.1.1 to 4.1.2: https://github.com/osscontainertools/kaniko/pull/686
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.100.1 to 1.101.0: https://github.com/osscontainertools/kaniko/pull/687
* build(deps): bump github.com/docker/docker-credential-helpers from 0.9.6 to 0.9.7: https://github.com/osscontainertools/kaniko/pull/689
* build(deps): bump golang.org/x/sys from 0.43.0 to 0.44.0: https://github.com/osscontainertools/kaniko/pull/690
* build(deps): bump github.com/moby/buildkit from 0.29.0 to 0.30.0: https://github.com/osscontainertools/kaniko/pull/697
* build(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.6.4 to 1.7.0: https://github.com/osscontainertools/kaniko/pull/700

### Fork Related
* encode the release process as slash commands: https://github.com/osscontainertools/kaniko/pull/671
* harden CI: https://github.com/osscontainertools/kaniko/pull/664
* pin ubuntu:24.04 digest in test Dockerfiles to avoid OCI annotation mismatch: https://github.com/osscontainertools/kaniko/pull/680
* docs overhaul: https://github.com/osscontainertools/kaniko/pull/676
* improve integration test coverage: https://github.com/osscontainertools/kaniko/pull/669


# v1.27.4 Release 2026-04-30

## Community Update
Many thanks to @ehfd for reporting an issue fixed in this release.

## What's Changed
### Security
* github.com/go-git/go-git/v5 v5.17.2: CVE-2026-41506

### Bugfixes
* FROM-only stages produce an empty cross-stage cache key causing a panic on the next build when the source image changes: https://github.com/osscontainertools/kaniko/pull/656
* secrets with paths inside the kaniko dir fail when `KANIKO_DIR` points to a non-default location: https://github.com/osscontainertools/kaniko/pull/662

### Packaging
* `kaniko-alpine` image (`martizih/kaniko:alpine`): https://github.com/osscontainertools/kaniko/pull/647 https://github.com/osscontainertools/kaniko/pull/659

### Maintenance
* build(deps): bump github.com/go-git/go-git/v5 from 5.17.2 to 5.18.0: https://github.com/osscontainertools/kaniko/pull/646
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.41.5 to 1.41.7: https://github.com/osscontainertools/kaniko/pull/650 https://github.com/osscontainertools/kaniko/pull/665
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.15 to 1.32.17: https://github.com/osscontainertools/kaniko/pull/650 https://github.com/osscontainertools/kaniko/pull/665
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.1.16 to 0.1.19: https://github.com/osscontainertools/kaniko/pull/650 https://github.com/osscontainertools/kaniko/pull/654 https://github.com/osscontainertools/kaniko/pull/665
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.99.0 to 1.100.1: https://github.com/osscontainertools/kaniko/pull/650 https://github.com/osscontainertools/kaniko/pull/654 https://github.com/osscontainertools/kaniko/pull/665
* build(deps): bump github.com/docker/docker-credential-helpers from 0.9.5 to 0.9.6: https://github.com/osscontainertools/kaniko/pull/650
* build(deps): bump github.com/moby/moby/api from 1.54.1 to 1.54.2: https://github.com/osscontainertools/kaniko/pull/650
* build(deps): bump step-security/harden-runner from 2.18.0 to 2.19.0: https://github.com/osscontainertools/kaniko/pull/649
* build(deps): bump github.com/docker/cli from 29.4.0 to 29.4.1: https://github.com/osscontainertools/kaniko/pull/651
* build(deps): bump docker/setup-docker-action from 5.0.0 to 5.1.0: https://github.com/osscontainertools/kaniko/pull/657
* build(deps): bump google.golang.org/api from 0.276.0 to 0.277.0: https://github.com/osscontainertools/kaniko/pull/666

### Fork Related
* deprecate `--kaniko-dir` CLI flag, use the `KANIKO_DIR` environment variable instead (removal planned for v1.28.0): https://github.com/osscontainertools/kaniko/pull/653
* coverage report for integration tests: https://github.com/osscontainertools/kaniko/pull/660
* `FF_KANIKO_CACHE_LOOKAHEAD=false` precompute final cache keys for all stages before build: https://github.com/osscontainertools/kaniko/pull/542
* add assertions throughout the build to enforce invariants: https://github.com/osscontainertools/kaniko/pull/621


# v1.27.3 Release 2026-04-17

## What's Changed
### Security
* go stdlib v1.26.1: CVE-2026-32280 CVE-2026-33810 CVE-2026-32281 CVE-2026-32283 CVE-2026-32282 CVE-2026-32289 CVE-2026-32288
* github.com/go-jose/go-jose/v4 v4.1.3: CVE-2026-34986
* go.opentelemetry.io/otel/sdk v1.42.0: CVE-2026-39883

### Bugfixes
* ARG values leak across sibling stages in multi-stage builds: https://github.com/osscontainertools/kaniko/pull/623

### Standardization
* `FF_KANIKO_VOLUME_SKIP_MKDIR=false` skip implicit mkdir in `VOLUME`: https://github.com/osscontainertools/kaniko/pull/638
* `FF_KANIKO_PRESERVE_HARDLINKS=false` preserve hardlinks during `COPY --from`: https://github.com/osscontainertools/kaniko/pull/630
* `FF_KANIKO_BUILDKIT_ARG_ENV_PRECEDENCE=false` upstream ENV shadows local ARG: https://github.com/osscontainertools/kaniko/pull/624
* `FF_KANIKO_RUN_MOUNT_BIND=false` support for `RUN --mount=type=bind`: https://github.com/osscontainertools/kaniko/pull/615

### Usability
* `FF_KANIKO_OCI_SCRATCH_BASE=false` oci scratch base image: https://github.com/osscontainertools/kaniko/pull/612

### Maintenance
* build(deps): bump github.com/go-jose/go-jose/v4 from 4.1.3 to 4.1.4: https://github.com/osscontainertools/kaniko/pull/617
* build(deps): bump google.golang.org/api from 0.273.1 to 0.276.0: https://github.com/osscontainertools/kaniko/pull/620 https://github.com/osscontainertools/kaniko/pull/628 https://github.com/osscontainertools/kaniko/pull/643
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.13 to 1.32.15: https://github.com/osscontainertools/kaniko/pull/619 https://github.com/osscontainertools/kaniko/pull/644
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.1.13 to 0.1.16: https://github.com/osscontainertools/kaniko/pull/619 https://github.com/osscontainertools/kaniko/pull/632 https://github.com/osscontainertools/kaniko/pull/644
* build(deps): bump github.com/moby/moby/api from 1.54.0 to 1.54.1: https://github.com/osscontainertools/kaniko/pull/619
* build(deps): bump cloud.google.com/go/storage from 1.61.3 to 1.62.1: https://github.com/osscontainertools/kaniko/pull/625 https://github.com/osscontainertools/kaniko/pull/639
* build(deps): bump github.com/google/go-containerregistry from 0.21.3 to 0.21.5: https://github.com/osscontainertools/kaniko/pull/627 https://github.com/osscontainertools/kaniko/pull/636
* build(deps): bump github.com/docker/cli from 29.3.1+incompatible to 29.4.0+incompatible: https://github.com/osscontainertools/kaniko/pull/629
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.98.0 to 1.99.0: https://github.com/osscontainertools/kaniko/pull/632
* build(deps): bump golang.org/x/sys from 0.42.0 to 0.43.0: https://github.com/osscontainertools/kaniko/pull/633
* build(deps): bump golang from 1.26.1 to 1.26.2: https://github.com/osscontainertools/kaniko/pull/631
* build(deps): bump step-security/harden-runner from 2.16.1 to 2.18.0: https://github.com/osscontainertools/kaniko/pull/634 https://github.com/osscontainertools/kaniko/pull/642
* build(deps): bump docker/build-push-action from 7.0.0 to 7.1.0: https://github.com/osscontainertools/kaniko/pull/635

### Fork Related
* drop skopeo in integration tests: https://github.com/osscontainertools/kaniko/pull/593
* integration test crosstalk: https://github.com/osscontainertools/kaniko/pull/599
* TestExpectError: https://github.com/osscontainertools/kaniko/pull/608
* `FF_KANIKO_INFER_CROSS_STAGE_CACHE_KEY=false` infer crossstage cache key: https://github.com/osscontainertools/kaniko/pull/618 https://github.com/osscontainertools/kaniko/pull/641


# v1.27.2 Release 2026-04-02

## What's Changed
### Security
* github.com/moby/buildkit 0.28.0: CVE-2026-33747 CVE-2026-33748
* github.com/go-git/go-git/v5 5.17.0: CVE-2026-34165 CVE-2026-33762
* prevent hijacking via `COPY --from=<image>`: https://github.com/osscontainertools/kaniko/pull/586

### Standardization
* activate dockerfile linter: https://github.com/osscontainertools/kaniko/pull/590
* `FF_KANIKO_NO_PROPAGATE_ANNOTATIONS=false` stop propagating base image annotations: https://github.com/osscontainertools/kaniko/pull/566 https://github.com/osscontainertools/kaniko/pull/605

### Maintenance
* build(deps): bump github.com/minio/highwayhash from 1.0.3 to 1.0.4 in the gomod group: https://github.com/osscontainertools/kaniko/pull/592
* build(deps): bump github.com/containerd/platforms from 1.0.0-rc.2 to 1.0.0-rc.4: https://github.com/osscontainertools/kaniko/pull/596 https://github.com/osscontainertools/kaniko/pull/614
* build(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.1.10 to 0.1.13: https://github.com/osscontainertools/kaniko/pull/597 https://github.com/osscontainertools/kaniko/pull/604 https://github.com/osscontainertools/kaniko/pull/613
* build(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.97.1 to 1.98.0: https://github.com/osscontainertools/kaniko/pull/597 https://github.com/osscontainertools/kaniko/pull/604 https://github.com/osscontainertools/kaniko/pull/613
* build(deps): bump github.com/moby/patternmatcher from 0.6.0 to 0.6.1 in the gomod group: https://github.com/osscontainertools/kaniko/pull/598
* build(deps): bump github.com/moby/buildkit from 0.28.0 to 0.29.0 in the gomod group: https://github.com/osscontainertools/kaniko/pull/600 https://github.com/osscontainertools/kaniko/pull/611
* build(deps): bump sigstore/cosign-installer from 4.1.0 to 4.1.1 in the actions group: https://github.com/osscontainertools/kaniko/pull/601
* build(deps): bump github.com/docker/cli from 29.3.0+incompatible to 29.3.1+incompatible in the gomod group: https://github.com/osscontainertools/kaniko/pull/602
* build(deps): bump google.golang.org/api from 0.272.0 to 0.273.1: https://github.com/osscontainertools/kaniko/pull/603 https://github.com/osscontainertools/kaniko/pull/613
* build(deps): bump github.com/aws/aws-sdk-go-v2 from 1.41.4 to 1.41.5: https://github.com/osscontainertools/kaniko/pull/604
* build(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.12 to 1.32.13: https://github.com/osscontainertools/kaniko/pull/604
* build(deps): bump github.com/go-git/go-git/v5 from 5.17.0 to 5.17.2 in the gomod group: https://github.com/osscontainertools/kaniko/pull/606 https://github.com/osscontainertools/kaniko/pull/610
* build(deps): bump actions/setup-go from 6.3.0 to 6.4.0 in the actions group: https://github.com/osscontainertools/kaniko/pull/607
* build(deps): bump step-security/harden-runner from 2.16.0 to 2.16.1 in the actions group: https://github.com/osscontainertools/kaniko/pull/609

### Fork Related
* normalize images in integration-tests: https://github.com/osscontainertools/kaniko/pull/570
* docs: https://github.com/osscontainertools/kaniko/pull/589

### Refactorings
* linter: perfsprint: https://github.com/osscontainertools/kaniko/pull/551
* linter: bodyclose: https://github.com/osscontainertools/kaniko/pull/594


# v1.27.1 Release 2026-03-19

## What's Changed
### Security
* google.golang.org/grpc v1.79.1: CVE-2026-33186
* go stdlib v1.26.0: CVE-2026-27137 CVE-2026-25679 CVE-2026-27142 CVE-2026-27138 CVE-2026-27139
* prevent hijacking via `ONBUILD COPY`: https://github.com/osscontainertools/kaniko/pull/587

### Maintenance
* chore(deps): bump step-security/harden-runner from 2.15.0 to 2.16.0: https://github.com/osscontainertools/kaniko/pull/563 https://github.com/osscontainertools/kaniko/pull/579
* chore(deps): bump docker/build-push-action from 6.19.2 to 7.0.0: https://github.com/osscontainertools/kaniko/pull/564
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.1.7 to 0.1.10 : https://github.com/osscontainertools/kaniko/pull/565 https://github.com/osscontainertools/kaniko/pull/576 https://github.com/osscontainertools/kaniko/pull/578
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.96.3 to 1.97.1: https://github.com/osscontainertools/kaniko/pull/565 https://github.com/osscontainertools/kaniko/pull/576 https://github.com/osscontainertools/kaniko/pull/578
* chore(deps): bump golang from 1.26.0 to 1.26.1 in /deploy: https://github.com/osscontainertools/kaniko/pull/562
* chore(deps): bump golang.org/x/sync from 0.19.0 to 0.20.0: https://github.com/osscontainertools/kaniko/pull/567
* chore(deps): bump golang.org/x/sys from 0.41.0 to 0.42.0: https://github.com/osscontainertools/kaniko/pull/568
* chore(deps): bump google.golang.org/api from 0.269.0 to 0.272.0: https://github.com/osscontainertools/kaniko/pull/569 https://github.com/osscontainertools/kaniko/pull/573 https://github.com/osscontainertools/kaniko/pull/580
* chore(deps): bump cloud.google.com/go/storage from 1.60.0 to 1.61.3: https://github.com/osscontainertools/kaniko/pull/572 https://github.com/osscontainertools/kaniko/pull/574 https://github.com/osscontainertools/kaniko/pull/575 https://github.com/osscontainertools/kaniko/pull/576
* chore(deps): bump sigstore/cosign-installer from 4.0.0 to 4.1.0: https://github.com/osscontainertools/kaniko/pull/571
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.41.3 to 1.41.4: https://github.com/osscontainertools/kaniko/pull/578
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.11 to 1.32.12: https://github.com/osscontainertools/kaniko/pull/578
* chore(deps): bump github.com/google/go-containerregistry from 0.21.2 to 0.21.3: https://github.com/osscontainertools/kaniko/pull/583
* chore(deps): bump google.golang.org/grpc from 1.79.2 to 1.79.3: https://github.com/osscontainertools/kaniko/pull/585

### Fork Related
* bump integration test target docker from 28.5.2 to 29.2.1: https://github.com/osscontainertools/kaniko/pull/533

### Refactorings
* linter: formatters: https://github.com/osscontainertools/kaniko/pull/549
* linter: staticcheck: https://github.com/osscontainertools/kaniko/pull/550
* linter: modernize: https://github.com/osscontainertools/kaniko/pull/552
* linter: unused: https://github.com/osscontainertools/kaniko/pull/553
* linter: usestdlibvars: https://github.com/osscontainertools/kaniko/pull/581


# v1.27.0 Release 2026-03-05
## Update Notice
In this Release we activated two feature-flags:
* [FF_KANIKO_RUN_MOUNT_SECRET](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_run_mount_secret)
* [FF_KANIKO_OCI_STAGES](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_oci_stages)

This will allow you to use the `type=secret` mount option in your dockerfile `RUN` steps.
```dockerfile
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
  uv pip install -r requirements.txt
```

**Note:** The secret is not stored securely during the build and may be recoverable by other `RUN` steps even without explicitly mounting it. It should therefore not be considered confidential within the context of the build. The secret is never added to the image and never pushed.

**Note:** The mediatype of your output image might change from dockerv2 to ociv1, if it's a multistage build and the base image is ociv1, as we no longer enforce dockerv2 during stage transitions.

You can roll-back those changes by overriding them in the environment ie.
```yaml
job:
  variables:
    FF_KANIKO_RUN_MOUNT_SECRET: "0"
    FF_KANIKO_OCI_STAGES: "0"
```
Please also notify us by [filing a new issue](https://github.com/osscontainertools/kaniko/issues/new/choose).

We further deprecated these feature-flags and cli-options:
* `FF_KANIKO_RUN_MOUNT_CACHE`
* `FF_KANIKO_NEW_CACHE_LAYOUT`
* `--skip-unused-stages`

They have no effect and can be removed.

If you rely on `--skip-unused-stages` to build multiple stages, you can now explicitly target multiple stages in a single build instead:
```bash
--target final --target test
```

**Note:** The order is important to avoid accidentally pushing the wrong image. The convention introduced here is that the first target listed denotes the image that will be pushed, if a push is desired. There is currently no option to push multiple targets.
 
## Community Update
Many thanks to @sentoz for reporting an issue fixed in this release.

## What's Changed
### Security
* go.opentelemetry.io/otel/sdk 1.39.0: CVE-2026-24051
* github.com/cloudflare/circl 1.6.1: CVE-2026-1229

### Bugfixes
* `FF_KANIKO_CLEAN_KANIKO_DIR=true` `--cleanup` causes push to fail: https://github.com/osscontainertools/kaniko/pull/532

### Performance
* allow squashing pure copydependencies again: https://github.com/osscontainertools/kaniko/pull/488

### Usability
* multitarget builds - part 1: https://github.com/osscontainertools/kaniko/pull/485
* activate featureflags for v1.27.0 release: https://github.com/osscontainertools/kaniko/pull/554

### Maintenance
* chore(deps): bump github.com/google/go-containerregistry from 0.20.7 to 0.21.2: https://github.com/osscontainertools/kaniko/pull/519 https://github.com/osscontainertools/kaniko/pull/525 https://github.com/osscontainertools/kaniko/pull/544
* chore(deps): bump google.golang.org/api from 0.267.0 to 0.269.0: https://github.com/osscontainertools/kaniko/pull/522 https://github.com/osscontainertools/kaniko/pull/528
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.41.1 to 1.41.3: https://github.com/osscontainertools/kaniko/pull/521 https://github.com/osscontainertools/kaniko/pull/547
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.9 to 1.32.11: https://github.com/osscontainertools/kaniko/pull/521 https://github.com/osscontainertools/kaniko/pull/547
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.1.4 to 0.1.7: https://github.com/osscontainertools/kaniko/pull/521 https://github.com/osscontainertools/kaniko/pull/538 https://github.com/osscontainertools/kaniko/pull/547
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.96.0 to 1.96.3: https://github.com/osscontainertools/kaniko/pull/521 https://github.com/osscontainertools/kaniko/pull/538 https://github.com/osscontainertools/kaniko/pull/547
* chore(deps): bump github.com/go-git/go-billy/v5 from 5.7.0 to 5.8.0: https://github.com/osscontainertools/kaniko/pull/526
* chore(deps): bump step-security/harden-runner from 2.14.2 to 2.15.0: https://github.com/osscontainertools/kaniko/pull/527
* chore(deps): bump github.com/go-git/go-git/v5 from 5.16.5 to 5.17.0: https://github.com/osscontainertools/kaniko/pull/530
* chore(deps): bump github.com/cloudflare/circl from 1.6.1 to 1.6.3: https://github.com/osscontainertools/kaniko/pull/531
* chore(deps): bump actions/setup-go from 6.2.0 to 6.3.0: https://github.com/osscontainertools/kaniko/pull/534
* chore(deps): bump docker/setup-docker-action from 4.7.0 to 5.0.0: https://github.com/osscontainertools/kaniko/pull/543
* chore(deps): bump github.com/moby/buildkit from 0.27.1 to 0.28.0: https://github.com/osscontainertools/kaniko/pull/548
* chore(deps): bump docker/setup-qemu-action from 3.7.0 to 4.0.0: https://github.com/osscontainertools/kaniko/pull/546
* chore(deps): bump docker/login-action from 3 to 4: https://github.com/osscontainertools/kaniko/pull/545
* chore(deps): bump github.com/awslabs/amazon-ecr-credential-helper/ecr-login from 0.11.0 to 0.12.0: https://github.com/osscontainertools/kaniko/pull/541
* chore(deps): bump go.opentelemetry.io/otel/sdk from 1.39.0 to 1.40.0: https://github.com/osscontainertools/kaniko/pull/540
* chore(deps): bump docker/setup-buildx-action from 3.12.0 to 4.0.0: https://github.com/osscontainertools/kaniko/pull/558
* chore(deps): bump github.com/moby/moby/api from 1.53.0 to 1.54.0: https://github.com/osscontainertools/kaniko/pull/557
* chore(deps): bump dominikh/staticcheck-action from 1.4.0 to 1.4.1: https://github.com/osscontainertools/kaniko/pull/556
* chore(deps): bump github.com/docker/cli from 29.2.1+incompatible to 29.3.0+incompatible: https://github.com/osscontainertools/kaniko/pull/555

### Fork Related
* docs: https://github.com/osscontainertools/kaniko/pull/517 https://github.com/osscontainertools/kaniko/pull/536

### Refactorings
* cache-lookahead refactoring - part 2: https://github.com/osscontainertools/kaniko/pull/518
* drop redundant saveStage function: https://github.com/osscontainertools/kaniko/pull/520
* minor fixes: https://github.com/osscontainertools/kaniko/pull/537


# v1.26.6 Release 2026-02-19
## Community Update
Many thanks to @Mynacol for reporting an issue fixed in this release.

## What's Changed
### Security
* github.com/go-git/go-git/v5 5.16.4: CVE-2026-25934

### Bugfixes
* refs/pull is not a valid branchname: https://github.com/osscontainertools/kaniko/pull/509
* persist secret files: https://github.com/osscontainertools/kaniko/pull/512

### Standardization
* `FF_KANIKO_COPY_CHMOD_ON_IMPLICIT_DIRS=false` add buildkit compatibility mode: https://github.com/osscontainertools/kaniko/pull/510

### Maintenance
* chore(deps): bump golang.org/x/sys from 0.40.0 to 0.41.0: https://github.com/osscontainertools/kaniko/pull/498
* chore(deps): bump step-security/harden-runner from 2.14.1 to 2.14.2: https://github.com/osscontainertools/kaniko/pull/499
* chore(deps): bump github.com/go-git/go-git/v5 from 5.16.4 to 5.16.5: https://github.com/osscontainertools/kaniko/pull/500
* chore(deps): bump google.golang.org/api from 0.265.0 to 0.267.0: https://github.com/osscontainertools/kaniko/pull/503 https://github.com/osscontainertools/kaniko/pull/514
* chore(deps): bump cloud.google.com/go/storage from 1.59.2 to 1.60.0: https://github.com/osscontainertools/kaniko/pull/502
* chore(deps): bump golang from 1.25.7 to 1.26.0 in /deploy: https://github.com/osscontainertools/kaniko/pull/501
* chore(deps): bump docker/build-push-action from 6.18.0 to 6.19.2: https://github.com/osscontainertools/kaniko/pull/504 https://github.com/osscontainertools/kaniko/pull/505 https://github.com/osscontainertools/kaniko/pull/506
* chore(deps): bump github.com/GoogleCloudPlatform/docker-credential-gcr/v2 from 2.1.31 to 2.1.32: https://github.com/osscontainertools/kaniko/pull/513
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.7 to 1.32.9: https://github.com/osscontainertools/kaniko/pull/513 https://github.com/osscontainertools/kaniko/pull/515
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager from 0.1.2 to 0.1.4: https://github.com/osscontainertools/kaniko/pull/513 https://github.com/osscontainertools/kaniko/pull/515

### Fork Related
* golden tests: https://github.com/osscontainertools/kaniko/pull/486
* update docs: https://github.com/osscontainertools/kaniko/pull/495
* rollback & freeze docker version in integration tests: https://github.com/osscontainertools/kaniko/pull/508

### Refactorings
* cache lookahead refactoring: https://github.com/osscontainertools/kaniko/pull/330
* move resolveCrossStageCommands forwards: https://github.com/osscontainertools/kaniko/pull/337
* staticcheck: github.com/aws/aws-sdk-go-v2/feature/s3/manager is deprecated: https://github.com/osscontainertools/kaniko/pull/497


# v1.26.5 Release 2026-02-05
## Community Update
@Bixilon made their first contribution in https://github.com/osscontainertools/kaniko/pull/458

Also many thanks to @BlackTurtle123 and @xathon for reporting the issues fixed in this release.

## What's Changed
### Security
* go stdlib v1.25.5: CVE-2025-61726 CVE-2025-61728 CVE-2025-61730 CVE-2025-68121

### Bugfixes
* dockerfile: don't use `+x` for chmod: by @Bixilon in https://github.com/osscontainertools/kaniko/pull/458
* fix `KANIKO_DIR` bootstrapping: https://github.com/osscontainertools/kaniko/pull/475
* cache mount fails to rename across filesystems: https://github.com/osscontainertools/kaniko/pull/455
* cleanup kaniko workspace on failure too: https://github.com/osscontainertools/kaniko/pull/453

### Standardization
* resolve remote `ONBUILD` instructions: https://github.com/osscontainertools/kaniko/pull/354

### Usability
* dynamically determine kanikoDir: https://github.com/osscontainertools/kaniko/pull/454

### Maintenance
* chore(deps): bump cloud.google.com/go/storage from 1.58.0 to 1.59.2: https://github.com/osscontainertools/kaniko/pull/457 https://github.com/osscontainertools/kaniko/pull/461 https://github.com/osscontainertools/kaniko/pull/482
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.41.0 to 1.41.1: https://github.com/osscontainertools/kaniko/pull/456
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.6 to 1.32.7: https://github.com/osscontainertools/kaniko/pull/456
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.20.18 to 1.21.1: https://github.com/osscontainertools/kaniko/pull/456 https://github.com/osscontainertools/kaniko/pull/467 https://github.com/osscontainertools/kaniko/pull/482
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.95.0 to 1.96.0: https://github.com/osscontainertools/kaniko/pull/456 https://github.com/osscontainertools/kaniko/pull/482
* chore(deps): bump actions/setup-go from 6.1.0 to 6.2.0: https://github.com/osscontainertools/kaniko/pull/459
* chore(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.6.3 to 1.6.4: https://github.com/osscontainertools/kaniko/pull/460
* chore(deps): bump google.golang.org/api from 0.259.0 to 0.265.0: https://github.com/osscontainertools/kaniko/pull/462 https://github.com/osscontainertools/kaniko/pull/469 https://github.com/osscontainertools/kaniko/pull/472 https://github.com/osscontainertools/kaniko/pull/479 https://github.com/osscontainertools/kaniko/pull/484 https://github.com/osscontainertools/kaniko/pull/490
* chore(deps): bump github.com/sirupsen/logrus from 1.9.3 to 1.9.4: https://github.com/osscontainertools/kaniko/pull/463
* chore(deps): bump github.com/docker/cli from 29.1.4+incompatible to 29.2.1+incompatible: https://github.com/osscontainertools/kaniko/pull/465 https://github.com/osscontainertools/kaniko/pull/478 https://github.com/osscontainertools/kaniko/pull/489
* chore(deps): bump actions/checkout from 6.0.1 to 6.0.2: https://github.com/osscontainertools/kaniko/pull/471
* chore(deps): bump golang from 1.25.5 to 1.25.7: https://github.com/osscontainertools/kaniko/pull/466 https://github.com/osscontainertools/kaniko/pull/491
* chore(deps): bump github.com/moby/buildkit from 0.26.3 to 0.27.1: https://github.com/osscontainertools/kaniko/pull/470 https://github.com/osscontainertools/kaniko/pull/483
* chore(deps): bump step-security/harden-runner from 2.14.0 to 2.14.1: https://github.com/osscontainertools/kaniko/pull/476
* chore(deps): bump github.com/moby/moby/api from 1.52.0 to 1.53.0: https://github.com/osscontainertools/kaniko/pull/477
* chore(deps): bump imjasonh/setup-crane from 0.4 to 0.5: https://github.com/osscontainertools/kaniko/pull/492


# v1.26.4 Release 2026-01-09
## Community Update
* @mesaglio made their first contribution in https://github.com/osscontainertools/kaniko/pull/435
* @nejch made their first contribution in https://github.com/osscontainertools/kaniko/pull/445

## What's Changed
### Standardization
* Skip chown/chmod for paths in ignore list: by @mesaglio in https://github.com/osscontainertools/kaniko/pull/435
* `FF_KANIKO_RUN_VIA_TINI=false` reap zombie processes: https://github.com/osscontainertools/kaniko/pull/211 https://github.com/osscontainertools/kaniko/pull/450

### Performance
* `FF_KANIKO_OCI_WARMER=false` ocilayout warmer: https://github.com/osscontainertools/kaniko/pull/307

### Maintenance
* chore(deps): bump github.com/go-git/go-billy/v5 from 5.6.2 to 5.7.0: https://github.com/osscontainertools/kaniko/pull/423
* chore(deps): bump golang.org/x/sync from 0.18.0 to 0.19.0: https://github.com/osscontainertools/kaniko/pull/424
* chore(deps): bump golang.org/x/sys from 0.38.0 to 0.40.0: https://github.com/osscontainertools/kaniko/pull/425 https://github.com/osscontainertools/kaniko/pull/448
* chore(deps): bump golang.org/x/net from 0.47.0 to 0.48.0: https://github.com/osscontainertools/kaniko/pull/429
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.32.3 to 1.32.6: https://github.com/osscontainertools/kaniko/pull/427 https://github.com/osscontainertools/kaniko/pull/431 https://github.com/osscontainertools/kaniko/pull/434
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.20.13 to 1.20.18: https://github.com/osscontainertools/kaniko/pull/427 https://github.com/osscontainertools/kaniko/pull/431 https://github.com/osscontainertools/kaniko/pull/433 https://github.com/osscontainertools/kaniko/pull/434 https://github.com/osscontainertools/kaniko/pull/441
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.93.0 to 1.95.0: https://github.com/osscontainertools/kaniko/pull/427 https://github.com/osscontainertools/kaniko/pull/431 https://github.com/osscontainertools/kaniko/pull/433 https://github.com/osscontainertools/kaniko/pull/441
* chore(deps): bump step-security/harden-runner from 2.13.3 to 2.14.0: https://github.com/osscontainertools/kaniko/pull/430
* chore(deps): bump github.com/docker/cli from 29.1.2+incompatible to 29.1.4+incompatible: https://github.com/osscontainertools/kaniko/pull/432 https://github.com/osscontainertools/kaniko/pull/451
* chore(deps): github.com/moby/buildkit from 0.26.2 to 0.26.3: https://github.com/osscontainertools/kaniko/pull/434
* chore(deps): bump google.golang.org/api from 0.257.0 to 0.259.0: https://github.com/osscontainertools/kaniko/pull/436 https://github.com/osscontainertools/kaniko/pull/447
* chore(deps): bump docker/setup-buildx-action from 3.11.1 to 3.12.0: https://github.com/osscontainertools/kaniko/pull/437
* chore(deps): bump github.com/moby/go-archive from 0.1.0 to 0.2.0: https://github.com/osscontainertools/kaniko/pull/438
* chore(deps): bump github.com/GoogleCloudPlatform/docker-credential-gcr/v2 from 2.1.30 to 2.1.31: https://github.com/osscontainertools/kaniko/pull/439
* chore(deps): bump github.com/docker/docker-credential-helpers from 0.9.4 to 0.9.5: https://github.com/osscontainertools/kaniko/pull/451

### Fork Related
* update docs: https://github.com/osscontainertools/kaniko/pull/426
* chore(ci): run staticcheck: by @nejch in https://github.com/osscontainertools/kaniko/pull/445

### Refactorings
* staticcheck: golang.org/x/net/context is deprecated: https://github.com/osscontainertools/kaniko/pull/442


# v1.26.3 Release 2025-12-05
## Community Update
We thank our sponsor **[L3montree](https://l3montree.com)** for their generous support and commitment to open-source sustainability.

@brandon1024 made their first contribution in https://github.com/osscontainertools/kaniko/pull/407

## What's Changed
### Security
* go stdlib v1.25.4: CVE-2025-61729 CVE-2025-61727

### Standardization
* cache mount option implements additional flags: https://github.com/osscontainertools/kaniko/pull/390
* `FF_KANIKO_RUN_MOUNT_SECRET=false` secret mounts: https://github.com/osscontainertools/kaniko/pull/391 https://github.com/osscontainertools/kaniko/pull/409

### Usability
* new subcommand `executor login` to authenticate with a registry: by @brandon1024 in https://github.com/osscontainertools/kaniko/pull/407

### Maintenance
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.31.20 to 1.32.3: https://github.com/osscontainertools/kaniko/pull/400 https://github.com/osscontainertools/kaniko/pull/406 https://github.com/osscontainertools/kaniko/pull/408 https://github.com/osscontainertools/kaniko/pull/418
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.20.7 to 1.20.13: https://github.com/osscontainertools/kaniko/pull/399 https://github.com/osscontainertools/kaniko/pull/406 https://github.com/osscontainertools/kaniko/pull/408 https://github.com/osscontainertools/kaniko/pull/418
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.90.2 to 1.92.1: https://github.com/osscontainertools/kaniko/pull/399 https://github.com/osscontainertools/kaniko/pull/408
* chore(deps): bump github.com/moby/buildkit from 0.26.1 to 0.26.2: https://github.com/osscontainertools/kaniko/pull/399
* chore(deps): bump actions/checkout from 5.0.1 to 6.0.1: https://github.com/osscontainertools/kaniko/pull/405 https://github.com/osscontainertools/kaniko/pull/415
* chore(deps): bump github.com/go-git/go-git/v5 from 5.16.3 to 5.16.4: https://github.com/osscontainertools/kaniko/pull/406
* chore(deps): bump github.com/google/go-containerregistry from 0.20.6 to 0.20.7: https://github.com/osscontainertools/kaniko/pull/408
* chore(deps): bump github.com/docker/cli from 29.0.3+incompatible to 29.1.2+incompatible: https://github.com/osscontainertools/kaniko/pull/411 https://github.com/osscontainertools/kaniko/pull/418
* chore(deps): bump step-security/harden-runner from 2.13.2 to 2.13.3: https://github.com/osscontainertools/kaniko/pull/412
* chore(deps): bump google.golang.org/api from 0.256.0 to 0.257.0: https://github.com/osscontainertools/kaniko/pull/417
* chore(deps): bump golang from 1.25.4 to 1.25.5: https://github.com/osscontainertools/kaniko/pull/414
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.40.0 to 1.40.1: https://github.com/osscontainertools/kaniko/pull/418
* chore(deps): bump github.com/spf13/cobra from 1.10.1 to 1.10.2: https://github.com/osscontainertools/kaniko/pull/418
* chore(deps): bump cloud.google.com/go/storage from 1.57.2 to 1.58.0: https://github.com/osscontainertools/kaniko/pull/421

### Fork Related
* docs update: https://github.com/osscontainertools/kaniko/pull/403
* sponsorships: https://github.com/osscontainertools/kaniko/pull/413
* ci: rework for clarity: by @babs in https://github.com/osscontainertools/kaniko/pull/419


# v1.26.2 Release 2025-11-20

## What's Changed
### Security
* golang.org/x/crypto 0.44.0: CVE-2025-47914 CVE-2025-58181

### Usability
* fix harbor authentication: https://github.com/osscontainertools/kaniko/pull/369

### Packaging
* ci: rework, use GHCR as primary, separate dev builds from release: by @babs in https://github.com/osscontainertools/kaniko/pull/368 https://github.com/osscontainertools/kaniko/pull/371

### Maintenance
* chore(deps): bump github.com/moby/moby/api from 1.52.0-beta.4 to  1.52.0: https://github.com/osscontainertools/kaniko/pull/367 https://github.com/osscontainertools/kaniko/pull/377
* chore(deps): bump golang.org/x/sync from 0.17.0 to 0.18.0: https://github.com/osscontainertools/kaniko/pull/374
* chore(deps): bump golang.org/x/sys from 0.37.0 to 0.38.0: https://github.com/osscontainertools/kaniko/pull/373
* chore(deps): bump github.com/awslabs/amazon-ecr-credential-helper/ecr-login from 0.10.1 to 0.11.0: https://github.com/osscontainertools/kaniko/pull/376
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.31.17 to 1.31.20: https://github.com/osscontainertools/kaniko/pull/375 https://github.com/osscontainertools/kaniko/pull/383 https://github.com/osscontainertools/kaniko/pull/386
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.20.4 to 1.20.7: https://github.com/osscontainertools/kaniko/pull/375 https://github.com/osscontainertools/kaniko/pull/383 https://github.com/osscontainertools/kaniko/pull/386
* chore(deps): bump google.golang.org/api from 0.255.0 to 0.256.0: https://github.com/osscontainertools/kaniko/pull/384
* chore(deps): bump golang.org/x/net from 0.46.0 to 0.47.0: https://github.com/osscontainertools/kaniko/pull/385
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.90.0 to 1.90.2: https://github.com/osscontainertools/kaniko/pull/383 https://github.com/osscontainertools/kaniko/pull/386
* chore(deps): bump github.com/moby/buildkit from 0.25.2 to 0.26.1: https://github.com/osscontainertools/kaniko/pull/387 https://github.com/osscontainertools/kaniko/pull/395
* chore(deps): bump cloud.google.com/go/storage from 1.57.1 to 1.57.2: https://github.com/osscontainertools/kaniko/pull/395
* chore(deps): bump actions/checkout from 5.0.0 to 5.0.1: https://github.com/osscontainertools/kaniko/pull/396
* chore(deps): bump golang.org/x/crypto from 0.44.0 to 0.45.0: https://github.com/osscontainertools/kaniko/pull/397
* chore(deps): bump actions/setup-go from 6.0.0 to 6.1.0: https://github.com/osscontainertools/kaniko/pull/398
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.39.6 to 1.40.0: https://github.com/osscontainertools/kaniko/pull/401

### Fork Related
* update security overview: https://github.com/osscontainertools/kaniko/pull/366
* readd maximize disk space: https://github.com/osscontainertools/kaniko/pull/392

### Refactorings
* replace github.com/pkg/errors with stdlib errors: by @BobDu in https://github.com/osscontainertools/kaniko/pull/370
* staticcheck: global aws endpoint resolver is deprecated: https://github.com/osscontainertools/kaniko/pull/378
* staticcheck: archive.Compression is deprecated: https://github.com/osscontainertools/kaniko/pull/380
* staticcheck: xattrs is deprecated: https://github.com/osscontainertools/kaniko/pull/379
* unittests should call makeKanikoStages directly: https://github.com/osscontainertools/kaniko/pull/356
* staticcheck: code quality: https://github.com/osscontainertools/kaniko/pull/372


# v1.26.1 Release 2025-11-07
## Community Update
Please welcome our new maintainers: @0hlov3 @babs @BobDu and @nejch

If you're interested in joining our community too, please reach out here:
https://github.com/osscontainertools/kaniko/discussions/304

Also many thanks to @Ashex @ehfd and @YevheniiSemendiak for reporting the issues fixed in this release.

## What's Changed
### Bugfixes
* squashing breaks `ONBUILD` instructions: https://github.com/osscontainertools/kaniko/pull/339
* image-index digests causes warmer cache misses: https://github.com/osscontainertools/kaniko/pull/321
* fix copy capabilities: https://github.com/osscontainertools/kaniko/pull/343

### Performance
* recompute whether a stage must be saved: https://github.com/osscontainertools/kaniko/pull/335
* port digest optimization to warmer: https://github.com/osscontainertools/kaniko/pull/325
* `FF_KANIKO_DISABLE_HTTP2=false` stop forcing http/2.0: https://github.com/osscontainertools/kaniko/pull/340

### Packaging
* publish images to ghcr: by @babs in https://github.com/osscontainertools/kaniko/pull/329 https://github.com/osscontainertools/kaniko/pull/353

### Maintenance
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.39.2 to 1.39.6: https://github.com/osscontainertools/kaniko/pull/317 https://github.com/osscontainertools/kaniko/pull/331 https://github.com/osscontainertools/kaniko/pull/349 https://github.com/osscontainertools/kaniko/pull/359
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.31.12 to 1.31.17: https://github.com/osscontainertools/kaniko/pull/317 https://github.com/osscontainertools/kaniko/pull/327 https://github.com/osscontainertools/kaniko/pull/331 https://github.com/osscontainertools/kaniko/pull/349 https://github.com/osscontainertools/kaniko/pull/359
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.19.12 to 1.20.4: https://github.com/osscontainertools/kaniko/pull/317 https://github.com/osscontainertools/kaniko/pull/327 https://github.com/osscontainertools/kaniko/pull/331 https://github.com/osscontainertools/kaniko/pull/341 https://github.com/osscontainertools/kaniko/pull/344 https://github.com/osscontainertools/kaniko/pull/349 https://github.com/osscontainertools/kaniko/pull/359 https://github.com/osscontainertools/kaniko/pull/363
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.88.4 to 1.90.0: https://github.com/osscontainertools/kaniko/pull/317 https://github.com/osscontainertools/kaniko/pull/327 https://github.com/osscontainertools/kaniko/pull/331 https://github.com/osscontainertools/kaniko/pull/344 https://github.com/osscontainertools/kaniko/pull/359 https://github.com/osscontainertools/kaniko/pull/363
* chore(deps): bump sigstore/cosign-installer from 3.10.0 to 4.0.0: https://github.com/osscontainertools/kaniko/pull/318 https://github.com/osscontainertools/kaniko/pull/349
* chore(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.6.2 to 1.6.3: https://github.com/osscontainertools/kaniko/pull/319
* chore(deps): bump google.golang.org/api from 0.252.0 to 0.255.0: https://github.com/osscontainertools/kaniko/pull/328 https://github.com/osscontainertools/kaniko/pull/345 https://github.com/osscontainertools/kaniko/pull/361
* chore(deps): bump cloud.google.com/go/storage from 1.57.0 to 1.57.1: https://github.com/osscontainertools/kaniko/pull/346
* chore(deps): bump github.com/moby/moby/api from 1.52.0-beta.2 to 1.52.0-beta.4: https://github.com/osscontainertools/kaniko/pull/348 https://github.com/osscontainertools/kaniko/pull/357
* chore(deps): bump github.com/moby/buildkit from 0.25.1 to 0.25.2: https://github.com/osscontainertools/kaniko/pull/359
* chore(deps): bump github.com/containerd/platforms from 1.0.0-rc.1 to 1.0.0-rc.2: https://github.com/osscontainertools/kaniko/pull/360
* chore(deps): bump step-security/harden-runner from 2.13.1 to 2.13.2: https://github.com/osscontainertools/kaniko/pull/358
* chore(deps): bump docker/setup-qemu-action from 3.6.0 to 3.7.0: https://github.com/osscontainertools/kaniko/pull/358
* chore(deps): bump golang from 1.25.3 to 1.25.4: https://github.com/osscontainertools/kaniko/pull/362

### Fork Related
* cleanup docs: https://github.com/osscontainertools/kaniko/pull/315
* cleanup unused release script: by @BobDu in https://github.com/osscontainertools/kaniko/pull/347
* use upstream images from local registry: https://github.com/osscontainertools/kaniko/pull/355

### Refactorings
* stageIdx is an int: https://github.com/osscontainertools/kaniko/pull/336


# v1.26.0 Release 2025-10-16
## Update Notice
In this Release we activated three feature-flags:
* [FF_KANIKO_SQUASH_STAGES](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_squash_stages)
* [FF_KANIKO_RUN_MOUNT_CACHE](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_run_mount_cache)
* [FF_KANIKO_NEW_CACHE_LAYOUT](https://github.com/osscontainertools/kaniko/blob/main/docs/feature-flags.md#flag-ff_kaniko_new_cache_layout)

You can roll-back those changes by overriding them in the environment ie.
```yaml
job:
  variables:
    FF_KANIKO_SQUASH_STAGES: "0"
    FF_KANIKO_RUN_MOUNT_CACHE: "0"
    FF_KANIKO_NEW_CACHE_LAYOUT: "0"
```
Please also notify us by [filing a new issue](https://github.com/osscontainertools/kaniko/issues/new/choose).

## What's Changed
### Bugfixes
* skip-unused-stages invalidates numeric references: https://github.com/osscontainertools/kaniko/pull/306

### Performance
* `FF_KANIKO_OCI_STAGES=false` use ocilayout instead of tarballs during stage transitions: https://github.com/mzihlmann/kaniko/pull/303

### Usability
* activate featureflags for v1.26.0 release: https://github.com/osscontainertools/kaniko/pull/312

### Maintenance
* chore(deps): bump golang.org/x/sys from 0.36.0 to 0.37.0: https://github.com/osscontainertools/kaniko/pull/296
* chore(deps): bump golang.org/x/oauth2 from 0.31.0 to 0.32.0: https://github.com/osscontainertools/kaniko/pull/297
* chore(deps): bump golang.org/x/net from 0.45.0 to 0.46.0: https://github.com/osscontainertools/kaniko/pull/298
* chore(deps): bump github.com/moby/moby/api from 1.52.0-beta.1 to 1.52.0-beta.2: https://github.com/osscontainertools/kaniko/pull/311
* chore(deps): bump golang from 1.25.2 to 1.25.3: https://github.com/osscontainertools/kaniko/pull/310

### Fork Related
* update docs: https://github.com/osscontainertools/kaniko/pull/294 https://github.com/osscontainertools/kaniko/pull/302 https://github.com/osscontainertools/kaniko/pull/313 https://github.com/osscontainertools/kaniko/pull/314
* update docs: by @6543 in https://github.com/osscontainertools/kaniko/pull/300
* enable `FF_KANIKO_SQUASH_STAGES` in integrationtests: https://github.com/osscontainertools/kaniko/pull/309


# v1.25.6 Release 2025-10-08
## What's changed
### Bugfixes
* parse metaArgs in warmer: https://github.com/osscontainertools/kaniko/pull/256
* warmer tries to load stage references: https://github.com/osscontainertools/kaniko/pull/266
* `FF_KANIKO_IGNORE_CACHED_MANIFEST=false` ignore potentially invalid cached manifest files: by @luxurine in https://github.com/osscontainertools/kaniko/pull/267
* oversteer predefined args: https://github.com/osscontainertools/kaniko/pull/277
* skip ignored stages during squash: https://github.com/osscontainertools/kaniko/pull/283
* don't hardcode kaniko dir: https://github.com/osscontainertools/kaniko/pull/284
* don't reuse interstage dependencies: https://github.com/osscontainertools/kaniko/pull/286

### Standardization
* `FF_KANIKO_RUN_MOUNT_CACHE=false` cache mounts: https://github.com/osscontainertools/kaniko/pull/245 https://github.com/osscontainertools/kaniko/pull/274

### Usability
* allow skip push cache: https://github.com/osscontainertools/kaniko/pull/268
* `FF_KANIKO_NEW_CACHE_LAYOUT=false` organize kaniko dir: https://github.com/osscontainertools/kaniko/pull/285

### Maintenance
* remove deprecated github.com/containerd/containerd/platforms: by @BobDu in https://github.com/osscontainertools/kaniko/pull/252
* drop deprecated packages: https://github.com/osscontainertools/kaniko/pull/255
* Remove github.com/docker/docker/builder as dependency: https://github.com/osscontainertools/kaniko/pull/260
* vendor in Lsetxattr: https://github.com/osscontainertools/kaniko/pull/261
* move github.com/docker/docker/api -> github.com/moby/moby/api: by @BobDu in https://github.com/osscontainertools/kaniko/pull/258
* drop docker daemon: https://github.com/osscontainertools/kaniko/pull/263
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.31.8 to 1.31.12: https://github.com/osscontainertools/kaniko/pull/262 https://github.com/osscontainertools/kaniko/pull/264 https://github.com/osscontainertools/kaniko/pull/273 https://github.com/osscontainertools/kaniko/pull/275
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.19.6 to 1.19.12: https://github.com/osscontainertools/kaniko/pull/262 https://github.com/osscontainertools/kaniko/pull/264 https://github.com/osscontainertools/kaniko/pull/273 https://github.com/osscontainertools/kaniko/pull/275 https://github.com/osscontainertools/kaniko/pull/281 https://github.com/osscontainertools/kaniko/pull/290
* chore(deps): bump cloud.google.com/go/storage from 1.56.2 to 1.57.0: https://github.com/osscontainertools/kaniko/pull/265
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.39.0 to 1.39.2: https://github.com/osscontainertools/kaniko/pull/264 https://github.com/osscontainertools/kaniko/pull/273
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.88.1 to 1.88.4: https://github.com/osscontainertools/kaniko/pull/264 https://github.com/osscontainertools/kaniko/pull/273 https://github.com/osscontainertools/kaniko/pull/290
* chore(deps): bump google.golang.org/api from 0.249.0 to 0.252.0: https://github.com/osscontainertools/kaniko/pull/269 https://github.com/osscontainertools/kaniko/pull/278 https://github.com/osscontainertools/kaniko/pull/292
* chore(deps): bump github.com/moby/buildkit from 0.24.0 to 0.25.1: https://github.com/osscontainertools/kaniko/pull/279 https://github.com/osscontainertools/kaniko/pull/290
* chore(deps): bump github.com/docker/docker-credential-helpers from 0.9.3 to 0.9.4: https://github.com/osscontainertools/kaniko/pull/281
* chore(deps): bump github.com/go-git/go-git/v5 from 5.16.2 to 5.16.3: https://github.com/osscontainertools/kaniko/pull/287
* chore(deps): bump golang from 1.25.1 to 1.25.2: https://github.com/osscontainertools/kaniko/pull/289
* chore(deps): bump golang.org/x/net from 0.44.0 to 0.45.0: https://github.com/osscontainertools/kaniko/pull/291

### Fork Related
* update readme: https://github.com/osscontainertools/kaniko/pull/254 https://github.com/osscontainertools/kaniko/pull/288 https://github.com/osscontainertools/kaniko/pull/293
* rename repository: https://github.com/osscontainertools/kaniko/pull/270 https://github.com/osscontainertools/kaniko/pull/271
* 🔗 fix code scanning alert 1: by @cpanato in https://github.com/osscontainertools/kaniko/pull/272


# v1.25.5 Release 2025-09-18
## What's changed
### Bugfixes
* prevent layer overwrites in image resulting in `BLOB_UNKNOWN` error: by @mafredri in https://github.com/mzihlmann/kaniko/pull/230
* Adjust the determination priority of runtime under the Kubernetes cluster with cgroupv2: by @lcgash in https://github.com/mzihlmann/kaniko/pull/235
* avoid skipping siblings if `/var/run` is a soft-link: https://github.com/mzihlmann/kaniko/pull/248

### Usability
* add env credential helper: https://github.com/mzihlmann/kaniko/pull/236 https://github.com/mzihlmann/kaniko/pull/249

### Maintenance
* chore(deps): bump github.com/spf13/pflag from 1.0.9 to 1.0.10: https://github.com/mzihlmann/kaniko/pull/225
* chore(deps): bump github.com/moby/buildkit from 0.23.2 to 0.24.0: https://github.com/mzihlmann/kaniko/pull/226
* chore(deps): bump github.com/docker/docker from 28.3.3+incompatible to 28.4.0+incompatible: https://github.com/mzihlmann/kaniko/pull/228
* chore(deps): bump actions/setup-go from 5.5.0 to 6.0.0: https://github.com/mzihlmann/kaniko/pull/227
* chore(deps): bump golang from 1.25.0 to 1.25.1: https://github.com/mzihlmann/kaniko/pull/229
* chore(deps): bump golang.org/x/oauth2 from 0.30.0 to 0.31.0: https://github.com/mzihlmann/kaniko/pull/232
* chore(deps): bump golang.org/x/sys from 0.35.0 to 0.36.0: https://github.com/mzihlmann/kaniko/pull/233
* chore(deps): bump golang.org/x/sync from 0.16.0 to 0.17.0: https://github.com/mzihlmann/kaniko/pull/234
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.38.3 to 1.39.0: https://github.com/mzihlmann/kaniko/pull/241
* chore(deps): bump github.com/spf13/afero from 1.14.0 to 1.15.0: https://github.com/mzihlmann/kaniko/pull/239
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.31.6 to 1.31.8: https://github.com/mzihlmann/kaniko/pull/238 https://github.com/mzihlmann/kaniko/pull/246
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.19.4 to 1.19.6: https://github.com/mzihlmann/kaniko/pull/238 https://github.com/mzihlmann/kaniko/pull/246
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.87.3 to 1.88.1: https://github.com/mzihlmann/kaniko/pull/238 https://github.com/mzihlmann/kaniko/pull/246
* chore(deps): bump google.golang.org/api from 0.248.0 to 0.249.0: https://github.com/mzihlmann/kaniko/pull/240
* chore(deps): bump golang.org/x/net from 0.43.0 to 0.44.0: https://github.com/mzihlmann/kaniko/pull/242
* chore(deps): bump step-security/harden-runner from 2.13.0 to 2.13.1: https://github.com/mzihlmann/kaniko/pull/244
* chore(deps): bump sigstore/cosign-installer from 3.9.2 to 3.10.0: https://github.com/mzihlmann/kaniko/pull/250
* chore(deps): bump cloud.google.com/go/storage from 1.56.1 to 1.56.2: https://github.com/mzihlmann/kaniko/pull/251

### Fork Related
* update readme: https://github.com/mzihlmann/kaniko/pull/223 https://github.com/mzihlmann/kaniko/pull/253


# v1.25.4 Release 2025-09-02
## What's changed
### Bugfixes
* pass correct storage account URL to azure blob client: by @okhaliavka in https://github.com/mzihlmann/kaniko/pull/201
* AWS ECR immutable tag update error message: by @Sapr0 in https://github.com/mzihlmann/kaniko/pull/204

### Standardization
* add heredoc `<<EOF` syntax support: https://github.com/mzihlmann/kaniko/pull/206 https://github.com/mzihlmann/kaniko/pull/213 https://github.com/mzihlmann/kaniko/pull/214 https://github.com/mzihlmann/kaniko/pull/215

### Caching
* whiteout annotations to prevent cache misses through `--annotation`: https://github.com/mzihlmann/kaniko/pull/209

### Performance
* `FF_KANIKO_SQUASH_STAGES=false` squash stages together skipping inter-stage cleanup & restore: https://github.com/mzihlmann/kaniko/pull/141

### Usability
* new cli option `--pre-cleanup` to clean the filesystem prior to build, allowing customized kaniko images to work properly: https://github.com/mzihlmann/kaniko/pull/196
* add git depth option: https://github.com/mzihlmann/kaniko/pull/203
* add docs for azure chinacloud: https://github.com/mzihlmann/kaniko/pull/216

### Packaging
* riscv image: https://github.com/mzihlmann/kaniko/pull/220

### Maintenance
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.38.0 to 1.38.3: https://github.com/mzihlmann/kaniko/pull/193 https://github.com/mzihlmann/kaniko/pull/205 https://github.com/mzihlmann/kaniko/pull/217
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.31.1 to 1.31.6: https://github.com/mzihlmann/kaniko/pull/193 https://github.com/mzihlmann/kaniko/pull/207 https://github.com/mzihlmann/kaniko/pull/205 https://github.com/mzihlmann/kaniko/pull/210 https://github.com/mzihlmann/kaniko/pull/217
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.87.0 to 1.87.3: https://github.com/mzihlmann/kaniko/pull/193 https://github.com/mzihlmann/kaniko/pull/205 https://github.com/mzihlmann/kaniko/pull/217
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.18.5 to 1.19.4: https://github.com/mzihlmann/kaniko/pull/194 https://github.com/mzihlmann/kaniko/pull/207 https://github.com/mzihlmann/kaniko/pull/205 https://github.com/mzihlmann/kaniko/pull/210 https://github.com/mzihlmann/kaniko/pull/217
* chore(deps): bump github.com/spf13/pflag from 1.0.7 to 1.0.9: https://github.com/mzihlmann/kaniko/pull/218
* chore(deps): bump github.com/spf13/cobra from 1.9.1 to 1.10.1: https://github.com/mzihlmann/kaniko/pull/219

### Fork Related
* cleanup integration tests: https://github.com/mzihlmann/kaniko/pull/198 https://github.com/mzihlmann/kaniko/pull/199 https://github.com/mzihlmann/kaniko/pull/202 https://github.com/mzihlmann/kaniko/pull/200 https://github.com/mzihlmann/kaniko/pull/212
* switch to cross-compilation of images for faster builds: https://github.com/mzihlmann/kaniko/pull/221


# v1.25.3 Release 2025-08-20
## What's changed
### Standardization
* snapshotting preserves atime: https://github.com/mzihlmann/kaniko/pull/178
* skip snapshotting rootdir: https://github.com/mzihlmann/kaniko/pull/183
* predefined build args: by @kit101 in https://github.com/mzihlmann/kaniko/pull/185

### Usability
* 🔗 Annotation flag: by @markusthoemmes in https://github.com/mzihlmann/kaniko/pull/98
* relative OCILayoutPath: by @EladAviczer in https://github.com/mzihlmann/kaniko/pull/187

### Packaging
* add OCI-Annotations to the images: https://github.com/mzihlmann/kaniko/pull/184

### Maintenance
* chore(deps): bump actions/checkout from 4.2.2 to 5.0.0: https://github.com/mzihlmann/kaniko/pull/174
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.30.3 to 1.31.1: https://github.com/mzihlmann/kaniko/pull/177 https://github.com/mzihlmann/kaniko/pull/191
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.18.3 to 1.18.5: https://github.com/mzihlmann/kaniko/pull/175 https://github.com/mzihlmann/kaniko/pull/191
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.86.0 to 1.87.0: https://github.com/mzihlmann/kaniko/pull/175
* chore(deps): bump golang from 1.24.6 to 1.25.0: https://github.com/mzihlmann/kaniko/pull/182
* chore(deps): bump google.golang.org/api from 0.246.0 to 0.248.0: https://github.com/mzihlmann/kaniko/pull/179 https://github.com/mzihlmann/kaniko/pull/186
* chore(deps): bump cloud.google.com/go/storage from 1.56.0 to 1.56.1: https://github.com/mzihlmann/kaniko/pull/188

### Fork Related
* pass feature flag into integration tests correctly: https://github.com/mzihlmann/kaniko/pull/173
* drop karrick/godirwalk in favour of stdlib: https://github.com/mzihlmann/kaniko/pull/180
* swap out filepath.Walk -> filepath.WalkDir: https://github.com/mzihlmann/kaniko/pull/181


# v1.25.2 Release 2025-08-08
## What's changed
### Security
* [CVE-2025-54388](https://github.com/advisories/GHSA-x4rx-4gw3-53p4): bump github.com/docker/docker from 28.3.2+incompatible to 28.3.3+incompatible: https://github.com/mzihlmann/kaniko/pull/152

### Standardization
* `FF_KANIKO_COPY_AS_ROOT=false` COPY from context should always default to root:root: https://github.com/mzihlmann/kaniko/pull/145 https://github.com/mzihlmann/kaniko/pull/166
* COPY --from preserves mtime: https://github.com/mzihlmann/kaniko/pull/161

### Usability
* kaniko learned `--credential-helpers` to select credential helpers: https://github.com/mzihlmann/kaniko/pull/135

### Maintenance
* chore(deps): bump cloud.google.com/go/storage from 1.55.0 to 1.56.0: https://github.com/mzihlmann/kaniko/pull/144
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.36.5 to 1.37.2: https://github.com/mzihlmann/kaniko/pull/131 https://github.com/mzihlmann/kaniko/pull/150 https://github.com/mzihlmann/kaniko/pull/159 https://github.com/mzihlmann/kaniko/pull/163
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.29.17 to 1.30.3: https://github.com/mzihlmann/kaniko/pull/132 https://github.com/mzihlmann/kaniko/pull/149 https://github.com/mzihlmann/kaniko/pull/163
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.17.84 to 1.18.3: https://github.com/mzihlmann/kaniko/pull/133 https://github.com/mzihlmann/kaniko/pull/148 https://github.com/mzihlmann/kaniko/pull/153 https://github.com/mzihlmann/kaniko/pull/158 https://github.com/mzihlmann/kaniko/pull/163
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.84.0 to 1.86.0: https://github.com/mzihlmann/kaniko/pull/134 https://github.com/mzihlmann/kaniko/pull/147 https://github.com/mzihlmann/kaniko/pull/157 https://github.com/mzihlmann/kaniko/pull/163
* chore(deps): bump github.com/awslabs/amazon-ecr-credential-helper/ecr-login from 0.9.1 to 0.10.1: https://github.com/mzihlmann/kaniko/pull/151
* chore(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.6.1 to 1.6.2: https://github.com/mzihlmann/kaniko/pull/143
* chore(deps): bump github.com/containerd/containerd from 1.7.27 to 1.7.28: https://github.com/mzihlmann/kaniko/pull/146
* chore(deps): bump golang from 1.24.5 to 1.24.6: https://github.com/mzihlmann/kaniko/pull/169
* chore(deps): bump golang.org/x/net from 0.42.0 to 0.43.0: https://github.com/mzihlmann/kaniko/pull/170
* chore(deps): bump golang.org/x/sys from 0.34.0 to 0.35.0: https://github.com/mzihlmann/kaniko/pull/168
* chore(deps): bump google.golang.org/api from 0.242.0 to 0.246.0: https://github.com/mzihlmann/kaniko/pull/140 https://github.com/mzihlmann/kaniko/pull/156 https://github.com/mzihlmann/kaniko/pull/165 https://github.com/mzihlmann/kaniko/pull/167

### Fork Related
* 🔗 update docs: by @mosabua @cpanato in https://github.com/mzihlmann/kaniko/pull/136
* optimize dockerfile: https://github.com/mzihlmann/kaniko/pull/138
* log kaniko output in integration tests: https://github.com/mzihlmann/kaniko/pull/142
* 🔗 group dependabot updates for go and github actions: by @cpanato in https://github.com/mzihlmann/kaniko/pull/162


# v1.25.1 Release 2025-07-17
## What's changed
### Bugfixes
* backwards compatibility for caches without layers: https://github.com/mzihlmann/kaniko/pull/120

### Maintenance
* chore(deps): bump golang from 1.24.4 to 1.24.5: https://github.com/mzihlmann/kaniko/pull/113
* chore(deps): bump google.golang.org/api from 0.240.0 to 0.242.0: https://github.com/mzihlmann/kaniko/pull/114 https://github.com/mzihlmann/kaniko/pull/128
* chore(deps): bump golang.org/x/sys from 0.33.0 to 0.34.0: https://github.com/mzihlmann/kaniko/pull/115
* chore(deps): bump golang.org/x/sync from 0.15.0 to 0.16.0: https://github.com/mzihlmann/kaniko/pull/116
* chore(deps): bump github.com/docker/docker from 28.3.1+incompatible to 28.3.2+incompatible: https://github.com/mzihlmann/kaniko/pull/117
* chore(deps): bump golang.org/x/net from 0.41.0 to 0.42.0: https://github.com/mzihlmann/kaniko/pull/118
* chore(deps): bump step-security/harden-runner from 2.12.2 to 2.13.0: https://github.com/mzihlmann/kaniko/pull/121
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.17.83 to 1.17.84: https://github.com/mzihlmann/kaniko/pull/122
* chore(deps): bump github.com/spf13/pflag from 1.0.6 to 1.0.7: https://github.com/mzihlmann/kaniko/pull/127

### Fork Related
* 🔗 debian buster was archived: @cpanato in https://github.com/mzihlmann/kaniko/pull/124 https://github.com/mzihlmann/kaniko/pull/125
* update readme: https://github.com/mzihlmann/kaniko/pull/112 https://github.com/mzihlmann/kaniko/pull/129


# v1.25.0 Release 2025-07-08
## What's changed
### Bugfixes
* skip-unused-stages fails on numeric references: https://github.com/mzihlmann/kaniko/pull/103
* skip-unused-stages fails on capitalized references: https://github.com/mzihlmann/kaniko/pull/104

### Standardization
* COPY with restrictive chmod makes directory inacessible: https://github.com/mzihlmann/kaniko/pull/80
* switch target implementation to buildkit, emit empty layers for `RUN` and `WORKDIR`: https://github.com/mzihlmann/kaniko/pull/81
* file permissions: https://github.com/mzihlmann/kaniko/pull/101
* Persist capabilities on COPY: https://github.com/mzihlmann/kaniko/pull/107
* COPY --chmod doesn't change existing directories: https://github.com/mzihlmann/kaniko/pull/109

### Usability
* deprecate force-build-metadata: https://github.com/mzihlmann/kaniko/pull/99
* make skip-unused-stages the default: https://github.com/mzihlmann/kaniko/pull/100

### Maintenance
* chore(deps): bump step-security/harden-runner from 2.12.1 to 2.12.2: https://github.com/mzihlmann/kaniko/pull/92
* chore(deps): bump github.com/moby/buildkit from 0.23.1 to 0.23.2: https://github.com/mzihlmann/kaniko/pull/93
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.17.82 to 1.17.83: https://github.com/mzihlmann/kaniko/pull/95
* chore(deps): bump google.golang.org/api from 0.239.0 to 0.240.0: https://github.com/mzihlmann/kaniko/pull/96
* chore(deps): bump github.com/docker/docker from 28.3.0+incompatible to 28.3.1+incompatible: https://github.com/mzihlmann/kaniko/pull/97

### Fork Related
* update flags documentation: https://github.com/mzihlmann/kaniko/pull/105
* cleanup: https://github.com/mzihlmann/kaniko/pull/110


# v1.24.3 Release 2025-06-29
## What's Changed
### Bugfixes
* cache collision under rename: by @SJrX in https://github.com/mzihlmann/kaniko/pull/62

### Packaging
* bootstrap image: https://github.com/mzihlmann/kaniko/pull/59

### Maintenance
* chore(deps): bump github.com/moby/buildkit from 0.23.0 to 0.23.1: https://github.com/mzihlmann/kaniko/pull/79
* chore(deps): bump sigstore/cosign-installer from 3.9.0 to 3.9.1: https://github.com/mzihlmann/kaniko/pull/82
* chore(deps): bump google.golang.org/api from 0.238.0 to 0.239.0: https://github.com/mzihlmann/kaniko/pull/84
* chore(deps): bump github.com/docker/docker from 28.2.2+incompatible to 28.3.0+incompatible: https://github.com/mzihlmann/kaniko/pull/83
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.17.81 to 1.17.82: https://github.com/mzihlmann/kaniko/pull/87
* chore(deps): bump github.com/GoogleCloudPlatform/docker-credential-gcr/v2 from 2.1.29 to 2.1.30: https://github.com/mzihlmann/kaniko/pull/86

### Fork Related
* switch container-diff for diffoci: https://github.com/mzihlmann/kaniko/pull/46
* update readme: https://github.com/mzihlmann/kaniko/pull/77 https://github.com/mzihlmann/kaniko/pull/78 https://github.com/mzihlmann/kaniko/pull/88 https://github.com/mzihlmann/kaniko/pull/89


# v1.24.2 Release 2025-06-19
## What's changed
### Security
* remove binary artifacts: by @tlk in https://github.com/mzihlmann/kaniko/pull/54

### Maintenance
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.17.75 to 1.17.81: https://github.com/mzihlmann/kaniko/pull/58 https://github.com/mzihlmann/kaniko/pull/73 https://github.com/mzihlmann/kaniko/pull/74
* chore(deps): bump github.com/GoogleCloudPlatform/docker-credential-gcr/v2 from 2.1.22 to 2.1.29: https://github.com/mzihlmann/kaniko/pull/40
* chore(deps): bump cloud.google.com/go/storage from 1.54.0 to 1.55.0: https://github.com/mzihlmann/kaniko/pull/43
* chore(deps): bump github.com/go-git/go-git/v5 from 5.16.0 to 5.16.2: https://github.com/mzihlmann/kaniko/pull/66
* chore(deps): bump github.com/google/go-containerregistry from 0.20.5 to 0.20.6: https://github.com/mzihlmann/kaniko/pull/65
* chore(deps): bump golang.org/x/sync from 0.14.0 to 0.15.0: https://github.com/mzihlmann/kaniko/pull/64
* chore(deps): bump google.golang.org/api from 0.235.0 to 0.238.0: https://github.com/mzihlmann/kaniko/pull/63 https://github.com/mzihlmann/kaniko/pull/71
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.80.2 to 1.80.3: https://github.com/mzihlmann/kaniko/pull/70
* chore(deps): bump github.com/moby/buildkit from 0.22.0 to 0.23.0: https://github.com/mzihlmann/kaniko/pull/75
* chore(deps): bump docker/setup-buildx-action from 3.10.0 to 3.11.1: https://github.com/mzihlmann/kaniko/pull/61 https://github.com/mzihlmann/kaniko/pull/69
* chore(deps): bump step-security/harden-runner from 2.12.0 to 2.12.1: https://github.com/mzihlmann/kaniko/pull/56
* chore(deps): bump sigstore/cosign-installer from 3.8.2 to 3.9.0: https://github.com/mzihlmann/kaniko/pull/67

### Fork Related
* 🔗 cleanup jobs: by @cpanato in https://github.com/mzihlmann/kaniko/pull/55
* 🔗 update ENV syntax in Dockerfile: by @babs in https://github.com/mzihlmann/kaniko/pull/60
* update readme: https://github.com/mzihlmann/kaniko/pull/52 https://github.com/mzihlmann/kaniko/pull/53 https://github.com/mzihlmann/kaniko/pull/76


# v1.24.1 Release 2025-06-12
## What's changed
### Security
* CVE-2025-22874: bump go 1.24.3 -> 1.24.4: https://github.com/mzihlmann/kaniko/pull/50
### Standardization
* sticky bit gets lost on COPY: https://github.com/mzihlmann/kaniko/pull/45
### Packaging
* enable keyless image signing: https://github.com/mzihlmann/kaniko/pull/34
### Maintenance
* chore(deps): bump docker/setup-qemu-action from 3.1.0 to 3.6.0: https://github.com/mzihlmann/kaniko/pull/35
* chore(deps): bump docker/setup-buildx-action from 3.4.0 to 3.10.0: https://github.com/mzihlmann/kaniko/pull/36
* chore(deps): bump actions/setup-go from 5.0.2 to 5.5.0: https://github.com/mzihlmann/kaniko/pull/37
* chore(deps): bump AdityaGarg8/remove-unwanted-software from 4 to 5: https://github.com/mzihlmann/kaniko/pull/38
* chore(deps): bump docker/build-push-action from 6.16.0 to 6.18.0: https://github.com/mzihlmann/kaniko/pull/39
* chore(deps): bump github.com/google/go-containerregistry from 0.20.4 to 0.20.5: https://github.com/mzihlmann/kaniko/pull/41
### Fork Related
* fix nightlies: https://github.com/mzihlmann/kaniko/pull/31
* Upstream archived notice: https://github.com/mzihlmann/kaniko/pull/32 https://github.com/mzihlmann/kaniko/pull/33


# v1.24.0-5 Release 2025-06-01
## What's changed
### Usability
* if target stage is unspecified we now implicitly target the last stage: https://github.com/mzihlmann/kaniko/pull/27
* kaniko learned `--preserve-context` to preserve the build-context across multi-stage builds: https://github.com/mzihlmann/kaniko/pull/28
* kaniko learned `--materialize` forcing the filesystem into a well-defined state after the build: https://github.com/mzihlmann/kaniko/pull/29

### Fork Related
* export warmer image properly: https://github.com/mzihlmann/kaniko/pull/26


# v1.24.0-4 Release 2025-05-31
## What's changed
### Caching
* WORKDIR learned to cache its potential output layer: https://github.com/mzihlmann/kaniko/pull/22 https://github.com/mzihlmann/kaniko/pull/23
* ADD learned to cache its output layer: https://github.com/mzihlmann/kaniko/pull/24


# v1.24.0-3 Release 2025-05-27
## What's changed
### Caching
* warn about potential cache-misses explicitly: https://github.com/mzihlmann/kaniko/pull/12 https://github.com/mzihlmann/kaniko/pull/18
* Fix caching for empty RUN: https://github.com/mzihlmann/kaniko/pull/19
### Testing
* Integration test for caching: https://github.com/mzihlmann/kaniko/pull/14
* integration tests args overrides: https://github.com/mzihlmann/kaniko/pull/15
### Amends
* no need for deepcopy: https://github.com/mzihlmann/kaniko/pull/17


# v1.24.0-2 Release 2025-05-25
## What's changed
### Amends
* add integration test: https://github.com/mzihlmann/kaniko/pull/10
* fix: preserve labels from base images: https://github.com/mzihlmann/kaniko/pull/6
* drop whitespace diff: https://github.com/mzihlmann/kaniko/pull/8
### Fork Related
* fix CI: https://github.com/mzihlmann/kaniko/pull/5
* drop image signing: https://github.com/mzihlmann/kaniko/pull/7


# v1.24.0-1 Release 2025-05-24
## What's changed
### Bugfixes
* cache extract fails on invalid symlinks: https://github.com/mzihlmann/kaniko/pull/3
### Caching
* sourceImage's CreatedAt timestamp should not be included in cache key: https://github.com/mzihlmann/kaniko/pull/1
* ignore labels on base image for cache: https://github.com/mzihlmann/kaniko/pull/2
* intermediate images should not be labelled: https://github.com/mzihlmann/kaniko/pull/4


# v1.24.0 Release 2025-05-21
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.24.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.24.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.24.0-slim
```



Huge thank you for this release towards our contributors: 
- Aaron Prindle
- Aswin A
- dependabot[bot]
- Michael Plump
- Mick van Gelderen
- Thomas L. Kjeldsen



# v1.23.2 Release 2024-07-09
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.23.2
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.23.2-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.23.2-slim
```

* deps: bump github.com/moby/buildkit and github.com/docker/docker [#3242](https://github.com/GoogleContainerTools/kaniko/pull/3242)
* chore(deps): bump docker/build-push-action from 6.1.0 to 6.3.0 [#3236](https://github.com/GoogleContainerTools/kaniko/pull/3236)
* chore(deps): bump docker/setup-qemu-action from 3.0.0 to 3.1.0 [#3235](https://github.com/GoogleContainerTools/kaniko/pull/3235)
* chore(deps): bump docker/setup-buildx-action from 3.3.0 to 3.4.0 [#3237](https://github.com/GoogleContainerTools/kaniko/pull/3237)
* chore(deps): bump google.golang.org/api from 0.185.0 to 0.187.0 [#3238](https://github.com/GoogleContainerTools/kaniko/pull/3238)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.17.1 to 1.17.5 [#3239](https://github.com/GoogleContainerTools/kaniko/pull/3239)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.16.24 to 1.17.1 [#3220](https://github.com/GoogleContainerTools/kaniko/pull/3220)
* chore(deps): bump docker/build-push-action from 6.0.0 to 6.1.0 [#3218](https://github.com/GoogleContainerTools/kaniko/pull/3218)
* chore(deps): bump google.golang.org/api from 0.183.0 to 0.185.0 [#3219](https://github.com/GoogleContainerTools/kaniko/pull/3219)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.55.1 to 1.56.1 [#3221](https://github.com/GoogleContainerTools/kaniko/pull/3221)
* chore(deps): bump docker/build-push-action from 5.3.0 to 6.0.0 [#3212](https://github.com/GoogleContainerTools/kaniko/pull/3212)
* chore(deps): bump cloud.google.com/go/storage from 1.41.0 to 1.42.0 [#3204](https://github.com/GoogleContainerTools/kaniko/pull/3204)
* chore(deps): bump github.com/spf13/cobra from 1.8.0 to 1.8.1 [#3205](https://github.com/GoogleContainerTools/kaniko/pull/3205)
* chore(deps): bump github.com/google/go-containerregistry from 0.19.1 to 0.19.2 [#3206](https://github.com/GoogleContainerTools/kaniko/pull/3206)
* chore(deps): bump imjasonh/setup-crane from 0.3 to 0.4 [#3210](https://github.com/GoogleContainerTools/kaniko/pull/3210)
* chore(deps): bump golang.org/x/net from 0.25.0 to 0.26.0 [#3190](https://github.com/GoogleContainerTools/kaniko/pull/3190)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.16.21 to 1.16.24 [#3191](https://github.com/GoogleContainerTools/kaniko/pull/3191)
* chore(deps): bump google.golang.org/api from 0.182.0 to 0.183.0 [#3192](https://github.com/GoogleContainerTools/kaniko/pull/3192)
* chore(deps): bump github.com/containerd/containerd from 1.7.17 to 1.7.18 [#3193](https://github.com/GoogleContainerTools/kaniko/pull/3193)
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.27.0 to 1.27.2 [#3194](https://github.com/GoogleContainerTools/kaniko/pull/3194)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- dependabot[bot]


# v1.23.1 Release 2024-06-07
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.23.1
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.23.1-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.23.1-slim
```

* Enable pushing cache with --no-push [#3181](https://github.com/GoogleContainerTools/kaniko/pull/3181)
* docs: document --no-push-cache flag in README.md [#3188](https://github.com/GoogleContainerTools/kaniko/pull/3188)
* chore(deps): bump google.golang.org/api from 0.181.0 to 0.182.0 [#3187](https://github.com/GoogleContainerTools/kaniko/pull/3187)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.16.17 to 1.16.21 [#3179](https://github.com/GoogleContainerTools/kaniko/pull/3179)
* chore(deps): bump google.golang.org/api from 0.180.0 to 0.181.0 [#3170](https://github.com/GoogleContainerTools/kaniko/pull/3170)
* chore(deps): bump google-github-actions/auth from 2.1.2 to 2.1.3 [#3168](https://github.com/GoogleContainerTools/kaniko/pull/3168)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.53.2 to 1.54.2 [#3169](https://github.com/GoogleContainerTools/kaniko/pull/3169)
* chore(deps): bump cloud.google.com/go/storage from 1.40.0 to 1.41.0 [#3171](https://github.com/GoogleContainerTools/kaniko/pull/3171)
* chore(deps): bump github.com/containerd/containerd from 1.7.16 to 1.7.17 [#3172](https://github.com/GoogleContainerTools/kaniko/pull/3172)
* chore(deps): bump github.com/docker/docker from 26.1.2+incompatible to 26.1.3+incompatible [#3173](https://github.com/GoogleContainerTools/kaniko/pull/3173)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- dependabot[bot]
- Leo Palmer Sunmo


# v1.23.0 Release 2024-05-14
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.23.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.23.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.23.0-slim
```

* give warn instead of error when wildcard not match any files [#3127](https://github.com/GoogleContainerTools/kaniko/pull/3127)
* warmer validate and copy registry mirror to registry map [#3140](https://github.com/GoogleContainerTools/kaniko/pull/3140)
* docs: update docs on mirrors and registry map. [#3153](https://github.com/GoogleContainerTools/kaniko/pull/3153)
* Fix: Make `--registry-map` compatible with namespaced images [#3138](https://github.com/GoogleContainerTools/kaniko/pull/3138)
* "Fixes #2752" [#3132](https://github.com/GoogleContainerTools/kaniko/pull/3132)
* chore(deps): bump github.com/docker/docker from 26.1.1+incompatible to 26.1.2+incompatible [#3161](https://github.com/GoogleContainerTools/kaniko/pull/3161)
* chore(deps): bump google.golang.org/api from 0.177.0 to 0.180.0 [#3160](https://github.com/GoogleContainerTools/kaniko/pull/3160)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.16.15 to 1.16.17 [#3158](https://github.com/GoogleContainerTools/kaniko/pull/3158)
* chore(deps): bump github.com/docker/docker from 26.1.0+incompatible to 26.1.1+incompatible [#3149](https://github.com/GoogleContainerTools/kaniko/pull/3149)
* chore(deps): bump actions/setup-go from 5.0.0 to 5.0.1 [#3152](https://github.com/GoogleContainerTools/kaniko/pull/3152)
* chore(deps): bump google.golang.org/api from 0.175.0 to 0.177.0 [#3151](https://github.com/GoogleContainerTools/kaniko/pull/3151)
* chore(deps): bump golang.org/x/oauth2 from 0.19.0 to 0.20.0 [#3150](https://github.com/GoogleContainerTools/kaniko/pull/3150)
* chore(deps): bump github.com/moby/buildkit from 0.13.1 to 0.13.2 [#3145](https://github.com/GoogleContainerTools/kaniko/pull/3145)
* chore(deps): bump github.com/containerd/containerd from 1.7.15 to 1.7.16 [#3144](https://github.com/GoogleContainerTools/kaniko/pull/3144)
* chore: bump cred helper libraries [#3133](https://github.com/GoogleContainerTools/kaniko/pull/3133)
* Added --chmod for ADD and COPY commands. Fixes #2850 and #1751 [#3119](https://github.com/GoogleContainerTools/kaniko/pull/3119)
* chore(deps): bump github.com/google/slowjam from 1.1.0 to 1.1.1 [#3129](https://github.com/GoogleContainerTools/kaniko/pull/3129)
* chore(deps): bump google.golang.org/api from 0.172.0 to 0.175.0 [#3128](https://github.com/GoogleContainerTools/kaniko/pull/3128)
* fix: integration: fail on error when build with docker [#3131](https://github.com/GoogleContainerTools/kaniko/pull/3131)
* fix(doc): wiki url [#3117](https://github.com/GoogleContainerTools/kaniko/pull/3117)
* chore(deps): bump golang.org/x/net from 0.22.0 to 0.24.0 [#3113](https://github.com/GoogleContainerTools/kaniko/pull/3113)
* chore(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.3.1 to 1.3.2 [#3114](https://github.com/GoogleContainerTools/kaniko/pull/3114)
* chore(deps): bump github.com/containerd/containerd from 1.7.14 to 1.7.15 [#3112](https://github.com/GoogleContainerTools/kaniko/pull/3112)
* chore(deps): bump docker/setup-buildx-action from 3.2.0 to 3.3.0 [#3111](https://github.com/GoogleContainerTools/kaniko/pull/3111)
* chore(deps): bump github.com/docker/docker from 26.0.0+incompatible to 26.0.2+incompatible [#3121](https://github.com/GoogleContainerTools/kaniko/pull/3121)
* chore(deps): bump AdityaGarg8/remove-unwanted-software from 2 to 3 [#3110](https://github.com/GoogleContainerTools/kaniko/pull/3110)
* chore(deps): bump sigstore/cosign-installer from 3.4.0 to 3.5.0 [#3109](https://github.com/GoogleContainerTools/kaniko/pull/3109)
* chore(deps): bump golang.org/x/sys from 0.18.0 to 0.19.0 [#3103](https://github.com/GoogleContainerTools/kaniko/pull/3103)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.16.9 to 1.16.15 [#3104](https://github.com/GoogleContainerTools/kaniko/pull/3104)
* chore(deps): bump golang.org/x/sync from 0.6.0 to 0.7.0 [#3105](https://github.com/GoogleContainerTools/kaniko/pull/3105)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.27.7 to 1.27.11 [#3106](https://github.com/GoogleContainerTools/kaniko/pull/3106)
* chore(deps): bump golang.org/x/oauth2 from 0.18.0 to 0.19.0 [#3107](https://github.com/GoogleContainerTools/kaniko/pull/3107)
* chore(deps): bump google.golang.org/api from 0.171.0 to 0.172.0 [#3094](https://github.com/GoogleContainerTools/kaniko/pull/3094)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.52.1 to 1.53.1 [#3096](https://github.com/GoogleContainerTools/kaniko/pull/3096)
* chore(deps): bump github.com/go-git/go-git/v5 from 5.11.0 to 5.12.0 [#3095](https://github.com/GoogleContainerTools/kaniko/pull/3095)
* chore(deps): bump github.com/moby/buildkit from 0.13.0 to 0.13.1 [#3093](https://github.com/GoogleContainerTools/kaniko/pull/3093)
* chore(deps): bump cloud.google.com/go/storage from 1.39.1 to 1.40.0 [#3097](https://github.com/GoogleContainerTools/kaniko/pull/3097)
* chore: update cred helper go libraries [#3087](https://github.com/GoogleContainerTools/kaniko/pull/3087)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- dependabot[bot]
- Djabx
- Marc Lallaouret
- Matthias Schneider
- Prima Adi Pradana
- Samarth08
- Verlhac Gaëtan


# v1.22.0 Release 2024-03-26
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.22.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.22.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.22.0-slim
```

* chore(deps): bump github.com/docker/docker from 25.0.4+incompatible to 26.0.0+incompatible [#3085](https://github.com/GoogleContainerTools/kaniko/pull/3085)
* chore(deps): bump google.golang.org/api from 0.167.0 to 0.171.0 [#3082](https://github.com/GoogleContainerTools/kaniko/pull/3082)
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.25.3 to 1.26.0 [#3083](https://github.com/GoogleContainerTools/kaniko/pull/3083)
* chore(deps): bump github.com/containerd/containerd from 1.7.13 to 1.7.14 [#3084](https://github.com/GoogleContainerTools/kaniko/pull/3084)
* chore(deps): bump docker/build-push-action from 5.2.0 to 5.3.0 [#3070](https://github.com/GoogleContainerTools/kaniko/pull/3070)
* Fix #3032: Remove query parameters in ADD command when the destinatio… [#3053](https://github.com/GoogleContainerTools/kaniko/pull/3053)
* Kaniko/add path regmaps [possible in registry maps and/or mirror] [#3051](https://github.com/GoogleContainerTools/kaniko/pull/3051)
* chore(deps): bump docker/setup-buildx-action from 3.1.0 to 3.2.0 [#3071](https://github.com/GoogleContainerTools/kaniko/pull/3071)
* chore(deps): bump github.com/moby/buildkit from 0.12.5 to 0.13.0 [#3072](https://github.com/GoogleContainerTools/kaniko/pull/3072)
* chore(deps): bump github.com/google/go-containerregistry from 0.19.0 to 0.19.1 [#3073](https://github.com/GoogleContainerTools/kaniko/pull/3073)
* chore(deps): bump golang.org/x/oauth2 from 0.17.0 to 0.18.0 [#3074](https://github.com/GoogleContainerTools/kaniko/pull/3074)
* chore(deps): bump cloud.google.com/go/storage from 1.39.0 to 1.39.1 [#3075](https://github.com/GoogleContainerTools/kaniko/pull/3075)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.51.4 to 1.52.1 [#3076](https://github.com/GoogleContainerTools/kaniko/pull/3076)
* Fix COPY fails when multiple files are copied to path specified in ENV [#3034](https://github.com/GoogleContainerTools/kaniko/pull/3034)
* Add AWS ECR error message for tag Immutability [#3045](https://github.com/GoogleContainerTools/kaniko/pull/3045)
* chore: update google.golang.org/protobuff to resolve CVE-2024-24786 [#3068](https://github.com/GoogleContainerTools/kaniko/pull/3068)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.16.6 to 1.16.9 [#3058](https://github.com/GoogleContainerTools/kaniko/pull/3058)
* chore(deps): bump golang.org/x/net from 0.21.0 to 0.22.0 [#3056](https://github.com/GoogleContainerTools/kaniko/pull/3056)
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.25.2 to 1.25.3 [#3057](https://github.com/GoogleContainerTools/kaniko/pull/3057)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.51.1 to 1.51.4 [#3059](https://github.com/GoogleContainerTools/kaniko/pull/3059)
* chore(deps): bump github.com/docker/docker from 25.0.3+incompatible to 25.0.4+incompatible [#3060](https://github.com/GoogleContainerTools/kaniko/pull/3060)
* chore(deps): bump docker/build-push-action from 5.1.0 to 5.2.0 [#3061](https://github.com/GoogleContainerTools/kaniko/pull/3061)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- Alessandro Bitocchi
- dependabot[bot]
- Jérémie Augustin
- Prima Adi Pradana


# v1.21.1 Release 2024-03-06
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.21.1
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.21.1-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.21.1-slim
```

* chore(deps): bump cloud.google.com/go/storage from 1.38.0 to 1.39.0 [#3040](https://github.com/GoogleContainerTools/kaniko/pull/3040)
* chore(deps): bump github.com/containerd/containerd from 1.7.6 to 1.7.13 [#3038](https://github.com/GoogleContainerTools/kaniko/pull/3038)
* test: fix test breakage caused by external dependency update [#3049](https://github.com/GoogleContainerTools/kaniko/pull/3049)
* chore(deps): bump docker/setup-buildx-action from 3.0.0 to 3.1.0 [#3037](https://github.com/GoogleContainerTools/kaniko/pull/3037)
* chore(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.3.0 to 1.3.1 [#3039](https://github.com/GoogleContainerTools/kaniko/pull/3039)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- dependabot[bot]


# v1.21.0 Release 2024-02-29
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.21.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.21.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.21.0-slim
```

* Add --push-ignore-immutable-tag-errors boolean CLI option [#2774](https://github.com/GoogleContainerTools/kaniko/pull/2774)
* docs: fix broken links and redirects [#3009](https://github.com/GoogleContainerTools/kaniko/pull/3009)
* feat: add skip tls flag for private git context [#2854](https://github.com/GoogleContainerTools/kaniko/pull/2854)
* Fix unpack tar.gz archive with ADD instruction, issue #2409 [#2991](https://github.com/GoogleContainerTools/kaniko/pull/2991)
* chore: update google github-action auth version [#3030](https://github.com/GoogleContainerTools/kaniko/pull/3030)
* refactor: remove artifact upload from nightly-vulnerabiliy-scan.yml [#3029](https://github.com/GoogleContainerTools/kaniko/pull/3029)
* feat: add nightly grype vuln scan to kaniko executor image [#2970](https://github.com/GoogleContainerTools/kaniko/pull/2970)
* chore: update docker-credential-gcr to use v2 [#3026](https://github.com/GoogleContainerTools/kaniko/pull/3026)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.16.1 to 1.16.6 [#3020](https://github.com/GoogleContainerTools/kaniko/pull/3020)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.50.0 to 1.51.1 [#3021](https://github.com/GoogleContainerTools/kaniko/pull/3021)
* chore(deps): bump google.golang.org/api from 0.165.0 to 0.167.0 [#3023](https://github.com/GoogleContainerTools/kaniko/pull/3023)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.27.0 to 1.27.4 [#3024](https://github.com/GoogleContainerTools/kaniko/pull/3024)
* chore(deps): bump google-github-actions/auth from 2.1.1 to 2.1.2 [#3025](https://github.com/GoogleContainerTools/kaniko/pull/3025)
* feat: add support for no push environment variable [#2983](https://github.com/GoogleContainerTools/kaniko/pull/2983)
* Add documentation for --chown support limitation [#3019](https://github.com/GoogleContainerTools/kaniko/pull/3019)
* chore(deps): bump github.com/Azure/azure-sdk-for-go/sdk/storage/azblob from 1.2.1 to 1.3.0 [#3013](https://github.com/GoogleContainerTools/kaniko/pull/3013)
* chore(deps): bump google.golang.org/api from 0.161.0 to 0.165.0 [#3016](https://github.com/GoogleContainerTools/kaniko/pull/3016)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.15.15 to 1.16.1 [#3014](https://github.com/GoogleContainerTools/kaniko/pull/3014)
* chore(deps): bump cloud.google.com/go/storage from 1.37.0 to 1.38.0 [#3015](https://github.com/GoogleContainerTools/kaniko/pull/3015)
* Add flag to remap registries for any registry mirror [#2935](https://github.com/GoogleContainerTools/kaniko/pull/2935)
* FIX: missing or partial support for pattern substition in variable when cache enabled [#2968](https://github.com/GoogleContainerTools/kaniko/pull/2968)
* docs: add ROADMAP.md to kaniko project [#3005](https://github.com/GoogleContainerTools/kaniko/pull/3005)
* chore: update MAINTAINERS file with up-to-date information [#3003](https://github.com/GoogleContainerTools/kaniko/pull/3003)
* chore(deps): bump golang.org/x/oauth2 from 0.16.0 to 0.17.0 [#3000](https://github.com/GoogleContainerTools/kaniko/pull/3000)
* chore(deps): bump golang.org/x/net from 0.20.0 to 0.21.0 [#2999](https://github.com/GoogleContainerTools/kaniko/pull/2999)
* chore(deps): bump golang from 1.21 to 1.22 in /deploy [#2997](https://github.com/GoogleContainerTools/kaniko/pull/2997)
* chore(deps): bump cloud.google.com/go/storage from 1.36.0 to 1.37.0 [#2998](https://github.com/GoogleContainerTools/kaniko/pull/2998)
* chore(deps): bump golang.org/x/sys from 0.16.0 to 0.17.0 [#3001](https://github.com/GoogleContainerTools/kaniko/pull/3001)
* chore(deps): bump google-github-actions/auth from 2.1.0 to 2.1.1 [#3002](https://github.com/GoogleContainerTools/kaniko/pull/3002)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- Alessandro Bitocchi
- Damien Degois
- dependabot[bot]
- JeromeJu
- Kraev Sergei
- Matheus Pimenta
- Oliver Radwell
- Sacha Smart
- schwannden


# v1.20.1 Release 2024-02-10
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.20.1
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.20.1-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.20.1-slim
```

* chore(deps): bump github.com/moby/buildkit from 0.11.6 to 0.12.5, github.com/docker/docker from 24.0.7+incompatible to 25.0.2+incompatible, and other deps [#2995](https://github.com/GoogleContainerTools/kaniko/pull/2995)
* chore(deps): bump google.golang.org/api from 0.157.0 to 0.161.0 [#2987](https://github.com/GoogleContainerTools/kaniko/pull/2987)
* chore(deps): bump github.com/google/go-containerregistry from 0.18.0 to 0.19.0 [#2988](https://github.com/GoogleContainerTools/kaniko/pull/2988)
* chore(deps): bump sigstore/cosign-installer from 3.3.0 to 3.4.0 [#2989](https://github.com/GoogleContainerTools/kaniko/pull/2989)
* chore(deps): bump github.com/opencontainers/runc from 1.1.5 to 1.1.12 [#2981](https://github.com/GoogleContainerTools/kaniko/pull/2981)
* README change only: Clarify why merging into another container is a bad idea [#2965](https://github.com/GoogleContainerTools/kaniko/pull/2965)
* chore(deps): bump google-github-actions/auth from 2.0.1 to 2.1.0 [#2972](https://github.com/GoogleContainerTools/kaniko/pull/2972)
* chore(deps): bump google-github-actions/setup-gcloud from 2.0.1 to 2.1.0 [#2973](https://github.com/GoogleContainerTools/kaniko/pull/2973)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.15.14 to 1.15.15 [#2975](https://github.com/GoogleContainerTools/kaniko/pull/2975)
* chore(deps): bump github.com/google/go-containerregistry from 0.17.0 to 0.18.0 [#2976](https://github.com/GoogleContainerTools/kaniko/pull/2976)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.15.11 to 1.15.14 [#2966](https://github.com/GoogleContainerTools/kaniko/pull/2966)
* chore(deps): bump google.golang.org/api from 0.155.0 to 0.157.0 [#2960](https://github.com/GoogleContainerTools/kaniko/pull/2960)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.26.3 to 1.26.5 [#2963](https://github.com/GoogleContainerTools/kaniko/pull/2963)
* chore(deps): update go-git/go-git, ProtonMail/go-cryto, and cloudflare/circl deps [#2959](https://github.com/GoogleContainerTools/kaniko/pull/2959)
* Update clarification for release.md [#2957](https://github.com/GoogleContainerTools/kaniko/pull/2957)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- Asher
- Bob Du
- dependabot[bot]
- JeromeJu
- Maximilian Hippler
- timbavtbc


# v1.20.0 Release 2024-01-17
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.20.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.20.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.20.0-slim
```

* chore(deps): bump golang.org/x/oauth2 from 0.15.0 to 0.16.0 [#2948](https://github.com/GoogleContainerTools/kaniko/pull/2948)
* chore(deps): bump google-github-actions/auth from 2.0.0 to 2.0.1 [#2947](https://github.com/GoogleContainerTools/kaniko/pull/2947)
* chore(deps): bump golang.org/x/sync from 0.5.0 to 0.6.0 [#2950](https://github.com/GoogleContainerTools/kaniko/pull/2950)
* chore(deps): bump github.com/containerd/containerd from 1.7.11 to 1.7.12 [#2951](https://github.com/GoogleContainerTools/kaniko/pull/2951)
* Prevent extra snapshot with --use-new-run [#2943](https://github.com/GoogleContainerTools/kaniko/pull/2943)
* replace github.com/Azure/azure-storage-blob-go => github.com/Azure/azure-sdk-for-go/sdk/storage/azblob [#2945](https://github.com/GoogleContainerTools/kaniko/pull/2945)
* Fixed wrong example in README.md [#2931](https://github.com/GoogleContainerTools/kaniko/pull/2931)
* chore(deps): bump golang.org/x/sys from 0.15.0 to 0.16.0 [#2936](https://github.com/GoogleContainerTools/kaniko/pull/2936)
* chore(deps): bump google.golang.org/api from 0.154.0 to 0.155.0 [#2937](https://github.com/GoogleContainerTools/kaniko/pull/2937)
* chore(deps): bump github.com/cloudflare/circl from 1.3.3 to 1.3.7 [#2942](https://github.com/GoogleContainerTools/kaniko/pull/2942)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.15.9 to 1.15.11 [#2939](https://github.com/GoogleContainerTools/kaniko/pull/2939)
* chore(deps): bump AdityaGarg8/remove-unwanted-software from 1 to 2 [#2940](https://github.com/GoogleContainerTools/kaniko/pull/2940)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.47.7 to 1.47.8 [#2932](https://github.com/GoogleContainerTools/kaniko/pull/2932)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.26.2 to 1.26.3 [#2933](https://github.com/GoogleContainerTools/kaniko/pull/2933)
* chore(deps): bump github.com/google/go-containerregistry from 0.15.2 to 0.17.0 [#2924](https://github.com/GoogleContainerTools/kaniko/pull/2924)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.15.7 to 1.15.9 [#2926](https://github.com/GoogleContainerTools/kaniko/pull/2926)
* chore(deps): bump google-github-actions/setup-gcloud from 2.0.0 to 2.0.1 [#2927](https://github.com/GoogleContainerTools/kaniko/pull/2927)


Huge thank you for this release towards our contributors: 
- Asher
- Bob Du
- dependabot[bot]
- Maximilian Hippler


# v1.19.2 Release 2023-12-19
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.19.2
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.19.2-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.19.2-slim
```

* chore: update gcr and acr cred helpers [#2910](https://github.com/GoogleContainerTools/kaniko/pull/2910)
* chore(deps): bump sigstore/cosign-installer from 3.2.0 to 3.3.0 [#2911](https://github.com/GoogleContainerTools/kaniko/pull/2911)
* chore(deps): bump google.golang.org/api from 0.152.0 to 0.154.0 [#2912](https://github.com/GoogleContainerTools/kaniko/pull/2912)
* chore(deps): bump cloud.google.com/go/storage from 1.35.1 to 1.36.0 [#2913](https://github.com/GoogleContainerTools/kaniko/pull/2913)
* chore(deps): bump github.com/spf13/cobra from 1.7.0 to 1.8.0 [#2914](https://github.com/GoogleContainerTools/kaniko/pull/2914)
* chore(deps): bump golang.org/x/crypto from 0.16.0 to 0.17.0 [#2915](https://github.com/GoogleContainerTools/kaniko/pull/2915)
* fix: resolve integration test issue issue where container-diff cannot pull OCI images properly from registry [#2918](https://github.com/GoogleContainerTools/kaniko/pull/2918)
* fix: also update github.com/awslabs/amazon-ecr-credential-helper to resolve issues with AWS ECR authentication (resolves #2882) [#2908](https://github.com/GoogleContainerTools/kaniko/pull/2908)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- dependabot[bot]
- Patrick Decat


# v1.19.1 Release 2023-12-15
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.19.1
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.19.1-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.19.1-slim
```

* Reproducing and Fixing #2892 [#2893](https://github.com/GoogleContainerTools/kaniko/pull/2893)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.15.3 to 1.15.7 [#2897](https://github.com/GoogleContainerTools/kaniko/pull/2897)
* chore(deps): bump google-github-actions/setup-gcloud from 1.1.1 to 2.0.0 [#2902](https://github.com/GoogleContainerTools/kaniko/pull/2902)
* chore(deps): bump actions/setup-go from 4.1.0 to 5.0.0 [#2901](https://github.com/GoogleContainerTools/kaniko/pull/2901)
* chore(deps): bump github.com/containerd/containerd from 1.7.10 to 1.7.11 [#2899](https://github.com/GoogleContainerTools/kaniko/pull/2899)
* chore(deps): bump github.com/go-git/go-git/v5 from 5.10.1 to 5.11.0 [#2898](https://github.com/GoogleContainerTools/kaniko/pull/2898)
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.23.5 to 1.24.0 [#2896](https://github.com/GoogleContainerTools/kaniko/pull/2896)
* chore(deps): bump github.com/containerd/containerd from 1.7.9 to 1.7.10 [#2888](https://github.com/GoogleContainerTools/kaniko/pull/2888)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.25.8 to 1.25.11 [#2889](https://github.com/GoogleContainerTools/kaniko/pull/2889)
* chore(deps): bump google-github-actions/auth from 1.2.0 to 2.0.0 [#2886](https://github.com/GoogleContainerTools/kaniko/pull/2886)
* chore(deps): bump github.com/go-git/go-git/v5 from 5.10.0 to 5.10.1 [#2890](https://github.com/GoogleContainerTools/kaniko/pull/2890)
* fix: resolve aws-sdk-go-v2 lib compat issues causing ECR failures [#2885](https://github.com/GoogleContainerTools/kaniko/pull/2885)
* chore(deps): bump github.com/spf13/afero from 1.10.0 to 1.11.0 [#2891](https://github.com/GoogleContainerTools/kaniko/pull/2891)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- dependabot[bot]
- Maxime BOSSARD


# v1.19.0 Release 2023-11-29
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.19.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.19.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.19.0-slim
```

* fix: resolve issue with copy_multistage_test.go and broken ioutil import [#2879](https://github.com/GoogleContainerTools/kaniko/pull/2879)
* Fix warmer memory leak. [#2763](https://github.com/GoogleContainerTools/kaniko/pull/2763)
* Skip the /kaniko directory when copying root [#2863](https://github.com/GoogleContainerTools/kaniko/pull/2863)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.25.5 to 1.25.8 [#2875](https://github.com/GoogleContainerTools/kaniko/pull/2875)
* fix: Remove references to deprecated io/ioutil pkg [#2867](https://github.com/GoogleContainerTools/kaniko/pull/2867)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.14.0 to 1.14.3 [#2874](https://github.com/GoogleContainerTools/kaniko/pull/2874)
* Create intermediate directories in COPY with correct uid and gid [#2795](https://github.com/GoogleContainerTools/kaniko/pull/2795)
* chore(deps): bump google-github-actions/auth from 1.1.1 to 1.2.0 [#2868](https://github.com/GoogleContainerTools/kaniko/pull/2868)
* chore(deps): bump golang.org/x/oauth2 from 0.13.0 to 0.14.0 [#2871](https://github.com/GoogleContainerTools/kaniko/pull/2871)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.43.0 to 1.44.0 [#2872](https://github.com/GoogleContainerTools/kaniko/pull/2872)
* chore(deps): bump github.com/containerd/containerd from 1.7.8 to 1.7.9 [#2873](https://github.com/GoogleContainerTools/kaniko/pull/2873)
* impl: add a retry with result function (#2837) [#2853](https://github.com/GoogleContainerTools/kaniko/pull/2853)
* chore(deps): bump docker/build-push-action from 5.0.0 to 5.1.0 [#2857](https://github.com/GoogleContainerTools/kaniko/pull/2857)
* chore(deps): bump golang.org/x/net from 0.17.0 to 0.18.0 [#2859](https://github.com/GoogleContainerTools/kaniko/pull/2859)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.13.1 to 1.14.0 [#2861](https://github.com/GoogleContainerTools/kaniko/pull/2861)
* chore(deps): bump google.golang.org/api from 0.150.0 to 0.151.0 [#2862](https://github.com/GoogleContainerTools/kaniko/pull/2862)
* fix: makefile container-diff on darwin [#2842](https://github.com/GoogleContainerTools/kaniko/pull/2842)
* Print error to stderr instead of stdout before exiting [#2823](https://github.com/GoogleContainerTools/kaniko/pull/2823)
* refactor: rm bool param detectFilesystem in `InitIgnoreList` [#2843](https://github.com/GoogleContainerTools/kaniko/pull/2843)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.22.0 to 1.24.0 [#2851](https://github.com/GoogleContainerTools/kaniko/pull/2851)
* chore(deps): bump google.golang.org/api from 0.149.0 to 0.150.0 [#2845](https://github.com/GoogleContainerTools/kaniko/pull/2845)
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.22.1 to 1.22.2 [#2846](https://github.com/GoogleContainerTools/kaniko/pull/2846)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.42.0 to 1.42.1 [#2847](https://github.com/GoogleContainerTools/kaniko/pull/2847)
* chore(deps): bump golang.org/x/sys from 0.13.0 to 0.14.0 [#2848](https://github.com/GoogleContainerTools/kaniko/pull/2848)
* chore(deps): bump sigstore/cosign-installer from 3.1.2 to 3.2.0 [#2849](https://github.com/GoogleContainerTools/kaniko/pull/2849)
* feat: support https URLs for digest-file [#2811](https://github.com/GoogleContainerTools/kaniko/pull/2811)
* impl: add a retry with result function [#2837](https://github.com/GoogleContainerTools/kaniko/pull/2837)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- Adrià Garriga-Alonso
- Anna Levenberg
- Anoop S
- dependabot[bot]
- JeromeJu
- Lio李歐
- Manish Giri
- Maxime BOSSARD
- tal66


# v1.18.0 Release 2023-11-07
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.18.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.18.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.18.0-slim
```

* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.92 to 1.13.1 [#2829](https://github.com/GoogleContainerTools/kaniko/pull/2829)
* chore(deps): bump google.golang.org/api from 0.148.0 to 0.149.0 [#2831](https://github.com/GoogleContainerTools/kaniko/pull/2831)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.40.2 to 1.42.0 [#2828](https://github.com/GoogleContainerTools/kaniko/pull/2828)
* chore(deps): bump golang.org/x/sync from 0.4.0 to 0.5.0 [#2827](https://github.com/GoogleContainerTools/kaniko/pull/2827)
* fix: fix COPY command error due to missing but ignored files [#2812](https://github.com/GoogleContainerTools/kaniko/pull/2812)
* snapshotter: use syncfs system call [#2816](https://github.com/GoogleContainerTools/kaniko/pull/2816)
* Fix missing slash [#2658](https://github.com/GoogleContainerTools/kaniko/pull/2658)
* chore(deps): bump github.com/containerd/containerd from 1.7.7 to 1.7.8 [#2819](https://github.com/GoogleContainerTools/kaniko/pull/2819)
* chore(deps): bump github.com/go-git/go-git/v5 from 5.9.0 to 5.10.0 [#2818](https://github.com/GoogleContainerTools/kaniko/pull/2818)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.91 to 1.11.92 [#2814](https://github.com/GoogleContainerTools/kaniko/pull/2814)
* chore(deps): bump google.golang.org/api from 0.145.0 to 0.148.0 [#2810](https://github.com/GoogleContainerTools/kaniko/pull/2810)


Huge thank you for this release towards our contributors: 
- dependabot[bot]
- Paolo Di Tommaso
- Quan Zhang
- zhouhaibing089


# v1.17.0 Release 2023-10-18
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.17.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.17.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.17.0-slim
```

* docs: fix readme sample typo [#2792](https://github.com/GoogleContainerTools/kaniko/pull/2792)
* fix: remove log line from listpullreqs.go and additional release.sh fixes [#2790](https://github.com/GoogleContainerTools/kaniko/pull/2790)
* chore(deps): bump golang.org/x/sync from 0.3.0 to 0.4.0 [#2798](https://github.com/GoogleContainerTools/kaniko/pull/2798)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.87 to 1.11.91 [#2805](https://github.com/GoogleContainerTools/kaniko/pull/2805)
* chore(deps): bump github.com/containerd/containerd from 1.7.6 to 1.7.7 [#2797](https://github.com/GoogleContainerTools/kaniko/pull/2797)
* chore(deps): bump github.com/google/go-cmp from 0.5.9 to 0.6.0 [#2796](https://github.com/GoogleContainerTools/kaniko/pull/2796)
* chore(deps): bump golang.org/x/net from 0.16.0 to 0.17.0 [#2791](https://github.com/GoogleContainerTools/kaniko/pull/2791)
* fix: resolve issue with integration tests where lack of disk space caused k3s issues [#2804](https://github.com/GoogleContainerTools/kaniko/pull/2804)
* test: add test cases and docString for regex in COPY command [#2773](https://github.com/GoogleContainerTools/kaniko/pull/2773)
* feat: add automated way of cutting releases w/ generation of CHANGELOG.md {{PULL_REQUESTS}} Makefile changes [#2786](https://github.com/GoogleContainerTools/kaniko/pull/2786)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.40.0 to 1.40.1 [#2780](https://github.com/GoogleContainerTools/kaniko/pull/2780)
* docs: Update designdoc.md with correct link to skaffold repository [#2775](https://github.com/GoogleContainerTools/kaniko/pull/2775)
* chore(deps): bump google.golang.org/api from 0.143.0 to 0.145.0 [#2778](https://github.com/GoogleContainerTools/kaniko/pull/2778)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.18.42 to 1.18.44 [#2777](https://github.com/GoogleContainerTools/kaniko/pull/2777)
* chore(deps): bump golang.org/x/oauth2 from 0.12.0 to 0.13.0 [#2781](https://github.com/GoogleContainerTools/kaniko/pull/2781)
* refactor: Remove fallbackToUID bool option from Kaniko code [#2767](https://github.com/GoogleContainerTools/kaniko/pull/2767)
* chore(deps): bump github.com/otiai10/copy from 1.12.0 to 1.14.0 [#2772](https://github.com/GoogleContainerTools/kaniko/pull/2772)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.86 to 1.11.87 [#2770](https://github.com/GoogleContainerTools/kaniko/pull/2770)
* chore(deps): bump google.golang.org/api from 0.142.0 to 0.143.0 [#2769](https://github.com/GoogleContainerTools/kaniko/pull/2769)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.39.0 to 1.40.0 [#2771](https://github.com/GoogleContainerTools/kaniko/pull/2771)
* chore(deps): bump github.com/spf13/afero from 1.9.5 to 1.10.0 [#2758](https://github.com/GoogleContainerTools/kaniko/pull/2758)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.83 to 1.11.86 [#2757](https://github.com/GoogleContainerTools/kaniko/pull/2757)
* chore(deps): bump google.golang.org/api from 0.141.0 to 0.142.0 [#2756](https://github.com/GoogleContainerTools/kaniko/pull/2756)


Huge thank you for this release towards our contributors: 
- Aaron Prindle
- dependabot[bot]
- JeromeJu
- Vishal Khot
- vivekkoya
- zhangzhiqiangcs


# v1.16.0 Release 2023-09-22
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.16.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.16.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.16.0-slim
```

* fix: make it so release.sh script doesn't output duplicate change PRs [#2735](https://github.com/GoogleContainerTools/kaniko/pull/2735)
* chore: update function names to be correct and representative of functionality [#2720](https://github.com/GoogleContainerTools/kaniko/pull/2720)
* chore(deps): bump github.com/go-git/go-git/v5 from 5.8.1 to 5.9.0 [#2749](https://github.com/GoogleContainerTools/kaniko/pull/2749)
* chore(deps): bump google.golang.org/api from 0.140.0 to 0.141.0 [#2748](https://github.com/GoogleContainerTools/kaniko/pull/2748)
* chore(deps): bump github.com/containerd/containerd from 1.7.5 to 1.7.6 [#2750](https://github.com/GoogleContainerTools/kaniko/pull/2750)
* fix: ensure images layers correspond with the image media type [#2719](https://github.com/GoogleContainerTools/kaniko/pull/2719)
* chore(deps): bump github.com/google/slowjam from 1.0.1 to 1.1.0 [#2745](https://github.com/GoogleContainerTools/kaniko/pull/2745)
* chore(deps): bump docker/setup-buildx-action from 2.10.0 to 3.0.0 [#2743](https://github.com/GoogleContainerTools/kaniko/pull/2743)
* chore(deps): bump github.com/go-git/go-billy/v5 from 5.4.1 to 5.5.0 [#2746](https://github.com/GoogleContainerTools/kaniko/pull/2746)
* chore(deps): bump google.golang.org/api from 0.138.0 to 0.140.0 [#2747](https://github.com/GoogleContainerTools/kaniko/pull/2747)
* chore(deps): bump docker/setup-qemu-action from 2.2.0 to 3.0.0 [#2744](https://github.com/GoogleContainerTools/kaniko/pull/2744)
* chore(deps): bump docker/build-push-action from 4.2.1 to 5.0.0 [#2742](https://github.com/GoogleContainerTools/kaniko/pull/2742)
* chore(deps): bump google.golang.org/api from 0.138.0 to 0.139.0 [#2741](https://github.com/GoogleContainerTools/kaniko/pull/2741)
* chore(deps): bump cloud.google.com/go/storage from 1.32.0 to 1.33.0 [#2740](https://github.com/GoogleContainerTools/kaniko/pull/2740)
* chore(deps): bump docker/build-push-action from 4.1.1 to 4.2.1 [#2739](https://github.com/GoogleContainerTools/kaniko/pull/2739)
* chore(deps): bump golang.org/x/oauth2 from 0.11.0 to 0.12.0 [#2732](https://github.com/GoogleContainerTools/kaniko/pull/2732)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.81 to 1.11.83 [#2733](https://github.com/GoogleContainerTools/kaniko/pull/2733)
* chore(deps): bump golang.org/x/net from 0.14.0 to 0.15.0 [#2734](https://github.com/GoogleContainerTools/kaniko/pull/2734)
* chore(deps): bump github.com/containerd/containerd from 1.7.3 to 1.7.5 [#2723](https://github.com/GoogleContainerTools/kaniko/pull/2723)
* chore(deps): bump sigstore/cosign-installer from 3.1.1 to 3.1.2 [#2727](https://github.com/GoogleContainerTools/kaniko/pull/2727)
* chore(deps): bump docker/setup-buildx-action from 2.9.1 to 2.10.0 [#2726](https://github.com/GoogleContainerTools/kaniko/pull/2726)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.18.37 to 1.18.38 [#2724](https://github.com/GoogleContainerTools/kaniko/pull/2724)
* chore(deps): bump golang.org/x/sys from 0.11.0 to 0.12.0 [#2722](https://github.com/GoogleContainerTools/kaniko/pull/2722)
* chore: unnecessary use of fmt.Sprintf [#2717](https://github.com/GoogleContainerTools/kaniko/pull/2717)
* fix function name on comment [#2707](https://github.com/GoogleContainerTools/kaniko/pull/2707)
* Avoid returning the UID when resolving the GIDs. [#2689](https://github.com/GoogleContainerTools/kaniko/pull/2689)

Huge thank you for this release towards our contributors: 
- Aaron Prindle
- dependabot[bot]
- Diego Gonzalez
- geekvest
- guangwu
- Logan Price


# v1.15.0 Release 2023-08-29
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.15.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.15.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.15.0-slim
```

* Ensure New Layers Match Image Media Type [#2700](https://github.com/GoogleContainerTools/kaniko/pull/2700)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.79 to 1.11.81 [#2702](https://github.com/GoogleContainerTools/kaniko/pull/2702)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.38.4 to 1.38.5 [#2706](https://github.com/GoogleContainerTools/kaniko/pull/2706)
* chore(deps): bump google.golang.org/api from 0.136.0 to 0.138.0 [#2704](https://github.com/GoogleContainerTools/kaniko/pull/2704)
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.20.3 to 1.21.0 [#2703](https://github.com/GoogleContainerTools/kaniko/pull/2703)
* docs: fix --use-new-run typo [#2698](https://github.com/GoogleContainerTools/kaniko/pull/2698)
* docs: add more information regarding --use-new-run [#2687](https://github.com/GoogleContainerTools/kaniko/pull/2687)
* chore(deps): bump cloud.google.com/go/storage from 1.31.0 to 1.32.0 [#2692](https://github.com/GoogleContainerTools/kaniko/pull/2692)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.77 to 1.11.79 [#2690](https://github.com/GoogleContainerTools/kaniko/pull/2690)
* Fix: Change condition for the behaviour when --no-push=true without setting --destinations [#2676](https://github.com/GoogleContainerTools/kaniko/pull/2676)

Huge thank you for this release towards our contributors: 
- Aaron Prindle
- dependabot[bot]
- JeromeJu
- Logan Price


# v1.14.0 Release 2023-08-15
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.14.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.14.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.14.0-slim
```

* chore(deps): bump actions/setup-go from 4.0.1 to 4.1.0 [#2672](https://github.com/GoogleContainerTools/kaniko/pull/2672)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.18.29 to 1.18.31 [#2651](https://github.com/GoogleContainerTools/kaniko/pull/2651)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.18.31 to 1.18.33 [#2680](https://github.com/GoogleContainerTools/kaniko/pull/2680)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.73 to 1.11.75 [#2650](https://github.com/GoogleContainerTools/kaniko/pull/2650)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.75 to 1.11.77 [#2679](https://github.com/GoogleContainerTools/kaniko/pull/2679)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.37.0 to 1.37.1 [#2648](https://github.com/GoogleContainerTools/kaniko/pull/2648)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.38.0 to 1.38.2 [#2673](https://github.com/GoogleContainerTools/kaniko/pull/2673)
* chore(deps): bump github.com/containerd/containerd from 1.7.2 to 1.7.3 [#2644](https://github.com/GoogleContainerTools/kaniko/pull/2644)
* chore(deps): bump github.com/go-git/go-git/v5 from 5.8.0 to 5.8.1 [#2662](https://github.com/GoogleContainerTools/kaniko/pull/2662)
* chore(deps): bump golang from 1.20 to 1.21 in /deploy [#2682](https://github.com/GoogleContainerTools/kaniko/pull/2682)
* chore(deps): bump golang.org/x/net from 0.12.0 to 0.14.0 [#2663](https://github.com/GoogleContainerTools/kaniko/pull/2663)
* chore(deps): bump golang.org/x/oauth2 from 0.10.0 to 0.11.0 [#2661](https://github.com/GoogleContainerTools/kaniko/pull/2661)
* chore(deps): bump golang.org/x/sys from 0.10.0 to 0.11.0 [#2659](https://github.com/GoogleContainerTools/kaniko/pull/2659)
* chore(deps): bump google.golang.org/api from 0.133.0 to 0.134.0 [#2645](https://github.com/GoogleContainerTools/kaniko/pull/2645)
* chore(deps): bump google.golang.org/api from 0.134.0 to 0.136.0 [#2681](https://github.com/GoogleContainerTools/kaniko/pull/2681)
* docs: add enforcement section to code-of-conduct.md [#2654](https://github.com/GoogleContainerTools/kaniko/pull/2654)
* feat: added skip-push-permission flag [#2657](https://github.com/GoogleContainerTools/kaniko/pull/2657)
* fix: resolve issue where CI env was failing due to dependency change [#2668](https://github.com/GoogleContainerTools/kaniko/pull/2668)
* refactor: Avoid redundant calls to filepath.Clean [#2652](https://github.com/GoogleContainerTools/kaniko/pull/2652)

Huge thank you for this release towards our contributors:
- Aaron Lehmann
- Aaron Prindle
- dependabot[bot]
- Julian


# v1.13.0 Release 2023-07-26
The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.13.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.13.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.13.0-slim
```


* chore(deps): bump cloud.google.com/go/storage from 1.30.1 to 1.31.0 [#2611](https://github.com/GoogleContainerTools/kaniko/pull/2611)
* chore(deps): bump docker/setup-buildx-action from 2.7.0 to 2.8.0 [#2606](https://github.com/GoogleContainerTools/kaniko/pull/2606)
* chore(deps): bump docker/setup-buildx-action from 2.8.0 to 2.9.1 [#2626](https://github.com/GoogleContainerTools/kaniko/pull/2626)
* chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.18.1 to 1.19.0 [#2623](https://github.com/GoogleContainerTools/kaniko/pull/2623)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.18.28 to 1.18.29 [#2638](https://github.com/GoogleContainerTools/kaniko/pull/2638)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.70 to 1.11.71 [#2610](https://github.com/GoogleContainerTools/kaniko/pull/2610)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.71 to 1.11.72 [#2624](https://github.com/GoogleContainerTools/kaniko/pull/2624)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.72 to 1.11.73 [#2639](https://github.com/GoogleContainerTools/kaniko/pull/2639)
* chore(deps): bump github.com/go-git/go-git/v5 from 5.7.0 to 5.8.0 [#2633](https://github.com/GoogleContainerTools/kaniko/pull/2633)
* chore(deps): bump golang.org/x/oauth2 from 0.9.0 to 0.10.0 [#2617](https://github.com/GoogleContainerTools/kaniko/pull/2617)
* chore(deps): bump golang.org/x/sys from 0.9.0 to 0.10.0 [#2613](https://github.com/GoogleContainerTools/kaniko/pull/2613)
* chore(deps): bump google.golang.org/api from 0.128.0 to 0.129.0 [#2609](https://github.com/GoogleContainerTools/kaniko/pull/2609)
* chore(deps): bump google.golang.org/api from 0.129.0 to 0.131.0 [#2625](https://github.com/GoogleContainerTools/kaniko/pull/2625)
* chore(deps): bump google.golang.org/api from 0.131.0 to 0.132.0 [#2634](https://github.com/GoogleContainerTools/kaniko/pull/2634)
* chore(deps): bump google.golang.org/api from 0.132.0 to 0.133.0 [#2636](https://github.com/GoogleContainerTools/kaniko/pull/2636)
* chore(deps): bump sigstore/cosign-installer from 3.1.0 to 3.1.1 [#2607](https://github.com/GoogleContainerTools/kaniko/pull/2607)
* feat: Allows to disable the fallback to the default registry on image pull [#2637](https://github.com/GoogleContainerTools/kaniko/pull/2637)

Huge thank you for this release towards our contributors: 
- dependabot[bot]
- Fernando Giannetti


# v1.12.1 Release 2023-06-29

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.12.1
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.12.1-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.12.1-slim
```

The warmer images are available at:
```
gcr.io/kaniko-project/warmer:v1.12.1
gcr.io/kaniko-project/warmer:latest
```

Fixes:
* fix: resolve issue where warmer CLI always validated optional arg -> breakage for majority of users [#2603](https://github.com/GoogleContainerTools/kaniko/pull/2603)


# v1.12.0 Release 2023-06-28

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.12.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.12.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.12.0-slim
```

* chore: add debug line to RedoHasher [#2591](https://github.com/GoogleContainerTools/kaniko/pull/2591)
* chore(deps): bump docker/build-push-action from 4.0.0 to 4.1.0 [#2557](https://github.com/GoogleContainerTools/kaniko/pull/2557)
* chore(deps): bump docker/build-push-action from 4.1.0 to 4.1.1 [#2580](https://github.com/GoogleContainerTools/kaniko/pull/2580)
* chore(deps): bump docker/setup-buildx-action from 2.5.0 to 2.6.0 [#2555](https://github.com/GoogleContainerTools/kaniko/pull/2555)
* chore(deps): bump docker/setup-buildx-action from 2.6.0 to 2.7.0 [#2579](https://github.com/GoogleContainerTools/kaniko/pull/2579)
* chore(deps): bump docker/setup-qemu-action from 2.1.0 to 2.2.0 [#2556](https://github.com/GoogleContainerTools/kaniko/pull/2556)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/config from 1.18.25 to 1.18.27 [#2581](https://github.com/GoogleContainerTools/kaniko/pull/2581)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/s3/manager from 1.11.67 to 1.11.70 [#2597](https://github.com/GoogleContainerTools/kaniko/pull/2597)
* chore(deps): bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.33.1 to 1.35.0 [#2582](https://github.com/GoogleContainerTools/kaniko/pull/2582)
* chore(deps): bump github.com/otiai10/copy from 1.11.0 to 1.12.0 [#2598](https://github.com/GoogleContainerTools/kaniko/pull/2598)
* chore(deps): bump golang.org/x/oauth2 from 0.8.0 to 0.9.0 [#2578](https://github.com/GoogleContainerTools/kaniko/pull/2578)
* chore(deps): bump golang.org/x/sync from 0.2.0 to 0.3.0 [#2573](https://github.com/GoogleContainerTools/kaniko/pull/2573)
* chore(deps): bump golang.org/x/sys from 0.8.0 to 0.9.0 [#2564](https://github.com/GoogleContainerTools/kaniko/pull/2564)
* chore(deps): bump google.golang.org/api from 0.125.0 to 0
* chore(deps): bump google.golang.org/api from 0.126.0 to 0.127.0 [#2565](https://github.com/GoogleContainerTools/kaniko/pull/2565)
* chore(deps): bump google.golang.org/api from 0.127.0 to 0.128.0 [#2596](https://github.com/GoogleContainerTools/kaniko/pull/2596)
* chore(deps): bump sigstore/cosign-installer from 3.0.5 to 3.1.0 [#2595](https://github.com/GoogleContainerTools/kaniko/pull/2595)
* Don't write whiteout files to directories that were replaced with files or links [#2590](https://github.com/GoogleContainerTools/kaniko/pull/2590)
* feat: cache dockerfile images through warmer [#2499](https://github.com/GoogleContainerTools/kaniko/pull/2499)
* Fix fs_util tests failing on systems with /tmp mountpoint [#2583](https://github.com/GoogleContainerTools/kaniko/pull/2583)
* Fix multistage caching with COPY --from [#2559](https://github.com/GoogleContainerTools/kaniko/pull/2559)
* fix: hack/boilerplate.sh: fix error handling and use python3 [#2587](https://github.com/GoogleContainerTools/kaniko/pull/2587)
* fix: hack/install_golint.sh: allow installation on linux/arm64 [#2585](https://github.com/GoogleContainerTools/kaniko/pull/2585)
* fix: install tools using go.mod for versioning [#2562](https://github.com/GoogleContainerTools/kaniko/pull/2562)
* fix: Refactors IsSrcRemoteFileURL to only validate the URL is valid [#2563](https://github.com/GoogleContainerTools/kaniko/pull/2563)
* fix: update cache-ttl help text to be correct regarding unit of duration [#2568](https://github.com/GoogleContainerTools/kaniko/pull/2568)
* fix: valdiateFlags typo fixed [#2554](https://github.com/GoogleContainerTools/kaniko/pull/2554)

Huge thank you for this release towards our contributors: 
- Aaron Prindle
- alexezio
- Andreas Fleig
- Angus Williams
- dependabot[bot]
- Kraev Sergei
- Liam Newman
- Zigelboim Misha


# v1.11.0 Release 2023-06-08

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.11.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.11.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.11.0-slim
```

* chore: run go mod tidy [#2532](https://github.com/GoogleContainerTools/kaniko/pull/2532)
* chore(deps): bump actions/setup-go from 3.2.0 to 4.0.1 [#2517](https://github.com/GoogleContainerTools/kaniko/pull/2517)
* chore(deps): bump cloud.google.com/go/storage from 1.29.0 to 1.30.1 [#2439](https://github.com/GoogleContainerTools/kaniko/pull/2439)
* chore(deps): bump docker/setup-buildx-action from 2.0.0 to 2.5.0 [#2519](https://github.com/GoogleContainerTools/kaniko/pull/2519)
* chore(deps): bump github.com/containerd/containerd from 1.7.0 to 1.7.1 [#2534](https://github.com/GoogleContainerTools/kaniko/pull/2534)
* chore(deps): bump github.com/containerd/containerd from 1.7.1 to 1.7.2 [#2542](https://github.com/GoogleContainerTools/kaniko/pull/2542)
* chore(deps): bump github.com/go-git/go-git/v5 from 5.4.2 to 5.7.0 [#2528](https://github.com/GoogleContainerTools/kaniko/pull/2528)
* chore(deps): bump github.com/google/go-containerregistry from 0.15.1 to 0.15.2 [#2546](https://github.com/GoogleContainerTools/kaniko/pull/2546)
* chore(deps): bump github.com/moby/buildkit from 0.11.4 to 0.11.6 [#2520](https://github.com/GoogleContainerTools/kaniko/pull/2520)
* chore(deps): bump github.com/sirupsen/logrus from 1.9.2 to 1.9.3 [#2545](https://github.com/GoogleContainerTools/kaniko/pull/2545)
* chore(deps): bump google.golang.org/api from 0.121.0 to 0.124.0 [#2535](https://github.com/GoogleContainerTools/kaniko/pull/2535)
* chore(deps): bump google.golang.org/api from 0.124.0 to 0.125.0 [#2544](https://github.com/GoogleContainerTools/kaniko/pull/2544)
* chore(deps): bump sigstore/cosign-installer from 3.0.3 to 3.0.5 [#2518](https://github.com/GoogleContainerTools/kaniko/pull/2518)
* chore(deps): update docker-credential-* binaries in kaniko images [#2531](https://github.com/GoogleContainerTools/kaniko/pull/2531)
* chore(deps): Update google-github-actions/setup-gcloud to v1.1.1 [#2548](https://github.com/GoogleContainerTools/kaniko/pull/2548)
* chore(deps): use aws-sdk-go-v2 [#2550](https://github.com/GoogleContainerTools/kaniko/pull/2550)
* docs: Add guide on creating multi-arch manifests [#2306](https://github.com/GoogleContainerTools/kaniko/pull/2306)
* docs: update changelog to correct old release tags [#2536](https://github.com/GoogleContainerTools/kaniko/pull/2536)
* fix: Deduplicate paths while saving files for later use [#2504](https://github.com/GoogleContainerTools/kaniko/pull/2504)
* fix: Download docker-credential-gcr from release artifacts [#2540](https://github.com/GoogleContainerTools/kaniko/pull/2540)
* refactor: Use a multistage image to remove all redundancies on Dockerfiles [#2547](https://github.com/GoogleContainerTools/kaniko/pull/2547)
* test: only build for linux/amd64 on PRs [#2460](https://github.com/GoogleContainerTools/kaniko/pull/2460)

Huge thank you for this release towards our contributors: 
- Aaron Prindle
- Bob Du
- dependabot[bot]
- Fedor V
- Ferran Vidal
- Jason Hall
- Jasper Ben Orschulko


# v1.10.0 Release 2023-05-24

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.10.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.10.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.10.0-slim
```

* chore(deps): bump github.com/sirupsen/logrus from 1.9.0 to 1.9.2 [#2522](https://github.com/GoogleContainerTools/kaniko/pull/2522)
* chore(deps): bump github.com/otiai10/copy from 1.7.0 to 1.11.0 [#2523](https://github.com/GoogleContainerTools/kaniko/pull/2523)
* Add mTLS (client cert) registry authentication [#2180](https://github.com/GoogleContainerTools/kaniko/pull/2180)
* chore: Revert "chore(deps): bump google-github-actions/setup-gcloud from 0.5.1 to 1.1.1 (#2502)" [#2524](https://github.com/GoogleContainerTools/kaniko/pull/2524)
* Light editing to scripts in hack/gofmt [#2236](https://github.com/GoogleContainerTools/kaniko/pull/2236)
* chore(deps): bump golang from 1.19 to 1.20 in /deploy [#2388](https://github.com/GoogleContainerTools/kaniko/pull/2388)
* chore(deps): bump imjasonh/setup-crane from 0.1 to 0.3 [#2401](https://github.com/GoogleContainerTools/kaniko/pull/2401)
* chore(deps): bump golang.org/x/sync from 0.1.0 to 0.2.0 [#2497](https://github.com/GoogleContainerTools/kaniko/pull/2497)
* fix: Correct deprecated flags in `README.md` [#2335](https://github.com/GoogleContainerTools/kaniko/pull/2335)
* chore(deps): bump docker/setup-qemu-action from 1.2.0 to 2.1.0 [#2287](https://github.com/GoogleContainerTools/kaniko/pull/2287)
* Delete scorecards-analysis.yml [#2510](https://github.com/GoogleContainerTools/kaniko/pull/2510)
* chore(deps): bump docker/build-push-action from 3.2.0 to 4.0.0 [#2505](https://github.com/GoogleContainerTools/kaniko/pull/2505)
* chore(deps): bump github.com/docker/distribution from 2.8.1+incompatible to 2.8.2+incompatible [#2503](https://github.com/GoogleContainerTools/kaniko/pull/2503)
* chore(deps): bump ossf/scorecard-action from 1.1.1 to 2.1.3 [#2506](https://github.com/GoogleContainerTools/kaniko/pull/2506)
* chore(deps): bump golang.org/x/sys from 0.7.0 to 0.8.0 [#2507](https://github.com/GoogleContainerTools/kaniko/pull/2507)
* chore(deps): bump github.com/google/go-containerregistry from 0.14.0 to 0.15.1 [#2508](https://github.com/GoogleContainerTools/kaniko/pull/2508)
* chore(deps): bump github.com/google/slowjam from 1.0.0 to 1.0.1 [#2498](https://github.com/GoogleContainerTools/kaniko/pull/2498)
* chore(deps): bump google-github-actions/setup-gcloud from 0.5.1 to 1.1.1 [#2502](https://github.com/GoogleContainerTools/kaniko/pull/2502)
* chore: add .vscode/ dir to .gitignore [#2501](https://github.com/GoogleContainerTools/kaniko/pull/2501)
* chore(deps): bump sigstore/cosign-installer from 3.0.1 to 3.0.3 [#2495](https://github.com/GoogleContainerTools/kaniko/pull/2495)
* chore(deps): bump google.golang.org/api from 0.120.0 to 0.121.0 [#2496](https://github.com/GoogleContainerTools/kaniko/pull/2496)
* chore(deps): bump github.com/spf13/afero from 1.9.2 to 1.9.5 [#2448](https://github.com/GoogleContainerTools/kaniko/pull/2448)
* chore(deps): bump google.golang.org/api from 0.110.0 to 0.120.0 [#2484](https://github.com/GoogleContainerTools/kaniko/pull/2484)
* chore(deps): bump github/codeql-action from 2.1.8 to 2.3.2 [#2487](https://github.com/GoogleContainerTools/kaniko/pull/2487)
* chore(deps): bump github.com/docker/docker from 23.0.1+incompatible to 23.0.5+incompatible [#2489](https://github.com/GoogleContainerTools/kaniko/pull/2489)
* chore(deps): bump github.com/aws/aws-sdk-go from 1.44.24 to 1.44.253 [#2490](https://github.com/GoogleContainerTools/kaniko/pull/2490)
* fix: use debian buster to fix tests using no longer supported stretch which had broken apt-get urls [#2485](https://github.com/GoogleContainerTools/kaniko/pull/2485)
* chore(deps): bump google.golang.org/protobuf from 1.29.0 to 1.29.1 [#2442](https://github.com/GoogleContainerTools/kaniko/pull/2442)
* Use correct media type for zstd layers [#2459](https://github.com/GoogleContainerTools/kaniko/pull/2459)
* Add support for zstd compression [#2313](https://github.com/GoogleContainerTools/kaniko/pull/2313)
* chore(deps): bump github.com/opencontainers/runc from 1.1.4 to 1.1.5 [#2453](https://github.com/GoogleContainerTools/kaniko/pull/2453)

Huge thank you for this release towards our contributors: 
- Aaron Prindle
- Aaruni Aggarwal
- Abirdcfly
- Adrian Newby
- almg80
- Anbraten
- Andreas Fleig
- Andrei Kvapil
- ankitm123
- Aris Buzachis
- Benjamin Krenn
- Bernardo Marques
- Bryan A. S
- chenggui53
- Chuang Wang
- claudex
- Dávid Szakállas
- Dawei Ma
- dependabot[bot]
- Diego Gonzalez
- dmr
- ejose19
- Eng Zer Jun
- ePirat
- Eric
- Florian Apolloner
- François JACQUES
- Gabriel Nützi
- Gilbert Gilb's
- Guillaume Calmettes
- Herman
- Hingbong Lo
- Igor Scheller
- Ishant Mrinal Haloi
- Jack
- Jake Sanders
- Janosch Maier
- Jason D'Amour
- Jason Hall
- Jasper Ben Orschulko
- Jerry Jones
- jeunii
- Joe Kimmel
- Joël Pepper
- Jonas Gröger
- Jose Donizetti
- Junwon Kwon
- Kamal Nasser
- Konstantin Demin
- Kun Lu
- Lars Seipel
- Lavrenti Frobeen
- Liwen Guo
- Lukas
- Mark Moretto
- Matt Moore
- Max Walther
- Mikhail Vasin
- Natalie Arellano
- Naveen
- nihilo
- Oliver Gregorius
- Pat Litke
- Patrick Barker
- priyawadhwa
- Ramy
- Rhianna
- Sebastiaan Tammer
- Shude Li
- Sigurd Spieckermann
- Silvano Cirujano Cuesta
- Tejal Desai
- Tony De La Nuez
- Travis DePrato
- Viacheslav Artamonov
- Víctor
- Wolfgang Walther
- wwade
- Yahav Itzhak
- ygelfand
- Yonatan Koren
- zhouhaibing089

# v1.9.2 Release 2023-03-27

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.9.2
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.9.2-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.9.2-slim
```

* fix(executor): make pax tar builds reproducible again [#2384](https://github.com/GoogleContainerTools/kaniko/pull/2384)
* Upgrade docker [#2440](https://github.com/GoogleContainerTools/kaniko/pull/2440)
* Update ACR credential helper to enable Azure Workload Identity [#2431](https://github.com/GoogleContainerTools/kaniko/pull/2431)
* bump cosign version used to sign images [#2437](https://github.com/GoogleContainerTools/kaniko/pull/2437)
* Fix Integration tests [#2425](https://github.com/GoogleContainerTools/kaniko/pull/2425)
* chore(deps): bump golang from 1.17 to 1.19 in /deploy [#2328](https://github.com/GoogleContainerTools/kaniko/pull/2328)
* chore: fix typo [#2316](https://github.com/GoogleContainerTools/kaniko/pull/2316)
* ci: don't cache certs stage [#2296](https://github.com/GoogleContainerTools/kaniko/pull/2296)
* fix(executor): make pax tar builds reproducible again [#2384](https://github.com/GoogleContainerTools/kaniko/pull/2384)
* Upgrade docker [#2440](https://github.com/GoogleContainerTools/kaniko/pull/2440)
* Update ACR credential helper to enable Azure Workload Identity [#2431](https://github.com/GoogleContainerTools/kaniko/pull/2431)
* bump cosign version used to sign images [#2437](https://github.com/GoogleContainerTools/kaniko/pull/2437)
* Fix Integration tests [#2425](https://github.com/GoogleContainerTools/kaniko/pull/2425)
* chore(deps): bump golang from 1.17 to 1.19 in /deploy [#2328](https://github.com/GoogleContainerTools/kaniko/pull/2328)
* chore: fix typo [#2316](https://github.com/GoogleContainerTools/kaniko/pull/2316)
* ci: don't cache certs stage [#2296](https://github.com/GoogleContainerTools/kaniko/pull/2296)
* chore: fix typo [#2289](https://github.com/GoogleContainerTools/kaniko/pull/2289)
* fix(WORKDIR): use the config.User for the new dir permissions [#2269](https://github.com/GoogleContainerTools/kaniko/pull/2269)
* Provide `--cache-repo` as OCI image layout path [#2250](https://github.com/GoogleContainerTools/kaniko/pull/2250)
Huge thank you for this release towards our contributors: 
- Aaruni Aggarwal
- Abirdcfly
- Adrian Newby
- almg80
- Anbraten
- Andreas Fleig
- Andrei Kvapil
- ankitm123
- Aris Buzachis
- Benjamin Krenn
- Bernardo Marques
- Bryan A. S
- chenggui53
- Chuang Wang
- claudex
- Dávid Szakállas
- Dawei Ma
- dependabot[bot]
- Diego Gonzalez
- dmr
- ejose19
- Eng Zer Jun
- ePirat
- Florian Apolloner
- François JACQUES
- Gabriel Nützi
- Gilbert Gilb's
- Guillaume Calmettes
- Herman
- Hingbong Lo
- Igor Scheller
- Ishant Mrinal Haloi
- Jack
- Jake Sanders
- Janosch Maier
- Jason D'Amour
- Jason Hall
- Jasper Ben Orschulko
- Jerry Jones
- jeunii
- Joe Kimmel
- Joël Pepper
- Jonas Gröger
- Jose Donizetti
- Junwon Kwon
- Kamal Nasser
- Konstantin Demin
- Kun Lu
- Lars Seipel
- Liwen Guo
- Lukas
- Matt Moore
- Max Walther
- Mikhail Vasin
- Natalie Arellano
- Naveen
- nihilo
- Oliver Gregorius
- Pat Litke
- Patrick Barker
- priyawadhwa
- Ramy
- Rhianna
- Sebastiaan Tammer
- Shude Li
- Sigurd Spieckermann
- Silvano Cirujano Cuesta
- Tejal Desai
- Tony De La Nuez
- Travis DePrato
- Viacheslav Artamonov
- Víctor
- Wolfgang Walther
- wwade
- Yahav Itzhak
- ygelfand
- Yonatan Koren
- zhouhaibing089

# v1.9.1 Release 2022-09-26

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.9.1
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.9.1-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.9.1-slim
```


* (fix):Pass full URI path to `bucket.GetNameAndFilepathFromURI` [#2221](https://github.com/GoogleContainerTools/kaniko/pull/2221)
* Add the ability to skip unpacking the initial file system [#2234](https://github.com/GoogleContainerTools/kaniko/pull/2234)
* chore: remove duplicate word in comments [#2232](https://github.com/GoogleContainerTools/kaniko/pull/2232)
* docs(CHANGELOG.md): fix link to issue #2040 [#2228](https://github.com/GoogleContainerTools/kaniko/pull/2228)
* feat: disable cache-copy-layers in multistage builds; closes 2065 [#2227](https://github.com/GoogleContainerTools/kaniko/pull/2227)
* bump cosign version so it can sign [#2224](https://github.com/GoogleContainerTools/kaniko/pull/2224)
* fix(README.md): remove duplicate caching section [#2223](https://github.com/GoogleContainerTools/kaniko/pull/2223)
* refactor: Make CLI argument names consistent [#2084](https://github.com/GoogleContainerTools/kaniko/pull/2084)
* fix(KanikoDir): update DOCKER_CONFIG env when use custom kanikoDir [#2202](https://github.com/GoogleContainerTools/kaniko/pull/2202)
* (fix):Pass full URI path to `bucket.GetNameAndFilepathFromURI` [#2221](https://github.com/GoogleContainerTools/kaniko/pull/2221)
* Add the ability to skip unpacking the initial file system [#2234](https://github.com/GoogleContainerTools/kaniko/pull/2234)
* chore: remove duplicate word in comments [#2232](https://github.com/GoogleContainerTools/kaniko/pull/2232)
* docs(CHANGELOG.md): fix link to issue #2040 [#2228](https://github.com/GoogleContainerTools/kaniko/pull/2228)
* feat: disable cache-copy-layers in multistage builds; closes 2065 [#2227](https://github.com/GoogleContainerTools/kaniko/pull/2227)
* bump cosign version so it can sign [#2224](https://github.com/GoogleContainerTools/kaniko/pull/2224)
* fix(README.md): remove duplicate caching section [#2223](https://github.com/GoogleContainerTools/kaniko/pull/2223)
* refactor: Make CLI argument names consistent [#2084](https://github.com/GoogleContainerTools/kaniko/pull/2084)
* fix(KanikoDir): update DOCKER_CONFIG env when use custom kanikoDir [#2202](https://github.com/GoogleContainerTools/kaniko/pull/2202)
Huge thank you for this release towards our contributors: 
- Aaruni Aggarwal
- Abirdcfly
- Adrian Newby
- almg80
- Anbraten
- Andreas Fleig
- Andrei Kvapil
- ankitm123
- Benjamin Krenn
- Bernardo Marques
- Bryan A. S
- chenggui53
- Chuang Wang
- claudex
- Dávid Szakállas
- Dawei Ma
- dependabot[bot]
- Diego Gonzalez
- dmr
- ejose19
- Eng Zer Jun
- ePirat
- Florian Apolloner
- François JACQUES
- Gabriel Nützi
- Gilbert Gilb's
- Guillaume Calmettes
- Herman
- Hingbong Lo
- Igor Scheller
- Ishant Mrinal Haloi
- Jack
- Jake Sanders
- Janosch Maier
- Jason D'Amour
- Jason Hall
- Jasper Ben Orschulko
- jeunii
- Jonas Gröger
- Jose Donizetti
- Kamal Nasser
- Konstantin Demin
- Kun Lu
- Lars Seipel
- Liwen Guo
- Lukas
- Matt Moore
- Max Walther
- Mikhail Vasin
- Natalie Arellano
- Naveen
- nihilo
- Oliver Gregorius
- Pat Litke
- Patrick Barker
- priyawadhwa
- Ramy
- Rhianna
- Sebastiaan Tammer
- Sigurd Spieckermann
- Silvano Cirujano Cuesta
- Tejal Desai
- Tony De La Nuez
- Travis DePrato
- Víctor
- Wolfgang Walther
- wwade
- Yahav Itzhak
- ygelfand
- Yonatan Koren
- zhouhaibing089

# v1.9.0 Release 2022-08-09

## Highlights
- Installed binaries are missing from image [#2049](https://github.com/GoogleContainerTools/kaniko/issues/2049)
- proc: detect kubernetes runtime by mounts [#2054](https://github.com/GoogleContainerTools/kaniko/pull/2054)
- Fixes #2046: make target stage lookup case insensitive [#2047](https://github.com/GoogleContainerTools/kaniko/pull/2047)
- fix: Refactor LayersMap to correct old strange code behavior [#2066](https://github.com/GoogleContainerTools/kaniko/pull/2066)
- Fix missing setuid flags on COPY --from=build operation [#2089](https://github.com/GoogleContainerTools/kaniko/pull/2089)
- Fixes #2046: make target stage lookup case insensitive [#2047](https://github.com/GoogleContainerTools/kaniko/pull/2047)
- Add GitLab CI credentials helper [#2040](https://github.com/GoogleContainerTools/kaniko/pull/2040)
- and a number of dependency bumps



The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.9.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.9.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.9.0-slim
```

* add cache option for run command [#2032](https://github.com/GoogleContainerTools/kaniko/pull/2032)
* fix: kaniko dir env unused [#2067](https://github.com/GoogleContainerTools/kaniko/pull/2067)
* fix: getUIDandGID is able to resolve non-existing users and groups [#2106](https://github.com/GoogleContainerTools/kaniko/pull/2106)
* fix(Dockerfile): use temporary busybox mount to create /kaniko directory [#2155](https://github.com/GoogleContainerTools/kaniko/pull/2155)
* Fix the /kaniko directory permissions in container [#2009](https://github.com/GoogleContainerTools/kaniko/pull/2009)
* ci(setup-minikube): use cri-dockerd [#2149](https://github.com/GoogleContainerTools/kaniko/pull/2149)
* CA certificates tasks in kaniko images [#2142](https://github.com/GoogleContainerTools/kaniko/pull/2142)
* refactor: simpler local integration tests [#2110](https://github.com/GoogleContainerTools/kaniko/pull/2110)
* fix: use refrence should after err handles [#2128](https://github.com/GoogleContainerTools/kaniko/pull/2128)
* fix: Add test for issue #2049 [#2114](https://github.com/GoogleContainerTools/kaniko/pull/2114)
* Bump ossf/scorecard-action from 1.0.4 to 1.1.1 [#2116](https://github.com/GoogleContainerTools/kaniko/pull/2116)
* Bump github.com/aws/aws-sdk-go from 1.43.36 to 1.44.24 [#2111](https://github.com/GoogleContainerTools/kaniko/pull/2111)
* Bump actions/setup-go from 3.0.0 to 3.2.0 [#2112](https://github.com/GoogleContainerTools/kaniko/pull/2112)
* Write parent directories to tar before whiteout files [#2113](https://github.com/GoogleContainerTools/kaniko/pull/2113)
* fix(ci): Docker build for issue 1837 [#2095](https://github.com/GoogleContainerTools/kaniko/pull/2095)
* Update Azure credHelpers docs [#2109](https://github.com/GoogleContainerTools/kaniko/pull/2109)
* Fix missing setuid flags on COPY --from=build operation [#2089](https://github.com/GoogleContainerTools/kaniko/pull/2089)
* fix: `COPY --chown` regression tests [#2097](https://github.com/GoogleContainerTools/kaniko/pull/2097)
* fix: Regression test for #2066 [#2096](https://github.com/GoogleContainerTools/kaniko/pull/2096)
* fix: Refactor `LayersMap` to correct old strange code behavior [#2066](https://github.com/GoogleContainerTools/kaniko/pull/2066)
* fix: Main [#2094](https://github.com/GoogleContainerTools/kaniko/pull/2094)
* feat: add flag to disable pushing cache [#2038](https://github.com/GoogleContainerTools/kaniko/pull/2038)
* hasher: hash security.capability attributes [#1994](https://github.com/GoogleContainerTools/kaniko/pull/1994)
* Documentation: Clarify README.md blurb on `--cache-copy-layers` [#2064](https://github.com/GoogleContainerTools/kaniko/pull/2064)
* Fix release tagging workflow [#2034](https://github.com/GoogleContainerTools/kaniko/pull/2034)
* Bump docker/setup-buildx-action from 1.6.0 to 2 [#2081](https://github.com/GoogleContainerTools/kaniko/pull/2081)
* Bump go-containerregistry dependency [#2076](https://github.com/GoogleContainerTools/kaniko/pull/2076)
* Fix: Flatten layer function needs to return existing files in the layer correctly [#2057](https://github.com/GoogleContainerTools/kaniko/pull/2057)
* fix: Remove hardcoded whiteout prefix [#2056](https://github.com/GoogleContainerTools/kaniko/pull/2056)
* proc: detect kubernetes runtime by mounts [#2054](https://github.com/GoogleContainerTools/kaniko/pull/2054)
* Fixes #2046: make target stage lookup case insensitive [#2047](https://github.com/GoogleContainerTools/kaniko/pull/2047)
* Add GitLab CI credentials helper [#2040](https://github.com/GoogleContainerTools/kaniko/pull/2040)
* Bump sigstore/cosign-installer from b4f55743d10d066fee1de1cf0fa26069700c0195 to 2.2.0 [#2044](https://github.com/GoogleContainerTools/kaniko/pull/2044)
* Bump github/codeql-action from 2.1.6 to 2.1.8 [#2043](https://github.com/GoogleContainerTools/kaniko/pull/2043)
* Bump github.com/aws/aws-sdk-go from 1.43.31 to 1.43.36 [#2042](https://github.com/GoogleContainerTools/kaniko/pull/2042)
* Bump cloud.google.com/go/storage from 1.21.0 to 1.22.0 [#2041](https://github.com/GoogleContainerTools/kaniko/pull/2041)
* add cache option for run command [#2032](https://github.com/GoogleContainerTools/kaniko/pull/2032)
* fix: kaniko dir env unused [#2067](https://github.com/GoogleContainerTools/kaniko/pull/2067)
* fix: getUIDandGID is able to resolve non-existing users and groups [#2106](https://github.com/GoogleContainerTools/kaniko/pull/2106)
* fix(Dockerfile): use temporary busybox mount to create /kaniko directory [#2155](https://github.com/GoogleContainerTools/kaniko/pull/2155)
* Fix the /kaniko directory permissions in container [#2009](https://github.com/GoogleContainerTools/kaniko/pull/2009)
* ci(setup-minikube): use cri-dockerd [#2149](https://github.com/GoogleContainerTools/kaniko/pull/2149)
* CA certificates tasks in kaniko images [#2142](https://github.com/GoogleContainerTools/kaniko/pull/2142)
* refactor: simpler local integration tests [#2110](https://github.com/GoogleContainerTools/kaniko/pull/2110)
* fix: use refrence should after err handles [#2128](https://github.com/GoogleContainerTools/kaniko/pull/2128)
* fix: Add test for issue #2049 [#2114](https://github.com/GoogleContainerTools/kaniko/pull/2114)
* Bump ossf/scorecard-action from 1.0.4 to 1.1.1 [#2116](https://github.com/GoogleContainerTools/kaniko/pull/2116)
* Bump github.com/aws/aws-sdk-go from 1.43.36 to 1.44.24 [#2111](https://github.com/GoogleContainerTools/kaniko/pull/2111)
* Bump actions/setup-go from 3.0.0 to 3.2.0 [#2112](https://github.com/GoogleContainerTools/kaniko/pull/2112)
* Write parent directories to tar before whiteout files [#2113](https://github.com/GoogleContainerTools/kaniko/pull/2113)
* fix(ci): Docker build for issue 1837 [#2095](https://github.com/GoogleContainerTools/kaniko/pull/2095)
* Update Azure credHelpers docs [#2109](https://github.com/GoogleContainerTools/kaniko/pull/2109)
* Fix missing setuid flags on COPY --from=build operation [#2089](https://github.com/GoogleContainerTools/kaniko/pull/2089)
* fix: `COPY --chown` regression tests [#2097](https://github.com/GoogleContainerTools/kaniko/pull/2097)
* fix: Regression test for #2066 [#2096](https://github.com/GoogleContainerTools/kaniko/pull/2096)
* fix: Refactor `LayersMap` to correct old strange code behavior [#2066](https://github.com/GoogleContainerTools/kaniko/pull/2066)
* fix: Main [#2094](https://github.com/GoogleContainerTools/kaniko/pull/2094)
* feat: add flag to disable pushing cache [#2038](https://github.com/GoogleContainerTools/kaniko/pull/2038)
* hasher: hash security.capability attributes [#1994](https://github.com/GoogleContainerTools/kaniko/pull/1994)
* Documentation: Clarify README.md blurb on `--cache-copy-layers` [#2064](https://github.com/GoogleContainerTools/kaniko/pull/2064)
* Fix release tagging workflow [#2034](https://github.com/GoogleContainerTools/kaniko/pull/2034)
* Bump docker/setup-buildx-action from 1.6.0 to 2 [#2081](https://github.com/GoogleContainerTools/kaniko/pull/2081)
* Bump go-containerregistry dependency [#2076](https://github.com/GoogleContainerTools/kaniko/pull/2076)
* Fix: Flatten layer function needs to return existing files in the layer correctly [#2057](https://github.com/GoogleContainerTools/kaniko/pull/2057)
* fix: Remove hardcoded whiteout prefix [#2056](https://github.com/GoogleContainerTools/kaniko/pull/2056)
* proc: detect kubernetes runtime by mounts [#2054](https://github.com/GoogleContainerTools/kaniko/pull/2054)
* Fixes #2046: make target stage lookup case insensitive [#2047](https://github.com/GoogleContainerTools/kaniko/pull/2047)
* Add GitLab CI credentials helper [#2040](https://github.com/GoogleContainerTools/kaniko/pull/2040)
* Bump sigstore/cosign-installer from b4f55743d10d066fee1de1cf0fa26069700c0195 to 2.2.0 [#2044](https://github.com/GoogleContainerTools/kaniko/pull/2044)
* Bump github/codeql-action from 2.1.6 to 2.1.8 [#2043](https://github.com/GoogleContainerTools/kaniko/pull/2043)
* Bump github.com/aws/aws-sdk-go from 1.43.31 to 1.43.36 [#2042](https://github.com/GoogleContainerTools/kaniko/pull/2042)
* Bump cloud.google.com/go/storage from 1.21.0 to 1.22.0 [#2041](https://github.com/GoogleContainerTools/kaniko/pull/2041)
Huge thank you for this release towards our contributors: 
- Aaruni Aggarwal
- Adrian Newby
- Anbraten
- Andreas Fleig
- Andrei Kvapil
- ankitm123
- Benjamin Krenn
- Bernardo Marques
- Chuang Wang
- claudex
- Dávid Szakállas
- Dawei Ma
- dependabot[bot]
- Diego Gonzalez
- ejose19
- Eng Zer Jun
- ePirat
- Florian Apolloner
- François JACQUES
- Gabriel Nützi
- Gilbert Gilb's
- Guillaume Calmettes
- Herman
- Hingbong Lo
- Igor Scheller
- Ishant Mrinal Haloi
- Jack
- Jake Sanders
- Janosch Maier
- Jason D'Amour
- Jason Hall
- Jasper Ben Orschulko
- jeunii
- Jose Donizetti
- Kamal Nasser
- Konstantin Demin
- Kun Lu
- Lars Seipel
- Liwen Guo
- Lukas
- Matt Moore
- Max Walther
- Mikhail Vasin
- Naveen
- nihilo
- Oliver Gregorius
- Pat Litke
- Patrick Barker
- priyawadhwa
- Ramy
- Rhianna
- Sebastiaan Tammer
- Sigurd Spieckermann
- Silvano Cirujano Cuesta
- Tejal Desai
- Tony De La Nuez
- Travis DePrato
- Víctor
- Wolfgang Walther
- wwade
- Yahav Itzhak
- ygelfand
- Yonatan Koren
- zhouhaibing089

# v1.8.1 Release 2022-04-01
This is Apr's 2022 release.

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.8.1
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.8.1-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.8.1-slim
```

* Use canonical platform values. Fix 1995. [#2025](https://github.com/GoogleContainerTools/kaniko/pull/2025)
* feat: kaniko dir config option [#1997](https://github.com/GoogleContainerTools/kaniko/pull/1997)
* Bump github.com/aws/aws-sdk-go from 1.43.17 to 1.43.26 [#2018](https://github.com/GoogleContainerTools/kaniko/pull/2018)
* Bump github.com/containerd/containerd from 1.6.1 to 1.6.2 [#2017](https://github.com/GoogleContainerTools/kaniko/pull/2017)
* Bump github.com/docker/docker from 20.10.13+incompatible to 20.10.14+incompatible [#2016](https://github.com/GoogleContainerTools/kaniko/pull/2016)
* README.md: Update docs on building for AWS ECR [#2020](https://github.com/GoogleContainerTools/kaniko/pull/2020)
* Move and fix GetContainerRuntime check from bpfd proc [#1996](https://github.com/GoogleContainerTools/kaniko/pull/1996)
* Fix minor glitch in the SVG logos [#2004](https://github.com/GoogleContainerTools/kaniko/pull/2004)
* Add SVG logos [#2002](https://github.com/GoogleContainerTools/kaniko/pull/2002)
* Bump github/codeql-action from 1.1.3 to 1.1.5 [#2000](https://github.com/GoogleContainerTools/kaniko/pull/2000)
* Fix - Incomplete regular expression for hostnames [#1993](https://github.com/GoogleContainerTools/kaniko/pull/1993)
* Bump github.com/spf13/cobra from 1.3.0 to 1.4.0 [#1985](https://github.com/GoogleContainerTools/kaniko/pull/1985)
* Bump github.com/aws/aws-sdk-go from 1.43.12 to 1.43.17 [#1986](https://github.com/GoogleContainerTools/kaniko/pull/1986)
* Bump github.com/spf13/afero from 1.8.1 to 1.8.2 [#1987](https://github.com/GoogleContainerTools/kaniko/pull/1987)
* Bump github.com/docker/docker from 20.10.12+incompatible to 20.10.13+incompatible [#1988](https://github.com/GoogleContainerTools/kaniko/pull/1988)
* Fix image tags in release workflow [#1977](https://github.com/GoogleContainerTools/kaniko/pull/1977)
* Use canonical platform values. Fix 1995. [#2025](https://github.com/GoogleContainerTools/kaniko/pull/2025)
* feat: kaniko dir config option [#1997](https://github.com/GoogleContainerTools/kaniko/pull/1997)
* Bump github.com/aws/aws-sdk-go from 1.43.17 to 1.43.26 [#2018](https://github.com/GoogleContainerTools/kaniko/pull/2018)
* Bump github.com/containerd/containerd from 1.6.1 to 1.6.2 [#2017](https://github.com/GoogleContainerTools/kaniko/pull/2017)
* Bump github.com/docker/docker from 20.10.13+incompatible to 20.10.14+incompatible [#2016](https://github.com/GoogleContainerTools/kaniko/pull/2016)
* README.md: Update docs on building for AWS ECR [#2020](https://github.com/GoogleContainerTools/kaniko/pull/2020)
* Move and fix GetContainerRuntime check from bpfd proc [#1996](https://github.com/GoogleContainerTools/kaniko/pull/1996)
* Fix minor glitch in the SVG logos [#2004](https://github.com/GoogleContainerTools/kaniko/pull/2004)
* Add SVG logos [#2002](https://github.com/GoogleContainerTools/kaniko/pull/2002)
* Bump github/codeql-action from 1.1.3 to 1.1.5 [#2000](https://github.com/GoogleContainerTools/kaniko/pull/2000)
* Fix - Incomplete regular expression for hostnames [#1993](https://github.com/GoogleContainerTools/kaniko/pull/1993)
* Bump github.com/spf13/cobra from 1.3.0 to 1.4.0 [#1985](https://github.com/GoogleContainerTools/kaniko/pull/1985)
* Bump github.com/aws/aws-sdk-go from 1.43.12 to 1.43.17 [#1986](https://github.com/GoogleContainerTools/kaniko/pull/1986)
* Bump github.com/spf13/afero from 1.8.1 to 1.8.2 [#1987](https://github.com/GoogleContainerTools/kaniko/pull/1987)
* Bump github.com/docker/docker from 20.10.12+incompatible to 20.10.13+incompatible [#1988](https://github.com/GoogleContainerTools/kaniko/pull/1988)
* Fix image tags in release workflow [#1977](https://github.com/GoogleContainerTools/kaniko/pull/1977)
Huge thank you for this release towards our contributors:
- Aaruni Aggarwal
- Adrian Newby
- Anbraten
- Andrei Kvapil
- ankitm123
- Benjamin Krenn
- Bernardo Marques
- Chuang Wang
- Dávid Szakállas
- Dawei Ma
- dependabot[bot]
- Diego Gonzalez
- ejose19
- Eng Zer Jun
- Florian Apolloner
- François JACQUES
- Gabriel Nützi
- Gilbert Gilb's
- Guillaume Calmettes
- Herman
- Igor Scheller
- Jack
- Jake Sanders
- Janosch Maier
- Jason Hall
- Jasper Ben Orschulko
- jeunii
- Jose Donizetti
- Kamal Nasser
- Kun Lu
- Lars Seipel
- Liwen Guo
- Matt Moore
- Max Walther
- Mikhail Vasin
- Naveen
- nihilo
- Oliver Gregorius
- Pat Litke
- Patrick Barker
- priyawadhwa
- Rhianna
- Sebastiaan Tammer
- Sigurd Spieckermann
- Silvano Cirujano Cuesta
- Tejal Desai
- Travis DePrato
- Wolfgang Walther
- wwade
- Yahav Itzhak
- ygelfand


# v1.8.0 Release 2022-03-08
This is Mar's 2022 release.

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.8.0
gcr.io/kaniko-project/executor:latest
```

The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.8.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.8.0-slim
```

* Update dependabot settings to get updates for docker [#1969](https://github.com/GoogleContainerTools/kaniko/pull/1969)
* Bump actions/setup-go from 2.2.0 to 3 [#1970](https://github.com/GoogleContainerTools/kaniko/pull/1970)
* Bump google-github-actions/setup-gcloud from 0.5.0 to 0.5.1 [#1950](https://github.com/GoogleContainerTools/kaniko/pull/1950)
* Pinned GitHub actions by SHA [#1963](https://github.com/GoogleContainerTools/kaniko/pull/1963)
* Bump actions/upload-artifact from 2.3.1 to 3 [#1968](https://github.com/GoogleContainerTools/kaniko/pull/1968)
* Bump actions/checkout from 2 to 3 [#1967](https://github.com/GoogleContainerTools/kaniko/pull/1967)
* Bump github.com/aws/aws-sdk-go from 1.42.52 to 1.43.12 [#1966](https://github.com/GoogleContainerTools/kaniko/pull/1966)
* Bump github.com/containerd/containerd from 1.6.0 to 1.6.1 [#1961](https://github.com/GoogleContainerTools/kaniko/pull/1961)
* Fix bug with log disabling [#1959](https://github.com/GoogleContainerTools/kaniko/pull/1959)
* Bump github/codeql-action from 1.1.2 to 1.1.3 [#1958](https://github.com/GoogleContainerTools/kaniko/pull/1958)
* Bump github.com/aws/aws-sdk-go from 1.42.52 to 1.43.7 [#1957](https://github.com/GoogleContainerTools/kaniko/pull/1957)
* Removed --whitelist-var-run normalization as this breaks functionality [#1956](https://github.com/GoogleContainerTools/kaniko/pull/1956)
* Bump github.com/containerd/containerd from 1.5.9 to 1.6.0 [#1948](https://github.com/GoogleContainerTools/kaniko/pull/1948)
* Bump cloud.google.com/go/storage from 1.20.0 to 1.21.0 [#1947](https://github.com/GoogleContainerTools/kaniko/pull/1947)
* Bump github/codeql-action from 1.1.0 to 1.1.2 [#1951](https://github.com/GoogleContainerTools/kaniko/pull/1951)
* Bump ossf/scorecard-action from 1.0.3 to 1.0.4 [#1952](https://github.com/GoogleContainerTools/kaniko/pull/1952)
* Bump ecr-login dep to avoid some log spam [#1946](https://github.com/GoogleContainerTools/kaniko/pull/1946)
* readme: Fix formatting for `--image-fs-extract-retry` [#1942](https://github.com/GoogleContainerTools/kaniko/pull/1942)
* Pick up per-repository auth changes from go-containerregistry [#1939](https://github.com/GoogleContainerTools/kaniko/pull/1939)
* Bump github.com/aws/aws-sdk-go from 1.42.47 to 1.42.52 [#1937](https://github.com/GoogleContainerTools/kaniko/pull/1937)
* Bump github/codeql-action from 1.0.31 to 1.1.0 [#1938](https://github.com/GoogleContainerTools/kaniko/pull/1938)
* Set DOCKER_BUILDKIT=1 in make images [#1906](https://github.com/GoogleContainerTools/kaniko/pull/1906)
* Fix resolving arguments over multi-stage build [#1928](https://github.com/GoogleContainerTools/kaniko/pull/1928)
* Correctly handle platforms that include CPU variants [#1929](https://github.com/GoogleContainerTools/kaniko/pull/1929)
* Restore build args after optimize. Fixes #1910, #1912. [#1915](https://github.com/GoogleContainerTools/kaniko/pull/1915)
* test: use `T.TempDir` to create temporary test directory [#1918](https://github.com/GoogleContainerTools/kaniko/pull/1918)
* Bump github.com/spf13/afero from 1.8.0 to 1.8.1 [#1922](https://github.com/GoogleContainerTools/kaniko/pull/1922)
* Bump github.com/aws/aws-sdk-go from 1.42.44 to 1.42.47 [#1923](https://github.com/GoogleContainerTools/kaniko/pull/1923)
* Bump cloud.google.com/go/storage from 1.19.0 to 1.20.0 [#1924](https://github.com/GoogleContainerTools/kaniko/pull/1924)
* Bump ossf/scorecard-action from 1.0.2 to 1.0.3 [#1926](https://github.com/GoogleContainerTools/kaniko/pull/1926)
* Bump google-github-actions/setup-gcloud from 0.4.0 to 0.5.0 [#1925](https://github.com/GoogleContainerTools/kaniko/pull/1925)
* Bump github/codeql-action from 1.0.30 to 1.0.31 [#1927](https://github.com/GoogleContainerTools/kaniko/pull/1927)
* Vagrantfile should install and configure go (see #1913) [#1914](https://github.com/GoogleContainerTools/kaniko/pull/1914)
* adding ppc64le support for executor and warmer image [#1908](https://github.com/GoogleContainerTools/kaniko/pull/1908)
* Remove deploy/cloudbuild-*.yaml files [#1907](https://github.com/GoogleContainerTools/kaniko/pull/1907)
* Bump go-containerregistry to pick up ACR fix [#1898](https://github.com/GoogleContainerTools/kaniko/pull/1898)
* Bump cloud.google.com/go/storage from 1.18.2 to 1.19.0 [#1903](https://github.com/GoogleContainerTools/kaniko/pull/1903)
* Bump github.com/aws/aws-sdk-go from 1.42.38 to 1.42.44 [#1902](https://github.com/GoogleContainerTools/kaniko/pull/1902)
* Bump ossf/scorecard-action from 5da1b6b2680a229f2e66131f5c6a692bcd80b246 to 1.0.2 [#1899](https://github.com/GoogleContainerTools/kaniko/pull/1899)
* Bump google-github-actions/setup-gcloud from 0.3.0 to 0.4.0 [#1900](https://github.com/GoogleContainerTools/kaniko/pull/1900)
* Bump github/codeql-action from 1.0.26 to 1.0.30 [#1901](https://github.com/GoogleContainerTools/kaniko/pull/1901)
* Enable dependabot for Go and GitHub Actions dependencies [#1884](https://github.com/GoogleContainerTools/kaniko/pull/1884)
* Update readme [#1897](https://github.com/GoogleContainerTools/kaniko/pull/1897)
* Remove k8schain, directly depend on cred helpers [#1891](https://github.com/GoogleContainerTools/kaniko/pull/1891)
* Update golang.org/x/oauth2/google [#1890](https://github.com/GoogleContainerTools/kaniko/pull/1890)
* Bump dependencies [#1885](https://github.com/GoogleContainerTools/kaniko/pull/1885)
* Fix broken anchor link [#1804](https://github.com/GoogleContainerTools/kaniko/pull/1804)
* Bump github.com/docker/docker to latest release [#1866](https://github.com/GoogleContainerTools/kaniko/pull/1866)
* Run GitHub Actions on pushes and PRs to main, not master [#1883](https://github.com/GoogleContainerTools/kaniko/pull/1883)
* Add KANIKO_REGISTRY_MIRROR env var [#1875](https://github.com/GoogleContainerTools/kaniko/pull/1875)
* Bump AWS ecr-login cred helper to v0.5.0 [#1880](https://github.com/GoogleContainerTools/kaniko/pull/1880)
* Pin to more recent version of scorecard [#1878](https://github.com/GoogleContainerTools/kaniko/pull/1878)
* Add ossf/scorecard Github Action to kaniko [#1874](https://github.com/GoogleContainerTools/kaniko/pull/1874)
* Attempt to fix erroneous build cancellation [#1867](https://github.com/GoogleContainerTools/kaniko/pull/1867)
* Add s390x support to docker images [#1749](https://github.com/GoogleContainerTools/kaniko/pull/1749)
* fix: ARG/ENV used in script does not invalidate build cache (#1688) [#1693](https://github.com/GoogleContainerTools/kaniko/pull/1693)
* fix: change the name of the acr cred helper [#1865](https://github.com/GoogleContainerTools/kaniko/pull/1865)
* Fix implicit GCR auth [#1856](https://github.com/GoogleContainerTools/kaniko/pull/1856)
* Log full image ref by digest when pushing an image [#1857](https://github.com/GoogleContainerTools/kaniko/pull/1857)
* Remove GitHub Actions concurrency limits [#1858](https://github.com/GoogleContainerTools/kaniko/pull/1858)
* tar: read directly from stdin [#1728](https://github.com/GoogleContainerTools/kaniko/pull/1728)
* Fix regression: can fetch branches and tags references without specifying commit hashes for private git repository used as context [#1823](https://github.com/GoogleContainerTools/kaniko/pull/1823)
* Use pax tar format [#1809](https://github.com/GoogleContainerTools/kaniko/pull/1809)
* Fix calculating path for copying ownership [#1859](https://github.com/GoogleContainerTools/kaniko/pull/1859)
* Fix copying ownership [#1725](https://github.com/GoogleContainerTools/kaniko/pull/1725)
* Fix typo [#1825](https://github.com/GoogleContainerTools/kaniko/pull/1825)
* Fix possible nil pointer derefence in fs_util.go [#1813](https://github.com/GoogleContainerTools/kaniko/pull/1813)
* include auth for FetchOptions [#1796](https://github.com/GoogleContainerTools/kaniko/pull/1796)
* Update readme insecure flags [#1811](https://github.com/GoogleContainerTools/kaniko/pull/1811)
* Add documentation on pushing to ACR [#1831](https://github.com/GoogleContainerTools/kaniko/pull/1831)
* Fixes #1837 : keep file capabilities on archival [#1838](https://github.com/GoogleContainerTools/kaniko/pull/1838)
* Use setup-gcloud@v0.3.0 instead of @master [#1854](https://github.com/GoogleContainerTools/kaniko/pull/1854)
* Collapse integration test workflows into one config [#1855](https://github.com/GoogleContainerTools/kaniko/pull/1855)
* Share the Go build cache when building in Dockerfiles [#1853](https://github.com/GoogleContainerTools/kaniko/pull/1853)
* Call cosign sign --key [#1849](https://github.com/GoogleContainerTools/kaniko/pull/1849)
* Consolidate PR and real release workflows [#1845](https://github.com/GoogleContainerTools/kaniko/pull/1845)
* Use golang:1.17 and build from reproducible source [#1848](https://github.com/GoogleContainerTools/kaniko/pull/1848)
* Start keyless signing kaniko releases [#1841](https://github.com/GoogleContainerTools/kaniko/pull/1841)
* Attempt to speed up PR image builds by sharing a cache [#1844](https://github.com/GoogleContainerTools/kaniko/pull/1844)
* Sign digests not tags. [#1840](https://github.com/GoogleContainerTools/kaniko/pull/1840)
* Fix the e2e K8s test [#1842](https://github.com/GoogleContainerTools/kaniko/pull/1842)
* Bump the cosign version (a lot) [#1839](https://github.com/GoogleContainerTools/kaniko/pull/1839)
* Revert "Support mirror registries with path component (#1707)" [#1794](https://github.com/GoogleContainerTools/kaniko/pull/1794)
* Fix syntax error in release.yaml [#1800](https://github.com/GoogleContainerTools/kaniko/pull/1800)
* Update dependabot settings to get updates for docker [#1969](https://github.com/GoogleContainerTools/kaniko/pull/1969)
* Bump actions/setup-go from 2.2.0 to 3 [#1970](https://github.com/GoogleContainerTools/kaniko/pull/1970)
* Bump google-github-actions/setup-gcloud from 0.5.0 to 0.5.1 [#1950](https://github.com/GoogleContainerTools/kaniko/pull/1950)
* Pinned GitHub actions by SHA [#1963](https://github.com/GoogleContainerTools/kaniko/pull/1963)
* Bump actions/upload-artifact from 2.3.1 to 3 [#1968](https://github.com/GoogleContainerTools/kaniko/pull/1968)
* Bump actions/checkout from 2 to 3 [#1967](https://github.com/GoogleContainerTools/kaniko/pull/1967)
* Bump github.com/aws/aws-sdk-go from 1.42.52 to 1.43.12 [#1966](https://github.com/GoogleContainerTools/kaniko/pull/1966)
* Bump github.com/containerd/containerd from 1.6.0 to 1.6.1 [#1961](https://github.com/GoogleContainerTools/kaniko/pull/1961)
* Fix bug with log disabling [#1959](https://github.com/GoogleContainerTools/kaniko/pull/1959)
* Bump github/codeql-action from 1.1.2 to 1.1.3 [#1958](https://github.com/GoogleContainerTools/kaniko/pull/1958)
* Bump github.com/aws/aws-sdk-go from 1.42.52 to 1.43.7 [#1957](https://github.com/GoogleContainerTools/kaniko/pull/1957)
* Removed --whitelist-var-run normalization as this breaks functionality [#1956](https://github.com/GoogleContainerTools/kaniko/pull/1956)
* Bump github.com/containerd/containerd from 1.5.9 to 1.6.0 [#1948](https://github.com/GoogleContainerTools/kaniko/pull/1948)
* Bump cloud.google.com/go/storage from 1.20.0 to 1.21.0 [#1947](https://github.com/GoogleContainerTools/kaniko/pull/1947)
* Bump github/codeql-action from 1.1.0 to 1.1.2 [#1951](https://github.com/GoogleContainerTools/kaniko/pull/1951)
* Bump ossf/scorecard-action from 1.0.3 to 1.0.4 [#1952](https://github.com/GoogleContainerTools/kaniko/pull/1952)
* Bump ecr-login dep to avoid some log spam [#1946](https://github.com/GoogleContainerTools/kaniko/pull/1946)
* readme: Fix formatting for `--image-fs-extract-retry` [#1942](https://github.com/GoogleContainerTools/kaniko/pull/1942)
* Pick up per-repository auth changes from go-containerregistry [#1939](https://github.com/GoogleContainerTools/kaniko/pull/1939)
* Bump github.com/aws/aws-sdk-go from 1.42.47 to 1.42.52 [#1937](https://github.com/GoogleContainerTools/kaniko/pull/1937)
* Bump github/codeql-action from 1.0.31 to 1.1.0 [#1938](https://github.com/GoogleContainerTools/kaniko/pull/1938)
* Set DOCKER_BUILDKIT=1 in make images [#1906](https://github.com/GoogleContainerTools/kaniko/pull/1906)
* Fix resolving arguments over multi-stage build [#1928](https://github.com/GoogleContainerTools/kaniko/pull/1928)
* Correctly handle platforms that include CPU variants [#1929](https://github.com/GoogleContainerTools/kaniko/pull/1929)
* Restore build args after optimize. Fixes #1910, #1912. [#1915](https://github.com/GoogleContainerTools/kaniko/pull/1915)
* test: use `T.TempDir` to create temporary test directory [#1918](https://github.com/GoogleContainerTools/kaniko/pull/1918)
* Bump github.com/spf13/afero from 1.8.0 to 1.8.1 [#1922](https://github.com/GoogleContainerTools/kaniko/pull/1922)
* Bump github.com/aws/aws-sdk-go from 1.42.44 to 1.42.47 [#1923](https://github.com/GoogleContainerTools/kaniko/pull/1923)
* Bump cloud.google.com/go/storage from 1.19.0 to 1.20.0 [#1924](https://github.com/GoogleContainerTools/kaniko/pull/1924)
* Bump ossf/scorecard-action from 1.0.2 to 1.0.3 [#1926](https://github.com/GoogleContainerTools/kaniko/pull/1926)
* Bump google-github-actions/setup-gcloud from 0.4.0 to 0.5.0 [#1925](https://github.com/GoogleContainerTools/kaniko/pull/1925)
* Bump github/codeql-action from 1.0.30 to 1.0.31 [#1927](https://github.com/GoogleContainerTools/kaniko/pull/1927)
* Vagrantfile should install and configure go (see #1913) [#1914](https://github.com/GoogleContainerTools/kaniko/pull/1914)
* adding ppc64le support for executor and warmer image [#1908](https://github.com/GoogleContainerTools/kaniko/pull/1908)
* Remove deploy/cloudbuild-*.yaml files [#1907](https://github.com/GoogleContainerTools/kaniko/pull/1907)
* Bump go-containerregistry to pick up ACR fix [#1898](https://github.com/GoogleContainerTools/kaniko/pull/1898)
* Bump cloud.google.com/go/storage from 1.18.2 to 1.19.0 [#1903](https://github.com/GoogleContainerTools/kaniko/pull/1903)
* Bump github.com/aws/aws-sdk-go from 1.42.38 to 1.42.44 [#1902](https://github.com/GoogleContainerTools/kaniko/pull/1902)
* Bump ossf/scorecard-action from 5da1b6b2680a229f2e66131f5c6a692bcd80b246 to 1.0.2 [#1899](https://github.com/GoogleContainerTools/kaniko/pull/1899)
* Bump google-github-actions/setup-gcloud from 0.3.0 to 0.4.0 [#1900](https://github.com/GoogleContainerTools/kaniko/pull/1900)
* Bump github/codeql-action from 1.0.26 to 1.0.30 [#1901](https://github.com/GoogleContainerTools/kaniko/pull/1901)
* Enable dependabot for Go and GitHub Actions dependencies [#1884](https://github.com/GoogleContainerTools/kaniko/pull/1884)
* Update readme [#1897](https://github.com/GoogleContainerTools/kaniko/pull/1897)
* Remove k8schain, directly depend on cred helpers [#1891](https://github.com/GoogleContainerTools/kaniko/pull/1891)
* Update golang.org/x/oauth2/google [#1890](https://github.com/GoogleContainerTools/kaniko/pull/1890)
* Bump dependencies [#1885](https://github.com/GoogleContainerTools/kaniko/pull/1885)
* Fix broken anchor link [#1804](https://github.com/GoogleContainerTools/kaniko/pull/1804)
* Bump github.com/docker/docker to latest release [#1866](https://github.com/GoogleContainerTools/kaniko/pull/1866)
* Run GitHub Actions on pushes and PRs to main, not master [#1883](https://github.com/GoogleContainerTools/kaniko/pull/1883)
* Add KANIKO_REGISTRY_MIRROR env var [#1875](https://github.com/GoogleContainerTools/kaniko/pull/1875)
* Bump AWS ecr-login cred helper to v0.5.0 [#1880](https://github.com/GoogleContainerTools/kaniko/pull/1880)
* Pin to more recent version of scorecard [#1878](https://github.com/GoogleContainerTools/kaniko/pull/1878)
* Add ossf/scorecard Github Action to kaniko [#1874](https://github.com/GoogleContainerTools/kaniko/pull/1874)
* Attempt to fix erroneous build cancellation [#1867](https://github.com/GoogleContainerTools/kaniko/pull/1867)
* Add s390x support to docker images [#1749](https://github.com/GoogleContainerTools/kaniko/pull/1749)
* fix: ARG/ENV used in script does not invalidate build cache (#1688) [#1693](https://github.com/GoogleContainerTools/kaniko/pull/1693)
* fix: change the name of the acr cred helper [#1865](https://github.com/GoogleContainerTools/kaniko/pull/1865)
* Fix implicit GCR auth [#1856](https://github.com/GoogleContainerTools/kaniko/pull/1856)
* Log full image ref by digest when pushing an image [#1857](https://github.com/GoogleContainerTools/kaniko/pull/1857)
* Remove GitHub Actions concurrency limits [#1858](https://github.com/GoogleContainerTools/kaniko/pull/1858)
* tar: read directly from stdin [#1728](https://github.com/GoogleContainerTools/kaniko/pull/1728)
* Fix regression: can fetch branches and tags references without specifying commit hashes for private git repository used as context [#1823](https://github.com/GoogleContainerTools/kaniko/pull/1823)
* Use pax tar format [#1809](https://github.com/GoogleContainerTools/kaniko/pull/1809)
* Fix calculating path for copying ownership [#1859](https://github.com/GoogleContainerTools/kaniko/pull/1859)
* Fix copying ownership [#1725](https://github.com/GoogleContainerTools/kaniko/pull/1725)
* Fix typo [#1825](https://github.com/GoogleContainerTools/kaniko/pull/1825)
* Fix possible nil pointer derefence in fs_util.go [#1813](https://github.com/GoogleContainerTools/kaniko/pull/1813)
* include auth for FetchOptions [#1796](https://github.com/GoogleContainerTools/kaniko/pull/1796)
* Update readme insecure flags [#1811](https://github.com/GoogleContainerTools/kaniko/pull/1811)
* Add documentation on pushing to ACR [#1831](https://github.com/GoogleContainerTools/kaniko/pull/1831)
* Fixes #1837 : keep file capabilities on archival [#1838](https://github.com/GoogleContainerTools/kaniko/pull/1838)
* Use setup-gcloud@v0.3.0 instead of @master [#1854](https://github.com/GoogleContainerTools/kaniko/pull/1854)
* Collapse integration test workflows into one config [#1855](https://github.com/GoogleContainerTools/kaniko/pull/1855)
* Share the Go build cache when building in Dockerfiles [#1853](https://github.com/GoogleContainerTools/kaniko/pull/1853)
* Call cosign sign --key [#1849](https://github.com/GoogleContainerTools/kaniko/pull/1849)
* Consolidate PR and real release workflows [#1845](https://github.com/GoogleContainerTools/kaniko/pull/1845)
* Use golang:1.17 and build from reproducible source [#1848](https://github.com/GoogleContainerTools/kaniko/pull/1848)
* Start keyless signing kaniko releases [#1841](https://github.com/GoogleContainerTools/kaniko/pull/1841)
* Attempt to speed up PR image builds by sharing a cache [#1844](https://github.com/GoogleContainerTools/kaniko/pull/1844)
* Sign digests not tags. [#1840](https://github.com/GoogleContainerTools/kaniko/pull/1840)
* Fix the e2e K8s test [#1842](https://github.com/GoogleContainerTools/kaniko/pull/1842)
* Bump the cosign version (a lot) [#1839](https://github.com/GoogleContainerTools/kaniko/pull/1839)
* Revert "Support mirror registries with path component (#1707)" [#1794](https://github.com/GoogleContainerTools/kaniko/pull/1794)
* Fix syntax error in release.yaml [#1800](https://github.com/GoogleContainerTools/kaniko/pull/1800)
Huge thank you for this release towards our contributors:
- Aaruni Aggarwal
- Adrian Newby
- Anbraten
- Andrei Kvapil
- ankitm123
- Benjamin Krenn
- Bernardo Marques
- Dávid Szakállas
- Dawei Ma
- dependabot[bot]
- ejose19
- Eng Zer Jun
- Florian Apolloner
- François JACQUES
- Gabriel Nützi
- Gilbert Gilb's
- Guillaume Calmettes
- Herman
- Jake Sanders
- Janosch Maier
- Jason Hall
- jeunii
- Jose Donizetti
- Kamal Nasser
- Kun Lu
- Lars Seipel
- Liwen Guo
- Matt Moore
- Max Walther
- Mikhail Vasin
- Naveen
- nihilo
- Oliver Gregorius
- Pat Litke
- Patrick Barker
- priyawadhwa
- Rhianna
- Sebastiaan Tammer
- Silvano Cirujano Cuesta
- Tejal Desai
- Travis DePrato
- Wolfgang Walther
- wwade
- Yahav Itzhak
- ygelfand


# v1.7.0 Release 2021-10-19
This is Oct's 2021 release.

## Highights

* In this release, we have kaniko **s390x** platform support for multi-arch image.
* Kaniko **Self Serve** documentation is up to enableuser to build and push kaniko images themselves [here](https://github.com/GoogleContainerTools/kaniko/blob/master/RELEASE.md)



The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.7.0
gcr.io/kaniko-project/executor:latest
```
The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.7.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.7.0-slim
```

*  git: accept explicit commit hash for git context [#1765](https://github.com/GoogleContainerTools/kaniko/pull/1765)
* Remove tarball.WithCompressedCaching flag to resolve OOM Killed error [#1722](https://github.com/GoogleContainerTools/kaniko/pull/1722)
* disable github action workflow on push to master [#1770](https://github.com/GoogleContainerTools/kaniko/pull/1770)
* Add s390x support to docker images [copy] [#1769](https://github.com/GoogleContainerTools/kaniko/pull/1769)
* Fix typo [#1719](https://github.com/GoogleContainerTools/kaniko/pull/1719)
* Fix composite cache key for multi-stage copy command [#1735](https://github.com/GoogleContainerTools/kaniko/pull/1735)
* chore: add workflows for pr tests [#1766](https://github.com/GoogleContainerTools/kaniko/pull/1766)
* Make /bin/sh available to debug image [#1748](https://github.com/GoogleContainerTools/kaniko/pull/1748)
* Fix executor Dockerfile, which wasn't building [#1741](https://github.com/GoogleContainerTools/kaniko/pull/1741)
* Support force-building metadata layers into snapshot [#1731](https://github.com/GoogleContainerTools/kaniko/pull/1731)
* Add support for CPU variants [#1676](https://github.com/GoogleContainerTools/kaniko/pull/1676)
* refactor: adjust bpfd container runtime detection [#1686](https://github.com/GoogleContainerTools/kaniko/pull/1686)
* Fix snapshotter ignore list; do not attempt to delete whiteouts of ignored paths [#1652](https://github.com/GoogleContainerTools/kaniko/pull/1652)
* Add instructions for using JFrog Artifactory [#1715](https://github.com/GoogleContainerTools/kaniko/pull/1715)
* add SECURITY.md [#1710](https://github.com/GoogleContainerTools/kaniko/pull/1710)
* Support mirror registries with path component [#1707](https://github.com/GoogleContainerTools/kaniko/pull/1707)
* Retry extracting filesystem from image [#1685](https://github.com/GoogleContainerTools/kaniko/pull/1685)
* Bugfix/trailing path separator [#1683](https://github.com/GoogleContainerTools/kaniko/pull/1683)
* docs: add missing cache-copy-layers arg in README [#1672](https://github.com/GoogleContainerTools/kaniko/pull/1672)
* save snaphots to tmp dir [#1662](https://github.com/GoogleContainerTools/kaniko/pull/1662)
* Revert "save snaphots to tmp dir" [#1670](https://github.com/GoogleContainerTools/kaniko/pull/1670)
* Try to warm all images and warn about errors [#1653](https://github.com/GoogleContainerTools/kaniko/pull/1653)
* Exit Code Propagation [#1655](https://github.com/GoogleContainerTools/kaniko/pull/1655)
* Fix changelog headings [#1643](https://github.com/GoogleContainerTools/kaniko/pull/1643)


Huge thank you for this release towards our contributors:
- Anbraten
- Benjamin Krenn
- Gilbert Gilb's
- Jake Sanders
- Janosch Maier
- Jason Hall
- Jose Donizetti
- Kamal Nasser
- Liwen Guo
- Max Walther
- Mikhail Vasin
- Patrick Barker
- Rhianna
- Silvano Cirujano Cuesta
- Tejal Desai
- Yahav Itzhak
- ankitm123
- ejose19
- nihilo
- priyawadhwa
- wwade

# v1.6.0 Release 2021-04-23
This is April's 2021 release.

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.6.0
gcr.io/kaniko-project/executor:latest
```
The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.6.0-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.6.0-slim
```

* Support warming images by digest [#1629](https://github.com/GoogleContainerTools/kaniko/pull/1629)
* Fix resolution of Dockerfile relative dockerignore [#1607](https://github.com/GoogleContainerTools/kaniko/pull/1607)
* create parent directory before writing digest files [#1612](https://github.com/GoogleContainerTools/kaniko/pull/1612)
* adds ignore-path command arguments to executor [#1622](https://github.com/GoogleContainerTools/kaniko/pull/1622)
* Specifying a tarPath will push the image as well [#1597](https://github.com/GoogleContainerTools/kaniko/pull/1597)

Huge thank you for this release towards our contributors:
- Chris Hoffman
- Colin
- Jon Friesen
- Lars Gröber
- Sascha Schwarze
- Tejal Desai
- Viktor Farcic
- Vivek Kumar
- priyawadhwa

# v1.5.2 Release 2021-03-30

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.5.2
gcr.io/kaniko-project/executor:latest
```
The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.5.2-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.5.2-slim
```

This release is the first to be signed by [cosign](https://github.com/sigstore/cosign)!
The PEM-encoded public key to validate against the released kaniko images is:

```
-----BEGIN PUBLIC KEY-----
MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE9aAfAcgAxIFMTstJUv8l/AMqnSKw
P+vLu3NnnBDHCfREQpV/AJuiZ1UtgGpFpHlJLCNPmFkzQTnfyN5idzNl6Q==
-----END PUBLIC KEY-----
```

# v1.5.1 Release 2021-02-22
This release is a minor release with following a fix to version number for v1.5.0
The kaniko images now report the right version number.

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.5.1
gcr.io/kaniko-project/executor:latest
```
The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.5.1-debug
```

The slim executor images which don't contain any authentication binaries are available at:
```
gcr.io/kaniko-project/executor:slim
gcr.io/kaniko-project/executor:v1.5.1-slim
```

In this release, we have 1 new feature:
* Improve retry behavior for push operation [#1578](https://github.com/GoogleContainerTools/kaniko/pull/1578)

And followinf refactors/updates to documentation
* Added a video introduction to Kaniko [#1517](https://github.com/GoogleContainerTools/kaniko/pull/1517)
* Use up-to-date ca-certificates during build [#1580](https://github.com/GoogleContainerTools/kaniko/pull/1580)


Huge thank you for this release towards our contributors:
- Sascha Schwarze
- Tejal Desai
- Viktor Farcic

# v1.5.0 Release 2021-01-25

This releases publishes multi-arch image kaniko images for following platforms
1. linux/amd64
2. linux/arm64
3. linux/ppc64le

If you want to add other platforms, please talk to @tejal29.

The executor images in this release are:
```
gcr.io/kaniko-project/executor:v1.5.0
gcr.io/kaniko-project/executor:latest
```
The debug images are available at:
```
gcr.io/kaniko-project/executor:debug
gcr.io/kaniko-project/executor:v1.5.0-debug
```

In this release, we have 2 slim executor images which don't contain any authentication binaries.

1. `gcr.io/kaniko-project/executor:slim`  &
2. `gcr.io/kaniko-project/executor:v1.5.0-slim`


## New Features

* Mutli-arch support  [#1531](https://github.com/GoogleContainerTools/kaniko/pull/1531), [#1474](https://github.com/GoogleContainerTools/kaniko/pull/1474)
* Add support to fetch a github pull request [#1543](https://github.com/GoogleContainerTools/kaniko/pull/1543)
* Add --image-name-tag-with-digest flag [#1541](https://github.com/GoogleContainerTools/kaniko/pull/1541)
* add caching copy layers back [#1518](https://github.com/GoogleContainerTools/kaniko/pull/1518)
* Profiling for Snapshotting errors. [#1530](https://github.com/GoogleContainerTools/kaniko/pull/1530)
* feat(warmer): Warmer now supports all registry-related flags [#1499](https://github.com/GoogleContainerTools/kaniko/pull/1499)
* feat: Add https tar.gz remote source for context [#1519](https://github.com/GoogleContainerTools/kaniko/pull/1519)
* Add option customPlatform [#1500](https://github.com/GoogleContainerTools/kaniko/pull/1500)
* feat: support multiple registry mirrors with fallback [#1498](https://github.com/GoogleContainerTools/kaniko/pull/1498)
* Add s390x kaniko build to multi-arch list [#1475](https://github.com/GoogleContainerTools/kaniko/pull/1475)

## Bug Fixes
* reject tarball writes with no destinations [#1534](https://github.com/GoogleContainerTools/kaniko/pull/1534)
* Fix travis-ci link [#1535](https://github.com/GoogleContainerTools/kaniko/pull/1535)
* fix: extract file as same user for warmer docker image [#1538](https://github.com/GoogleContainerTools/kaniko/pull/1538)
* fix: update busybox version to fix CVE-2018-1000500 [#1532](https://github.com/GoogleContainerTools/kaniko/pull/1532)
* Fix typo in error message [#1494](https://github.com/GoogleContainerTools/kaniko/pull/1494)
* Fix COPY with --chown command [#1477](https://github.com/GoogleContainerTools/kaniko/pull/1477)
* Remove unused code [#1495](https://github.com/GoogleContainerTools/kaniko/pull/1495)
* Fixes #1469 : Remove file that matches with the directory path [#1478](https://github.com/GoogleContainerTools/kaniko/pull/1478)
* fix: CheckPushPermissions not being called when using --no-push and --cache-repo [#1471](https://github.com/GoogleContainerTools/kaniko/pull/1471)

## Refactors
* Switch to runtime detection via bpfd/proc [#1502](https://github.com/GoogleContainerTools/kaniko/pull/1502)
* Update ggcr to pick up estargz and caching option [#1527](https://github.com/GoogleContainerTools/kaniko/pull/1527)

## Documentation
* Document flags for tarball build only [#1503](https://github.com/GoogleContainerTools/kaniko/pull/1503)
* doc: clarify the format of --registry-mirror [#1504](https://github.com/GoogleContainerTools/kaniko/pull/1504)
* add section to run lints [#1480](https://github.com/GoogleContainerTools/kaniko/pull/1480)
* Add docs for GKE workload identity. [#1476](https://github.com/GoogleContainerTools/kaniko/pull/1476)

Huge thank you for this release towards our contributors:
- Alec Rajeev
- Fabrice
- Josh Chorlton
- Lars
- Lars Toenning
- Matt Moore
- Or Geva
- Severin Strobl
- Shashank
- Sladyn
- Tejal Desai
- Theofilos Papapanagiotou
- Vincent Behar
- Yulia Gaponenko
- ankitm123
- bahetiamit
- ejose19
- mickkael
- zhouhaibing089

# v1.3.0 Release 2020-10-22

This release publishes, multi-arch image kaniko executor images.

Note: The muti-arch images are **only** available for executor images. Contributions Welcome!!

The executor images in this release are:

```
gcr.io/kaniko-project/executor:v1.3.0
gcr.io/kaniko-project/executor:latest

gcr.io/kaniko-project/executor:arm64
gcr.io/kaniko-project/executor:arm64-v1.3.0

gcr.io/kaniko-project/executor:amd64
gcr.io/kaniko-project/executor:amd64-v1.3.0

gcr.io/kaniko-project/executor:multi-arch
gcr.io/kaniko-project/executor:multi-arch-v1.3.0

```
The debug images are available at:
```
gcr.io/kaniko-project/executor:v1.3.0-debug
gcr.io/kaniko-project/executor:debug-v1.3.0 and
gcr.io/kaniko-project/executor:debug
```

## New Features
* Added in docker cred helper for Azure Container Registry sourcing auth tokens directly from environment to debug image [#1458](https://github.com/GoogleContainerTools/kaniko/pull/1458)
* Add multi-arch image via Bazel [#1452](https://github.com/GoogleContainerTools/kaniko/pull/1452)

## Bug Fixes
* Fix docker build tag [#1460](https://github.com/GoogleContainerTools/kaniko/pull/1460)
* Fix .dockerignore for build context copies in later stages [#1447](https://github.com/GoogleContainerTools/kaniko/pull/1447)
* Fix permissions on cache when --no-push is set [#1445](https://github.com/GoogleContainerTools/kaniko/pull/1445)


Huge thank you for this release towards our contributors:

- Akram Ben Aissi
- Alex Szakaly
- Alexander Sharov
- Anthony Davies
- Art Begolli
- Batuhan Apaydın
- Ben Einaudi
- Carlos Alexandro Becker
- Carlos Sanchez
- Chris Mellard
- Chris Sng
- Christopher Hlubek
- Cole Wippern
- Dani Raznikov
- Daniel Marks
- David Dooling
- Didier Durand
- DracoBlue
- Gabriel Virga
- Gilbert Gilb's
- Giovan Isa Musthofa
- Gábor Lipták
- Harmen Stoppels
- Ian Kerins
- James Ravn
- Joe Kutner
- Jon Henrik Bjørnstad
- Jon Johnson
- Jordan GOASDOUE
- Jordan Goasdoue
- Jordan Goasdoué
- Josh Chorlton
- Josh Soref
- Keisuke Umegaki
- Liubov Grinkevich
- Logan.Price
- Lukasz Jakimczuk
- Martin Treusch von Buttlar
- Matt Moore
- Mehdi Abaakouk
- Michel Hollands
- Mitchell Friedman
- Moritz Wanzenböck
- Or Sela
- PhoenixMage
- Pierre-Louis Bonicoli
- Renato Suero
- Sam Stoelinga
- Shihab Hasan
- Sladyn
- Takumasa Sakao
- Tejal Desai
- Thomas Bonfort
- Thomas Stromberg
- Tinjo Schöni
- Tom Prince
- Vincent Latombe
- Wietse Muizelaar
- Yoan Blanc
- Yoriyasu Yano
- Yuheng Zhang
- aca
- cvgw
- ejose19
- ohchang-kwon
- priyawadhwa
- tinkerborg
- tsufeki
- xanonid
- yw-liu
- 好风

# v1.2.0 Release 2020-09-30
This is 27th release of Kaniko!

In this release, Copy layers are not cached there by making builds faster!!
* Stop caching COPY layers [#1408](https://github.com/GoogleContainerTools/kaniko/pull/1408)

Huge thank you for this release towards our contributors:
- Ian Kerins

# v1.1.0 Release 2020-09-30
This is the 26th release of Kaniko!

## New Features
* Add support for Vagrant [#1428](https://github.com/GoogleContainerTools/kaniko/pull/1428)
* Allow DOCKER_CONFIG to be a filename [#1409](https://github.com/GoogleContainerTools/kaniko/pull/1409)

## Bug Fixes
* Fix docker-credential-gcr helper being called for multiple registries [#1439](https://github.com/GoogleContainerTools/kaniko/pull/1439)
* Fix docker-credential-gcr not configured across regions[#1417](https://github.com/GoogleContainerTools/kaniko/pull/1417)

## Updates and Refactors
* add tests for configuring docker credentials across regions. [#1426](https://github.com/GoogleContainerTools/kaniko/pull/1426)

## Documentation
* Update README.md [#1437](https://github.com/GoogleContainerTools/kaniko/pull/1437)
* spelling: storage [#1425](https://github.com/GoogleContainerTools/kaniko/pull/1425)
* Readme.md : Kaniko -> kaniko [#1435](https://github.com/GoogleContainerTools/kaniko/pull/1435)
* initial release instructions [#1419](https://github.com/GoogleContainerTools/kaniko/pull/1419)
* Improve --use-new-run help text, update README with missing flags [#1405](https://github.com/GoogleContainerTools/kaniko/pull/1405)
* Add func to append to ignorelist [#1397](https://github.com/GoogleContainerTools/kaniko/pull/1397)
* Update README.md re: layer cache behavior [#1394](https://github.com/GoogleContainerTools/kaniko/pull/1394)
* Fix links on README [#1398](https://github.com/GoogleContainerTools/kaniko/pull/1398)

Huge thank you for this release towards our contributors:
- aca
- Akram Ben Aissi
- Alexander Sharov
- Alex Szakaly
- Anthony Davies
- Art Begolli
- Batuhan Apaydın
- Ben Einaudi
- Carlos Alexandro Becker
- Carlos Sanchez
- Chris Sng
- Christopher Hlubek
- Cole Wippern
- cvgw
- Daniel Marks
- Dani Raznikov
- David Dooling
- Didier Durand
- DracoBlue
- Gábor Lipták
- Gabriel Virga
- Gilbert Gilb's
- Giovan Isa Musthofa
- Harmen Stoppels
- Ian Kerins
- James Ravn
- Joe Kutner
- Jon Henrik Bjørnstad
- Jon Johnson
- Jordan Goasdoue
- Jordan GOASDOUE
- Jordan Goasdoué
- Josh Chorlton
- Josh Soref
- Keisuke Umegaki
- Liubov Grinkevich
- Logan.Price
- Lukasz Jakimczuk
- Martin Treusch von Buttlar
- Mehdi Abaakouk
- Michel Hollands
- Mitchell Friedman
- Moritz Wanzenböck
- ohchang-kwon
- Or Sela
- PhoenixMage
- Pierre-Louis Bonicoli
- priyawadhwa
- Renato Suero
- Sam Stoelinga
- Shihab Hasan
- Takumasa Sakao
- Tejal Desai
- Thomas Bonfort
- Thomas Stromberg
- Thomas Strömberg
- tinkerborg
- Tom Prince
- tsufeki
- Vincent Latombe
- Wietse Muizelaar
- xanonid
- Yoan Blanc
- Yoriyasu Yano
- Yuheng Zhang
- yw-liu
- 好风

# v1.0.0 Release 2020-08-17
This is the 25th release of Kaniko!

## New Features
* Specify advance options for git checkout branch. [#1322](https://github.com/GoogleContainerTools/kaniko/pull/1322)
  * To specify a branch, use `--git=branch=branchName`
  * To specify an option to checkout a single branch, use `--git=single-branch=true`
  * To change submodule recursions behavior while cloning, use `--git=recurse-submodules=true`
* Checkout a specific git commit [#1153](https://github.com/GoogleContainerTools/kaniko/pull/1153)
* Add ability to specify GIT_TOKEN for git source repository. [#1318](https://github.com/GoogleContainerTools/kaniko/pull/1318)
* The experimental `--use-new-run` flag avoid relying on timestamp. [#1383](https://github.com/GoogleContainerTools/kaniko/pull/1383)

## Bug Fixes
* Set correct PATH for exec form [#1342](https://github.com/GoogleContainerTools/kaniko/pull/1342)
* executor image: fix USER environment variable [#1364](https://github.com/GoogleContainerTools/kaniko/pull/1364)
* fix use new run marker [#1379](https://github.com/GoogleContainerTools/kaniko/pull/1379)
* Use current platform when fetching image in warmer [#1374](https://github.com/GoogleContainerTools/kaniko/pull/1374)
* Bump version number mismatch [#1338](https://github.com/GoogleContainerTools/kaniko/pull/1338)
* Bugfix: Reproducible layers with whiteout [#1350](https://github.com/GoogleContainerTools/kaniko/pull/1350)
* prepend image name when using `registry-mirror` so `library/` is inferred [#1264](https://github.com/GoogleContainerTools/kaniko/pull/1264)
* Add command should fail on 40x when fetching remote file [#1326](https://github.com/GoogleContainerTools/kaniko/pull/1326)

## Refactors & Updates
* bump go-containerregistry dep [#1371](https://github.com/GoogleContainerTools/kaniko/pull/1371)
* feat: upgrade go-git [#1319](https://github.com/GoogleContainerTools/kaniko/pull/1319)
* Move snapshotPathPrefix into a method [#1359](https://github.com/GoogleContainerTools/kaniko/pull/1359)

## Documentation
* Added instructions to use gcr without kubernetes [#1385](https://github.com/GoogleContainerTools/kaniko/pull/1385)
* Format json & yaml in README [#1358](https://github.com/GoogleContainerTools/kaniko/pull/1358)


Huge thank you for this release towards our contributors:
- Alex Szakaly
- Alexander Sharov
- Anthony Davies
- Art Begolli
- Batuhan Apaydın
- Ben Einaudi
- Carlos Alexandro Becker
- Carlos Sanchez
- Chris Sng
- Christopher Hlubek
- Cole Wippern
- Dani Raznikov
- Daniel Marks
- David Dooling
- DracoBlue
- Gabriel Virga
- Gilbert Gilb's
- Giovan Isa Musthofa
- Gábor Lipták
- Harmen Stoppels
- James Ravn
- Joe Kutner
- Jon Henrik Bjørnstad
- Jon Johnson
- Jordan GOASDOUE
- Jordan Goasdoue
- Jordan Goasdoué
- Josh Chorlton
- Liubov Grinkevich
- Logan.Price
- Lukasz Jakimczuk
- Mehdi Abaakouk
- Michel Hollands
- Mitchell Friedman
- Moritz Wanzenböck
- Or Sela
- PhoenixMage
- Pierre-Louis Bonicoli
- Renato Suero
- Sam Stoelinga
- Shihab Hasan
- Takumasa Sakao
- Tejal Desai
- Thomas Bonfort
- Thomas Stromberg
- Thomas Strömberg
- Tom Prince
- Vincent Latombe
- Wietse Muizelaar
- Yoan Blanc
- Yoriyasu Yano
- Yuheng Zhang
- aca
- cvgw
- ohchang-kwon
- priyawadhwa
- tinkerborg
- tsufeki
- xanonid
- yw-liu

# v0.24.0 Release 2020-07-01
This is the 24th release of Kaniko!

## New Features
* Add a new run command along with a new flag [#1300](https://github.com/GoogleContainerTools/kaniko/pull/1300)
* Add redo snapshotter.  [#1301](https://github.com/GoogleContainerTools/kaniko/pull/1301)
* Add pkg.dev to automagic config file population [#1328](https://github.com/GoogleContainerTools/kaniko/pull/1328)
* kaniko now clone git repositories recursing submodules by default [#1320](https://github.com/GoogleContainerTools/kaniko/pull/1320)

## Bug Fixes
* Fix README.md [#1323](https://github.com/GoogleContainerTools/kaniko/pull/1323)
* Fix docker-credential-gcr owner and group id [#1307](https://github.com/GoogleContainerTools/kaniko/pull/1307)

## Refactors
* check file changed in loop [#1302](https://github.com/GoogleContainerTools/kaniko/pull/1302)
* ADD GCB benchmark code [#1299](https://github.com/GoogleContainerTools/kaniko/pull/1299)
* benchmark FileSystem snapshot project added [#1288](https://github.com/GoogleContainerTools/kaniko/pull/1288)
* [Perf] Reduce loops over files when taking FS snapshot. [#1283](https://github.com/GoogleContainerTools/kaniko/pull/1283)
* Fix README.md [#1323](https://github.com/GoogleContainerTools/kaniko/pull/1323)
* Fix docker-credential-gcr owner and group id [#1307](https://github.com/GoogleContainerTools/kaniko/pull/1307)
* benchmark FileSystem snapshot project added [#1288](https://github.com/GoogleContainerTools/kaniko/pull/1288)
* [Perf] Reduce loops over files when taking FS snapshot. [#1283](https://github.com/GoogleContainerTools/kaniko/pull/1283)

Huge thank you for this release towards our contributors:
- Alexander Sharov
- Alex Szakaly
- Anthony Davies
- Art Begolli
- Batuhan Apaydın
- Ben Einaudi
- Carlos Alexandro Becker
- Carlos Sanchez
- Chris Sng
- Cole Wippern
- cvgw
- Daniel Marks
- Dani Raznikov
- David Dooling
- DracoBlue
- Gábor Lipták
- Gabriel Virga
- Gilbert Gilb's
- Giovan Isa Musthofa
- James Ravn
- Jon Henrik Bjørnstad
- Jon Johnson
- Jordan Goasdoué
- Liubov Grinkevich
- Logan.Price
- Lukasz Jakimczuk
- Mehdi Abaakouk
- Michel Hollands
- Mitchell Friedman
- Moritz Wanzenböck
- ohchang-kwon
- Or Sela
- PhoenixMage
- priyawadhwa
- Sam Stoelinga
- Tejal Desai
- Thomas Bonfort
- Thomas Stromberg
- Thomas Strömberg
- tinkerborg
- Tom Prince
- Vincent Latombe
- Wietse Muizelaar
- xanonid
- Yoan Blanc
- Yoriyasu Yano
- Yuheng Zhang
- yw-liu


# v0.23.0 Release 2020-06-04
This is the 23rd release of Kaniko!

## Bug Fixes
* Resolving nested meta ARGs [#1260](https://github.com/GoogleContainerTools/kaniko/pull/1260)
* add 64 busybox [#1254](https://github.com/GoogleContainerTools/kaniko/pull/1254)
* Apply dockefile exclude only for first stage [#1234](https://github.com/GoogleContainerTools/kaniko/pull/1234)

## New Features
* Add /etc/nsswitch.conf for /etc/hosts name resolution [#1251](https://github.com/GoogleContainerTools/kaniko/pull/1251)
* Add ability to set git auth token using environment variables [#1263](https://github.com/GoogleContainerTools/kaniko/pull/1263)
* Add retries to image push. [#1258](https://github.com/GoogleContainerTools/kaniko/pull/1258)
* Update docker-credential-gcr to support auth with GCP Artifact Registry [#1255](https://github.com/GoogleContainerTools/kaniko/pull/1255)

## Updates and Refactors
* Added integration test for multi level argument [#1285](https://github.com/GoogleContainerTools/kaniko/pull/1285)
* rename whitelist to ignorelist [#1295](https://github.com/GoogleContainerTools/kaniko/pull/1295)
* Remove direct use of DefaultTransport [#1221](https://github.com/GoogleContainerTools/kaniko/pull/1221)
* fix switching to non existent workdir [#1253](https://github.com/GoogleContainerTools/kaniko/pull/1253)
* remove duplicates save for the same dir [#1252](https://github.com/GoogleContainerTools/kaniko/pull/1252)
* add timings for resolving paths [#1284](https://github.com/GoogleContainerTools/kaniko/pull/1284)

## Documentation
* Instructions for using stdin with kubectl [#1289](https://github.com/GoogleContainerTools/kaniko/pull/1289)
* Add GoReportCard badge to README [#1249](https://github.com/GoogleContainerTools/kaniko/pull/1249)
* Make support clause more bold. [#1273](https://github.com/GoogleContainerTools/kaniko/pull/1273)
* Correct typo [#1250](https://github.com/GoogleContainerTools/kaniko/pull/1250)
* docs: add registry-certificate flag to readme [#1276](https://github.com/GoogleContainerTools/kaniko/pull/1276)

Huge thank you for this release towards our contributors:
- Anthony Davies
- Art Begolli
- Batuhan Apaydın
- Ben Einaudi
- Carlos Alexandro Becker
- Carlos Sanchez
- Chris Sng
- Cole Wippern
- Dani Raznikov
- Daniel Marks
- David Dooling
- DracoBlue
- Gabriel Virga
- Gilbert Gilb's
- Giovan Isa Musthofa
- Gábor Lipták
- James Ravn
- Jon Henrik Bjørnstad
- Jordan GOASDOUE
- Liubov Grinkevich
- Logan.Price
- Lukasz Jakimczuk
- Mehdi Abaakouk
- Michel Hollands
- Mitchell Friedman
- Moritz Wanzenböck
- Or Sela
- PhoenixMage
- Sam Stoelinga
- Tejal Desai
- Thomas Bonfort
- Thomas Stromberg
- Thomas Strömberg
- Tom Prince
- Vincent Latombe
- Wietse Muizelaar
- Yoan Blanc
- Yoriyasu Yano
- Yuheng Zhang
- cvgw
- ohchang-kwon
- tinkerborg
- xanonid
- yw-liu

# v0.22.0 Release 2020-05-07
This is a minor release of kaniko fixing:
- GCB Authentication issue
  [1242](https://github.com/GoogleContainerTools/kaniko/issues/1242)
- Re-added files if removed from base imaged [1236](https://github.com/GoogleContainerTools/kaniko/issues/1236)

Big thanks to
- David Dooling

# v0.21.0 Release - 2020-05-04
This is the 21th release of Kaniko! Thank you for patience.

This is minor release which fixes the `/kaniko/.docker` being removed in executor image
* Fixes #1227 - Readded the `/kaniko/.docker` directory [#1230](https://github.com/GoogleContainerTools/kaniko/pull/1230)

# v0.20.0 Release - 2020-05-04
This is the 20th release of Kaniko! Thank you for patience.
Please give us feedback on how we are doing by taking a short [5 question survey](https://forms.gle/HhZGEM33x4FUz9Qa6)

In this release, the highlights are:
1. Fix doubling cache layers size and error due to duplicate files in cached layers
1. Kaniko now supports reading a tar context from a stdin using `--context=tar:/.
1. Kaniko adds a new flag `--context-sub-path` to represent a subpath within the given context
1. Skip buiklding unused stages using `--skip-unused-stages` flags.

## Bug Fixes
* Snapshot FS on first cache miss. [#1214](https://github.com/GoogleContainerTools/kaniko/pull/1214)
* Add secondary group impersonation w/ !cgo support  [#1164](https://github.com/GoogleContainerTools/kaniko/pull/1164)
* kaniko generates images that docker supports in the presence of dangling symlinks [#1193](https://github.com/GoogleContainerTools/kaniko/pull/1193)
* Handle `MAINTAINERS` when passing `--single-snapshot`. [#1192](https://github.com/GoogleContainerTools/kaniko/pull/1192)
* Multistage ONBUILD COPY Support [#1190](https://github.com/GoogleContainerTools/kaniko/pull/1190)
* fix previous name checking in 'executor.build.fetchExtraStages' [#1167](https://github.com/GoogleContainerTools/kaniko/pull/1167)
* Always add parent directories of files to snapshots. [#1166](https://github.com/GoogleContainerTools/kaniko/pull/1166)
* Fix `workdir` command pointing to relative dir in first command.
* fix stages are now resolved correctly when `--skip-unused-stages` is used

## New Features
* Add ability to use public GCR repos without being authenticated [#1140](https://github.com/GoogleContainerTools/kaniko/pull/1140)
* Add timestamp to logs [#1211](https://github.com/GoogleContainerTools/kaniko/pull/1211)
* Add http support for git repository context [#1196](https://github.com/GoogleContainerTools/kaniko/pull/1196)
* Kaniko now resolves args from all stages [#1160](https://github.com/GoogleContainerTools/kaniko/pull/1160)
* kaniko adds a new flag `--context-sub-path` to represent a subpath within the given context
* feat: allow injecting through stdin tar.gz on kaniko [#1139](https://github.com/GoogleContainerTools/kaniko/pull/1139)
* Set image platform for any build [#1130](https://github.com/GoogleContainerTools/kaniko/pull/1130)
* Add --log-format parameter to README.md [#1216](https://github.com/GoogleContainerTools/kaniko/pull/1216)
* feat: multistages now respect dependencies without building unnecessary stages [#1165](https://github.com/GoogleContainerTools/kaniko/pull/1165)

## Refactors and Updates
* Refactor Kaniko to test across multistages [#1155](https://github.com/GoogleContainerTools/kaniko/pull/1155)
* upgrade go container registry to latest master [#1146](https://github.com/GoogleContainerTools/kaniko/pull/1146)
* small perf optimizing. Only remove whiteout path if it needs to be included in base image [#1147](https://github.com/GoogleContainerTools/kaniko/pull/1147)
* Don't generate cache key, if not caching builds. [#1194](https://github.com/GoogleContainerTools/kaniko/pull/1194)
* Set very large logs to Trace level [#1203](https://github.com/GoogleContainerTools/kaniko/pull/1203)
* optimize: don't parse Dockerfile twice, reusing stages [#1174](https://github.com/GoogleContainerTools/kaniko/pull/1174)
* 32bit overflow fix [#1168](https://github.com/GoogleContainerTools/kaniko/pull/1168)

## Documentation
* Update Pushing to Docker Hub to use v2 api [#1204](https://github.com/GoogleContainerTools/kaniko/pull/1204)
* Fix line endings in shell script [#1199](https://github.com/GoogleContainerTools/kaniko/pull/1199)

Huge thank you for this release towards our contributors:
- Anthony Davies
- Batuhan Apaydın
- Ben Einaudi
- Carlos Alexandro Becker
- Carlos Sanchez
- Cole Wippern
- cvgw
- Dani Raznikov
- DracoBlue
- Gilbert Gilb's
- Giovan Isa Musthofa
- James Ravn
- Jon Henrik Bjørnstad
- Jordan GOASDOUE
- Jordan Goasdoué
- Liubov Grinkevich
- Logan.Price
- Michel Hollands
- Moritz Wanzenböck
- ohchang-kwon
- Or Sela
- PhoenixMage
- Sam Stoelinga
- Tejal Desai
- Thomas Bonfort
- Thomas Stromberg
- Thomas Strömberg
- tinkerborg
- Tom Prince
- Vincent Latombe
- Wietse Muizelaar
- xanonid
- Yoan Blanc
- Yuheng Zhang
- yw-liu


# v0.19.0 Release - 2020-03-18
This is the 19th release of Kaniko!

In this release, the highlights are:
1. Cache layer size duplication regression in v0.18.0 is fixed. [#1138](https://github.com/GoogleContainerTools/kaniko/issues/1138)
1. Cache performance when using build-args. `build-args` are only part of cache key for a layer if it is used.
1. Kaniko can support a `tar.gz` context with `tar://` prefix.
1. Users can provide registry certificates for private registries.

## Bug Fixes
* Use the correct name for acr helper [#1121](https://github.com/GoogleContainerTools/kaniko/pull/1121)
* remove build args from composite key and replace all build args [#1085](https://github.com/GoogleContainerTools/kaniko/pull/1085)
* fix resolve link for dirs with trailing / [#1113](https://github.com/GoogleContainerTools/kaniko/pull/1113)

## New Features
* feat: add support of local '.tar.gz' file inside the kaniko container [#1115](https://github.com/GoogleContainerTools/kaniko/pull/1115)
* Add support to `--chown` flag to ADD command (Issue #57) [#1134](https://github.com/GoogleContainerTools/kaniko/pull/1134)
* executor: add --label flag [#1075](https://github.com/GoogleContainerTools/kaniko/pull/1075)
* Allow user to provide registry certificate [#1037](https://github.com/GoogleContainerTools/kaniko/pull/1037)

## Refactors And Updates
* Migrate to golang 1.14 [#1098](https://github.com/GoogleContainerTools/kaniko/pull/1098)
* Make cloudbuild.yaml re-usable for anyone [#1135](https://github.com/GoogleContainerTools/kaniko/pull/1135)
* fix: credential typo [#1128](https://github.com/GoogleContainerTools/kaniko/pull/1128)
* Travis k8s integration test [#1124](https://github.com/GoogleContainerTools/kaniko/pull/1124)
* Add more tests for Copy and some fixes. [#1114](https://github.com/GoogleContainerTools/kaniko/pull/1114)

## Documentation
* Update README on running in Docker [#1141](https://github.com/GoogleContainerTools/kaniko/pull/1141)

Huge thank you for this release towards our contributors:
 - Anthony Davies
 - Batuhan Apaydın
 - Ben Einaudi
 - Carlos Sanchez
 - Cole Wippern
 - cvgw
 - Dani Raznikov
 - DracoBlue
 - James Ravn
 - Jordan GOASDOUE
 - Logan.Price
 - Moritz Wanzenböck
 - ohchang-kwon
 - Or Sela
 - Sam Stoelinga
 - Tejal Desai
 - Thomas Bonfort
 - Thomas Strömberg
 - tinkerborg
 - Wietse Muizelaar
 - xanonid
 - Yoan Blanc
 - Yuheng Zhang

 # v0.18.0 Release -2020-03-05
This release fixes all the regression bugs associated with v0.17.0 and v0.17.1.
This release, the team did a lot of work improving our test infrastructure, more tests cases
and refactored filesystem walking.

Thank you all for your patience and supporting us throughout!

## Bug Fixes
* fix home being reset to root [#1072](https://github.com/GoogleContainerTools/kaniko/pull/1072)
* fix user metadata set to USER:GROUP if group string is not set [#1105](https://github.com/GoogleContainerTools/kaniko/pull/1105)
* check for filepath.Walk error everywhere [#1086](https://github.com/GoogleContainerTools/kaniko/pull/1086)
* fix #1092 TestRelativePaths [#1093](https://github.com/GoogleContainerTools/kaniko/pull/1093)
* Resolve filepaths before scanning for changes [#1069](https://github.com/GoogleContainerTools/kaniko/pull/1069)
* Fix #1020 os.Chtimes invalid arg [#1074](https://github.com/GoogleContainerTools/kaniko/pull/1074)
* Fix #1067 - image no longer available [#1068](https://github.com/GoogleContainerTools/kaniko/pull/1068)
* Ensure image SHA stays consistent when layer contents haven't changed [#1032](https://github.com/GoogleContainerTools/kaniko/pull/1032)
* fix flake TestRun/Dockerfile_test_copy_symlink [#1030](https://github.com/GoogleContainerTools/kaniko/pull/1030)

## New Features
* root: add --registry-mirror flag [#836](https://github.com/GoogleContainerTools/kaniko/pull/836)
* set log format using a flag [#1031](https://github.com/GoogleContainerTools/kaniko/pull/1031)
* Do not recompute layers retrieved from cache [#882](https://github.com/GoogleContainerTools/kaniko/pull/882)
* More idiomatic logging config [#1040](https://github.com/GoogleContainerTools/kaniko/pull/1040)


## Test Refactors and Updates
* Split travis integration tests [#1090](https://github.com/GoogleContainerTools/kaniko/pull/1090)
* Add integration tests from Issues [#1054](https://github.com/GoogleContainerTools/kaniko/pull/1054)
* add integration tests with their own context [#1088](https://github.com/GoogleContainerTools/kaniko/pull/1088)
* Fixed typo in README.md [#1060](https://github.com/GoogleContainerTools/kaniko/pull/1060)
* test: refactor container-diff call [#1077](https://github.com/GoogleContainerTools/kaniko/pull/1077)
* Refactor integration image built [#1049](https://github.com/GoogleContainerTools/kaniko/pull/1049)
* separate travis into multiple jobs for parallelization [#1055](https://github.com/GoogleContainerTools/kaniko/pull/1055)
* refactor copy.chown code and add more tests [#1027](https://github.com/GoogleContainerTools/kaniko/pull/1027)
* Allow contributors to launch integration tests against local registry [#1014](https://github.com/GoogleContainerTools/kaniko/pull/1014)

## Documentation
* add design proposal template [#1046](https://github.com/GoogleContainerTools/kaniko/pull/1046)
* Update filesystem proposal status to Reviewed [#1066](https://github.com/GoogleContainerTools/kaniko/pull/1066)
* update instructions for running integration tests [#1034](https://github.com/GoogleContainerTools/kaniko/pull/1034)
* design proposal 01: filesystem resolution [#1048](https://github.com/GoogleContainerTools/kaniko/pull/1048)
* Document that this tool is not officially supported by Google [#1044](https://github.com/GoogleContainerTools/kaniko/pull/1044)
* Fix example pod.yml to not mount to root [#1043](https://github.com/GoogleContainerTools/kaniko/pull/1043)
* fixing docker run command in README.md [#1103](https://github.com/GoogleContainerTools/kaniko/pull/1103)

Huge thank you for this release towards our contributors:
- Anthony Davies
- Batuhan Apaydın
- Ben Einaudi
- Cole Wippern
- cvgw
- DracoBlue
- James Ravn
- Logan.Price
- Moritz Wanzenböck
- ohchang-kwon
- Or Sela
- Sam Stoelinga
- Tejal Desai
- Thomas Bonfort
- Thomas Strömberg
- tinkerborg
- Wietse Muizelaar
- xanonid
- Yoan Blanc

# v0.17.1 Release - 2020-02-04

This is minor patch release to fix [#1002](https://github.com/GoogleContainerTools/kaniko/issues/1002)

# v0.17.0 Release - 2020-02-03

## New Features
* Expand build argument from environment when no value specified [#993](https://github.com/GoogleContainerTools/kaniko/pull/993)
* whitelist  /tmp/apt-key-gpghome.* directory [#1000](https://github.com/GoogleContainerTools/kaniko/pull/1000)
* Add flag to `--whitelist-var-run` set to true to preserver default kani… [#1011](https://github.com/GoogleContainerTools/kaniko/pull/1011)
* Prefer platform that is currently running for pulling remote images and kaniko binary Makefile target [#980](https://github.com/GoogleContainerTools/kaniko/pull/980)

## Bug Fixes
* Fix caching to respect .dockerignore [#854](https://github.com/GoogleContainerTools/kaniko/pull/854)
* Fixes #988 run_in_docker.sh only works with gcr.io [#990](https://github.com/GoogleContainerTools/kaniko/pull/990)
* Fix Symlinks not being copied across stages [#971](https://github.com/GoogleContainerTools/kaniko/pull/971)
* Fix home and group set for user command [#995](https://github.com/GoogleContainerTools/kaniko/pull/995)
* Fix COPY or ADD to symlink destination breaks image [#943](https://github.com/GoogleContainerTools/kaniko/pull/943)
* [Caching] Fix bug with deleted files and cached run and copy commands
* [Mutistage Build] Fix bug with capital letter in stage names [#983](https://github.com/GoogleContainerTools/kaniko/pull/983)
* Fix #940 set modtime when extracting [#981](https://github.com/GoogleContainerTools/kaniko/pull/981)
* Fix Ability for ADD to unTar a file [#792](https://github.com/GoogleContainerTools/kaniko/pull/792)

## Updates and Refactors
* fix test flake [#1016](https://github.com/GoogleContainerTools/kaniko/pull/1016)
* Upgrade go-containerregistry third-party library [#957](https://github.com/GoogleContainerTools/kaniko/pull/957)
* Remove debug tag being built for every push to master [#1004](https://github.com/GoogleContainerTools/kaniko/pull/1004)
* Run integration tests in Travis CI [#979](https://github.com/GoogleContainerTools/kaniko/pull/979)


Huge thank you for this release towards our contributors:
- Anthony Davies
- Ben Einaudi
- Cole Wippern
- cvgw
- Logan.Price
- Moritz Wanzenböck
- ohchang-kwon
- Sam Stoelinga
- Tejal Desai
- Thomas Bonfort
- Wietse Muizelaar

# v0.16.0 Release - 2020-01-17

Happy New Year 2020!

## Bug Fixes
* Support for private registries in the cache warmer [#941](https://github.com/GoogleContainerTools/kaniko/pull/941)
* Fix bug with docker compatibility ArgsEscaped [#964](https://github.com/GoogleContainerTools/kaniko/pull/964)
* Clean code (Condition is always 'false' because 'err' is always 'nil' ). [#967](https://github.com/GoogleContainerTools/kaniko/pull/967)
* Fix #647 Copy dir permissions [#961](https://github.com/GoogleContainerTools/kaniko/pull/961)
* Allow setting serviceAccount in integration test [#965](https://github.com/GoogleContainerTools/kaniko/pull/965)
* Fix #926 cache warmer and method signature [#927](https://github.com/GoogleContainerTools/kaniko/pull/927)
* Fix #948 update valid license years [#949](https://github.com/GoogleContainerTools/kaniko/pull/949)
* Move hash bang to first line. [#954](https://github.com/GoogleContainerTools/kaniko/pull/954)
* Fix #944 include docker-credential-acr-linux [#945](https://github.com/GoogleContainerTools/kaniko/pull/945)
* Fix #925 broken insecure pull [#932](https://github.com/GoogleContainerTools/kaniko/pull/932)
* Push to ECR using instance roles [#930](https://github.com/GoogleContainerTools/kaniko/pull/930)
* Upgrade aws go sdk for supporting eks oidc credential chain [#832](https://github.com/GoogleContainerTools/kaniko/pull/832)
* Push image [#866](https://github.com/GoogleContainerTools/kaniko/pull/866)

## Updates and Refactors
* Fixes #950 integration test failing on go 1.13 [#955](https://github.com/GoogleContainerTools/kaniko/pull/955)
* Tidy dependencies [#939](https://github.com/GoogleContainerTools/kaniko/pull/939)
* changing to modules from dependencies [#869](https://github.com/GoogleContainerTools/kaniko/pull/869)
* Changing Log to trace [#920](https://github.com/GoogleContainerTools/kaniko/pull/920)

## Documentation
* docs: fix document on DoBuild [#668](https://github.com/GoogleContainerTools/kaniko/pull/668)
* Update outdated toc in README.md [#867](https://github.com/GoogleContainerTools/kaniko/pull/867)

Huge thank you for this release towards our contributors:
- Adrian Mouat
- Balint Pato
- Ben Einaudi
- Benjamin EINAUDI
- Carlos Sanchez
- Cole Wippern
- Daniel Strobusch
- Eduard Laur
- Fahri Yardımcı
- Josh Soref
- lou-lan
- Nao YONASHIRO
- poy
- Prashant Arya
- priyawadhwa
- Pweetoo
- Remko van Hunen
- Sam Stoelinga
- Stijn De Haes
- Tejal Desai
- tommaso.doninelli
- Will Ripley


# v0.15.0 Release - 2019-12-20

## Bug fixes
* Fix #899 cached copy results in inconsistent key [#914](https://github.com/GoogleContainerTools/kaniko/pull/914)
* Fix contribution issue sentence [#912](https://github.com/GoogleContainerTools/kaniko/pull/912)
* Include source stage cache key in cache key for COPY commands using --from [#883](https://github.com/GoogleContainerTools/kaniko/pull/883)
* Fix failure when using capital letters in image alias in 'FROM ... AS…' instruction [#839](https://github.com/GoogleContainerTools/kaniko/pull/839)
* Add golangci.yaml file matching current config [#893](https://github.com/GoogleContainerTools/kaniko/pull/893)
* when copying, skip files with the same name [#905](https://github.com/GoogleContainerTools/kaniko/pull/905)
* Modified error message for writing image with digest file [#849](https://github.com/GoogleContainerTools/kaniko/pull/849)
* Don't exit optimize early; record last cachekey [#892](https://github.com/GoogleContainerTools/kaniko/pull/892)
* Final cachekey for stage [#891](https://github.com/GoogleContainerTools/kaniko/pull/891)
* Update error handling and logging for cache [#879](https://github.com/GoogleContainerTools/kaniko/pull/879)
* Resolve symlink targets to abs path before copying [#857](https://github.com/GoogleContainerTools/kaniko/pull/857)
* Fix quote strip behavior for ARG values [#850](https://github.com/GoogleContainerTools/kaniko/pull/850)

## Updates and Refactors
* add unit tests for caching run and copy [#888](https://github.com/GoogleContainerTools/kaniko/pull/888)
* Only build required docker images for integration tests [#898](https://github.com/GoogleContainerTools/kaniko/pull/898)
* Add integration test for add url with arg [#863](https://github.com/GoogleContainerTools/kaniko/pull/863)
* Add unit tests for compositecache and stagebuilder [#890](https://github.com/GoogleContainerTools/kaniko/pull/890)

## Documentation
* updated readme [#906](https://github.com/GoogleContainerTools/kaniko/pull/906)
* nits in README [#861](https://github.com/GoogleContainerTools/kaniko/pull/861)
* Invalid link to missing file config.json [#876](https://github.com/GoogleContainerTools/kaniko/pull/876)
* Fix README.md anchor links [#872](https://github.com/GoogleContainerTools/kaniko/pull/872)
* Update readme known issues [#874](https://github.com/GoogleContainerTools/kaniko/pull/874)

Huge thank you for this release towards our contributors:
- Balint Pato
- Ben Einaudi
- Cole Wippern
- Eduard Laur
- Josh Soref
- Pweetoo
- Tejal Desai
- Will Ripley
- poy
- priyawadhwa
- tommaso.doninelli


# v0.14.0 Release - 2019-11-08

## New Features
* Added --image-name-with-digest flag [#841](https://github.com/GoogleContainerTools/kaniko/pull/841)
* Add support to download context file from Azure Blob Storage [#816](https://github.com/GoogleContainerTools/kaniko/pull/816)
* Add BUILD_ARGs to ease use of proxy [#810](https://github.com/GoogleContainerTools/kaniko/pull/810)

## Bug Fixes
* fix tests for default home [#824](https://github.com/GoogleContainerTools/kaniko/pull/824)
* Issue #439 Strip out double quotes in ARG value [#834](https://github.com/GoogleContainerTools/kaniko/pull/834)
* Fixes caching with COPY command [#773](https://github.com/GoogleContainerTools/kaniko/pull/773)
* 828: clean up docker doc, fix context var in run cmd [#829](https://github.com/GoogleContainerTools/kaniko/pull/829)
* fix build_args in MakeFile, have Travis run make images to preven issue in future [#821](https://github.com/GoogleContainerTools/kaniko/pull/821)

## Updates and Refactors
* changing debug to trace [#825](https://github.com/GoogleContainerTools/kaniko/pull/825)

## Documentation
* Details about --tarPath usage improved [#811](https://github.com/GoogleContainerTools/kaniko/pull/811)


# v0.13.0 Release - 2019-10-04

## New Features
* Add `kaniko version` command [#796](https://github.com/GoogleContainerTools/kaniko/pull/796)
* Write data about pushed images for GCB kaniko build step if env var `BUILDER_OUTPUT` is set [#602](https://github.com/GoogleContainerTools/kaniko/pull/602)
* Support `Dockerfile.dockerignore` relative to `Dockerfile` [#801](https://github.com/GoogleContainerTools/kaniko/pull/801)

## Bug Fixes
* fix creating abs path for urls [#804](https://github.com/GoogleContainerTools/kaniko/pull/804)
* Fix #691 - ADD does not understand ENV variables [#768](https://github.com/GoogleContainerTools/kaniko/pull/768)
* Resolve relative paths to absolute paths in command line arguments [#736](https://github.com/GoogleContainerTools/kaniko/pull/736)
* insecure flag is now honored with `--cache` flag. [#685](https://github.com/GoogleContainerTools/kaniko/pull/685)
* Reduce log level for adding file message [#624](https://github.com/GoogleContainerTools/kaniko/pull/624)
* Fix SIGSEGV on file system deletion while building [#765](https://github.com/GoogleContainerTools/kaniko/pull/765)

## Updates and Refactors
* add debug level info what is the layer type [#805](https://github.com/GoogleContainerTools/kaniko/pull/805)
* Update base image to golang:1.12 [#648](https://github.com/GoogleContainerTools/kaniko/pull/648)
* Add some triage notes to issue template. [#794](https://github.com/GoogleContainerTools/kaniko/pull/794)
* double help text about skip-verify-tls [#782](https://github.com/GoogleContainerTools/kaniko/pull/782)
* Add a pull request template [#795](https://github.com/GoogleContainerTools/kaniko/pull/795)
* Correct CheckPushPermission comment. [#671](https://github.com/GoogleContainerTools/kaniko/pull/671)

## Documentation
* Use kaniko with docker config.json password [#129](https://github.com/GoogleContainerTools/kaniko/pull/129)
* Add getting started tutorial [#790](https://github.com/GoogleContainerTools/kaniko/pull/790)

## Performance
* feat: optimize build [#694](https://github.com/GoogleContainerTools/kaniko/pull/694)

Huge thank you for this release towards our contributors:
- alexa
- Andreas Bergmeier
- Carlos Alexandro Becker
- Carlos Sanchez
- chhsia0
- debuggy
- Deniz Zoeteman
- Don McCasland
- Fred Cox
- Herrmann Hinz
- Hugues Alary
- Jason Hall
- Johannes 'fish' Ziemke
- jonjohnsonjr
- Luke Wood
- Matthew Dawson
- Mingliang Tao
- Monard Vong
- Nao YONASHIRO
- Niels Denissen
- Prashant
- priyawadhwa
- Priya Wadhwa
- Sascha Askani
- sharifelgamal
- Sharif Elgamal
- Takeaki Matsumoto
- Taylor Barrella
- Tejal Desai
- Thao-Nguyen Do
- tralexa
- Victor Noel
- v.rul
- Warren Seymour
- xanonid
- Xueshan Feng
- Антон Костенко
- Роман Небалуев

# v0.12.0 Release - 2019-09/13

## New Features
* Added `--oci-layout-path` flag to save image in OCI layout. [#744](https://github.com/GoogleContainerTools/kaniko/pull/744)
* Add support for S3 custom endpoint [#698](https://github.com/GoogleContainerTools/kaniko/pull/698)

## Bug Fixes
* Setting PATH [#760](https://github.com/GoogleContainerTools/kaniko/pull/760)
* Remove leading slash in layer tarball paths (Closes: #726) [#729](https://github.com/GoogleContainerTools/kaniko/pull/729)

## Updates and Refactors
* Remove cruft [#635](https://github.com/GoogleContainerTools/kaniko/pull/635)
* Add desc for `--skip-tls-verify-pull` to README [#493](https://github.com/GoogleContainerTools/kaniko/pull/493)

Huge thank you for this release towards our contributors:
- Carlos Alexandro Becker
- Carlos Sanchez
- chhsia0
- Deniz Zoeteman
- Luke Wood
- Matthew Dawson
- Niels Denissen
- Priya Wadhwa
- Sharif Elgamal
- Takeaki Matsumoto
- Taylor Barrella
- Tejal Desai
- v.rul
- Warren Seymour
- xanonid
- Xueshan Feng
- Роман Небалуев


# v0.11.0 Release - 2019-08-23

## Bug Fixes
* fix unpacking archives via ADD [#717](https://github.com/GoogleContainerTools/kaniko/pull/717)
* Reverted not including build args in cache key [#739](https://github.com/GoogleContainerTools/kaniko/pull/739)
* Create cache directory if it doesn't already exist [#452](https://github.com/GoogleContainerTools/kaniko/pull/452)

## New Features
* add multiple user agents to kaniko if upstream_client_type value  is set [#750](https://github.com/GoogleContainerTools/kaniko/pull/750)
* Make container layers captured using FS snapshots reproducible [#714](https://github.com/GoogleContainerTools/kaniko/pull/714)
* Include warmer in debug image [#497](https://github.com/GoogleContainerTools/kaniko/pull/497)
* Bailout when there is not enough input arguments [#735](https://github.com/GoogleContainerTools/kaniko/pull/735)
* Add checking image presence in cache prior to downloading it [#723](https://github.com/GoogleContainerTools/kaniko/pull/723)

## Additonal PRs
* Document how to build from git reference [#730](https://github.com/GoogleContainerTools/kaniko/pull/730)
* Misc. small changes/refactoring [#712](https://github.com/GoogleContainerTools/kaniko/pull/712)
* Update go-containerregistry [#680](https://github.com/GoogleContainerTools/kaniko/pull/680)
* Update version of go-containerregistry [#724](https://github.com/GoogleContainerTools/kaniko/pull/724)
* feat: support specifying branch for cloning [#703](https://github.com/GoogleContainerTools/kaniko/pull/703)

Huge thank you for this release towards our contributors:
- Carlos Alexandro Becker
- Carlos Sanchez
- Deniz Zoeteman
- Luke Wood
- Matthew Dawson
- priyawadhwa
- sharifelgamal
- Sharif Elgamal
- Taylor Barrella
- Tejal Desai
- v.rul
- Warren Seymour
- Xueshan Feng
- Роман Небалуе

# v0.10.0 Release - 2019-06-19

## Bug Fixes
* Fix kaniko caching [#639](https://github.com/GoogleContainerTools/kaniko/pull/639)
* chore: fix typo [#665](https://github.com/GoogleContainerTools/kaniko/pull/665)
* Fix file mode bug [#618](https://github.com/GoogleContainerTools/kaniko/pull/618)
* Fix arg handling for multi-stage images in COPY instructions. [#621](https://github.com/GoogleContainerTools/kaniko/pull/621)
* Fix parent directory permissions [#619](https://github.com/GoogleContainerTools/kaniko/pull/619)
* Environment variables should be replaced in URLs in ADD commands. [#580](https://github.com/GoogleContainerTools/kaniko/pull/580)
* Update the cache warmer to also save manifests. [#576](https://github.com/GoogleContainerTools/kaniko/pull/576)
* Fix typo in error message [#569](https://github.com/GoogleContainerTools/kaniko/pull/569)

## New Features
* Add SkipVerify support to CheckPushPermissions. [#663](https://github.com/GoogleContainerTools/kaniko/pull/663)
* Creating  github Build Context [#672](https://github.com/GoogleContainerTools/kaniko/pull/672)
* Add `--digest-file` flag to output built digest to file. [#655](https://github.com/GoogleContainerTools/kaniko/pull/655)
* README.md: update BuildKit/img comparison [#642](https://github.com/GoogleContainerTools/kaniko/pull/642)
* Add documentation for --verbosity flag [#634](https://github.com/GoogleContainerTools/kaniko/pull/634)
* Optimize file copying and stage saving between stages. [#605](https://github.com/GoogleContainerTools/kaniko/pull/605)
* Add an integration test for USER unpacking. [#600](https://github.com/GoogleContainerTools/kaniko/pull/600)
* Added missing documentation for --skip-tls-verify-pull arg [#593](https://github.com/GoogleContainerTools/kaniko/pull/593)
* README.me: update Buildah description [#586](https://github.com/GoogleContainerTools/kaniko/pull/586)
* Add missing tests for bucket util [#565](https://github.com/GoogleContainerTools/kaniko/pull/565)
* Look for manifests in the local cache next to the full images. [#570](https://github.com/GoogleContainerTools/kaniko/pull/570)
* Make the run_in_docker script support caching. [#564](https://github.com/GoogleContainerTools/kaniko/pull/564)
* Refactor snapshotting [#561](https://github.com/GoogleContainerTools/kaniko/pull/561)
* Stop storing a separate cache hash. [#560](https://github.com/GoogleContainerTools/kaniko/pull/560)
* Speed up workdir by always returning an empty filelist (rather than a… [#557](https://github.com/GoogleContainerTools/kaniko/pull/557)
* Refactor whitelist handling. [#559](https://github.com/GoogleContainerTools/kaniko/pull/559)
* Refactor the build loop to fetch stagebuilders earlier. [#558](https://github.com/GoogleContainerTools/kaniko/pull/558)

## Additonal PRs
* Improve changelog dates [#657](https://github.com/GoogleContainerTools/kaniko/pull/657)
* Change verbose output from info to debug [#640](https://github.com/GoogleContainerTools/kaniko/pull/640)
* Check push permissions before building images [#622](https://github.com/GoogleContainerTools/kaniko/pull/622)
* Bump go-containerregistry to 8c1640add99804503b4126abc718931a4d93c31a [#609](https://github.com/GoogleContainerTools/kaniko/pull/609)
* Update go-containerregistry [#599](https://github.com/GoogleContainerTools/kaniko/pull/599)
* Log "Skipping paths under..." to debug [#571](https://github.com/GoogleContainerTools/kaniko/pull/571)

Huge thank you for this release towards our contributors:
- Achilleas Pipinellis
- Adrian Duong
- Akihiro Suda
- Andreas Bergmeier
- Andrew Rynhard
- Anthony Weston
- Anurag Goel
- Balint Pato
- Christie Wilson
- Daisuke Taniwaki
- Dan Cecile
- Dirk Gustke
- dlorenc
- Fredrik Lönnegren
- Gijs
- Jake Shadle
- James Rawlings
- Jason Hall
- Johan Hernandez
- Johannes 'fish' Ziemke
- Kartik Verma
- linuxshokunin
- MMeent
- Myers Carpenter
- Nándor István Krácser
- Nao YONASHIRO
- Priya Wadhwa
- Sharif Elgamal
- Shuhei Kitagawa
- Valentin Rothberg
- Vincent Demeester

# v0.9.0 Release - 2019-02-08

## Bug Fixes
* Bug fix with volumes declared in base images during multi-stage builds
* Bug fix during snapshotting multi-stage builds.
* Bug fix for caching with tar output.

# v0.8.0 Release - 2019-01-29

## New Features
* Even faster snapshotting with godirwalk
* Added TTL for caching

## Updates
* Change cache key calculation to be more reproducible.
* Make the Digest calculation faster for locally-cached images.
* Simplify snapshotting.

## Bug Fixes
* Fix bug with USER command and unpacking base images.
* Added COPY --from=previous stage name/number validation

# v0.7.0 Release - 2018-12-10

## New Features
* Add support for COPY --from an unrelated image

## Updates
* Speed up snapshotting by using filepath.SkipDir
* Improve layer cache upload performance
* Skip unpacking the base image in certain cases

## Bug Fixes
* Fix bug with call loop
* Fix caching for multi-step builds

# v0.6.0 Release - 2018-11-06

## New Features
* parse arg commands at the top of dockerfiles [#404](https://github.com/GoogleContainerTools/kaniko/pull/404)
* Add buffering for large layers. [#428](https://github.com/GoogleContainerTools/kaniko/pull/428)
* Separate Insecure Pull Options [#409](https://github.com/GoogleContainerTools/kaniko/pull/409)
* Add support for .dockerignore file [#394](https://github.com/GoogleContainerTools/kaniko/pull/394)
* Support insecure pull [#401](https://github.com/GoogleContainerTools/kaniko/pull/401)

## Updates
* Preserve options when doing a cache push [#423](https://github.com/GoogleContainerTools/kaniko/pull/423)
* More cache cleanups: [#397](https://github.com/GoogleContainerTools/kaniko/pull/397)
*  adding documentation for base image caching [#421](https://github.com/GoogleContainerTools/kaniko/pull/421)
* Update go-containerregistry [#420](https://github.com/GoogleContainerTools/kaniko/pull/420)
* Update README [#419](https://github.com/GoogleContainerTools/kaniko/pull/419)
* Use remoteImage function when getting digest for cache [#413](https://github.com/GoogleContainerTools/kaniko/pull/413)
* adding exit 1 when there are not enough command line vars passed to `… [#415](https://github.com/GoogleContainerTools/kaniko/pull/415)
* "Container Builder" - > "Cloud Build" [#414](https://github.com/GoogleContainerTools/kaniko/pull/414)
* adding the cache warmer to the release process [#412](https://github.com/GoogleContainerTools/kaniko/pull/412)

## Bug Fixes
* Fix bugs with .dockerignore and improve integration test [#424](https://github.com/GoogleContainerTools/kaniko/pull/424)
* fix releasing the cache warmer [#418](https://github.com/GoogleContainerTools/kaniko/pull/418)


# v0.5.0 Release - 2018-10-16

## New Features
* Persistent volume caching for base images [#383](https://github.com/GoogleContainerTools/kaniko/pull/383)

## Updates
* Use only the necessary files in the cache keys. [#387](https://github.com/GoogleContainerTools/kaniko/pull/387)
* Change loglevel for copying files to debug (#303) [#393](https://github.com/GoogleContainerTools/kaniko/pull/393)
* Improve IsDestDir functionality with filesystem info [#390](https://github.com/GoogleContainerTools/kaniko/pull/390)
* Refactor the build loop. [#385](https://github.com/GoogleContainerTools/kaniko/pull/385)
* Rework cache key generation a bit. [#375](https://github.com/GoogleContainerTools/kaniko/pull/375)

## Bug Fixes
* fix mispell [#396](https://github.com/GoogleContainerTools/kaniko/pull/396)
* Update go-containerregistry dependency [#388](https://github.com/GoogleContainerTools/kaniko/pull/388)
* chore: fix broken markdown (CHANGELOG.md) [#382](https://github.com/GoogleContainerTools/kaniko/pull/382)
* Don't cut everything after an equals sign [#381](https://github.com/GoogleContainerTools/kaniko/pull/381)


# v0.4.0 Release - 2018-10-01

## New Features
* Add a benchmark package to store and monitor timings. [#367](https://github.com/GoogleContainerTools/kaniko/pull/367)
* Add layer caching to kaniko [#353](https://github.com/GoogleContainerTools/kaniko/pull/353)
* Update issue templates [#340](https://github.com/GoogleContainerTools/kaniko/pull/340)
* Separate --insecure-skip-tls-verify flag into two separate flags [#311](https://github.com/GoogleContainerTools/kaniko/pull/311)
* Updated created by time for built image [#328](https://github.com/GoogleContainerTools/kaniko/pull/328)
* Add Flag to Disable Push to Container Registry [#292](https://github.com/GoogleContainerTools/kaniko/pull/292)
* Add a new flag to cleanup the filesystem at the end [#370](https://github.com/GoogleContainerTools/kaniko/pull/370)

## Updates
* Update README to add information about layer caching [#364](https://github.com/GoogleContainerTools/kaniko/pull/364)
* Suppress usage upon Run error [#356](https://github.com/GoogleContainerTools/kaniko/pull/356)
* Refactor build into stageBuilder type [#343](https://github.com/GoogleContainerTools/kaniko/pull/343)
* Replace gometalinter with GolangCI-Lint [#349](https://github.com/GoogleContainerTools/kaniko/pull/349)
* Add Key() to LayeredMap and Snapshotter [#337](https://github.com/GoogleContainerTools/kaniko/pull/337)
* Add CacheCommand to DockerCommand interface [#336](https://github.com/GoogleContainerTools/kaniko/pull/336)
* Extract filesystem in order rather than in reverse [#326](https://github.com/GoogleContainerTools/kaniko/pull/326)
* Configure logs to show colors [#327](https://github.com/GoogleContainerTools/kaniko/pull/327)
* Enable shared config for s3 [#321](https://github.com/GoogleContainerTools/kaniko/pull/321)
* Update go-containerregistry. [#305](https://github.com/GoogleContainerTools/kaniko/pull/305)
* Tag latest in cloudbuild.yaml [#287](https://github.com/GoogleContainerTools/kaniko/pull/287)
* Set default home value [#281](https://github.com/GoogleContainerTools/kaniko/pull/281)
* Update deps [#265](https://github.com/GoogleContainerTools/kaniko/pull/265)
* Update go-containerregistry dep and remove unnecessary Options [#376](https://github.com/GoogleContainerTools/kaniko/pull/376)
* Add a bit more context to layer offset failures [#264](https://github.com/GoogleContainerTools/kaniko/pull/264)

## Bug Fixes
* Whitelist /busybox in the debug image [#369](https://github.com/GoogleContainerTools/kaniko/pull/369)
* Check --cache-repo is provided with --cache and --no-push [#374](https://github.com/GoogleContainerTools/kaniko/pull/374)
* Fixes a whitelist issue when untarring files in ADD commands. [#371](https://github.com/GoogleContainerTools/kaniko/pull/371)
* set default HOME env properly [#341](https://github.com/GoogleContainerTools/kaniko/pull/341)
* Review config for cmd/entrypoint after building a stage [#348](https://github.com/GoogleContainerTools/kaniko/pull/348)
* Enable overwriting of links (solves #351) [#360](https://github.com/GoogleContainerTools/kaniko/pull/360)
* Only return stdout when running commands for integration tests [#363](https://github.com/GoogleContainerTools/kaniko/pull/363)
* Whitelist /etc/mtab [#347](https://github.com/GoogleContainerTools/kaniko/pull/347)
* Added a KanikoStage type for each stage of a Dockerfile [#320](https://github.com/GoogleContainerTools/kaniko/pull/320)
* Make sure paths are absolute before matching files to wildcard sources [#330](https://github.com/GoogleContainerTools/kaniko/pull/330)
* Build each kaniko image separately [#324](https://github.com/GoogleContainerTools/kaniko/pull/324)
* support multiple tags when writing to a tarfile [#323](https://github.com/GoogleContainerTools/kaniko/pull/323)
* Snapshot only specific files for COPY [#319](https://github.com/GoogleContainerTools/kaniko/pull/319)
* Remove some constraints from our Gopkg.toml. [#318](https://github.com/GoogleContainerTools/kaniko/pull/318)
* Always snapshot files in COPY and RUN commands [#289](https://github.com/GoogleContainerTools/kaniko/pull/289)
* Refactor command line arguments and the executor [#306](https://github.com/GoogleContainerTools/kaniko/pull/306)
* Fix bug in SaveStage function for multistage builds [#295](https://github.com/GoogleContainerTools/kaniko/pull/295)
* Get absolute path of file before checking whitelist [#293](https://github.com/GoogleContainerTools/kaniko/pull/293)
* Fix support for insecure registry [#169](https://github.com/GoogleContainerTools/kaniko/pull/169)
* ignore sockets when adding to tar [#288](https://github.com/GoogleContainerTools/kaniko/pull/288)
* fix add command bug when adding remote URLs [#277](https://github.com/GoogleContainerTools/kaniko/pull/277)
* Environment variables with multiple '=' are not parsed correctly [#278](https://github.com/GoogleContainerTools/kaniko/pull/278)
* Ensure cmd.SysProcAttr is set before modifying it [#275](https://github.com/GoogleContainerTools/kaniko/pull/275)
* Don't copy same files twice in copy integration tests [#273](https://github.com/GoogleContainerTools/kaniko/pull/273)
* Extract intermediate stages to filesystem [#266](https://github.com/GoogleContainerTools/kaniko/pull/266)
* Fix process group handling. [#271](https://github.com/GoogleContainerTools/kaniko/pull/271)
* Only add whiteout files once [#270](https://github.com/GoogleContainerTools/kaniko/pull/270)
* Fix handling of the volume directive [#334](https://github.com/GoogleContainerTools/kaniko/pull/334)


# v0.3.0 Release - 2018-07-31
## New Features
* Local integration testing [#256](https://github.com/GoogleContainerTools/kaniko/pull/256)
* Add --target flag for multistage builds [#255](https://github.com/GoogleContainerTools/kaniko/pull/255)
* Look for on cluster credentials using k8s chain [#243](https://github.com/GoogleContainerTools/kaniko/pull/243)

## Bug Fixes
* Kill grandchildren spun up by child processes [#247](https://github.com/GoogleContainerTools/kaniko/issues/247)
* Fix bug in copy command [#221](https://github.com/GoogleContainerTools/kaniko/issues/221)
* Multi-stage errors when referencing earlier stages [#233](https://github.com/GoogleContainerTools/kaniko/issues/233)


# v0.2.0 Release - 2018-07-09

## New Features
* Support for adding different source contexts, including Amazon S3 [#195](https://github.com/GoogleContainerTools/kaniko/issues/195)
* Added --reproducible [#205](https://github.com/GoogleContainerTools/kaniko/pull/205) and --single-snapshot [#204](https://github.com/GoogleContainerTools/kaniko/pull/204) flags
* Documented running kaniko in gVisor [#194](https://github.com/GoogleContainerTools/kaniko/pull/194)
* Update go-containerregistry so kaniko works better with Harbor and Gitlab[#227](https://github.com/GoogleContainerTools/kaniko/pull/227)
* Push image to multiple destinations [#184](https://github.com/GoogleContainerTools/kaniko/pull/184)

# v0.1.0 Release - 2018-05-17

## New Features
* The majority of Dockerfile commands are feature complete [#1](https://github.com/GoogleContainerTools/kaniko/issues/1)
* Support for multi-stage Dockerfile builds [#141](https://github.com/GoogleContainerTools/kaniko/pull/141)
* Refactored integration tests [#126](https://github.com/GoogleContainerTools/kaniko/pull/126)
* Added debug image with a busybox shell [#171](https://github.com/GoogleContainerTools/kaniko/pull/1710)
* Added credential helper for Amazon ECR [#167](https://github.com/GoogleContainerTools/kaniko/pull/167)

