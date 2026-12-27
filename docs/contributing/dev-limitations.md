# Dev environment limitations

Known gaps in the local development tooling. For limitations that affect people *using* xscan, see [Known limitations](../limitations.md).

Two engine-level details that matter mostly when adding rules:

- **The Helm chart's RBAC is maintained by hand.** `charts/xscan-controller/templates/clusterrole.yaml` must list every kind a built-in rule targets. A rule for a new kind without a matching RBAC entry is silently skipped by the Controller at startup (a log line, not a crash).
- **One `check` per rule, no boolean combinators.** A field with an insecure default when omitted can only be caught for the explicit wrong value or for the missing field, not both. See `azure/containerservice/KubernetesCluster/cni-networking-required.yaml`.

## Tilt hot-reload dev loop (`Tiltfile`, `make tilt-up`)

- **Host architecture is hardcoded.** The `local_resource` cross-compile step in the `Tiltfile` builds `GOARCH=arm64` unconditionally, matching this dev machine. It would need editing (or deriving dynamically) on an amd64 host.
- **Tailored to Podman on macOS.** The `DOCKER_HOST`/`hack/podman-shim`/`DOCKER_BUILDKIT=0` wiring in the `Makefile`'s `tilt-up`/`tilt-down` targets exists specifically to bridge Tilt (which assumes a Docker daemon) to this machine's Podman setup, including a workaround for a real upstream kind+Podman bug. Untested with an actual Docker daemon or on Linux.
- **Only Go source and `rules/*.yaml` hot-reload.** The `local_resource`'s watched deps are the Go module (`internal/engine` included), `cmd/xscan-controller`, and `rules` — changes to the Helm chart, `values.yaml`, or RBAC require a fresh `tilt up` (or at least a chart re-render) rather than the same sub-2s cycle.
- **Deliberately less hardened than production.** The dev-only image (`build/xscan-controller/Dockerfile.dev`) and its Tilt-managed release run with `readOnlyRootFilesystem: false`, since `live_update` writes the rebuilt binary directly into the running container. This override is scoped to the `xscan-tilt` Helm release only — the production default (`values.yaml`) and `dev-up-controller`'s `xscan` release are unaffected — but it's worth knowing this image is intentionally weaker and never meant to ship.
