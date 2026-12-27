# Accepting risk with exceptions

Not every finding is a mistake. A built-in system role may really need wildcard permissions, or a legacy service may be scheduled for replacement next quarter. When a finding has been reviewed and accepted, record it as an **exception** rather than lowering your thresholds for everyone.

An exception:

- **keeps the finding visible**: it still appears in reports, marked `acknowledged`, together with your reason and link;
- **stops it counting**: by default an acknowledged finding no longer fails the CLI or lowers the score;
- **can expire**: after its `expires` date, the finding counts again, so accepted risks get reviewed again instead of being forgotten.

## Writing an exception

The CLI and the controller use the same format:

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

| Field | Required | Meaning |
|---|---|---|
| `ruleId` | yes | The rule to accept, as shown in the report. |
| `namespace` | no | Only resources in this namespace. Leave it out, or use `"*"`, for any namespace. |
| `name` | no | Only the resource with this name. Leave it out, or use `"*"`, for any name. |
| `reason` | no, but recommended | Why the risk is accepted. Shown next to the finding. |
| `link` | no | A ticket, wiki page or risk record. Shown next to the finding. |
| `acknowledgedBy` | no | Who accepted the risk. |
| `expires` | no | A date (`YYYY-MM-DD`). The exception applies through the end of that day, then stops applying on its own. |

Keep exceptions as narrow as you can. One rule for one named resource is ideal. `ruleId: "*"` with no namespace or name accepts every finding everywhere, which turns xscan off.

## In CI (CLI)

Commit the exceptions file next to your manifests and pass it in:

```sh
xscan files --exceptions exceptions.yaml --fail-on-severity high manifests/
```

Because the file is in Git, every new exception goes through code review like any other change.

Acknowledged findings are still printed, marked with your reason and link:

```
[medium] kubernetes/Pod/no-latest-tag (Pod shop/nginx): Container image "nginx:latest" is not pinned to a specific, non-latest tag. (acknowledged: Accepted by platform team. https://wiki.example.com/RA-1)
  fix: https://kubernetes.io/docs/concepts/configuration/overview/#container-images

score: 100/100 (1 violation(s), 1 acknowledged)
```

In `--format json` output, they have `"acknowledged": true` along with `ackReason` and `ackLink`.

## In a cluster (controller)

Put the same YAML in a ConfigMap in the controller's namespace (`xscan` if you followed [Deploy to Cluster](deploy-to-cluster.md)) and add the `xscan.openchack.com/exceptions=true` label:

```sh
kubectl -n xscan create configmap payments-team-exceptions --from-file=exceptions.yaml
kubectl -n xscan label configmap payments-team-exceptions xscan.openchack.com/exceptions=true
```

The controller picks it up within seconds. No restart or Helm change is needed.

- Each team can have its own ConfigMap. The controller combines all of them.
- A ConfigMap can hold several files (data keys). Each one is read separately.
- Deleting a ConfigMap removes only the exceptions it contained.
- The ConfigMap must be in the controller's own namespace, so whoever can write there decides which risks are accepted. Grant that access deliberately.

## Counting acknowledged findings anyway

If you want accepted findings to stay visible **and** still count toward the score and the pass/fail result, for example in a strict audit pipeline, use `--exceptions-affect-score` on the CLI or the Helm value `exceptions.affectScore=true` on the controller.

## When a rule doesn't apply: the skip annotation

An exception records an accepted risk. Sometimes a check simply doesn't apply to a resource, for example the `latest` tag on a scratch Pod that is rebuilt on purpose all the time. For that, annotate the resource itself:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: scratch
  annotations:
    xscan.openchack.com/skip: kubernetes/Pod/no-latest-tag
```

The value is a comma-separated list. Each entry is a rule ID, or a pattern such as `kubernetes/Pod/*`; `*` alone skips every rule. On a provider-kubernetes `Object`, the annotation can go on the `Object` or on the manifest it wraps.

| | Exception | Skip annotation |
|---|---|---|
| Lives in | An exceptions file or ConfigMap | The resource's own manifest |
| The finding | Still reported, marked `acknowledged` | Never evaluated, so never reported |
| Reason and expiry | Recorded | None; use a YAML comment beside it |
| Applies in | Wherever you pass the file or ConfigMap | Everywhere: CLI, MCP server and controller |

Because a skipped rule leaves no trace in the report, review new skip annotations in code review. When you want an audit trail, use an exception instead.
