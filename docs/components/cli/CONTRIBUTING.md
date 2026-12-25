# Contributing to the CLI (xscan)

The `xscan` binary (`cmd/xscan/`) is a light, one-shot CLI for git pipelines and ArgoCD pre-deploy hooks — scans files, prints a report, exits non-zero to block a merge.

## Setup

```sh
git clone <repo>
cd xscan
go build ./...
```

podman/Docker is only needed if you're touching `build/xscan/Dockerfile` (see "Building the image" below) — not for working on the CLI's Go code itself.

## Running it

```sh
go run ./cmd/xscan path/to/manifests/
```

Or build the binary directly:

```sh
make dev-up-cli   # builds ./bin/xscan
./bin/xscan rules/
```

Full flag/exit-code reference: [README.md](README.md).

## Testing

```sh
go test ./cmd/xscan/...   # just the CLI
go test ./...             # everything, including the shared engine it calls into
```

Write the failing test first for any non-trivial change (new flag, new gating behavior), confirm it's red for the reason you expect, then implement.

## An invariant to preserve

`cmd/xscan` has **zero Kubernetes client dependencies** — that's deliberate, and it's what keeps the CLI's image genuinely light (see [docs/architecture.md](../../architecture.md)). Don't import anything from `cmd/xscan-controller` or pull in `controller-runtime`/`client-go` here, even transitively; if a change seems to need that, it likely belongs in the Controller instead.

## Building the image

```sh
podman build -f build/xscan/Dockerfile -t xscan:dev .
```

Plain Dockerfile, no BuildKit-only syntax — `docker build` works identically.
