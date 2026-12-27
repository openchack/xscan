# Scan in CI

<!-- description: Scan Crossplane and Kubernetes manifests in GitHub Actions, GitLab CI or Jenkins, including crossplane render output, and block risky changes. -->

Running xscan on every pull request catches insecure resources before anyone merges them. The CLI decides pass or fail with its exit code, so any CI system can run it as an ordinary step.

## Before you start

- **Choose a threshold.** By default, any finding fails the job. Most teams start with `--fail-on-severity high` (or `critical` on an existing codebase) and tighten it later. See [Decide what should fail](../getting-started.md#4-decide-what-should-fail).
- **Pin a version.** Use an exact image tag (for example `0.1.0-alpha.7`) so a new release can't change your results unexpectedly. Available versions are on the [releases page](https://github.com/openchack/xscan/releases).
- **Render templates first.** xscan reads plain YAML, and builds local Kustomize overlays itself (see [Kustomize](../reference/cli.md#kustomize)). If your manifests come from Helm or a Crossplane Composition, render them first and pipe the output in with `-`, for example `helm template ... | xscan files -`, or write them to files in an earlier step.

In the examples below, replace `manifests/` with the directory holding your YAML.

The examples use `xscan files`, the mode for scanning manifests, which is new in v0.1.0-alpha.5. Pipelines written for earlier releases, as `xscan [flags] <paths>`, keep working but print a deprecation notice; see [Older forms](../reference/cli.md#older-forms).

## Crossplane: scan a Composition's rendered output

[`crossplane render`](https://docs.crossplane.io/latest/cmd/crossplane_render/) runs a Composition's functions locally, against a Composite Resource (XR), and prints the composite resource plus every managed resource the functions produced — no live cluster needed. Pipe that straight into xscan (`-` means read from standard input) to catch problems like a public S3 bucket or a static-credentials `ProviderConfig` before they reach the cluster:

```sh
set -o pipefail
crossplane render xr.yaml composition.yaml functions.yaml | xscan files --fail-on-severity high -
```

`set -o pipefail` makes the step fail if `crossplane render` itself fails. As a backstop, xscan exits `2` if nothing arrives on standard input, so a broken render never shows up as a clean scan.

Run it as its own step before `kubectl apply` or a GitOps sync. A non-zero exit blocks the change, just like a `helm template` or raw-manifest scan. `crossplane render` runs functions in Docker by default, so the CI runner needs Docker available.

## GitHub Actions

```yaml
name: xscan
on: pull_request

jobs:
  scan:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: Scan manifests
        run: |
          docker run --rm -v "$PWD:/workspace" -w /workspace \
            ghcr.io/openchack/xscan:0.1.0-alpha.7 \
            files --fail-on-severity high manifests/
```

To make this check required before merging, add it under **Settings → Branches → Branch protection rules → Require status checks**.

### Show findings in GitHub code scanning

With `--format sarif`, xscan writes [SARIF 2.1.0](https://docs.oasis-open.org/sarif/sarif/v2.1.0/), which GitHub code scanning reads. Each finding then shows on the repository's **Security** tab and as an annotation on the pull request, at the file and line of the resource it's about. SARIF output is new after v0.1.0-alpha.7.

```yaml
name: xscan
on: pull_request

permissions:
  contents: read
  security-events: write # to upload the SARIF file

jobs:
  scan:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: Scan manifests
        run: |
          docker run --rm -v "$PWD:/workspace" -w /workspace \
            ghcr.io/openchack/xscan:<version> \
            files --format sarif --fail-on-severity high manifests/ > xscan.sarif
      - name: Upload to code scanning
        if: always() # upload the findings when the scan fails the job too
        uses: github/codeql-action/upload-sarif@v3
        with:
          sarif_file: xscan.sarif
          category: xscan
```

- **Levels.** `critical` and `high` findings are errors, `medium` and `low` warnings, `info` notes. Each rule also carries a `security-severity` score, so the Security tab sorts them as Critical, High, Medium or Low.
- **Exceptions.** A finding an [exception](exceptions.md) matches is uploaded as suppressed, with the exception's reason as the justification, so it doesn't open an alert.
- **Scan files, not stdin.** A finding read from standard input (`-`) or from a live cluster has no file to point at. Write rendered output to a file first, for example `crossplane render ... > rendered/app.yaml`, then scan that file.
- **Private repositories.** Code scanning is free for public repositories. Private ones need GitHub Advanced Security; without it, keep the SARIF file as a build artifact instead.

## GitLab CI

The xscan image has no shell, so GitLab can't use it directly as a job image. Install the CLI with Go instead:

```yaml
xscan:
  stage: test
  image: golang:1.26
  script:
    - go install github.com/openchack/xscan/cmd/xscan@v0.1.0-alpha.7
    - xscan files --fail-on-severity high manifests/
```

If your runners support Docker-in-Docker, you can use the same `docker run` command as in the GitHub Actions example.

## Jenkins (declarative pipeline)

```groovy
stage('xscan') {
  steps {
    sh '''
      docker run --rm -v "$WORKSPACE:/workspace" -w /workspace \
        ghcr.io/openchack/xscan:0.1.0-alpha.7 \
        files --fail-on-severity high manifests/
    '''
  }
}
```

## Scan a live cluster on a schedule

The same image can audit what's already deployed, from any job whose kubeconfig can `list` the kinds xscan checks:

```sh
xscan cluster --context production --fail-on-severity high
```

Add `--resource ProviderConfig` (or any other kind) to check only that kind. For continuous monitoring inside the cluster, [deploy the controller](deploy-to-cluster.md) instead.

## ArgoCD and other pre-deploy hooks

The same command works anywhere you can run a container before a sync or deploy, such as an ArgoCD `PreSync` hook Job. A non-zero exit stops the rollout.

## Reading a failed job

- **Exit code `1`**: xscan found a problem at or above your threshold. The job log lists each finding with its rule ID and what to change. Run `xscan rules <rule-id>`, or look it up in the [rule catalog](https://xscan.openchack.com/reference/rules/), for background.
- **Exit code `2`**: xscan couldn't run, for example because of a mistyped flag, a wrong path, invalid YAML or `xscan files` given no paths. xscan reports this separately so a configuration mistake never looks like a clean scan or a real finding.

If a finding is intentional, don't weaken the threshold for everyone. [Add an exception](exceptions.md) for that resource and point xscan at the file with `--exceptions exceptions.yaml`.

## Machine-readable output

Add `--format json` to get the full report as JSON, for example to post it as a PR comment or feed it to a dashboard. Its fields are listed in the [CLI reference](../reference/cli.md#json-output). For GitHub code scanning, or any other tool that reads SARIF, use `--format sarif`; see [Show findings in GitHub code scanning](#show-findings-in-github-code-scanning).
