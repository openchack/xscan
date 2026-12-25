# Security Policy

xscan is itself a security tool, so vulnerabilities in it get taken seriously.

## Reporting a vulnerability

Please **do not** open a public GitHub issue for a security vulnerability. Instead, use GitHub's private vulnerability reporting:

1. Go to the [Security tab](../../security) of this repository.
2. Click **Report a vulnerability**.

This opens a private disclosure thread with maintainers only, until a fix is ready.

*(One-time repo setup, for maintainers: **Settings → Security → Private vulnerability reporting** must be enabled for the link above to work.)*

If you'd rather not use GitHub's flow, open a regular issue asking a maintainer to reach out, without including any exploit details in the issue itself.

## Supported versions

This project is pre-1.0 and evolving quickly. Fixes land against `main` and the latest tagged release; there's no long-term-support branch yet.

## Scope

In scope: the `xscan` CLI, the `xscan-controller` binary and its RBAC/Helm chart, the rule engine, and the published container images and their signatures/SBOMs (see [docs/releasing.md](docs/releasing.md)).

Also worth reporting: a rule under `rules/` that's *wrong* in a way that could mask a real security issue (a false negative) — that's a security bug in this tool even though it's not a traditional vulnerability.

## What CI checks on every change

Every pull request and push to `main` runs, in addition to the test suite:

- **`govulncheck`** — known vulnerabilities in dependencies, reachable from this project's own code.
- **`gosec`** (`make sast`) — static analysis for common Go security issues (command/path injection, weak permissions, unhandled error returns on writes, missing HTTP server timeouts, etc.). Pinned via `go run .../gosec@<version>` in the `Makefile` rather than a `go.mod` tool dependency — see the comment above `GOSEC_VERSION` in the `Makefile` for why.
- **Container image scan** (Trivy) — CRITICAL/HIGH vulnerabilities in the built `xscan` and `xscan-controller` images, fails the build on anything without an available fix.
- **Secret scanning** (gitleaks) — catches committed credentials/API keys/tokens.
- **Dogfooding** (`make dogfood`) — the project's own Helm chart, rendered via `helm template`, is scanned by `xscan` itself using the project's own rule set. The chart must pass its own tool's checks.
- **OpenSSF Scorecard** ([.github/workflows/scorecard.yml](.github/workflows/scorecard.yml)) — runs weekly (and on branch-protection changes), scoring the repo's overall supply-chain security posture (branch protection, pinned dependencies, SAST/fuzzing presence, etc.). Results publish to [scorecard.dev](https://scorecard.dev/viewer/?uri=github.com/openchack/xscan) and the badge in [README.md](README.md).

None of these replace human review for logic bugs or design issues — they catch the mechanical stuff so reviewers can focus on the rest.
