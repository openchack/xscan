# Rule schema

A rule is one YAML file under `rules/`. Its ID is derived from its path (minus the `rules/` prefix and `.yaml` suffix) — there's no separate ID field to keep in sync. See [Contributing a rule](../contributing/rules.md) for the directory convention and a worked example; this is the field-by-field reference.

There's also a machine-readable version: [schemas/rule.schema.json](../../schemas/rule.schema.json). `.vscode/settings.json` wires it up for autocomplete/inline validation in VS Code, and `go test ./...` validates every rule file against it (`TestRulesMatchSchema`) plus checks each rule's canonical selector matches its directory location (`TestAllEmbeddedRulesPassLint`) — both run on every PR via CI.

## Top level

| Field | Type | Required | Notes |
|---|---|---|---|
| `title` | string | yes | Short, human-readable summary. |
| `description` | string | no | Longer explanation of the issue and why it matters. |
| `severity` | string | yes | `critical` \| `high` \| `medium` \| `low` \| `info`. Impact if exploited. |
| `likelihood` | string | no | `high` \| `medium` \| `low`. How often/easily this class of issue is actually exploited or occurs. Defaults to `medium` if omitted. |
| `category` | string | no | Free-text grouping (e.g. `access-control`, `images`, `versioning`). |
| `resourceSelectors` | list of [ResourceSelector](#resourceselector) | yes | What this rule matches. A rule can have more than one selector — see below. |
| `check` | [Check](#check) | yes | The condition that, if it matches, is a violation. Shared across all of a rule's selectors. |
| `remediation` | [Remediation](#remediation) | no | Guidance shown alongside a violation. |
| `references` | list of [Reference](#reference) | no | Links to external sources (e.g. an equivalent check ID in a benchmark or standard). |

## Scoring

`severity` × `likelihood` produce the score deduction for a violation (OWASP-style Risk = Impact × Likelihood):

| | critical | high | medium | low | info |
|---|---|---|---|---|---|
| **weight** | 5 | 4 | 3 | 2 | 1 |

| | high | medium (default) | low |
|---|---|---|---|
| **weight** | 3 | 2 | 1 |

A report starts at 100 and subtracts `severity weight × likelihood weight` per violation, floored at 0.

## ResourceSelector

| Field | Type | Notes |
|---|---|---|
| `provider.family` | string | Optional. Provider family (e.g. `aws`) for providers split into family + sub-provider packages. |
| `provider.name` | string | Provider name (e.g. `s3`, `kubernetes`, `helm`). Only used for organization/documentation — matching is driven by `apiGroup`/`kind` below, not this field. |
| `apiGroup` | string | The resource's API group. Empty string for core Kubernetes types (`v1`). |
| `version` | string | A specific version (e.g. `v1beta1`), or `"*"` to match any version. |
| `kind` | string | The resource `kind` (e.g. `Pod`, `Bucket`). |
| `basePath` | string | Optional. Re-roots path evaluation (for both `when` and `check`) into a nested field — e.g. `spec.forProvider.manifest` for provider-kubernetes' `Object`, which wraps an arbitrary embedded manifest. |
| `when` | list of [Condition](#condition) | Optional. Guard conditions (ANDed) evaluated, relative to `basePath`, before `check` runs. All must hold for this selector to apply. |
| `checkPath` | string | Optional. The field to check for resources this selector matches, in place of `check.path`. Use it when a provider renamed a field between API versions: give each name its own selector, and a resource is checked at whichever field it has. See `rules/azure/storage/Account/https-traffic-only-required.yaml`. |

**Multiple selectors**: when a rule lists more than one, each is tried independently against a resource; the shared `check` runs against whichever selector matched (using that selector's `basePath`). This is how a single rule can cover both a native resource and a wrapped/embedded form of it — see `rules/kubernetes/Pod/no-latest-tag.yaml` for a rule that matches both a native `Pod` and a `Pod` manifest embedded in provider-kubernetes' `Object`.

## Condition

Used by both `resourceSelectors[].when` (a guard) and `check` (the violation condition) — same shape, different role.

| Field | Type | Notes |
|---|---|---|
| `path` | string | Dot-separated path into the resource, e.g. `spec.containers[*].image`. `[*]` expands every element of an array; `[N]` selects one index. Relative to the selector's `basePath` if set. |
| `operator` | string | See [Operators](#operators). |
| `value` | any | The comparison value. A scalar for `equals`/`notEquals`/`matches`/`notMatches`; a list for `in`/`notIn`; omitted for `exists`/`notExists`. |

## Check

Same fields as [Condition](#condition) (`path`, `operator`, `value`) — a rule has exactly one `check`, evaluated once a selector's `when` guards (if any) have passed.

## Operators

| Operator | Matches when |
|---|---|
| `equals` | the value at `path` equals `value` |
| `notEquals` | the value at `path` does not equal `value` |
| `matches` | the value at `path`, as a string, matches the regex in `value` |
| `notMatches` | the value at `path` does not match the regex in `value` |
| `in` | the value at `path` is a member of the list in `value` |
| `notIn` | the value at `path` is not a member of the list in `value` |
| `exists` | `path` resolves to at least one value |
| `notExists` | `path` resolves to no value at all (missing field) |
| `looksLikeSecret` | a string field anywhere under `path` (`""` is the whole resource) holds what looks like a literal secret: a value shaped like a known credential (an AWS access key ID, a private key, a GitHub, Slack, Google or Stripe token, a password in a URL), or a value of 12 or more random-looking characters under a secret-like name such as `password`, `token` or `apiKey`, including an env var's `name`. Paths, `${VAR}` placeholders and names like `secretName` or `tokenFile` don't count, and `status`, `managedFields` and the last-applied-configuration annotation are skipped. One violation per field; the message's template gets `.path` and `.reason`, never the value. Check only, not a `when` guard. |

| `refersTo` | the name at `path` is not the `metadata.name` of any resource of a kind in `value.targets` among the resources scanned with it, in the same namespace. A graph check (see below). |
| `selects` | the label map at `path` matches no resource of a kind in `value.targets` among the resources scanned with it, in the same namespace: none has all of its labels at the target's `labelsPath` (default `metadata.labels`). A graph check (see below). |

**Graph checks**: `refersTo` and `selects` check a relationship between resources, so they only run when xscan has the other resources: with `xscan files --graph`, which scans every file, directory, Kustomize build and stdin given in one run together. `xscan cluster` and the controller skip them. `value` lists the kinds to look for:

```yaml
check:
  path: spec.selector
  operator: selects
  value:
    targets:
      - { apiGroup: "", kind: Pod }
      - { apiGroup: apps, kind: Deployment, labelsPath: spec.template.metadata.labels }
```

A resource with no `metadata.namespace` matches any namespace, since manifests often leave it to `kubectl`. Only resources that were scanned count: a namespace's implicit `default` ServiceAccount isn't there unless its manifest is. The message's `.value` is the name, or the selector as `key=value` pairs. Check only, not a `when` guard.

**Every kind**: a selector with `apiGroup: "*"` and `kind: "*"` matches every resource that is scanned; use a `when` guard to leave kinds out. It checks what xscan already reads, but names no kind to list, so `xscan cluster` and the Controller don't list every kind in the cluster because of it. Such a rule lives at `<provider>/<name>`, for example `rules/kubernetes/no-embedded-secret.yaml`.

For `check.path` values that resolve to multiple elements (via `[*]`), one violation is produced per matching element — e.g. a Pod with three containers, two of which use `:latest`, produces two violations.

## Remediation

| Field | Type | Notes |
|---|---|---|
| `message` | string | Go `text/template` string, rendered per violation. Available fields: `.value` (the specific matched value) and `.resource` (the full resource map, e.g. `.resource.metadata.name`). |
| `links` | list of string | Documentation URLs. |

## Reference

| Field | Type | Notes |
|---|---|---|
| `source` | string | Where this cross-reference comes from (e.g. the name of a benchmark or standard). |
| `id` | string | The ID in that source. |
