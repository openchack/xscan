# xscan report viewer

A single static page (`index.html`, no build step, no dependencies) that reads from an `xscan-controller`'s `/violations` report API and lets you filter by namespace, rule, and severity.

**[Live demo](https://xscan.openchack.com/demo/?demo=1)** — this exact page, loaded with example violations (`demo-violations.json`) instead of a live controller.

## Normal case: served by the controller itself

`xscan-controller` embeds this page (`go:embed`) and serves it at `/`, on the same HTTP server as `/violations`. Same origin means the page's default fetch needs **no configuration at all** — just reach the controller and it works:

```sh
kubectl port-forward svc/xscan-xscan-controller 8082:8082
open http://localhost:8082/
```

(Or `make dev-up-controller` + `make port-forward` from [CONTRIBUTING.md](../CONTRIBUTING.md), which does the same thing against a local kind cluster.)

## Standalone, for frontend-only dev

You can also serve `index.html` on its own — e.g. to iterate on the page without rebuilding the Go binary each time:

```sh
make dev-up-web   # or by hand: cd web && python3 -m http.server 8000
```

Since it's now on a different origin than the controller, its default same-origin fetch will fail with a clear error. Enter the controller's URL (e.g. `http://localhost:8082` from a port-forward) in the field at the top and click **Connect** — that's stored in `localStorage` so you don't need to re-enter it every time you reload.

## Why no framework/build step

The controller's `/violations` endpoint already returns exactly the shape this page needs — there's no client-side state complex enough to justify a framework, and keeping it a single dependency-free file means it can be embedded directly into the Go binary (`webui.go` at the repo root) with zero build tooling.
