# Contributing

Thanks for helping improve xscan. This section is for people changing xscan itself. If you only want to *use* it, start with [Getting started](../getting-started.md).

xscan has four parts you can change independently. Pick the guide for whichever one you're actually changing — each is self-contained for that surface, so you don't need to read the others first.

| Surface | Guide | Needs |
|---|---|---|
| A rule (`rules/`) | [Rules](rules.md) | Just Go + `go test` |
| The CLI (`xscan`, `cmd/xscan/`) | [CLI](cli.md) | Go |
| The Controller (`xscan-controller`, `cmd/xscan-controller/`) | [Controller](controller.md) | Go, podman/Docker, kind, helm, kubectl |
| The web UI (`web/`) | [Web UI](web.md) | Just a browser |

If you're not sure which applies, or you're touching the shared engine itself (the root Go package — rule loading, evaluation, scoring) rather than one binary in particular, start with the rules guide and [Architecture](architecture.md); most cross-cutting changes are easiest to reason about from there.

## What's being worked on

The [xscan kanban](https://github.com/orgs/openchack/projects/2) shows what's planned, in progress and done. Issues labelled [`good first issue`](https://github.com/openchack/xscan/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) are a good place to start. Comment on an issue before you start, so two people don't do the same work.

## Setup

```sh
git clone https://github.com/openchack/xscan.git
cd xscan
```

Each scoped guide above lists exactly what else it needs — most contributions need far less than the full toolchain.

## Test-first for non-trivial changes

Write the failing test or BDD scenario first, confirm it's actually red (fails to compile or fails to pass) for the reason you expect, then implement. This applies to new rule-engine behavior, new CLI flags, and new controller behavior. It doesn't apply to pure plumbing (Dockerfiles, Makefile targets, dependency bumps) where there's no behavior to assert ahead of time.

## BDD vs. plain Go tests

Externally-observable, business-rule-shaped behavior — what a rule flags, how exceptions match/score, what the CLI or the Controller's report API returns for a given input, **what the Controller's exported metrics report for a given state** — belongs in a Gherkin `.feature` file wherever a `features/` + `TestFeatures` godog suite already exists for that component (`internal/engine/`, `cmd/xscan/`, `cmd/xscan-controller/`). Plumbing/infrastructure details — REST-mapper/GVK discovery, real-cluster integration wiring, basic data-structure CRUD, SDK/exporter construction (e.g. *whether* an OTel exporter gets built, not the metric *values* it reports) — stay as plain Go tests.

"Business-rule-shaped" is the product owner's call, not a default to fall back on when a feature looks like infrastructure — metrics, observability, and anything else that reads as plumbing to an engineer can still be something the owner cares about watching as product behavior. When in doubt, ask rather than assume plumbing.

## Core logic lives in one place

The root Go package (the shared engine: rule loading, `Evaluate`, scoring, exceptions matching) is the one home for any feature that's conceptually shared between the CLI and the Controller — rule evaluation, exceptions/acknowledgement, scoring, severity gating, anything either binary needs to decide "is this a violation, does it count, what's the score." The CLI (`cmd/xscan/`) and the Controller (`cmd/xscan-controller/`) are thin wrappers around that engine: the CLI adapts it to a one-shot file scan, the Controller adapts it to a continuous watch + served report. Neither binary may reimplement a piece of that decision-making independently, even in a smaller or differently-shaped way — if you find yourself writing a loop in `cmd/xscan-controller/http.go` that does the same thing a loop in `cmd/xscan/main.go` does (or vice versa), that logic belongs in the root package as an exported function both call, not duplicated in either `main.go`.

This isn't just tidiness: two independent implementations of "does this exception match this violation" or "which violations count toward the score" drift apart silently — one gets a bugfix or a new case the other doesn't, and the CLI and Controller start disagreeing about something a user expects to behave identically in both.

## Working across more than one surface

```sh
make dev-up-all   # or: make dev-up — brings up the CLI + Controller together
make dev-down      # tears both back down (kind cluster stays up for next time)
make check         # fmt, vet, build, test, lint, vulncheck, sast, dogfood — the full local gate
```

See the Controller guide for what these actually do, and for `make dev-up-web` if you want the standalone web UI running alongside.

## Security gates before merge

`make check` is also what CI runs on every pull request, plus a container image vulnerability scan (Trivy) and secret scanning (gitleaks) that aren't practical to run locally in the same way. All of it is required to pass before a merge — see [SECURITY.md](../../SECURITY.md#what-ci-checks-on-every-change) for what each check actually covers and why. Run `make check` before pushing so CI isn't the first place you find out something's wrong.

## Known limitations

[Known limitations](../limitations.md) lists what xscan deliberately doesn't do, and [Dev environment limitations](dev-limitations.md) covers rough edges in the local tooling. Skim both before assuming a behavior is a bug.

## Testing

```sh
go test ./...              # unit + BDD (godog) suite, no cluster required
go tool gotestsum ./...    # same, nicer output
make test-integration      # spins up kind if needed, then runs -tags=integration tests
```

## Releasing

Maintainers: see [Releasing](releasing.md).

## Logo and colours

xscan's logo files are in [`docs/images/`](https://github.com/openchack/xscan/tree/main/docs/images). How to use them, and the colours every openchack site shares, are on the [openchack brand page](https://openchack.com/brand/). New docs styling or images should stick to that palette.
