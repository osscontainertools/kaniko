# Custom root certificates

kaniko loads its trusted root certificates once at process startup using Go's `crypto/x509` system cert pool. The official images ship a default CA bundle at `/kaniko/ssl/certs/ca-certificates.crt` and set `SSL_CERT_DIR=/kaniko/ssl/certs`.

You can add or replace trusted root CAs for each new kaniko run with volume mounts and environment variables, without rebuilding the kaniko image. Because the system cert pool is built once at startup, changing these root certificates does not affect an already-running kaniko process.

## Adding root certificates

Adding certificates keeps the bundled default CAs and trusts your additional CAs for every TLS connection kaniko makes: registries, HTTPS and `git://` build contexts, `ADD https://...`, remote Dockerfiles, cloud storage contexts and OTLP telemetry collectors.

### Mount PEM files into `/kaniko/ssl/certs/`

Go reads every PEM-encoded certificate file in `SSL_CERT_DIR`, so mounting extra files alongside `ca-certificates.crt` appends them to the trust store.

With Docker:

```shell
docker run --rm \
  -v "$PWD":/workspace:ro \
  -v /path/to/my-ca.crt:/kaniko/ssl/certs/my-ca.crt:ro \
  ghcr.io/osscontainertools/kaniko:latest \
  --dockerfile=Dockerfile \
  --context=dir:///workspace \
  --destination=registry.example.com/org/app:latest
```

With Kubernetes, use `subPath` so the mount adds a file without hiding the existing `ca-certificates.crt`:

```yaml
volumeMounts:
  - name: custom-ca
    mountPath: /kaniko/ssl/certs/my-ca.crt
    subPath: my-ca.crt
    readOnly: true
volumes:
  - name: custom-ca
    configMap:
      name: custom-ca
```

### Use `SSL_CERT_DIR` or `SSL_CERT_FILE`

If you cannot mount files into `/kaniko/ssl/certs/` (for example, when relocating `/kaniko` with `KANIKO_DIR` or `--kaniko-dir`, see [Bootstrapping kaniko](bootstrapping.md)), mount your certificates outside `/kaniko` and point Go at them.

To add a directory of certificates, pass a colon-separated `SSL_CERT_DIR`:

```shell
docker run --rm \
  -v "$PWD":/workspace:ro \
  -v /path/to/extra-certs:/certs:ro \
  -e SSL_CERT_DIR=/kaniko/ssl/certs:/certs \
  ghcr.io/osscontainertools/kaniko:latest \
  --dockerfile=Dockerfile \
  --context=dir:///workspace \
  --destination=registry.example.com/org/app:latest
```

To add a single CA bundle file, set `SSL_CERT_FILE`. Go loads `SSL_CERT_FILE` in addition to `SSL_CERT_DIR`:

```shell
docker run --rm \
  -v "$PWD":/workspace:ro \
  -v /path/to/my-ca.crt:/certs/my-ca.crt:ro \
  -e SSL_CERT_FILE=/certs/my-ca.crt \
  ghcr.io/osscontainertools/kaniko:latest \
  --dockerfile=Dockerfile \
  --context=dir:///workspace \
  --destination=registry.example.com/org/app:latest
```

## Replacing root certificates

Replacing certificates removes the bundled default CAs so kaniko trusts only the certificates you supply.

Set both `SSL_CERT_FILE` and `SSL_CERT_DIR` on every image, otherwise a credential helper can still trust the CA file of the image you are building.

### Scratch-based images (`latest`, `debug`, `bootstrap`, `slim`, `slim-fips`, `warmer`)

These images do not contain `/etc/ssl/certs`, so `/kaniko/ssl/certs/` is the only default certificate source.

Either mount a directory or Kubernetes `ConfigMap` directly over `/kaniko/ssl/certs/` to shadow the image's `ca-certificates.crt`:

```yaml
volumeMounts:
  - name: ca-bundle
    mountPath: /kaniko/ssl/certs
    readOnly: true
volumes:
  - name: ca-bundle
    configMap:
      name: ca-bundle
```

Or mount your certificates elsewhere and override `SSL_CERT_DIR`:

