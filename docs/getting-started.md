# Getting started

This page takes you from nothing to a first scan in a few minutes, then shows how to turn that scan into a check that blocks risky changes.

## 1. Get the CLI

Pick whichever fits your setup.

**Homebrew** (macOS and Linux):

```sh
brew install openchack/tap/xscan
```

**.deb / .rpm** (Debian/Ubuntu or Fedora/RHEL): download the package for your architecture from the [releases page](https://github.com/openchack/xscan/releases) and install it with `sudo dpkg -i xscan_*.deb` or `sudo rpm -i xscan_*.rpm`.

**Windows**: download the zip for your architecture (`windows_amd64` or `windows_arm64`) from the [releases page](https://github.com/openchack/xscan/releases), unzip it and put `xscan.exe` in a folder on your `PATH`. To upgrade, download the new zip.

After the next release, xscan will be in [Scoop](https://scoop.sh) too:

```powershell
scoop bucket add openchack https://github.com/openchack/scoop-bucket
scoop install xscan
```

Upgrade with `scoop update xscan`.

**Container image** (nothing to install):

```sh
docker run --rm -v "$PWD:/workspace" -w /workspace \
  ghcr.io/openchack/xscan:0.1.0-alpha.7 --help
```

The image runs on `linux/amd64` and `linux/arm64`, including Apple Silicon Macs.

**With Go** (Go 1.26 or newer):

```sh
go install github.com/openchack/xscan/cmd/xscan@latest
xscan --help
```

Homebrew and the packages also set up Tab completion for bash, zsh and fish. For other installs, see [Shell completion](reference/cli.md#shell-completion).

Released versions are listed on the [releases page](https://github.com/openchack/xscan/releases). xscan is in alpha, so pin an exact version anywhere it matters, such as CI.

## 2. Run your first scan

Point `xscan files` at a file or a directory. Directories are scanned recursively for `.yaml` and `.yml` files, and a file can hold several documents separated by `---`.

To try it on something you know is insecure, save this Crossplane Azure `ProviderConfig` as `providerconfig.yaml`. It authenticates with a long-lived key stored in a Kubernetes Secret:

```yaml
apiVersion: azure.upbound.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: Secret
    secretRef:
      namespace: crossplane-system
      name: azure-creds
      key: credentials
```

```sh
xscan files providerconfig.yaml
```

```
[high] azure/ProviderConfig/no-static-credentials (ProviderConfig default): ProviderConfig "default" uses credentials.source "Secret", a static key, instead of workload identity (OIDCTokenFile).
  fix: https://xscan.openchack.com/recommendations/azure/providerconfig/#workload-identity

score: 92/100 (1 violation(s))
```

To fix it, switch the provider to Azure Workload Identity (`source: OIDCTokenFile`), as shown in [Azure ProviderConfig: Workload identity](recommendations/azure/providerconfig.md#workload-identity).

### Or scan what a Composition generates

A Composition's resources never appear in Git. [`crossplane render`](https://docs.crossplane.io/latest/cmd/crossplane_render/) produces them locally, and `-` tells xscan to read them from standard input:

```sh
crossplane render xr.yaml composition.yaml functions.yaml | xscan files -
```

See [Crossplane: scan a Composition's rendered output](guides/ci-pipelines.md#crossplane-scan-a-compositions-rendered-output).

### Or scan what's running in your cluster

`xscan cluster` checks the objects already in a cluster instead of files. It uses your kubeconfig, like `kubectl`, and only reads:

```sh
# The cluster your current kubectl context points at
xscan cluster

# Another context from your kubeconfig
xscan cluster --context staging

# Only one kind, for example every ProviderConfig
xscan cluster --context staging --resource ProviderConfig
```

`--resource` takes a kind, or a kind and its API group such as `ProviderConfig.aws.upbound.io`, and can be repeated. It works for file scans too. See [Scanning a live cluster](reference/cli.md#scanning-a-live-cluster) for the permissions it needs and `--namespace`.

## 3. Read the results

Each finding is one **violation** in this form:

```
[severity] rule-id (resource): what is wrong
  fix: where to read how to fix it
```

- **Severity** is how much damage the issue could cause: `critical`, `high`, `medium`, `low` or `info`.
- **Rule ID** names the check that fired. Run `xscan rules <rule-id>` or look it up in the [rule catalog](https://xscan.openchack.com/reference/rules/) to see exactly what it checks and why.
- **fix** links to the rule's best-practice page, when it has one: why it matters and how to fix it.
- **Score** starts at 100 and drops with every violation; more serious findings cost more points. [How the score is calculated](reference/rule-schema.md#scoring).

If nothing is wrong, xscan prints `xscan: no issues found` and `score: 100/100`.

For tools and dashboards, use `--format json`:

```json
{
  "violations": [
    {
      "ruleId": "azure/ProviderConfig/no-static-credentials",
      "severity": "high",
      "likelihood": "medium",
      "message": "ProviderConfig \"default\" uses credentials.source \"Secret\", a static key, instead of workload identity (OIDCTokenFile).",
      "links": [
        "https://xscan.openchack.com/recommendations/azure/providerconfig/#workload-identity",
        "https://learn.microsoft.com/en-us/azure/aks/workload-identity-overview"
      ],
      "resource": {
        "apiVersion": "azure.upbound.io/v1beta1",
        "kind": "ProviderConfig",
        "name": "default"
      }
    }
  ],
  "score": 92
}
```

## 4. Decide what should fail

By default, **any** violation makes xscan exit with code `1`. That's usually too strict on an existing codebase, so choose a threshold:

```sh
# Fail only on high or critical findings; report the rest
xscan files --fail-on-severity high manifests/

# Fail if the overall score drops below 80
xscan files --min-score 80 manifests/
```

You can combine both. The run fails if either threshold is crossed. A common way to roll xscan out is to start at `--fail-on-severity critical`, fix what it finds, then tighten the threshold over time.

| Exit code | Meaning |
|---|---|
| `0` | Passed. |
| `1` | Failed: a finding crossed your threshold. |
| `2` | xscan itself couldn't run, for example because of a bad flag, a missing file or invalid YAML. |

## 5. Handle findings you have accepted

Sometimes a finding is expected. For example, a built-in system role really does need wildcard permissions. Rather than lowering your threshold for everyone, record an exception for that one resource, with a reason and an expiry date. See [Accepting risk with exceptions](guides/exceptions.md). If a rule simply doesn't apply to a resource, annotate it with `xscan.openchack.com/skip: <rule-id>` instead; see [the skip annotation](guides/exceptions.md#when-a-rule-doesnt-apply-the-skip-annotation).

## Where to go next

- **[Scan in CI](guides/ci-pipelines.md)**: copy-paste setups for GitHub Actions, GitLab CI and Jenkins.
- **[Deploy to Cluster](guides/deploy-to-cluster.md)**: run xscan continuously inside Kubernetes, with a dashboard.
- **[CLI reference](reference/cli.md)**: every flag.
