# CLI reference

```
xscan [flags] <file-or-dir> [file-or-dir ...]
```

Scans one or more files or directories. Directories are searched recursively for `.yaml` and `.yml` files, and each file may contain several `---`-separated documents. The CLI reads files only; it never connects to a cluster.

## Flags

| Flag | Default | Effect |
|---|---|---|
| `--format` | `text` | Output format: `text` for people, `json` for tools. |
| `--fail-on-severity` | *(off)* | Fail only when a finding is at or above this severity: `critical`, `high`, `medium`, `low` or `info`. |
| `--min-score` | *(off)* | Fail when the score is below this value (0 to 100). |
| `--exceptions` | *(off)* | Path to an exceptions file. See [Accepting risk with exceptions](../guides/exceptions.md). |
| `--exceptions-affect-score` | `false` | Let acknowledged findings still count toward the score and the pass/fail result. |
| `--rules-dir` | *(built-in rules)* | Use the rules in this directory **instead of** the built-in ones. See [Writing your own rules](../guides/custom-rules.md). |

With neither `--fail-on-severity` nor `--min-score` set, any unacknowledged finding fails the run. With both set, the run fails if either is crossed.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Passed. No threshold was crossed. |
| `1` | Failed. A finding, or the score, crossed the threshold. |
| `2` | xscan couldn't run: no paths given, an unknown flag value, a missing file or invalid YAML. |

## Text output

```
[critical] kubernetes/Pod/no-privileged-container: Pod "web" has a container running with securityContext.privileged: true.

score: 90/100 (1 violation(s))
```

There is one line per finding (`[severity] rule-id: message`), followed by the score. A clean scan prints `xscan: no issues found`.

A finding matched by an exception is still listed, but marked with the exception's reason and link. The summary line also counts acknowledged findings:

```
[medium] kubernetes/Pod/no-latest-tag: Container image "nginx:latest" is not pinned to a specific, non-latest tag. (acknowledged: Accepted by platform team. https://wiki.example.com/RA-1)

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
      "message": "Pod \"web\" has a container running with securityContext.privileged: true."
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
| `violations[].message` | What is wrong and with which resource. |
| `violations[].acknowledged` | `true` if an exception matched. Present only when it did. |
| `violations[].ackReason`, `ackLink` | The matching exception's `reason` and `link`. |
| `score` | 0 to 100. [How it's calculated](rule-schema.md#scoring). |

`violations` is always an array, even when it's empty.

## Container image

```sh
docker run --rm -v "$PWD:/workspace" -w /workspace \
  ghcr.io/openchack/xscan:<version> [flags] <paths>
```

The image contains only the `xscan` binary: no shell, running as a non-root user. Image tags match release versions without the leading `v`, for example `0.1.0-alpha.4`. Images are built for `linux/amd64` and `linux/arm64`, and are signed. See [Security](../security.md#verifying-a-release) to verify them.
