# Web UI

A single static page (`web/index.html`, no build step, no framework) that reads from an `xscan-controller`'s `/violations` report API and lets you filter by namespace, rule, and severity.

**[Live demo](https://xscan.openchack.com/demo/?demo=1)** — the same page, loaded with example violations instead of a live controller, so you can see what the report looks like without deploying anything.

Full usage doc (how it's normally served, the standalone-dev connect flow, why there's no framework): [web/README.md](../../../web/README.md).

## Where to go next

- **Contributing to the web UI**: [CONTRIBUTING.md](CONTRIBUTING.md)
- **The API it consumes**: [docs/components/controller/README.md](../controller/README.md)
