# Scan in CI

Running xscan on every pull request catches insecure resources before anyone merges them. The CLI decides pass or fail with its exit code, so any CI system can run it as an ordinary step.

## Before you start

- **Choose a threshold.** By default, any finding fails the job. Most teams start with `--fail-on-severity high` (or `critical` on an existing codebase) and tighten it later. See [Decide what should fail](../getting-started.md#4-decide-what-should-fail).
- **Pin a version.** Use an exact image tag (for example `0.1.0-alpha.4`) so a new release can't change your results unexpectedly. Available versions are on the [releases page](https://github.com/openchack/xscan/releases).
- **Render templates first.** xscan reads plain YAML. If your manifests come from Helm or Kustomize, render them to files in an earlier step, for example `helm template ... > rendered/app.yaml`.

In the examples below, replace `manifests/` with the directory holding your YAML.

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
            ghcr.io/openchack/xscan:0.1.0-alpha.4 \
            --fail-on-severity high manifests/
```

To make this check required before merging, add it under **Settings → Branches → Branch protection rules → Require status checks**.

## GitLab CI

The xscan image has no shell, so GitLab can't use it directly as a job image. Install the CLI with Go instead:

```yaml
xscan:
  stage: test
  image: golang:1.26
  script:
    - go install github.com/openchack/xscan/cmd/xscan@v0.1.0-alpha.4
    - xscan --fail-on-severity high manifests/
```

If your runners support Docker-in-Docker, you can use the same `docker run` command as in the GitHub Actions example.

## Jenkins (declarative pipeline)

```groovy
stage('xscan') {
  steps {
    sh '''
      docker run --rm -v "$WORKSPACE:/workspace" -w /workspace \
        ghcr.io/openchack/xscan:0.1.0-alpha.4 \
        --fail-on-severity high manifests/
    '''
  }
}
```

## ArgoCD and other pre-deploy hooks

The same command works anywhere you can run a container before a sync or deploy, such as an ArgoCD `PreSync` hook Job. A non-zero exit stops the rollout.

## Reading a failed job

- **Exit code `1`**: xscan found a problem at or above your threshold. The job log lists each finding with its rule ID and what to change. Look up the rule ID in the [rule catalog](https://xscan.openchack.com/reference/rules/) for background.
- **Exit code `2`**: xscan couldn't run, for example because of a mistyped flag, a wrong path or invalid YAML. xscan reports this separately so a configuration mistake never looks like a clean scan or a real finding.

If a finding is intentional, don't weaken the threshold for everyone. [Add an exception](exceptions.md) for that resource and point xscan at the file with `--exceptions exceptions.yaml`.

## Machine-readable output

Add `--format json` to get the full report as JSON, for example to post it as a PR comment or feed it to a dashboard. Its fields are listed in the [CLI reference](../reference/cli.md#json-output).
