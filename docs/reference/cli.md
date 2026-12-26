# CLI reference

<!-- description: xscan CLI reference: scan Crossplane and Kubernetes YAML files, stdin or a live cluster, with flags, exit codes and text or JSON output for CI. -->

```
xscan [flags] <file-or-dir> [file-or-dir ...]
xscan [flags] --cluster [--namespace <ns>] [--context <name>]
xscan mcp [--rules-dir <dir>] [--exceptions <file>]
```

Scans one or more files or directories. Pass `-` to read manifests from standard input instead, for example `crossplane render ... | xscan -`; it can be mixed with paths, but given only once. Directories are searched recursively for `.yaml` and `.yml` files, and each file may contain several `---`-separated documents. Without `--cluster`, the CLI never connects to a cluster.

## Scanning a live cluster

`--cluster` scans the objects already running in your current kubectl context, instead of files:

```sh
xscan --cluster --fail-on-severity high
xscan --cluster --namespace shop
xscan --cluster --context staging
```

xscan lists every kind that at least one loaded rule checks, at the version the cluster prefers. It lists across all namespaces unless you pass `--namespace`. Kinds whose CRD isn't installed are skipped. For example, the AWS rules do nothing on a cluster without Crossplane's AWS provider. The kubeconfig is found the same way `kubectl` finds it: `KUBECONFIG`, then `~/.kube/config`.

You need `list` permission on those kinds. If a list request is refused or fails, xscan exits `2` rather than report a partial scan as clean. If you can only read one namespace, pass `--namespace`. Cluster-scoped kinds such as `ProviderConfig` and `ClusterRole` are then skipped.

`xscan mcp` serves xscan's checks to AI assistants over the Model Context Protocol, on standard input and output, until the assistant disconnects. It accepts only `--rules-dir` and `--exceptions`. See [Use xscan with AI assistants](../guides/ai-assistants.md).

## Flags

| Flag | Default | Effect |
|---|---|---|
| `--format` | `text` | Output format: `text` for people, `json` for tools. |
| `--fail-on-severity` | *(off)* | Fail only when a finding is at or above this severity: `critical`, `high`, `medium`, `low` or `info`. |
| `--min-score` | *(off)* | Fail when the score is below this value (0 to 100). |
| `--exceptions` | *(off)* | Path to an exceptions file. See [Accepting risk with exceptions](../guides/exceptions.md). |
| `--exceptions-affect-score` | `false` | Let acknowledged findings still count toward the score and the pass/fail result. |
| `--cluster` | `false` | Scan live objects in the current kubectl context instead of files. See [Scanning a live cluster](#scanning-a-live-cluster). |
| `--namespace` | *(all)* | With `--cluster`, scan only this namespace and skip cluster-scoped kinds. |
| `--context` | *(current)* | With `--cluster`, use this kubeconfig context. |
| `--rules-dir` | *(built-in rules)* | Use the rules in this directory **instead of** the built-in ones. See [Writing your own rules](../guides/custom-rules.md). |

With neither `--fail-on-severity` nor `--min-score` set, any unacknowledged finding fails the run. With both set, the run fails if either is crossed.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Passed. No threshold was crossed. |
| `1` | Failed. A finding, or the score, crossed the threshold. |
| `2` | xscan couldn't run: no paths given, an unknown flag value, a missing file, invalid YAML, `-` given with nothing on standard input, or (with `--cluster`) a kubeconfig, discovery or list error. |

## Text output

```
[critical] kubernetes/Pod/no-privileged-container (Pod shop/web): Pod "web" has a container running with securityContext.privileged: true.

score: 90/100 (1 violation(s))
```

There is one line per finding (`[severity] rule-id (resource): message`), followed by the score. The resource is its kind, namespace and name, or just kind and name for a cluster-scoped kind such as `Bucket`. A clean scan prints `xscan: no issues found`.

A finding matched by an exception is still listed, but marked with the exception's reason and link. The summary line also counts acknowledged findings:

```
[medium] kubernetes/Pod/no-latest-tag (Pod shop/nginx): Container image "nginx:latest" is not pinned to a specific, non-latest tag. (acknowledged: Accepted by platform team. https://wiki.example.com/RA-1)

score: 100/100 (1 violation(s), 1 acknowledged)
```

## JSON output

```json
{
  "violations": [
    {
      "ruleId": "kubernetes/Pod/no-privileged-container",
      "severity": "critical",
      "likelihood": "medium",
      "message": "Pod \"web\" has a container running with securityContext.privileged: true.",
      "resource": {
        "apiVersion": "v1",
        "kind": "Pod",
        "namespace": "shop",
        "name": "web"
      }
    }
  ],
  "score": 90
}
```

| Field | Meaning |
|---|---|
| `violations[].ruleId` | The rule that fired. See the [rule catalog](https://xscan.openchack.com/reference/rules/). |
| `violations[].severity` | `critical`, `high`, `medium`, `low` or `info`. |
| `violations[].likelihood` | `high`, `medium` or `low`. Used in the score. |
| `violations[].message` | What is wrong. |
| `violations[].resource` | The resource it's about: `apiVersion`, `kind`, `namespace` (left out for cluster-scoped kinds) and `name`. |
| `violations[].acknowledged` | `true` if an exception matched. Present only when it did. |
| `violations[].ackReason`, `ackLink` | The matching exception's `reason` and `link`. |
| `score` | 0 to 100. [How it's calculated](rule-schema.md#scoring). |

`violations` is always an array, even when it's empty.

## Container image

```sh
docker run --rm -v "$PWD:/workspace" -w /workspace \
  ghcr.io/openchack/xscan:<version> [flags] <paths>
```

To pipe manifests into the container, add `-i` and pass `-`:

```sh
crossplane render xr.yaml composition.yaml functions.yaml \
  | docker run --rm -i ghcr.io/openchack/xscan:<version> -
```

The image contains only the `xscan` binary: no shell, running as a non-root user. Image tags match release versions without the leading `v`, for example `0.1.0-alpha.4`. Images are built for `linux/amd64` and `linux/arm64`, and are signed. See [Security](../security.md#verifying-a-release) to verify them.
