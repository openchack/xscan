# Controller

A continuous, in-cluster controller — watches live objects via the Kubernetes API and serves both a JSON report API and the web report viewer, from the same endpoint, with no configuration needed to connect the two.

## Quickstart

```sh
make kind-up                                          # creates a local kind cluster (xscan-dev)
podman build -f build/xscan-controller/Dockerfile -t xscan-controller:dev .
podman save xscan-controller:dev -o /tmp/xscan-controller.tar
kind load image-archive /tmp/xscan-controller.tar --name xscan-dev
helm install xscan charts/xscan-controller
```

Then create something noncompliant (e.g. a Pod with `image: nginx:latest`), `kubectl port-forward svc/xscan-xscan-controller 8082:8082`, and open `http://localhost:8082/` — the same port serves both `/violations` (JSON) and the report viewer.

Or, for local dev: `make dev-up-controller` does all of the above in one step (see [CONTRIBUTING.md](CONTRIBUTING.md)).

```
xscan-controller [flags]
```

Takes no positional arguments — it runs continuously, watching the cluster it's deployed into.

| Flag | Default | Effect |
|---|---|---|
| `-namespace-regex` | `""` (disabled) | Only watch namespaces whose *name* matches this regex. |
| `-namespace-label-selector` | `""` (disabled) | Only watch namespaces whose *Namespace object* matches this label selector (same syntax as `kubectl --selector`, e.g. `"team=platform,env!=prod"`). Requires `get/list/watch` RBAC on `namespaces` — see `charts/xscan-controller/templates/clusterrole.yaml`. |
| `-apigroup-regex` | `""` (disabled) | Only watch resource kinds whose apiGroup matches this regex, narrowing what the loaded rules would otherwise watch. |
| `-exceptions-configmap-selector` | `""` (disabled) | Label selector for ConfigMaps, within `-exceptions-namespace`, to treat as exception/risk-acceptance sources. See [Exceptions](#exceptions) below. |
| `-exceptions-namespace` | `""` | Namespace to watch for exception ConfigMaps. Required if `-exceptions-configmap-selector` is set (fatal error otherwise) — the Helm chart always sets this to its own release namespace. |
| `-exceptions-affect-score` | `false` | If set, an acknowledged violation still counts toward the `/violations` score. Defaults to excluded (still shown in the result list, just doesn't pull the score down). |
| `-report-addr` | `:8082` | Address serving `GET /violations` (JSON) and `GET /` (the embedded [web/](../../../web/) report viewer — same origin as the API, so it connects with no configuration). |
| `-health-addr` | `:8081` | Address serving `/healthz` and `/readyz`. |
| `-otel-endpoint` | `""` (disabled) | OTLP/HTTP Collector endpoint (host:port, no scheme) to export metrics to, e.g. `otel-collector:4318`. Empty disables metrics entirely. See [Observability](#observability) below. |
| `-otel-export-interval` | `30s` | How often to collect and export metrics to `-otel-endpoint`. Has no effect if `-otel-endpoint` is empty. |

`-namespace-regex` and `-namespace-label-selector` are independent filters (both must pass if both are set). `-apigroup-regex` filters which *kinds* are watched at all — it doesn't affect namespace filtering.

If, after applying `-apigroup-regex` and resolving each candidate kind against the cluster's API discovery, there is nothing left to watch (e.g. no matching CRDs are installed), the controller exits with a fatal error rather than starting up and silently doing nothing.

See the [Helm chart](../../../charts/xscan-controller/) for how these map to `values.yaml` (`namespaceRegex`, `namespaceLabelSelector`, `apiGroupRegex`, `exceptions.configMapSelector`, `exceptions.affectScore`, `otel.endpoint`, `otel.exportInterval`).

## Exceptions

Some violations are accepted risks (reviewed and signed off) rather than bugs to fix. Rather than a new CRD or database, the Controller reads any number of ConfigMaps — in its own release namespace, matching `-exceptions-configmap-selector` — and merges their contents into one list of exceptions, checked against every violation at `/violations` read time.

A ConfigMap can have any number of data keys; each key's value is parsed independently as:

```yaml
exceptions:
  - ruleId: kubernetes/ClusterRole/no-wildcard-verbs
    namespace: kube-system
    name: "system:kubelet-api-admin"
    reason: "Built-in cluster role; accepted by platform team."
    link: https://wiki.example.com/risk-acceptances/RA-123
    acknowledgedBy: platform-team
    expires: "2027-06-30"
```

- `ruleId` is required. Any field — `ruleId`, `namespace`, or `name` — can be the literal `"*"` (or `namespace`/`name` simply omitted) to mean "any", so an exception can be scoped as narrowly as one resource or as broadly as every resource a rule fires on.
- `expires` is optional. Once past that date (inclusive — it still applies through the end of the day), the exception stops applying and the violation reverts to unacknowledged automatically, with no manual cleanup needed.
- A matching violation gets `acknowledged: true`, `ackReason`, and `ackLink` added to it in the `/violations` JSON and the web UI — it isn't hidden, just marked (and, by default, excluded from the score; see `-exceptions-affect-score`).

Because the controller only watches ConfigMaps in its own namespace, a team that wants to add exceptions applies their own ConfigMap there (any name, as long as it carries the selector's label) rather than needing a Helm upgrade — the default selector (`xscan.openchack.com/exceptions=true`) means just applying and labeling a ConfigMap is enough:

```sh
kubectl create configmap my-team-exceptions \
  -n <controller-release-namespace> \
  --from-file=exceptions.yaml

kubectl label configmap my-team-exceptions \
  -n <controller-release-namespace> \
  xscan.openchack.com/exceptions=true
```

Multiple ConfigMaps (from different teams) merge together; deleting one only removes the exceptions it contributed.

## Observability

Metrics are **disabled by default**, with zero network activity and zero background goroutines, unless `-otel-endpoint` is explicitly set. This is deliberate: xscan is a security tool, and it must never dial out on its own — unlike the OpenTelemetry Go SDK's own default behavior (which, left unconfigured, assumes a Collector at `localhost:4318` and tries to export there anyway), xscan has no default endpoint of its own. Point `-otel-endpoint` at an OTLP/HTTP Collector **you run** — xscan never has a default endpoint and never sends data anywhere on its own; this is for *your* observability stack, not a project-run endpoint.

Set `-otel-endpoint` (host:port, no scheme — e.g. `otel-collector:4318`) to enable export; `-otel-export-interval` (default `30s`) controls how often metrics are collected and pushed. Export uses OTLP/HTTP in plaintext (`WithInsecure`) — there's currently no flag to opt into TLS; that's a documented gap, not an oversight (see `cmd/xscan-controller/otel.go`).

The CLI (`xscan`) does not export metrics — see [docs/limitations.md](../../limitations.md).

Five gauges are reported, all recomputed fresh on every collection (never cached):

| Metric | Type | Attributes | Meaning |
|---|---|---|---|
| `xscan.score` | gauge (int64) | none | The current `/violations` report score (0-100). |
| `xscan.violations` | gauge (int64) | `severity` | Count of all current violations of that severity, regardless of acknowledgment. One data point per distinct severity present. |
| `xscan.violations.acknowledged` | gauge (int64) | `severity` | Same shape as `xscan.violations`, but counting only violations that are currently acknowledged (exception-matched). |
| `xscan.exceptions` | gauge (int64) | none | Number of currently-loaded exceptions, merged across every exceptions ConfigMap (0 if the exceptions feature is disabled). |
| `xscan.watched_objects` | gauge (int64) | none | Number of currently-watched objects with at least one violation. |

## Where to go next

- **Contributing to the Controller** (local dev loop, Tilt hot-reload, integration tests): [CONTRIBUTING.md](CONTRIBUTING.md)
- **How it fits together internally** (startup, per-event reconcile, report API): [docs/architecture.md](../../architecture.md)
- **Known limitations** (single-replica only, no leader election, no admission enforcement): [docs/limitations.md](../../limitations.md)
