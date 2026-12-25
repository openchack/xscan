# Planned features

`.feature` files here are target specs for capabilities that don't exist
yet — written first, deliberately, per this project's test-first convention
(see [CONTRIBUTING.md](../CONTRIBUTING.md#test-first-for-non-trivial-changes)).

They're kept **outside** `features/`, which `go test ./...` actually runs via
godog (`features_test.go`'s `Strict: true` fails the build on any step with
no matching definition) — so a file in here can describe desired behavior,
including steps that don't exist yet, without breaking the build.

When a feature here gets built: write the step definitions, move the
`.feature` file into `features/` (or the relevant component's `features/`
directory), confirm it runs red-to-green against the real implementation,
and delete it from here. A stale file in this directory with no matching
work in progress should be deleted, not kept as aspirational documentation.

## Current contents

Ranked roughly by value-to-effort (see the IaC-scanner feature-mapping
discussion this came from); none started.

- [`secret-detection.feature`](secret-detection.feature) — generic,
  provider-agnostic detection of a likely secret (regex for known
  credential shapes + a high-entropy-string heuristic) embedded as a
  literal value in any manifest field, not just the one Terraform-inline-HCL
  field the existing `inline-config-no-hardcoded-credentials`-style rule
  covered (that rule no longer exists — see "HCL is out of scope" below).
  Highest identified value: the most common real IaC mistake, and it's
  provider-agnostic rather than needing one rule per provider.
- [`sarif-output.feature`](sarif-output.feature) — a SARIF 2.1.0 `--format`
  option alongside `text`/`json`, so a CI run's findings show up natively in
  GitHub's code-scanning / Security tab as PR-level results, not just CI log
  text. Cheapest item here: a new serializer over the existing
  `xscan.Report`, no change to how a violation is computed.
- [`inline-skip-annotation.feature`](inline-skip-annotation.feature) — a
  `xscan.openchack.com/skip` annotation to suppress a rule directly on the
  resource that triggers it, self-documenting and travelling with the
  manifest. A different mechanism from the exceptions system
  ([`exceptions.go`](../exceptions.go)), not a replacement for it — see the
  scenario in this file that spells out the semantic difference (skip =
  "doesn't apply, never shown"; exception = "accepted risk, shown
  acknowledged").
- [`kustomize-scanning.feature`](kustomize-scanning.feature) — render a
  directory's `kustomization.yaml` (via `kustomize build` or equivalent)
  before scanning, so overlay-introduced violations are actually caught.
  Still YAML/Kubernetes-native, so it's coverage breadth, not scope creep —
  contrast with Dockerfile scanning, which was considered in the same
  discussion and **deliberately excluded**: a Dockerfile is a different DSL
  entirely, not YAML, the same structural mismatch that got
  Terraform/OpenTofu removed (see `docs/limitations.md`'s "HCL-based IaC...
  is out of scope, by design" note) — there's no spec file for it here
  because it isn't planned, not because it was forgotten.
- [`graph-checks.feature`](graph-checks.feature) — cross-resource/graph
  checks (Service selector → Pod, Pod → ServiceAccount, Ingress → Service),
  the gap tracked in [docs/limitations.md](../docs/limitations.md) as
  "Single-resource checks only — no cross-resource/graph checks."
