# Writing your own rules

The built-in rules cover common security problems. Your organisation probably has its own policies too, such as "every bucket must have a `cost-center` label" or "no LoadBalancer Services in the `payments` namespace". You can write these as xscan rules without writing any code.

## A rule is one YAML file

```yaml
# my-rules/kubernetes/Pod/no-default-service-account.yaml
title: Pods must not use the default ServiceAccount
description: >
  The default ServiceAccount is shared by every Pod in a namespace, so a
  compromise of one Pod's token is a compromise of all of them.
severity: medium
likelihood: medium
category: access-control

resourceSelectors:
  - apiGroup: ""
    version: v1
    kind: Pod

check:
  path: spec.serviceAccountName
  operator: notExists

remediation:
  message: 'Pod "{{ .resource.metadata.name }}" should set spec.serviceAccountName to a dedicated ServiceAccount.'
```

Every rule has the same parts:

- **`resourceSelectors`**: which resources the rule applies to, by API group, version and kind.
- **`check`**: the field to look at (`path`) and the condition that makes it a violation (`operator` and `value`). Operators include `equals`, `notEquals`, `matches` (a regex), `in`, `exists` and `notExists`.
- **`severity`** and **`likelihood`**: how serious a violation is. Together they set how much it lowers the score.
- **`remediation.message`**: what the report tells the user. It can include the offending value (`{{ .value }}`) or any field of the resource.

The rule's ID comes from its path inside the rules directory. The example above becomes `kubernetes/Pod/no-default-service-account`.

The [Rule schema reference](../reference/rule-schema.md) lists every field and operator, with exact defaults.

## Running your rules

Point xscan at your rules directory. Its rules run **alongside** the built-in ones:

```sh
xscan files --rules-dir my-rules/ manifests/
```

- **Several directories.** Repeat `--rules-dir`, for example one directory per team: `xscan files --rules-dir platform-rules/ --rules-dir payments-rules/ manifests/`.
- **Only your own rules.** Add `--no-builtin-rules` to turn the built-in rules off: `xscan files --no-builtin-rules --rules-dir my-rules/ manifests/`. It needs at least one `--rules-dir`; on its own it's an error rather than a scan with no rules.
- **Every mode takes them.** `xscan cluster`, `xscan mcp` and `xscan rules` accept the same flags, so your rules apply to a live cluster and to your AI assistant too.

Check that xscan loads your rules, and see exactly what one checks:

```sh
xscan rules --rules-dir my-rules/
xscan rules --rules-dir my-rules/ kubernetes/Pod/no-default-service-account
```

### Rule IDs must be unique

Every rule needs its own ID, and the ID is the rule's path. If a custom rule has the same ID as a built-in rule, or two of your directories both define one, xscan stops with exit code `2`:

```
xscan: rule "kubernetes/Pod/no-latest-tag" is defined more than once; give the custom rule its own ID (its path under the rules directory)
```

A custom rule can't silently replace a built-in one. To change how a built-in check behaves, give your version a different path, such as `my-rules/acme/Pod/no-latest-tag.yaml`, and run with `--no-builtin-rules` if you don't want the original too.

### Upgrading from an earlier release

`--rules-dir` used to **replace** the built-in rules, so the guide said to copy `rules/` into your rules directory. With that copy in place, every copied rule now clashes with its built-in original. Delete the copied built-in rules and keep only your own, or add `--no-builtin-rules` to keep the old behaviour.

The controller currently runs only the rules built into its image. Custom rules are a CLI feature for now.

## Tips

- **Start from a similar built-in rule.** Browse the [rule catalog](https://xscan.openchack.com/reference/rules/) and copy the closest one.
- **Test against a known-bad manifest.** Write a small YAML file that should fail and one that should pass, and run `xscan files --rules-dir my-rules/` on both. Add `--resource <Kind>` to see only the findings for the kind your rule checks.
- **Get editor help.** [`schemas/rule.schema.json`](../../schemas/rule.schema.json) is a JSON Schema for rule files. Point your editor's YAML extension at it for autocompletion and validation.
- **Know the current limits.** A rule checks one field of one resource. It can't compare two resources, and it can't do numeric comparisons such as "at least 3 replicas". See [Known limitations](../limitations.md).

If your rule would help other people, consider [contributing it](../contributing/rules.md).

## Custom rules in the cluster

The in-cluster controller runs the same rule files, from labelled ConfigMaps in its namespace, in addition to its built-in rules. It picks up changes without a restart. Each ConfigMap key names its rule: `acme.Pod.require-team-label.yaml` holds `acme/Pod/require-team-label`. See [Custom rules](deploy-to-cluster.md#custom-rules) in the Deploy to Cluster guide.
