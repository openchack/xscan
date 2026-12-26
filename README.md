# xscan

[![CI](https://github.com/openchack/xscan/actions/workflows/ci.yml/badge.svg)](https://github.com/openchack/xscan/actions/workflows/ci.yml)
[![Release](https://github.com/openchack/xscan/actions/workflows/release.yml/badge.svg)](https://github.com/openchack/xscan/actions/workflows/release.yml)
[![Coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/openchack/xscan/badges/coverage.json)](https://github.com/openchack/xscan/actions/workflows/ci.yml)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/openchack/xscan/badge)](https://scorecard.dev/viewer/?uri=github.com/openchack/xscan)
[![Go Reference](https://pkg.go.dev/badge/github.com/openchack/xscan.svg)](https://pkg.go.dev/github.com/openchack/xscan)
[![golangci-lint](https://img.shields.io/badge/golangci--lint-enabled-brightgreen.svg)](https://github.com/openchack/xscan/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/openchack/xscan?include_prereleases&sort=semver)](https://github.com/openchack/xscan/releases)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

A security scanner for Kubernetes and Crossplane resources — the manifests and managed resources running in (or heading into) your cluster.

xscan ships as two binaries built from one Go module, sharing one rule-evaluation engine:

- **`xscan`** (CLI) — a light, one-shot CLI for git pipelines and ArgoCD pre-deploy hooks. Scans files, prints a report, exits non-zero to block a merge.
- **`xscan-controller`** (Controller) — a continuous, in-cluster controller. Watches live objects via the Kubernetes API and serves both a JSON report API and the [web/](web/) report viewer, from the same endpoint — no configuration needed to connect the two.

Both call the same `Evaluate()` — the Controller is the CLI's scan step wired to a Kubernetes watch instead of a file list. See [docs/architecture.html](docs/architecture.html) (visual) or [docs/architecture.md](docs/architecture.md) (text) for a full runtime trace of both.

## The rules

Findings come from YAML files under [`rules/`](rules/), organized by provider (`rules/<provider>/<kind>/<rule-id>.yaml`, or `rules/<family>/<provider>/<kind>/...` for provider families like AWS). Each rule declares what it matches (`resourceSelectors`: apiGroup/version/kind, with optional `basePath`/`when` guards for wrapper resources), what counts as a violation (`check`: a path + operator + value), and a severity/likelihood pair used for scoring (OWASP-style Risk = Impact × Likelihood). Full field reference: [docs/rule-schema.md](docs/rule-schema.md).

## Quickstart

Requires Go 1.24+.

**CLI — scan files:**

```sh
go run ./cmd/xscan path/to/manifests/
```

Add `--format json` for machine-readable output, `--min-score`/`--fail-on-severity` to control what fails the run, or `--rules-dir` to use a rule set other than the one embedded in the binary. Exit codes (`0`/`1`/`2`) make it a real CI gate, not just a report — see [CI pipeline examples](docs/components/cli/README.md#ci-pipeline-examples) for GitHub Actions/GitLab CI/Jenkins snippets. Full flag reference: [docs/components/cli/README.md](docs/components/cli/README.md) (CLI) and [docs/components/controller/README.md](docs/components/controller/README.md) (Controller).

**Controller — run against a local cluster:**

```sh
make kind-up                                          # creates a local kind cluster (xscan-dev)
podman build -f build/xscan-controller/Dockerfile -t xscan-controller:dev .
podman save xscan-controller:dev -o /tmp/xscan-controller.tar
kind load image-archive /tmp/xscan-controller.tar --name xscan-dev
helm install xscan charts/xscan-controller
```

Then create something noncompliant (e.g. a Pod with `image: nginx:latest`), `kubectl port-forward svc/xscan-xscan-controller 8082:8082`, and open `http://localhost:8082/` — the same port serves both `/violations` (JSON) and the report viewer, which auto-connects with no configuration since it's the same origin.

## Testing

```sh
go test ./...                                    # unit + BDD (godog) suite, no cluster required
go tool gotestsum ./...                           # same, nicer output
make test-integration                             # spins up kind if needed, then runs -tags=integration tests
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the full dev setup and a walkthrough for adding a new rule.

## Status

This is an early-stage, actively developed project. [Todo.md](Todo.md) is the working roadmap — what's done, what's next, and the reasoning behind non-obvious decisions along the way. See [docs/limitations.md](docs/limitations.md) for known gaps and design trade-offs, by component.

## Releasing & security

Versioned images are published to `ghcr.io/openchack/*`, signed keylessly with [cosign](https://github.com/sigstore/cosign), with an SBOM attached — see [docs/releasing.md](docs/releasing.md). To report a vulnerability, see [SECURITY.md](SECURITY.md).

## License

See [LICENSE](LICENSE).
