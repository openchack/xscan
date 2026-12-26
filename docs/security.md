# Security

<!-- description: How xscan keeps itself safe to run: read-only CLI and controller, minimal RBAC, signed releases and images, and how to report a vulnerability. -->

xscan is a security tool, so it's built to be safe to run.

## What xscan can access

- **The CLI** reads only the files, directories or standard input you give it, and makes no network connections. The exception is `xscan cluster`: it connects to the API server in your kubeconfig and makes only read-only discovery and `list` requests, for the kinds the loaded rules check. It never creates, changes or deletes anything. `xscan mcp` works the same way: its tools read the YAML the assistant passes in, or list the cluster like `xscan cluster`, and nothing else.
- **The controller** needs only read access (`get`, `list` and `watch`) to the resource kinds that its rules cover, plus ConfigMaps in its own namespace for exceptions. It never creates, changes or deletes anything. See [Permissions](reference/controller.md#permissions).
- **No outbound traffic.** Neither component sends data anywhere unless you set a metrics endpoint for your own OpenTelemetry collector. xscan has no default endpoint and no usage reporting.
- **Minimal images.** Both images contain only their binary: no shell or package manager, running as a non-root user. The controller runs with a read-only root filesystem.

## Verifying a release

Every release image and Helm chart is signed with [cosign](https://github.com/sigstore/cosign) by the project's GitHub Actions release workflow, and carries a signed SBOM (software bill of materials). There are no long-lived signing keys. Verify that an image really came from this repository before you run it:

```sh
cosign verify ghcr.io/openchack/xscan:0.1.0-alpha.6 \
  --certificate-identity-regexp 'https://github.com/openchack/xscan/.github/workflows/release.yml@.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

To check the SBOM attestation:

```sh
cosign verify-attestation ghcr.io/openchack/xscan:0.1.0-alpha.6 \
  --type spdxjson \
  --certificate-identity-regexp 'https://github.com/openchack/xscan/.github/workflows/release.yml@.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Do the same for `ghcr.io/openchack/xscan-controller`.

The Helm chart is signed the same way:

```sh
cosign verify ghcr.io/openchack/charts/xscan-controller:0.1.0-alpha.6 \
  --certificate-identity-regexp 'https://github.com/openchack/xscan/.github/workflows/release.yml@.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

### CLI downloads

From v0.1.0-alpha.6, the archives and `.deb`/`.rpm` packages on the [releases page](https://github.com/openchack/xscan/releases) come with two extra files. The checksums file is signed with cosign: `xscan_<version>_checksums.txt.sigstore.json` is its signature bundle. Check the signature, then check your download against the checksums:

```sh
cosign verify-blob xscan_0.1.0-alpha.6_checksums.txt \
  --bundle xscan_0.1.0-alpha.6_checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/openchack/xscan/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c xscan_0.1.0-alpha.6_checksums.txt
```

`xscan.intoto.jsonl` is [SLSA](https://slsa.dev) build provenance: a signed record of the workflow, commit and tag that built each file. Check it with [slsa-verifier](https://github.com/slsa-framework/slsa-verifier):

```sh
slsa-verifier verify-artifact xscan_0.1.0-alpha.6_linux_amd64.tar.gz \
  --provenance-path xscan.intoto.jsonl \
  --source-uri github.com/openchack/xscan \
  --source-tag v0.1.0-alpha.6
```

Pre-release versions, such as `-alpha` builds, are never tagged `latest`.

## Reporting a vulnerability

Please don't open a public issue. Follow the private reporting process in [SECURITY.md](../SECURITY.md).
