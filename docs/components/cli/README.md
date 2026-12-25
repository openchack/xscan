# CLI

A light, one-shot CLI for git pipelines and ArgoCD pre-deploy hooks — scans files against the rule set, prints a report, exits non-zero to block a merge on a real finding.

## Quickstart

```sh
go run ./cmd/xscan path/to/manifests/
```

```
xscan [flags] <file-or-dir> [file-or-dir ...]
```

Accepts one or more paths; directories are walked recursively and every `.yaml`/`.yml` file found is scanned. Each file may contain multiple `---`-separated documents.

| Flag | Default | Effect |
|---|---|---|
| `--format` | `text` | Output format: `text` (human-readable) or `json` (machine-readable, for pipeline tooling). |
| `--min-score` | `-1` (disabled) | Fail if the report's score drops below this (0-100). With this unset, any violation at all fails the run. |
| `--fail-on-severity` | `""` (disabled) | Fail only when a violation is at or above this severity (`critical`, `high`, `medium`, `low`, `info`) — e.g. block on `high`+, ignore `low`/`info`. Can be combined with `--min-score`; either gate tripping fails the run. |
| `--rules-dir` | *(embedded rules)* | Load rules from this directory instead of the rule set built into the binary via `go:embed`. |
| `--exceptions` | `""` (disabled) | Path to a local exceptions/risk-acceptance YAML file. Same format as a Controller exceptions ConfigMap's data value — see [Exceptions](../controller/README.md#exceptions) in the Controller docs for the full format. A matching violation is still shown in the report, marked `acknowledged: true`, but by default no longer trips `--fail-on-severity`/no-gate-flags or pulls down the score. |
| `--exceptions-affect-score` | `false` | If set, an acknowledged (exception-matched) violation still counts toward the score and the pass/fail gate. Mirrors the Controller's flag of the same name. |

**Exit codes:**

| Code | Meaning |
|---|---|
| `0` | Clean — no gate tripped. |
| `1` | Gated failure — a violation (or the score) crossed the configured threshold. This is what a pipeline step reads to block a merge. |
| `2` | Usage or I/O error — no paths given, an unknown `--fail-on-severity` value, a missing file, unparsable YAML. Distinct from `1` so a pipeline doesn't mistake a config mistake for a real finding. |

## Exceptions

For an accepted risk you don't want failing CI, point `--exceptions` at a local YAML file:

```yaml
# exceptions.yaml
exceptions:
  - ruleId: kubernetes/ClusterRole/no-wildcard-verbs
    namespace: kube-system
    name: "system:kubelet-api-admin"
    reason: "Built-in cluster role; accepted by platform team."
    link: https://wiki.example.com/risk-acceptances/RA-123
    acknowledgedBy: platform-team
    expires: "2027-06-30"
```

```sh
go run ./cmd/xscan --exceptions exceptions.yaml path/to/manifests/
```

The file format is identical to a Controller exceptions ConfigMap's content — see [Exceptions](../controller/README.md#exceptions) in the Controller docs for the full field reference. A matching violation stays visible in both `--format text` and `--format json` output, just annotated as acknowledged; use `--exceptions-affect-score` to opt back into it still gating the build.

## CI pipeline examples

The exit codes above (`0`/`1`/`2`) are what makes `xscan` a gate, not just a report: wire it in as a step that must succeed, pointed at whichever severity or score threshold your pipeline should enforce. Replace `ghcr.io/openchack/xscan:latest` with a pinned version tag (see [docs/releasing.md](../../releasing.md)) once you've picked one — floating on `latest` in a gating step isn't reproducible.

**GitHub Actions:**

```yaml
- name: xscan security scan
  run: |
    docker run --rm -v "$PWD:/workspace" ghcr.io/openchack/xscan:latest \
      --fail-on-severity high manifests/
```

**GitLab CI:**

```yaml
xscan:
  stage: test
  image: ghcr.io/openchack/xscan:latest
  script:
    - xscan --fail-on-severity high manifests/
```

**Jenkinsfile (declarative):**

```groovy
stage('xscan security scan') {
  steps {
    sh 'docker run --rm -v "$WORKSPACE:/workspace" ghcr.io/openchack/xscan:latest --fail-on-severity high manifests/'
  }
}
```

All three fail the job on a non-zero exit — `1` for a real finding at or above `high`, `2` for a usage/config mistake (so a typo'd flag doesn't look like a clean scan). Swap `--fail-on-severity high` for `--min-score <N>` (or both — either tripping fails the run) depending on whether you want a hard severity floor or an overall score threshold; see the flag table above.

## Why it's built this way

`cmd/xscan` has zero Kubernetes client dependencies — it never talks to a cluster, only reads files — which keeps its image genuinely light (see [docs/architecture.md](../../architecture.md)). That's what makes it suitable to drop into a CI pipeline or pre-deploy hook without pulling in a Kubernetes toolchain.

## Where to go next

- **Contributing to the CLI**: [CONTRIBUTING.md](CONTRIBUTING.md)
- **Rule set it scans against**: [docs/components/rules/README.md](../rules/README.md)
