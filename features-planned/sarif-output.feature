# PLANNED — not implemented. No step definitions exist for this file yet,
# and it is deliberately outside the "features/" directory godog scans (see
# features-planned/README.md), so it doesn't break `go test ./...`.
#
# From the feature-mapping discussion: the cheapest high-leverage
# item identified — a SARIF 2.1.0 serializer over the CLI's existing
# xscan.Report, alongside the current "text"/"json" --format values. SARIF is
# what GitHub's code-scanning / Security tab natively ingests, so this is
# what turns a CI run into PR-level inline findings "for free," with zero
# change to how a violation is computed — purely a new printReport branch.

Feature: SARIF output format
  As a developer with xscan wired into a GitHub Actions pipeline
  I want violations in SARIF format
  So that GitHub's code-scanning / Security tab shows them as native,
  PR-level findings instead of buried CI log text

  Background:
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded

  Scenario: A violation produces a valid SARIF result
    Given the following Kubernetes manifest in file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I scan the manifest with output format "sarif"
    Then the output should be a valid SARIF 2.1.0 document
    And it should contain exactly 1 result
    And result 1's ruleId should be "kubernetes/Pod/no-latest-tag"
    And result 1's level should be "warning"
    # Severity-to-SARIF-level mapping: critical/high -> "error",
    # medium/low -> "warning", info -> "note". no-latest-tag is medium.
    And result 1's location should reference file "pod.yaml"

  Scenario: A clean scan produces a valid SARIF document with zero results
    Given the following Kubernetes manifest in file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest with output format "sarif"
    Then the output should be a valid SARIF 2.1.0 document
    And it should contain exactly 0 results
    # A clean run must still exit 0 and still produce a well-formed SARIF
    # document (an empty "results" array) — not an error, and not an
    # omitted/null results field, since GitHub's SARIF upload action
    # rejects a malformed document either way.

  Scenario: Every severity maps to its documented SARIF level
    Given violations of severity "critical", "high", "medium", "low", and "info"
    When I convert them to SARIF
    Then the SARIF levels should be "error", "error", "warning", "warning", "note" respectively