```shell
docker run --rm \
  -v "$PWD":/workspace:ro \
  -v /path/to/certs:/certs:ro \
  -e SSL_CERT_DIR=/certs \
  ghcr.io/osscontainertools/kaniko:latest \
  --dockerfile=Dockerfile \
  --context=dir:///workspace \
  --destination=registry.example.com/org/app:latest
```

### Alpine image (`alpine`)

Unlike the scratch-based images, `alpine` also installs `/etc/ssl/certs/ca-certificates.crt` via `apk add ca-certificates`. Because Go loads both its default system file (`/etc/ssl/certs/ca-certificates.crt`) and `SSL_CERT_DIR` at process startup (before `KANIKO_PRE_CLEANUP` runs), mounting over `/kaniko/ssl/certs/` alone still trusts Alpine's default CAs.

To replace all root CAs on the `alpine` image, set both `SSL_CERT_FILE` and `SSL_CERT_DIR`:

```shell
docker run --rm \
  -v "$PWD":/workspace:ro \
  -v /path/to/ca-bundle.crt:/certs/ca-bundle.crt:ro \
  -e SSL_CERT_FILE=/certs/ca-bundle.crt \
  -e SSL_CERT_DIR=/nonexistent \
  ghcr.io/osscontainertools/kaniko:alpine \
  --dockerfile=Dockerfile \
  --context=dir:///workspace \
  --destination=registry.example.com/org/app:latest
```

You can also point `SSL_CERT_DIR` at a directory of replacement certificates alongside `SSL_CERT_FILE`.

## Per-registry certificates and mTLS

To trust a CA only for a specific registry rather than globally, pass [`--registry-certificate`](cli.md#flag---registry-certificate):

```shell
--registry-certificate=registry.example.com=/path/to/ca.crt
```

By default ([`FF_KANIKO_SCOPED_REGISTRY_CERTIFICATES`](feature-flags.md#flag-ff_kaniko_scoped_registry_certificates)), each `--registry-certificate` CA is appended to a copy of the system root pool used only for that registry. This flag applies only to registry traffic, not to HTTPS or `git://` build contexts or `ADD https://...`.

For registries requiring mutual TLS (mTLS), pass a client certificate and key with [`--registry-client-cert`](cli.md#flag---registry-client-cert):

```shell
--registry-client-cert=registry.example.com=/path/to/client.crt,/path/to/client.key
```

## Rotating or revoking root certificates

A running kaniko process does not reliably pick up certificate changes.
Start a new run after changing any certificate file, directory or Kubernetes `ConfigMap`.

### Rotating a CA

1. Add the new CA alongside the current CA in the mounted file, directory or `ConfigMap` so both old and new certificates validate during rollout.
2. Start a new kaniko run after the mount is updated (in Kubernetes, start a new Pod or Job once the `ConfigMap` is updated).
3. After all registries and endpoints serve certificates signed by the new CA, remove the old CA from the mount and start a new kaniko run.

### Recovering from a compromised CA

- If the compromised CA is one you added, remove it from the mounted file, directory or `ConfigMap`, cancel any in-flight kaniko runs that loaded it, and start a new run.
- If the compromised CA is in the image's bundled `/kaniko/ssl/certs/ca-certificates.crt`, adding files or using `--registry-certificate` cannot remove it, since both only append to the system cert pool. Switch to [Replacing root certificates](#replacing-root-certificates) with a curated CA bundle that omits the compromised CA (on the `alpine` image, set both `SSL_CERT_FILE` and `SSL_CERT_DIR` so `/etc/ssl/certs/ca-certificates.crt` is also excluded), cancel any in-flight runs, and start a new run.
- Also remove the compromised CA from every file passed with `--registry-certificate`, since these are trusted on top of the root certificates.
  If a file has no certificate left, supply a replacement or drop the flag, otherwise the build fails.

## Scope and isolation

- `/kaniko` is in kaniko's default ignore list, and bind-mounted paths are automatically added to the ignore list at startup, so mounted certificates do not leak into the built image.
- These settings apply only to kaniko's own TLS connections. `RUN` instructions execute with the target image's own environment and `/etc/ssl/certs`. If commands inside `RUN` need a custom CA, supply it within the Dockerfile, for example with `RUN --mount=type=secret` or by installing the CA in the target image.
