# CLI

The `xscan` binary (`cmd/xscan/`) is a light, one-shot CLI for git pipelines and ArgoCD pre-deploy hooks — scans files or a live cluster, prints a report, exits non-zero to block a merge. Each mode (`files`, `cluster`, `mcp`, `rules`) has its own `flag.FlagSet`; the flags `files` and `cluster` share are registered once, in `addScanFlags` (`flags.go`), so the two can't drift apart.

## Setup

```sh
git clone <repo>
cd xscan
go build ./...
```

podman/Docker is only needed if you're touching `build/xscan/Dockerfile` (see "Building the image" below) — not for working on the CLI's Go code itself.

## Running it

```sh
go run ./cmd/xscan files path/to/manifests/
```

Or build the binary directly:

```sh
make dev-up-cli   # builds ./bin/xscan
./bin/xscan rules
./bin/xscan files charts/
```

Full flag/exit-code reference: [CLI reference](../reference/cli.md).

## Testing

```sh
go test ./cmd/xscan/...   # just the CLI
go test ./...             # everything, including the shared engine it calls into
```

Write the failing test first for any non-trivial change (new flag, new gating behavior), confirm it's red for the reason you expect, then implement.

## An invariant to preserve

`cmd/xscan` stays out of the controller's world: don't import anything from `cmd/xscan-controller` or pull in `controller-runtime`, even transitively. `xscan cluster` does use `client-go`, but only discovery and the dynamic client, for one-shot lists; there are no informers, caches or watches. If a change seems to need those, it likely belongs in the Controller instead (see [architecture](architecture.md)).

## Building the image

```sh
podman build -f build/xscan/Dockerfile -t xscan:dev .
```

Plain Dockerfile, no BuildKit-only syntax — `docker build` works identically.
