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
  --version 0.1.0-alpha.7 \
  --namespace xscan --create-namespace
```

The chart is published to GitHub's container registry and installs the controller image of the same version. The image runs on both `amd64` and `arm64` nodes. See [Security](../security.md#verifying-a-release) to verify the chart's signature before installing.

Check that it's running:

```sh
kubectl -n xscan get pods
kubectl -n xscan logs deploy/xscan-xscan-controller
```

When it starts, the controller finds out which resource kinds your cluster has and watches only the ones a rule applies to. It does this again whenever your [custom rules](#custom-rules) change.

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

The namespace filters only narrow namespaced resources. Cluster-scoped ones, such as ClusterRoles or cluster-scoped managed resources, are in no namespace and are always scanned.

```sh
helm upgrade xscan oci://ghcr.io/openchack/charts/xscan-controller --version 0.1.0-alpha.7 \
  -n xscan --reuse-values --set namespaceLabelSelector="team=platform"
```

If you set both namespace filters, a namespace must match both.

## Accepted risks

Teams can mark a finding as accepted by applying a labelled ConfigMap in the `xscan` namespace. No Helm change is needed. The finding stays visible in the dashboard, marked as acknowledged, but no longer lowers the score. See [Accepting risk with exceptions](exceptions.md).

## Custom rules

The controller runs the built-in rules, plus any rules you add in ConfigMaps. A rule in a ConfigMap is the same YAML as a rule file for the CLI (see [Writing your own rules](custom-rules.md)). Put it in a ConfigMap in the controller's namespace, labelled `xscan.openchack.com/rules=true`:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: acme-rules
  namespace: xscan
  labels:
    xscan.openchack.com/rules: "true"
data:
  # The key is the rule ID with "." in place of "/", plus ".yaml".
  # This key holds the rule acme/Pod/require-team-label.
  acme.Pod.require-team-label.yaml: |
    title: Pods must carry a team label
    severity: low
    resourceSelectors:
      - apiGroup: ""
        version: v1
        kind: Pod
    check:
      path: metadata.labels.team
      operator: notExists
    remediation:
      message: Add a "team" label so the owning team can be found.
```

```sh
kubectl apply -f acme-rules.yaml
```

The controller picks it up within seconds, with no restart or Helm change. It checks every Pod against the new rule straight away.

- **One rule per key.** A ConfigMap can hold several rules, and you can have several ConfigMaps. The key names the rule: `acme.Pod.require-team-label.yaml` holds `acme/Pod/require-team-label`. Because the key spells the ID with dots, the parts of a rule ID can't contain dots themselves.
- **Rules are added, never replaced.** A rule whose ID is already in use, by a built-in rule or by another ConfigMap, is ignored and reported. The first definition stays: built-in rules come first, then ConfigMaps in `namespace/name` order. Give your rules a prefix of your own, such as `acme/`.
- **A broken rule doesn't stop the others.** A key that isn't a valid rule is skipped and reported, and the other rules keep running. Each rule is checked against the [rule schema](../reference/rule-schema.md), and its regular expressions must compile.
- **Changes take effect while the controller runs.** Editing, adding or deleting a ConfigMap updates the findings. Deleting a rule clears the findings it made.
- **Whoever can write ConfigMaps in the controller's namespace decides what is checked.** Grant that access deliberately.

### Where problems show up

A rule the controller can't run appears in three places:

- a banner at the top of the dashboard;
- `ruleErrors` in [`/violations`](../reference/controller.md#get-violations);
- the `xscan.rules.errors` metric, if you've set up [metrics](#metrics-and-alerting).

The controller also logs each one, naming the ConfigMap, the key and the reason:

```sh
kubectl -n xscan logs deploy/xscan-xscan-controller | grep "custom rule problem"
```

### Rules for other kinds of resource

The chart lets the controller read only the kinds that the built-in rules check. If your rule checks another kind, such as Deployments, grant read access with `rules.extraWatchPermissions`:

```yaml
# values.yaml
rules:
  extraWatchPermissions:
    - apiGroups: ["apps"]
      resources: ["deployments"]
```

```sh
helm upgrade xscan oci://ghcr.io/openchack/charts/xscan-controller --version 0.1.0-alpha.7 \
  -n xscan --reuse-values -f values.yaml
```

Without that permission, the controller doesn't watch the kind and reports the rule as a problem. It starts watching the kind the next time a rules ConfigMap changes or the controller restarts.

### Only your own rules

To turn off the built-in rules and run only the rules in your ConfigMaps:

```sh
helm upgrade xscan oci://ghcr.io/openchack/charts/xscan-controller --version 0.1.0-alpha.7 \
  -n xscan --reuse-values --set rules.builtin=false
```

If no rules are left at all, the controller keeps running and logs a warning. It has nothing to check until you add a rules ConfigMap.

To turn custom rules off, set `rules.configMapSelector` to `""`.

## Metrics and alerting

Metrics are **off by default**. To turn them on, point the controller at an OpenTelemetry collector that you run:

```sh
helm upgrade xscan oci://ghcr.io/openchack/charts/xscan-controller --version 0.1.0-alpha.7 \
  -n xscan --reuse-values --set otel.endpoint=otel-collector.observability:4318
```

The controller then exports the current score, finding counts by severity, and exception counts every 30 seconds. With these you can graph security posture over time, or alert when the score drops or a `critical` finding appears. The full metric list is in the [Controller reference](../reference/controller.md#metrics).

## Good to know

- **Run a single replica.** Each replica keeps its own report in memory, so more than one gives inconsistent results.
- **Findings are not kept as history.** A fixed problem simply disappears from the report. Export metrics if you need trends over time.
- **Restart after installing new CRDs.** The controller decides what to watch when it starts and when your custom rules change. After installing a Crossplane provider that it should cover, restart it.

More detail is on [Known limitations](../limitations.md).
