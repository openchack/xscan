# Controller reference

`xscan-controller` runs inside a cluster, watches every resource kind that a rule applies to, and serves the current findings as a dashboard and a JSON API. For a walkthrough, see [Deploy to Cluster](../guides/deploy-to-cluster.md).

## Helm values

Chart: `oci://ghcr.io/openchack/charts/xscan-controller` (source: [`charts/xscan-controller`](../../charts/xscan-controller/)). Chart versions match xscan release versions.

| Value | Default | Effect |
|---|---|---|
| `image.repository` | `ghcr.io/openchack/xscan-controller` | Change only to use a mirror or a private registry. |
| `image.tag` | the chart's version | Leave empty to run the controller version that matches the chart. |
| `namespaceRegex` | `""` | Only watch namespaces whose name matches this regex. Empty means all. Cluster-scoped resources are always watched. |
| `namespaceLabelSelector` | `""` | Only watch namespaces whose labels match, for example `team=platform,env!=dev`. Cluster-scoped resources are always watched. |
| `apiGroupRegex` | `""` | Only watch kinds whose API group matches, for example `\\.aws\\.`. |
| `exceptions.configMapSelector` | `xscan.openchack.com/exceptions=true` | Label that marks a ConfigMap in the release namespace as an exceptions source. Empty turns exceptions off. |
| `exceptions.affectScore` | `false` | Let acknowledged findings still lower the score. |
| `checkStatus` | `false` | Also check `status.atProvider`, the state the provider observed, for settings the spec leaves to a cloud default. See [Checking the observed state](cli.md#checking-the-observed-state). |
| `rules.builtin` | `true` | Run the built-in rules. Set to `false` to run only the rules from rules ConfigMaps. |
| `rules.configMapSelector` | `xscan.openchack.com/rules=true` | Label that marks a ConfigMap in the release namespace as a source of custom rules. Empty turns custom rules off. See [Custom rules](../guides/deploy-to-cluster.md#custom-rules). |
| `rules.extraWatchPermissions` | `[]` | Extra kinds the controller may read, for custom rules that check kinds the built-in rules don't. Each entry has `apiGroups` and `resources`, and is granted `get`, `list` and `watch`. |
| `otel.endpoint` | `""` | OTLP/HTTP collector address (`host:port`). Empty turns metrics off. |
| `otel.exportInterval` | `30s` | How often metrics are exported. |
| `reportPort` | `8082` | Port for the dashboard and `/violations`. |
| `healthPort` | `8081` | Port for `/healthz` and `/readyz`. |
| `replicaCount` | `1` | Keep this at `1`. Replicas don't share state. |
| `resources` | 10m CPU, 32Mi to 64Mi memory | Pod resource requests and limits. |

## Permissions

The chart grants:

- **cluster-wide** `get`, `list` and `watch` on the resource kinds that the built-in rules cover, plus any in `rules.extraWatchPermissions` (and `namespaces` if `namespaceLabelSelector` is set);
- **in its own namespace only**, `get`, `list` and `watch` on ConfigMaps, for exceptions and custom rules.

The controller never creates, changes or deletes anything. Before it watches a kind, it asks the API server whether it may list and watch it (a `SelfSubjectAccessReview`, which every account may make). If it may not, it skips that kind and reports the rules that need it in `ruleErrors`.

## Endpoints

| Path | Port | Returns |
|---|---|---|
| `/` | `reportPort` | The dashboard. |
| `/violations` | `reportPort` | The current report as JSON (below). |
| `/healthz`, `/readyz` | `healthPort` | Liveness and readiness probes. |

None of these require authentication. Don't expose them outside the cluster network without an authenticating proxy in front.

### `GET /violations`

```json
{
  "score": 54,
  "results": [
    {
      "namespace": "payments",
      "name": "api",
      "violations": [
        {
          "ruleId": "kubernetes/Pod/no-privileged-container",
          "severity": "critical",
          "likelihood": "high",
          "message": "Container \"api\" in Pod \"api\" runs privileged."
        }
      ]
    }
  ]
}
```

`results` has one entry per resource that has at least one finding. Each violation has the same fields as the [CLI's JSON output](cli.md#json-output), including `links` (the rule's remediation links, its best-practice page first), and `acknowledged`, `ackReason` and `ackLink` when an exception matches.

`ruleErrors` is present only when some rule can't run. Each entry names the problem and, where they apply, the ConfigMap (`namespace/name`), the data key and the rule ID:

```json
{
  "score": 100,
  "results": [],
  "ruleErrors": [
    {
      "configMap": "xscan/acme-rules",
      "key": "acme.Pod.typo.yaml",
      "ruleId": "acme/Pod/typo",
      "error": "rule \"acme/Pod/typo\" does not match the rule schema: ..."
    }
  ]
}
```

A rule appears here when:

- its key doesn't end in `.yaml`, or the rule doesn't match the [rule schema](rule-schema.md), or one of its regular expressions doesn't compile;
- its ID is already used by a built-in rule or by a ConfigMap earlier in `namespace/name` order (the earlier definition keeps running);
- the controller may not list and watch the kind it checks (see [Permissions](#permissions));
- it's a custom rule for a kind the cluster doesn't serve. That's usually a missing CRD, or a typo in `apiGroup` or `kind`.

The other rules keep running in every case.

## Metrics

Exported over OTLP/HTTP only when `otel.endpoint` is set. All are gauges, recalculated at each export.

| Metric | Attributes | Meaning |
|---|---|---|
| `xscan.score` | | The current score (0 to 100). |
| `xscan.violations` | `severity` | Number of findings at each severity, acknowledged or not. |
| `xscan.violations.acknowledged` | `severity` | Number of acknowledged findings at each severity. |
| `xscan.exceptions` | | Number of exceptions currently loaded. |
| `xscan.watched_objects` | | Number of resources with at least one finding. |
| `xscan.rules` | | Number of rules running, built-in and custom. |
| `xscan.rules.errors` | | Number of entries in `ruleErrors`: rules that can't run. |

The export is plaintext (no TLS), so send it to a collector on the same cluster network.

## Command-line flags

The Helm chart sets these for you. They're listed here for running the binary directly.

| Flag | Default | Helm value |
|---|---|---|
| `-namespace-regex` | `""` | `namespaceRegex` |
| `-namespace-label-selector` | `""` | `namespaceLabelSelector` |
| `-apigroup-regex` | `""` | `apiGroupRegex` |
| `-exceptions-configmap-selector` | `""` | `exceptions.configMapSelector` |
| `-exceptions-namespace` | `""` | The release namespace. Required if a selector is set. |
| `-exceptions-affect-score` | `false` | `exceptions.affectScore` |
| `-check-status` | `false` | `checkStatus` |
| `-rules-configmap-selector` | `""` | `rules.configMapSelector` |
| `-rules-namespace` | `""` | The release namespace. Required if a selector is set. |
| `-no-builtin-rules` | `false` | `rules.builtin` set to `false` |
| `-report-addr` | `:8082` | `reportPort` |
| `-health-addr` | `:8081` | `healthPort` |
| `-otel-endpoint` | `""` | `otel.endpoint` |
| `-otel-export-interval` | `30s` | `otel.exportInterval` |
