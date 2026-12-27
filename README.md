# xscan

<!-- description: xscan finds security misconfigurations in Crossplane and Kubernetes resources, in CI, in Compositions and in live clusters, and tells you exactly what to fix. -->

[![CI](https://github.com/openchack/xscan/actions/workflows/ci.yml/badge.svg)](https://github.com/openchack/xscan/actions/workflows/ci.yml)
[![Release](https://github.com/openchack/xscan/actions/workflows/release.yml/badge.svg)](https://github.com/openchack/xscan/actions/workflows/release.yml)
[![Coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/openchack/xscan/badges/coverage.json)](https://github.com/openchack/xscan/actions/workflows/ci.yml)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/openchack/xscan/badge)](https://scorecard.dev/viewer/?uri=github.com/openchack/xscan)
[![Go Reference](https://pkg.go.dev/badge/github.com/openchack/xscan.svg)](https://pkg.go.dev/github.com/openchack/xscan)
[![golangci-lint](https://img.shields.io/badge/golangci--lint-enabled-brightgreen.svg)](https://github.com/openchack/xscan/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/openchack/xscan?include_prereleases&sort=semver)](https://github.com/openchack/xscan/releases)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

**xscan finds misconfigurations in the cloud infrastructure you deploy with [Crossplane](https://www.crossplane.io/), before it ships and while it runs, and tells you exactly what to change to make it secure.**

## What is xscan?

With Crossplane, your databases, buckets, networks and clusters are Kubernetes resources: YAML in Git, applied to a cluster, turned into real cloud infrastructure. xscan checks that YAML against a built-in set of security rules and tells you what's wrong, how serious it is, and which field to change.

It covers Crossplane managed resources on **AWS** (S3, RDS, EC2 security groups, EKS, IAM, KMS, SNS, SQS), **Azure** (storage accounts, AKS, Key Vault) and **GCP** (firewalls, Compute instances, GKE, Cloud SQL, Cloud Storage), plus provider credentials, Helm releases and Vault mounts. It also checks the everyday Kubernetes objects around them: Pods, RBAC, Services and Ingresses.

## The problem it solves

When infrastructure is YAML, one line can expose a production system:

```yaml
apiVersion: rds.aws.upbound.io/v1beta1
kind: Instance
spec:
  forProvider:
    publiclyAccessible: true   # the production database is now reachable from anywhere
```

Reviewers miss lines like this, and most existing tools don't check them either:

- **Kubernetes scanners** know Pods and Deployments, not a Crossplane `Bucket` or `SecurityGroupIngressRule`.
- **Infrastructure-as-code scanners** know Terraform, not Kubernetes-style cloud resources.
- **Checking Git is not enough.** Compositions generate resources that never appear in Git, and people still run `kubectl edit`. What's running can differ from what was reviewed.

## Three ways to use it

All use **the same rules**, so you get the same answer before you deploy and after. The provider rules check both forms Crossplane v2 providers serve: cluster-scoped managed resources and namespaced ones (the `.m.` API groups, such as `s3.aws.m.upbound.io`).

### In your pipeline: the `xscan` CLI

Add xscan to CI to catch misconfigurations before they are deployed:

- **Reject the merge.** xscan exits non-zero when a finding crosses your threshold: any finding, anything at or above a severity (`--fail-on-severity high`), or a score below a minimum (`--min-score 80`).
- **Send a report.** `--format json` gives a machine-readable report to keep as a build artifact, post on the pull request or feed into your own tooling. `--format sarif` shows findings in GitHub code scanning.
- **Run it anywhere.** GitHub Actions, GitLab CI, Jenkins, an Argo CD pre-sync hook or your laptop. `xscan files` scans manifests on disk or piped in, `xscan cluster` audits what's already running in a kubectl context, and `xscan rules` lists and explains every check. Add your own rules with `--rules-dir`, alongside the built-in ones.

### In your AI assistant: `xscan mcp`

`xscan mcp` connects xscan to Claude Code, Cursor, VS Code and other assistants over the [Model Context Protocol](https://modelcontextprotocol.io). The assistant can then scan the YAML it writes, explain each finding and fix it. See [Use xscan with AI assistants](docs/guides/ai-assistants.md).

### In your cluster: the xscan operator

Install `xscan-controller` with Helm for **a single view of your infrastructure's security issues**:

- It watches the live resources in your cluster, including the ones Crossplane Compositions generate and changes made outside Git.
- It keeps one continuously updated report, browsable in a **web dashboard** and available as a **JSON API**.
- It can export **metrics** for alerting and tracking over time.
- It only needs read access, never changes anything, and sends no data anywhere unless you point it at your own metrics collector.

## See it in action

One common, critical mistake, a production database left open to the internet, caught four ways. Each finding links to the [best-practice page](docs/recommendations/aws/rds-instance.md#no-public-access) that explains the risk and how to fix it.

**A manifest in Git**, before it is deployed:

![xscan files finds a public, unencrypted RDS instance in database.yaml and links each finding to its fix](docs/images/demo-files.svg)

**What a Composition generates**, piped from `crossplane render`:

![crossplane render piped into xscan files finds the public database the Composition generates](docs/images/demo-render.svg)

**What is running in a cluster**, including changes made outside Git:

![xscan cluster finds the one public RDS instance among those running in the cluster](docs/images/demo-cluster.svg)

**The xscan-controller dashboard**, which keeps watching the cluster. The Fix link opens the best-practice page:

![The xscan-controller dashboard lists the critical finding; its Fix link opens the RDS best-practice page](docs/images/demo-dashboard.svg)

## What every finding gives you

- a **severity** (`critical` to `info`), so you decide what blocks a merge and what is only reported;
- a **message naming the exact resource, field and value** to change, and a **link to how to fix it**;
- a share of an overall **score from 0 to 100**, so you can track posture over time or require a minimum.

When a finding is a risk you have reviewed and accepted, record an **exception** with a reason, an owner and an expiry date. xscan keeps the finding visible but stops it failing the build, and it comes back on its own when the exception expires.

Release images are signed and ship with an SBOM.

## Try it in one minute

Scan a directory of Crossplane manifests with the published container image:

```sh
docker run --rm -v "$PWD:/workspace" -w /workspace \
  ghcr.io/openchack/xscan:0.1.0-alpha.7 files path/to/manifests/
```

```
[high] aws/rds/Instance/encryption-at-rest-required (Instance orders-db): Instance "orders-db" has storageEncrypted set to false.
  fix: https://xscan.openchack.com/recommendations/aws/rds-instance/#encryption-at-rest
[critical] aws/rds/Instance/no-public-access (Instance orders-db): Instance "orders-db" has publiclyAccessible set to true.
  fix: https://xscan.openchack.com/recommendations/aws/rds-instance/#no-public-access
[high] aws/ProviderConfig/no-static-credentials (ProviderConfig default): ProviderConfig "default" uses credentials.source "Secret", a static key, instead of workload identity (PodIdentity or IRSA).
  fix: https://xscan.openchack.com/recommendations/aws/providerconfig/#workload-identity

score: 74/100 (3 violation(s))
```

To see what the in-cluster dashboard looks like, open the **[live demo](https://xscan.openchack.com/demo/?demo=1)**. It runs on sample data, so there's nothing to install.

## Next steps

- **[Getting started](docs/getting-started.md)**: install xscan, run your first scan and read the results.
- **[Scan in CI](docs/guides/ci-pipelines.md)**: block risky changes in GitHub Actions, GitLab CI or Jenkins.
- **[Deploy to Cluster](docs/guides/deploy-to-cluster.md)**: install the controller with Helm and open the dashboard.
- **[Use xscan with AI assistants](docs/guides/ai-assistants.md)**: connect it to Claude Code, Cursor or VS Code over MCP.
- **[Rule catalog](https://xscan.openchack.com/reference/rules/)**: every check xscan runs.
- **[Known limitations](docs/limitations.md)**: what xscan doesn't do yet. Worth reading before you rely on it.

## Project status

xscan is in **early alpha**. It works and is tested in CI against a real cluster, but flags, rule IDs and output formats can still change between releases. Pin a version and read the release notes before upgrading.

xscan is part of [openchack](https://openchack.com/), a family of open-source security tools.

## Contributing, security and license

- Want to add a rule or fix a bug? See the [contributing guide](CONTRIBUTING.md).
- See what's planned and in progress on the [xscan kanban](https://github.com/orgs/openchack/projects/2).
- To report a vulnerability privately, see [SECURITY.md](SECURITY.md).
- xscan is licensed under [Apache-2.0](LICENSE).
