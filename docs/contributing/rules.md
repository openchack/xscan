# Rules

Rules are plain YAML — no Go toolchain knowledge needed beyond what's here, and no cluster tooling at all. If all you want to do is add or fix a rule, this page is everything you need.

## Setup

```sh
git clone <repo>
cd xscan
```

That's it. No podman, kind, helm, or kubectl — a rule's only dependency is Go itself, and only to run its tests:

```sh
go test ./...              # unit + BDD (godog) suite, no cluster required
go tool gotestsum ./...    # same, nicer output
```

## Directory convention

Rules live under `rules/`, one YAML file per rule, in a directory that encodes what it targets:

- `rules/<provider>/<kind>/<rule-id>.yaml` for standalone providers (e.g. `rules/helm/Release/pinned-chart-version.yaml`)
- `rules/<family>/<provider>/<kind>/<rule-id>.yaml` for provider families (e.g. `rules/aws/s3/Bucket/no-public-acl.yaml`)
- `rules/kubernetes/<kind>/<rule-id>.yaml` for native Kubernetes objects

A rule's ID is derived from its path (minus `rules/` and `.yaml`) — no separate ID field to keep in sync.

## Anatomy of a rule

```yaml
title: S3 Bucket must not use a public-read ACL
description: >
  A publicly readable bucket ACL exposes objects to anyone on the internet
  unless overridden by an explicit bucket policy.
severity: high      # critical | high | medium | low | info — impact if exploited
likelihood: high    # critical | high | medium | low — how often/easily this is actually exploited or occurs
category: access-control

resourceSelectors:
  - provider: { family: aws, name: s3 }
    apiGroup: s3.aws.upbound.io
    version: "*"          # "*" matches any version
    kind: Bucket

check:
  path: spec.forProvider.acl
  operator: in                 # equals | notEquals | matches | notMatches | in | notIn | exists | notExists
  value: ["public-read", "public-read-write"]

remediation:
  message: 'Bucket "{{ .resource.metadata.name }}" has ACL "{{ .value }}", which allows public access.'
  links:
    - https://docs.aws.amazon.com/AmazonS3/latest/userguide/access-control-block-public-access.html
```

`severity` × `likelihood` produce the score deduction (`internal/engine/engine.go`'s `impactWeight`/`likelihoodWeight`) — pick both deliberately, not just severity. `check.path` supports `[*]` (every array element) and `[N]` (a specific index), e.g. `spec.containers[*].image`.

**Multiple selectors**: a rule can list more than one `resourceSelector` if the same check applies to more than one shape of resource — e.g. a native `Pod` and the same Pod wrapped by provider-kubernetes' `Object` (see `rules/kubernetes/Pod/no-latest-tag.yaml`). A selector can set `basePath` (re-root path evaluation into a nested field, e.g. `spec.forProvider.manifest`) and `when` (guard conditions, same operators as `check`, that must all hold before the check runs).

**Cluster-scoped and namespaced managed resources**: Crossplane v2 providers serve most managed resources twice, cluster-scoped in the classic API group (`s3.aws.upbound.io`) and namespaced in the same group with `.m.` added (`s3.aws.m.upbound.io`). A rule on an Upbound provider's kind lists a selector for each, and a ProviderConfig rule also selects `ClusterProviderConfig` in the `.m.` group. `TestUpboundRulesCoverBothScopes` fails if one is missing. The Controller's ClusterRole (`charts/xscan-controller/templates/clusterrole.yaml`) must grant every kind a built-in rule selects; `TestClusterRoleCoversBuiltinRules` fails until it does.

**Check the real CRDs**: run `make check-crds` after adding or changing a provider rule. It downloads the providers' CRDs and fails if a selected kind doesn't exist, or if the checked field isn't in the schema of the CRD's storage version. Such a rule could never match, so it would pass silently. When a provider renames a field between versions, give each name its own selector with `checkPath`.

See [rule schema reference](../reference/rule-schema.md) for the full field-by-field reference — every operator, every field, exact defaults.

## Testing a new rule

Write the failing scenario first, confirm it's actually red, then write the rule to make it pass — this applies to all non-trivial rule work, not just a formality.

Rule tests live under `features/rules/`, mirroring `rules/`'s directory structure exactly one level in — e.g. `rules/aws/s3/Bucket/no-public-acl.yaml` is tested by `features/rules/aws/s3/Bucket/no-public-acl.feature`. Add a scenario at the matching path (or a new file, for a new rule), following the existing Given/When/Then vocabulary — no new Go step code needed, the steps are already generic over rule ID and manifest content:

```gherkin
Feature: Scan <your resource> for security issues

  Background:
    Given the rule "aws/s3/Bucket/no-public-acl" is loaded

  Scenario: Detect <the violation>
    Given the following Kubernetes manifest:
      """
      <a manifest that should trigger the rule>
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/s3/Bucket/no-public-acl"
    And the violation severity should be "high"

  Scenario: Allow <the compliant case>
    Given the following Kubernetes manifest:
      """
      <a manifest that should NOT trigger the rule>
      """
    When I scan the manifest
    Then the scan should report 0 violations
```

Always include both the violating and the compliant case — a rule that can't fail to match anything isn't actually tested. Run `go test ./...` to confirm.

(`features/core/` is a separate space for engine-mechanic tests that aren't about any one rule's content — you won't need it for a normal rule contribution.)
