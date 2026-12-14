# SBOM

`--sbom` generates a software bill of materials from the final image inside the executor and attaches it to the pushed image. The scanner runs before the image is pushed, so the SBOM always describes exactly what was built.

SBOM generation is only available in the `executor:alpine-ci` image, which bundles the [Syft](https://github.com/anchore/syft) scanner. Every other executor image rejects `--sbom` with:

```
--sbom is only supported in the executor:alpine-ci image, which bundles the Syft scanner
```

`executor:alpine-ci` is published for `linux/amd64`, `linux/arm64`, `linux/s390x`, `linux/ppc64le` and `linux/riscv64`.

```bash
docker run --rm \
  -v "$PWD":/workspace \
  ghcr.io/osscontainertools/kaniko:alpine-ci \
  --context=/workspace \
  --dockerfile=/workspace/Dockerfile \
  --destination=registry.example.com/app:v1 \
  --sbom
```

The tag then points at an OCI index holding the image manifest and one attestation manifest, the layout `docker buildx` and Docker Scout read. Use `--digest-file` to keep the image digest and `--index-file` to save the index.

## Formats

`--sbom-format` selects the document Syft produces. It defaults to `spdx-json`.

| `--sbom-format` | document | in-toto predicate type |
| --- | --- | --- |
| `spdx-json` | [SPDX 2.3 JSON](https://spdx.github.io/spdx-spec/v2.3/) | `https://spdx.dev/Document` |
| `cyclonedx-json` | [CycloneDX JSON](https://cyclonedx.org/specification/overview/) | `https://cyclonedx.org/bom` |

Each document is wrapped in an [in-toto v1 statement](https://github.com/in-toto/attestation/blob/main/spec/v1/statement.md) whose subject is the image manifest. The attestation manifest holds one layer per statement and annotates every layer with its `in-toto.io/predicate-type`, so `--provenance` and `--sbom` can share one index.

## Inspecting the SBOM

Docker Scout reads the attestation directly:

```bash
docker scout sbom registry.example.com/app:v1
```

The image files keep the layer they came from, as a BuildKit SBOM does. Syft reports that attribution in the SPDX file `comment` and in the CycloneDX `syft:location:0:layerID` property.

## Saving the document

`--sbom-file` writes the raw SBOM document to a path in the executor container, in addition to attaching it to the image:

```bash
--sbom --sbom-file=/workspace/attestations/sbom.spdx.json
```

The file holds the scanner document, not the in-toto wrapper. Without `--reproducible` it is exactly what Syft produced.

## Reproducible builds

With `--reproducible`, kaniko rewrites the fields that change between identical builds before attaching and saving the SBOM:

| format | fields |
| --- | --- |
| `spdx-json` | `creationInfo.created` is `1970-01-01T00:00:00Z` and `documentNamespace` is derived from the image digest |
| `cyclonedx-json` | `metadata.timestamp` is `1970-01-01T00:00:00Z` and `serialNumber` is a UUID derived from the image digest |

The rest of the document still comes from the scanner, so identical images produce identical SBOMs as long as Syft catalogs them identically.

## Scope and limitations

- Only the final image is scanned. Kaniko does not attach SBOMs for the build context or for intermediate stages.
- `--sbom-file` requires `--sbom`. `--sbom-format` requires `--sbom` and accepts only `spdx-json` and `cyclonedx-json`.
- There is no `--sbom-generator` or `--sbom-opt`; the scanner is bundled with the executor.
- Scanning writes the image to a temporary OCI layout, so the executor needs free disk roughly the size of the image while the SBOM is generated.
- With `--no-push` the attestation is only stored in the `--oci-layout-path`; a Docker tarball cannot hold it.
