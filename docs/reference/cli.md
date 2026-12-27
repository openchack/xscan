# CLI reference

<!-- description: xscan CLI reference: the files, cluster, mcp and rules modes, their flags, shell completion, exit codes and text, JSON or SARIF output for CI. -->

```
xscan files   [flags] <path|->...   scan manifests on disk, or from stdin with -
xscan cluster [flags]               scan live objects in a cluster
xscan mcp     [flags]               serve the checks to AI assistants over MCP
xscan rules   [flags] [id]          list the rules, or explain one
xscan completion bash|zsh|fish      print a shell completion script
xscan version                       print the version
```

xscan has one mode per kind of job. Each mode accepts only its own flags, so a flag that doesn't apply, such as `--namespace` on a file scan, is an error rather than silently ignored. `xscan <mode> -h` lists a mode's flags, and `xscan help` lists the modes. Flags can go before or after the paths.

Which flags each mode takes:

| Flags | `files` | `cluster` | `mcp` | `rules` |
|---|:-:|:-:|:-:|:-:|
| [`--format`](#scan-flags), [`--fail-on-severity`](#scan-flags), [`--min-score`](#scan-flags) | ✓ | ✓ | | `--format` only |
| [`--exceptions`](#scan-flags) | ✓ | ✓ | ✓ | |
| [`--exceptions-affect-score`](#scan-flags) | ✓ | ✓ | | |
| [`--check-status`](#checking-the-observed-state) | ✓ | ✓ | | |
| [`--graph`](#checking-references-between-resources) | ✓ | | | |
| [`--rules-dir`, `--no-builtin-rules`](#rule-sources) | ✓ | ✓ | ✓ | ✓ |
| [`--resource`](#choosing-kinds-with---resource) | ✓ | ✓ | | ✓ (filters the list) |
| [`--namespace`, `--context`](#scanning-a-live-cluster) | | ✓ | | |

## Scanning files

```sh
xscan files manifests/
xscan files overlays/production/
xscan files --fail-on-severity high providerconfig.yaml compositions/
crossplane render xr.yaml composition.yaml functions.yaml | xscan files -
helm template ./chart | xscan files - extra.yaml
```

Scans one or more files or directories. Directories are searched recursively for `.yaml` and `.yml` files, and each file may contain several `---`-separated documents. `files` never connects to a cluster.

### Kustomize

A directory with a `kustomization.yaml` (or `kustomization.yml` or `Kustomization`) is scanned as what `kustomize build` produces from it, not as its own files: those are a base and patch fragments, while the build is what gets applied. The same goes for a path to the kustomization file itself. When xscan walks a tree, it builds each kustomization directory it finds once, and skips the files inside it, so `xscan files .` in a repository with `base/` and `overlays/*/` scans the base and every overlay. A finding's location is the kustomization file, with no line.

The build runs inside xscan, with kustomize's defaults: no plugins and no Helm charts. It uses only local files. A remote base, such as a Git URL, fails with exit `2` instead of being fetched, so a scan never reaches the network. Build those with `kustomize build` and pipe the output in with `-`. A kustomization that doesn't build is also exit `2`.

### Standard input

`-` reads manifests from standard input. It can be mixed with paths, but given only once. Errors about it, such as invalid YAML, name the source `<stdin>`. xscan never reads standard input unless you pass `-`: `xscan files` with no paths fails with exit `2` and `no paths given; use - to read from stdin`, so a CI job with a forgotten path can't scan nothing and pass. `-` with nothing on standard input is also exit `2`, because it almost always means the command piping into xscan failed.

### Checking references between resources

```sh
xscan files --graph manifests/
helm template ./chart | xscan files --graph -
```

With `--graph`, everything one run reads is scanned together, so rules can check that what a manifest refers to is there:

- a Pod's (or a workload's Pod template's) `serviceAccountName` is a ServiceAccount;
- an Ingress backend is a Service;
- a Service's selector matches a Pod or a workload's Pod template.

The other resource must be in the same namespace, or either may leave `metadata.namespace` out. It can come from any file, directory, Kustomize build or standard input in the run. `--resource` narrows what is reported, not what can be referred to. Only what was scanned counts: a namespace's implicit `default` ServiceAccount is missing unless its manifest is given too. Rules are listed with `xscan rules`; see [Graph checks](rule-schema.md#operators) to write your own.

## Scanning a live cluster

`xscan cluster` scans the objects already running in a cluster, using your kubeconfig:

```sh
xscan cluster --fail-on-severity high
xscan cluster --namespace shop
xscan cluster --context staging
xscan cluster --context staging --resource ProviderConfig
```

xscan lists every kind that at least one loaded rule checks, at the version the cluster prefers, or only the kinds you name with [`--resource`](#choosing-kinds-with---resource). It lists across all namespaces unless you pass `--namespace`. Kinds whose CRD isn't installed are skipped. For example, the AWS rules do nothing on a cluster without Crossplane's AWS provider. The kubeconfig is found the same way `kubectl` finds it: `KUBECONFIG`, then `~/.kube/config`. It only reads: discovery and `list` requests, nothing else.

You need `list` permission on those kinds. If a list request is refused or fails, xscan exits `2` rather than report a partial scan as clean. If you can only read one namespace, pass `--namespace`. Cluster-scoped kinds such as `ProviderConfig` and `ClusterRole` are then skipped.

| Flag | Default | Effect |
|---|---|---|
| `--namespace` | *(all)* | Scan only this namespace and skip cluster-scoped kinds. |
| `--context` | *(current)* | Use this kubeconfig context instead of the current one. |

`xscan cluster` also takes all the [scan flags](#scan-flags), the [rule sources](#rule-sources) and [`--resource`](#choosing-kinds-with---resource). It takes no paths.

## Serving AI assistants

`xscan mcp` serves xscan's checks to AI assistants over the Model Context Protocol, on standard input and output, until the assistant disconnects. It takes `--exceptions` and the [rule sources](#rule-sources). See [Use xscan with AI assistants](../guides/ai-assistants.md).

## Listing and explaining rules

```sh
xscan rules
xscan rules --resource ProviderConfig
xscan rules aws/s3/Bucket/no-public-acl
xscan rules aws/s3/Bucket/no-public-acl --format json
```

With no arguments, `xscan rules` lists every loaded rule with its severity and title. `--resource` narrows the list to the rules that check those kinds. With a rule ID, it explains that rule: why it matters, the kinds it applies to, the exact field and condition it checks, how to fix a finding, and a link to its documentation page. These are the same answers as the MCP server's `list_rules` and `explain_rule` tools. `--format json` prints them as JSON, in the same shape as those tools' results.

The rule sources apply here too, so `xscan rules --rules-dir my-rules/` shows your own rules alongside the built-in ones.

## Shell completion

`xscan completion <shell>` prints a script that completes, on Tab, the modes, each mode's flags, the values of `--format`, `--fail-on-severity`, `--resource` and `--context` (the contexts in your kubeconfig), and rule IDs after `xscan rules`. Paths, `--exceptions` and `--rules-dir` complete as file and directory names. Rule IDs and kinds include those from any `--rules-dir` already on the line.

The Homebrew cask and the .deb and .rpm packages install it for bash, zsh and fish, so it works in a new shell with nothing to set up. Otherwise, load it yourself:

| Shell | Add this |
|---|---|
| bash | `eval "$(xscan completion bash)"` in `~/.bashrc` |
| zsh | `source <(xscan completion zsh)` in `~/.zshrc`, after `compinit` |
| fish | run `xscan completion fish > ~/.config/fish/completions/xscan.fish` once |

## Scan flags

`files` and `cluster` share these flags.

| Flag | Default | Effect |
|---|---|---|
| `--format` | `text` | Output format: `text` for people, `json` for tools, `sarif` for GitHub code scanning. See [SARIF output](#sarif-output). |
| `--fail-on-severity` | *(off)* | Fail only when a finding is at or above this severity: `critical`, `high`, `medium`, `low` or `info`. |
| `--min-score` | *(off)* | Fail when the score is below this value (0 to 100). |
| `--exceptions` | *(off)* | Path to an exceptions file. See [Accepting risk with exceptions](../guides/exceptions.md). |
| `--exceptions-affect-score` | `false` | Let acknowledged findings still count toward the score and the pass/fail result. |
| `--check-status` | `false` | Also check `status.atProvider`, the state the provider observed. See [Checking the observed state](#checking-the-observed-state). |
| `--resource` | *(every kind)* | Scan only these kinds. See [Choosing kinds with `--resource`](#choosing-kinds-with---resource). |
| `--rules-dir`, `--no-builtin-rules` | *(built-in rules)* | Which rules to run. See [Rule sources](#rule-sources). |

With neither `--fail-on-severity` nor `--min-score` set, any unacknowledged finding fails the run. With both set, the run fails if either is crossed.

### Checking the observed state

A field left out of a managed resource's `spec.forProvider` gets the cloud's default, and the default is not always safe: an RDS instance is unencrypted unless `storageEncrypted` is set. The spec doesn't show the default. The provider writes it to `status.atProvider` once it has observed the resource.

With `--check-status`, every rule that checks a field under `spec.forProvider` also checks the same field under `status.atProvider`:

```sh
xscan cluster --check-status
kubectl get instances.rds.aws.upbound.io -A -o yaml | xscan files --check-status -
```

- A problem seen only in the status is reported with `(observed state)` in its message.
- A problem seen in both places is reported once, with `(spec and observed state)`.
- In JSON output, `sources` lists where it was seen: `spec`, `status` or both.

Rules using `exists` or `notExists` only check the spec, because a field missing from the status may just mean the provider hasn't reported it. Status is there only for resources read back from a cluster, so the flag adds nothing for rendered manifests. It is off by default. The controller takes the same option as the Helm value `checkStatus`.

## Choosing kinds with `--resource`

`--resource` limits a scan to some kinds:

```sh
xscan files --resource ProviderConfig manifests/
xscan cluster --resource ProviderConfig.aws.upbound.io
xscan cluster --resource Bucket,Pod --resource ProviderConfig.azure.upbound.io
```

- A value is `Kind` or `Kind.group`. A bare kind matches it in every API group. Add the group to tell apart kinds that share a name, such as `ProviderConfig` in `aws.upbound.io` and in `azure.upbound.io`.
- The kind is matched case-insensitively (`bucket` works); the group must match exactly.
- Repeat the flag, or separate kinds with commas, to scan several.
- In `files` mode, only resources of those kinds are checked, by their own `apiVersion` and `kind`. In `cluster` mode, xscan only lists those kinds, so it never asks the cluster for anything else. In `rules` mode, only the rules that check those kinds are listed.
- A kind that no loaded rule checks is an error (exit `2`), so a typo such as `--resource Bukcet` can't pass as a clean scan. Run `xscan rules` to see the kinds xscan checks.

## Rule sources

By default xscan runs its built-in rules. These flags change that, and work the same way in every mode:

| Flag | Effect |
|---|---|
| `--rules-dir <dir>` | **Add** the rules in this directory to the built-in ones. Repeat it to add several directories. |
| `--no-builtin-rules` | Don't load the built-in rules, only those from `--rules-dir`. It needs at least one `--rules-dir`. |

A rule's ID is its path inside its directory. Two rules with the same ID, whether a custom rule and a built-in one or two custom ones, are an error (exit `2`): a custom rule can't silently replace a built-in check. See [Writing your own rules](../guides/custom-rules.md).

## Older forms

Before modes, which are new in v0.1.0-alpha.5, xscan took paths and flags directly. These forms still work for now, but print a deprecation notice on standard error that names the command to use instead. They will be removed in a later release, announced in the release notes.

| Old form | Use instead |
|---|---|
| `xscan [flags] <paths>` | `xscan files [flags] <paths>` |
| `xscan --cluster [flags]` | `xscan cluster [flags]` |

`--rules-dir` used to **replace** the built-in rules. It now adds to them. If your rules directory holds a copy of the built-in rules, remove the copy, or add `--no-builtin-rules` to keep the old behaviour.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Passed. No threshold was crossed. |
| `1` | Failed. A finding, or the score, crossed the threshold. |
| `2` | xscan couldn't run: an unknown mode or flag, a flag value it doesn't accept, no paths given to `files`, a missing file, invalid YAML, `-` given with nothing on standard input, a `--resource` kind no rule checks, a rule that fails to load or repeats another's ID, or (in `cluster` mode) a kubeconfig, discovery or list error. |

## Text output

```
[critical] kubernetes/Pod/no-privileged-container (Pod shop/web): Pod "web" has a container running with securityContext.privileged: true.
  fix: https://kubernetes.io/docs/tasks/configure-pod-container/security-context/

score: 90/100 (1 violation(s))
```

Each finding is one line (`[severity] rule-id (resource): message`), followed by a `fix:` line with the rule's first remediation link when it has one: its best-practice page, or the upstream documentation. The score comes last. The resource is its kind, namespace and name, or just kind and name for a cluster-scoped kind such as `Bucket`. A clean scan prints `xscan: no issues found`.

A finding matched by an exception is still listed, but marked with the exception's reason and link. The summary line also counts acknowledged findings:

```
[medium] kubernetes/Pod/no-latest-tag (Pod shop/nginx): Container image "nginx:latest" is not pinned to a specific, non-latest tag. (acknowledged: Accepted by platform team. https://wiki.example.com/RA-1)
  fix: https://kubernetes.io/docs/concepts/configuration/overview/#container-images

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
      "links": [
        "https://kubernetes.io/docs/tasks/configure-pod-container/security-context/"
      ],
      "resource": {
        "apiVersion": "v1",
        "kind": "Pod",
        "namespace": "shop",
        "name": "web"
      },
      "location": {
        "file": "manifests/web.yaml",
        "line": 1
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
| `violations[].links` | The rule's remediation links, its best-practice page first. Left out when the rule has none. |
| `violations[].resource` | The resource it's about: `apiVersion`, `kind`, `namespace` (left out for cluster-scoped kinds) and `name`. |
| `violations[].location` | Where the resource was read from: `file` as given on the command line, and the `line` its YAML document starts on. Left out for standard input and `xscan cluster`. |
| `violations[].sources` | With [`--check-status`](#checking-the-observed-state), where the problem was seen: `spec`, `status` or both. Left out otherwise. |
| `violations[].acknowledged` | `true` if an exception matched. Present only when it did. |
| `violations[].ackReason`, `ackLink` | The matching exception's `reason` and `link`. |
| `score` | 0 to 100. [How it's calculated](rule-schema.md#scoring). |

`violations` is always an array, even when it's empty.

## SARIF output

`--format sarif` writes a [SARIF 2.1.0](https://docs.oasis-open.org/sarif/sarif/v2.1.0/) log with one run. Its tool is `xscan`. It lists each rule that fired, with its title, description and remediation links, and a result for every finding:

| SARIF | From |
|---|---|
| `ruleId` | The rule ID. |
| `level` | The severity: `critical` and `high` are `error`, `medium` and `low` are `warning`, `info` is `note`. |
| `message.text` | The resource and what is wrong, for example `Pod shop/web: Pod "web" has a container running with securityContext.privileged: true.` |
| `locations[].physicalLocation` | The file and the line the resource's YAML document starts on. Left out for standard input and `xscan cluster`. |
| `locations[].logicalLocations` | The resource, as `Kind namespace/name`. |
| `suppressions` | Present when an exception matched: `accepted`, with the exception's reason and link as the justification. |
| `rules[].properties.security-severity` | GitHub's 0 to 10 score: 9.5 for `critical`, 8.0 for `high`, 5.5 for `medium`, 3.0 for `low`. |

A clean scan still writes a complete log, with an empty `results` array. To upload it from GitHub Actions, see [Show findings in GitHub code scanning](../guides/ci-pipelines.md#show-findings-in-github-code-scanning).

## Container image

```sh
docker run --rm -v "$PWD:/workspace" -w /workspace \
  ghcr.io/openchack/xscan:<version> files [flags] <paths>
```

To pipe manifests into the container, add `-i` and pass `-`:

```sh
crossplane render xr.yaml composition.yaml functions.yaml \
  | docker run --rm -i ghcr.io/openchack/xscan:<version> files -
```

The image contains only the `xscan` binary: no shell, running as a non-root user. Image tags match release versions without the leading `v`, for example `0.1.0-alpha.7`. Images are built for `linux/amd64` and `linux/arm64`, and are signed. See [Security](../security.md#verifying-a-release) to verify them.
