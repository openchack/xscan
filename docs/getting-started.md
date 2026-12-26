# Getting started

This page takes you from nothing to a first scan in a few minutes, then shows how to turn that scan into a check that blocks risky changes.

## 1. Get the CLI

Pick whichever fits your setup.

**Homebrew** (macOS and Linux):

```sh
brew install openchack/xscan/xscan
```

**.deb / .rpm** (Debian/Ubuntu or Fedora/RHEL): download the package for your architecture from the [releases page](https://github.com/openchack/xscan/releases) and install it with `sudo dpkg -i xscan_*.deb` or `sudo rpm -i xscan_*.rpm`.

**Container image** (nothing to install):

```sh
docker run --rm -v "$PWD:/workspace" -w /workspace \
  ghcr.io/openchack/xscan:0.1.0-alpha.4 --help
```

The image runs on `linux/amd64` and `linux/arm64`, including Apple Silicon Macs.

**With Go** (Go 1.26 or newer):

```sh
go install github.com/openchack/xscan/cmd/xscan@latest
xscan --help
```

Released versions are listed on the [releases page](https://github.com/openchack/xscan/releases). xscan is in alpha, so pin an exact version anywhere it matters, such as CI.

## 2. Run your first scan

Point xscan at a file or a directory. Directories are scanned recursively for `.yaml` and `.yml` files, and a file can hold several documents separated by `---`.

To try it on something you know is insecure, save this as `pod.yaml`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: web
  namespace: shop
spec:
  containers:
    - name: web
      image: nginx:latest
      securityContext:
        privileged: true
```

```sh
xscan pod.yaml
```

```
[medium] kubernetes/Pod/no-latest-tag: Container image "nginx:latest" is not pinned to a specific, non-latest tag.
[critical] kubernetes/Pod/no-privileged-container: Pod "web" has a container running with securityContext.privileged: true.
[medium] kubernetes/Pod/seccomp-profile-required: Pod "web" does not set spec.securityContext.seccompProfile.type.

score: 78/100 (3 violation(s))
```

## 3. Read the results

Each line is one **violation** in this form:

```
[severity] rule-id: what is wrong, and with which resource
```

- **Severity** is how much damage the issue could cause: `critical`, `high`, `medium`, `low` or `info`.
- **Rule ID** names the check that fired. Look it up in the [rule catalog](https://xscan.openchack.com/reference/rules/) to see exactly what it checks and why.
- **Score** starts at 100 and drops with every violation; more serious findings cost more points. [How the score is calculated](reference/rule-schema.md#scoring).

If nothing is wrong, xscan prints `xscan: no issues found` and `score: 100/100`.

For tools and dashboards, use `--format json`:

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
  "score": 78
}
```

## 4. Decide what should fail

By default, **any** violation makes xscan exit with code `1`. That's usually too strict on an existing codebase, so choose a threshold:

```sh
# Fail only on high or critical findings; report the rest
xscan --fail-on-severity high manifests/

# Fail if the overall score drops below 80
xscan --min-score 80 manifests/
```

You can combine both. The run fails if either threshold is crossed. A common way to roll xscan out is to start at `--fail-on-severity critical`, fix what it finds, then tighten the threshold over time.

| Exit code | Meaning |
|---|---|
| `0` | Passed. |
| `1` | Failed: a finding crossed your threshold. |
| `2` | xscan itself couldn't run, for example because of a bad flag, a missing file or invalid YAML. |

## 5. Handle findings you have accepted

Sometimes a finding is expected. For example, a built-in system role really does need wildcard permissions. Rather than lowering your threshold for everyone, record an exception for that one resource, with a reason and an expiry date. See [Accepting risk with exceptions](guides/exceptions.md).

## Where to go next

- **[Scan in CI](guides/ci-pipelines.md)**: copy-paste setups for GitHub Actions, GitLab CI and Jenkins.
- **[Monitor a cluster](guides/cluster-monitoring.md)**: run xscan continuously inside Kubernetes, with a dashboard.
- **[CLI reference](reference/cli.md)**: every flag.
