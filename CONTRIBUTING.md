# Contributing to xscan

Thanks for your interest! The contributing guide lives with the rest of the documentation:

- **On the docs site:** <https://xscan.openchack.com/contributing/>
- **In this repository:** [docs/contributing/README.md](docs/contributing/README.md)

It covers setting up a dev environment, adding a rule, working on the CLI, the controller or the web UI, the test-first workflow, and the checks CI runs before a merge.

## Where things live

- `cmd/xscan/` is the CLI, and `cmd/xscan-controller/` is the Controller. Each `main` package holds its own wiring.
- `internal/engine/` is the engine both binaries share: loading rules, evaluating them, scoring and exceptions.
- `internal/fieldpath/` resolves a rule's dot paths, and `internal/secrets/` finds values that look like credentials. Neither knows about rules.
- `internal/discover/` maps the kinds the rules select to the resources a cluster serves.
- `rules/` holds one YAML file per rule, and `schemas/` holds the JSON Schema they must match.
- `web/` is the Controller's report page.
- `embed.go` is the root's only Go source file. It embeds `rules/`, `schemas/` and `web/` into the binaries, and it sits at the root because `go:embed` can't reach parent directories.
- `features/` holds the Gherkin scenarios for the engine and the rules. The CLI and the Controller keep theirs in their own `features/` folders.
- `charts/` is the Helm chart and `build/` holds the Dockerfiles.
- `docs/` holds the docs pages, and `site/` builds them into the docs site with Hugo.
- `hack/` holds maintainer tools: the docs generator, the demos, the badges and the CRD check.

[Architecture](docs/contributing/architecture.md) explains how the parts fit together.
