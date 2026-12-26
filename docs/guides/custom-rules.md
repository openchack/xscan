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

Point the CLI at your rules directory:

```sh
xscan --rules-dir my-rules/ manifests/
```

`--rules-dir` **replaces** the built-in rules instead of adding to them. To keep the built-in rules as well, copy the [`rules/`](../../rules/) directory from the release you use into `my-rules/`, then add your own files next to them.

The controller currently runs only the rules built into its image. Custom rules are a CLI feature for now.

## Tips

- **Start from a similar built-in rule.** Browse the [rule catalog](https://xscan.openchack.com/reference/rules/) and copy the closest one.
- **Test against a known-bad manifest.** Write a small YAML file that should fail and one that should pass, and run xscan on both.
- **Get editor help.** [`schemas/rule.schema.json`](../../schemas/rule.schema.json) is a JSON Schema for rule files. Point your editor's YAML extension at it for autocompletion and validation.
- **Know the current limits.** A rule checks one field of one resource. It can't compare two resources, and it can't do numeric comparisons such as "at least 3 replicas". See [Known limitations](../limitations.md).

If your rule would help other people, consider [contributing it](../contributing/rules.md).
