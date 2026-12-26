# Controller

`xscan-controller` (`cmd/xscan-controller/`) is a continuous, in-cluster controller — watches live objects via the Kubernetes API and serves both a JSON report API and the web report viewer, from the same endpoint. Working on it needs the full local-cluster toolchain, unlike the CLI or a plain rule contribution.

## Setup

Prerequisites: Go 1.24+, [podman](https://podman.io/) or Docker, [kind](https://kind.sigs.k8s.io/), [helm](https://helm.sh/), `kubectl`.

```sh
git clone <repo>
cd xscan
go build ./...
```

## Running it locally

```sh
make dev-up-controller
```

Build-image → load-into-kind → helm-install, creating the `xscan-dev` kind cluster first if needed. Safe to re-run after a code change — upgrades the existing release rather than erroring. Finishes by starting a **background** port-forward, so it's immediately usable at `http://localhost:8082/` (`/violations` JSON and the report viewer, same origin, no configuration needed).

```sh
make port-forward-stop   # stop the background port-forward without tearing anything else down
make port-forward        # foreground alternative, e.g. to watch its output while debugging
```

Create something noncompliant to see it show up:

```sh
kubectl create namespace smoke-test
kubectl run nginx --image=nginx:latest --namespace=smoke-test --restart=Never
```

When you're done:

```sh
make dev-down    # stops the background port-forward and removes the xscan Helm release; the kind cluster stays up for next time
make kind-down   # tears down the whole kind cluster too, if you want a clean slate
```

## Hot-reload dev loop (Tilt)

`make dev-up-controller` rebuilds the image, reloads it into kind, and does a Helm upgrade on every change — correct, but tens of seconds per iteration, since it's the same path a real deploy uses. For active iteration, `make tilt-up` is a much faster inner loop: edit a `.go` file, save, and the change is running in the pod in ~1-2s — cross-compiled on the host, synced straight into the container, process restarted in place, no image rebuild, no `kind load`, no `helm upgrade`.

This also covers editing rules under `rules/`: they're `go:embed`'d into the binary at compile time (see `embed.go`), not read from a live path, so a rule edit triggers the exact same recompile/sync/restart cycle as a Go source edit — no separate reload mechanism needed.

One-time setup: `brew install tilt-dev/tap/tilt`.

```sh
make tilt-up     # foreground — Tilt's own live-updating terminal UI, also browsable at http://localhost:10350
                  # reachable at http://localhost:8082/ once the controller resource goes green, same as dev-up-controller
make tilt-down   # tear down the Tilt-managed release (Ctrl-C the tilt-up terminal first)
```

This deploys via the same Helm chart as `dev-up-controller`, just under a different release name (`xscan-tilt`, vs. `xscan`) and a dev-only `build/xscan-controller/Dockerfile.dev` (see `Tiltfile`) — so the two flows don't collide and either can be running independently. The production `build/xscan-controller/Dockerfile` and the chart's defaults are untouched; Tilt overrides `readOnlyRootFilesystem` to `false` only for its own release, since live_update writes the rebuilt binary directly into the running container's filesystem.

This machine has no `docker` CLI, only podman — `tilt-up`/`tilt-down` already handle what that needs (pointing `DOCKER_HOST` at the podman machine's socket, and a `hack/podman-shim/docker` on `PATH` working around a [known kind+podman bug](https://github.com/kubernetes-sigs/kind/issues/2760) where kind's podman provider still shells out to a binary literally named `docker`). No manual steps needed unless you're running `tilt` directly instead of through `make`.

## Integration tests

```sh
make kind-up                                          # creates a local kind cluster (xscan-dev)
go test -tags=integration ./cmd/xscan-controller/...  # or: make test-integration
make kind-down                                        # tear it down when you're done
```

These are guarded to refuse running against anything whose kubectl context doesn't start with `kind-`, so a stray run can't accidentally mutate a real cluster.

Unit + BDD tests (no cluster needed): `go test ./...`.

Write the failing test/integration-test first for any non-trivial change, confirm it's red for the reason you expect, then implement.

## A trap worth knowing: RBAC must stay in sync with rules

The Helm chart's `ClusterRole` (`charts/xscan-controller/templates/clusterrole.yaml`) is statically scoped to exactly the kinds the built-in rules target. If a rule is added for a kind the chart doesn't already grant `get/list/watch` on, the Controller **skips that kind** (checked up front with a `SelfSubjectAccessReview`, see `access.go`) and reports the rule in `/violations`' `ruleErrors` rather than failing loudly. Adding a built-in rule for a genuinely new kind means updating `clusterrole.yaml` too. Users' custom rules get extra kinds through the `rules.extraWatchPermissions` value instead.

## Building the image

```sh
podman build -f build/xscan-controller/Dockerfile -t xscan-controller:dev .
```

Plain Dockerfile, no BuildKit-only syntax — `docker build` works identically. To run a locally built image against kind by hand (rather than `make dev-up-controller`):

```sh
podman save xscan-controller:dev -o /tmp/xscan-controller.tar
kind load image-archive /tmp/xscan-controller.tar --name xscan-dev
# (with Docker instead: `kind load docker-image xscan-controller:dev --name xscan-dev`, no save/load needed)
# The chart defaults to the published ghcr.io image; point it at the local
# build instead (podman tags local images as localhost/<name>):
helm install xscan charts/xscan-controller \
  --set image.repository=localhost/xscan-controller --set image.tag=dev
```

See [architecture](architecture.md) for how the Controller's internals fit together (startup, per-event reconcile, report API), and [the Controller reference](../reference/controller.md) for the full flag reference.
