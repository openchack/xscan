# Deploy to Cluster

<!-- description: Run the xscan controller in your cluster to keep checking live Crossplane and Kubernetes resources for misconfigurations, with a dashboard and metrics. -->

Scanning in CI only covers what goes through Git. The xscan controller runs inside your cluster and keeps checking what is **actually running**, including:

- resources that Crossplane Compositions create, which never appear in Git;
- changes made directly with `kubectl edit` or `kubectl apply`;
- workloads deployed by tools or teams that skip your pipeline.

It uses the same rules as the CLI, so a finding means the same thing in both places.

## What the controller does

- **Watches** every kind of resource that a rule applies to, and re-checks each one whenever it changes.
- **Serves a dashboard** you can filter by namespace, rule and severity. [See the live demo](https://xscan.openchack.com/demo/?demo=1).
- **Serves the same report as JSON** at `/violations`, for scripts and other tools.
- **Optionally exports metrics** to your own OpenTelemetry collector, so you can graph and alert on the score.

It never changes or blocks anything. It needs only read access (`get`, `list` and `watch`) to the cluster, and it never sends data anywhere unless you set up metrics.

## Install with Helm

You'll need `kubectl` access to the cluster and [Helm](https://helm.sh/) 3.

```sh
helm install xscan oci://ghcr.io/openchack/charts/xscan-controller \
  --version 0.1.0-alpha.4 \
  --namespace xscan --create-namespace
```

The chart is published to GitHub's container registry and installs the controller image of the same version. The image runs on both `amd64` and `arm64` nodes. See [Security](../security.md#verifying-a-release) to verify the chart's signature before installing.

Check that it's running:

```sh
kubectl -n xscan get pods
kubectl -n xscan logs deploy/xscan-xscan-controller
```

When it starts, the controller finds out which resource kinds your cluster has and watches only the ones a rule applies to. If your cluster has none of them at all, it stops with an error rather than running and doing nothing.

## Open the dashboard

The chart creates an internal (`ClusterIP`) Service. To view the dashboard from your machine:

```sh
kubectl -n xscan port-forward svc/xscan-xscan-controller 8082:8082
```

Then open <http://localhost:8082/>. The page refreshes every 10 seconds. The raw report is at <http://localhost:8082/violations>.

To try it, create something insecure and watch it appear:

```sh
kubectl run demo --image=nginx:latest
```

Delete the Pod and the finding disappears on the next refresh.

**Before you expose the dashboard more widely, note that it has no login.** Anyone who can reach the Service can read every finding. Keep it inside the cluster network, or put it behind your own authenticating proxy or ingress. The chart doesn't include an Ingress.

## Choose what to watch

By default, the controller watches every namespace. Narrow it with Helm values:

| Value | Example | Effect |
|---|---|---|
| `namespaceRegex` | `"^(prod\|staging)-"` | Only namespaces whose **name** matches. |
| `namespaceLabelSelector` | `"team=platform,env!=dev"` | Only namespaces whose **labels** match. |
| `apiGroupRegex` | `"\\.aws\\."` | Only resource kinds from matching API groups. For example, only AWS resources. |

```sh
helm upgrade xscan oci://ghcr.io/openchack/charts/xscan-controller --version 0.1.0-alpha.4 \
  -n xscan --reuse-values --set namespaceLabelSelector="team=platform"
```

If you set both namespace filters, a namespace must match both.

## Accepted risks

Teams can mark a finding as accepted by applying a labelled ConfigMap in the `xscan` namespace. No Helm change is needed. The finding stays visible in the dashboard, marked as acknowledged, but no longer lowers the score. See [Accepting risk with exceptions](exceptions.md).

## Metrics and alerting

Metrics are **off by default**. To turn them on, point the controller at an OpenTelemetry collector that you run:

```sh
helm upgrade xscan oci://ghcr.io/openchack/charts/xscan-controller --version 0.1.0-alpha.4 \
  -n xscan --reuse-values --set otel.endpoint=otel-collector.observability:4318
```

The controller then exports the current score, finding counts by severity, and exception counts every 30 seconds. With these you can graph security posture over time, or alert when the score drops or a `critical` finding appears. The full metric list is in the [Controller reference](../reference/controller.md#metrics).

## Good to know

- **Run a single replica.** Each replica keeps its own report in memory, so more than one gives inconsistent results.
- **Findings are not kept as history.** A fixed problem simply disappears from the report. Export metrics if you need trends over time.
- **Restart after installing new CRDs.** The controller decides what to watch when it starts, so restart it after installing a Crossplane provider that it should cover.

More detail is on [Known limitations](../limitations.md).
