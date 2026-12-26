# Releasing

Versions are plain [semver](https://semver.org/) git tags: `vX.Y.Z` (e.g. `v0.1.0`). Pushing one triggers [.github/workflows/release.yml](../../.github/workflows/release.yml), which for each image (`xscan`, `xscan-controller`):

1. Builds it from `build/<image>/Dockerfile` for `linux/amd64` and `linux/arm64` (cross-compiled, no emulation) as one multi-arch image.
2. Pushes it to `ghcr.io/openchack/<image>` tagged both `<version>` and `latest`.
3. Generates an SPDX SBOM ([anchore/sbom-action](https://github.com/anchore/sbom-action)) and uploads it as a workflow artifact.
4. Signs the image and attests the SBOM with [cosign](https://github.com/sigstore/cosign), **keyless** — using GitHub Actions' own OIDC token as the signing identity. No key to generate, store, or rotate.

Once both images are published, a second job packages `charts/xscan-controller` with its `version` and `appVersion` set to the release version, pushes it to `oci://ghcr.io/openchack/charts/xscan-controller`, and signs it with cosign the same way. Because `image.tag` defaults to `appVersion`, a chart always installs the controller image from the same release.

```sh
git tag v0.1.0
git push origin v0.1.0
```

A tag with a semver pre-release identifier (e.g. `v0.1.0-alpha.1`) releases
normally but is never tagged `:latest` on the registry — only a plain
`vX.Y.Z` tag is, so an alpha/beta/rc build can never silently become what
`ghcr.io/openchack/<image>:latest` resolves to.

## One-time setup

The workflow needs the repo's default `GITHUB_TOKEN` to have package-write access, which is **not** the default for a repo:

1. Repo **Settings → Actions → General → Workflow permissions** → select "Read and write permissions".

Without this, the image and chart pushes fail with a permissions error.

2. After the **first** release that publishes a new package (the chart's first release included), open it under the organization's **Packages** page, then **Package settings → Change visibility → Public**. GHCR creates new organization packages as private, and users can't pull them anonymously until this is done.

## Verifying a release

```sh
cosign verify ghcr.io/openchack/xscan:0.1.0 \
  --certificate-identity-regexp 'https://github.com/openchack/xscan/.github/workflows/release.yml@.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com

cosign verify-attestation ghcr.io/openchack/xscan:0.1.0 \
  --type spdxjson \
  --certificate-identity-regexp 'https://github.com/openchack/xscan/.github/workflows/release.yml@.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Both should confirm the image was built and signed by this exact workflow, not by anyone with push access to the registry alone.

## Vulnerability scanning

`govulncheck` runs on every PR and push to `main` (see `.github/workflows/ci.yml`), scanning the Go module (including the standard library) for known, *reachable* vulnerabilities — not just "a dependency has a CVE somewhere," but "your code actually calls the vulnerable path." Dependabot ([.github/dependabot.yml](../../.github/dependabot.yml)) opens PRs weekly for outdated Go modules, GitHub Actions, and base images in both Dockerfiles.
