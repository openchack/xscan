# Contributing to the web UI (web/)

`web/index.html` is a single static page — no build step, no framework, no dependencies. See [web/README.md](../../../web/README.md) for what it does and how it's normally served (embedded by `xscan-controller`, same origin as `/violations`); this page is about making a change to it.

## Setup

Just the repo — no Go toolchain, no cluster tooling, to edit the page itself:

```sh
git clone <repo>
cd xscan
```

## Running it locally

```sh
make dev-up-web   # or by hand: cd web && python3 -m http.server 8000
```

This serves the page standalone, on a different origin than any controller — so its default same-origin fetch will fail with a clear error, and you'll need to enter a controller's URL in the field at the top (stored in `localStorage`, see `web/README.md`).

To see it against real data, pair it with a running Controller: [make dev-up-controller or make tilt-up](../controller/CONTRIBUTING.md).

## Testing

There's no automated test suite for `web/index.html` itself today — it's plain, dependency-free JS with no test harness wired up. Verify changes manually in a browser:

1. `make dev-up-web`
2. Point it at a live controller (`make dev-up-controller` or `make tilt-up`, per the Controller guide) — or use the standalone connect flow against one already running
3. Create a noncompliant resource (see the Controller guide's smoke-test snippet) and confirm it shows up, filters correctly by namespace/rule/severity, and the page still auto-refreshes as expected

If your change affects `xscan-controller`'s embedding of the page (`webui.go`, at the repo root) rather than the page's own content, that has real Go test coverage (`webui_test.go`) — run `go test ./...`.

Keeping the page dependency-free and buildless is deliberate (see `web/README.md`'s "Why no framework/build step") — don't introduce a bundler or framework without raising that tradeoff first.
