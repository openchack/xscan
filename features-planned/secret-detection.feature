# PLANNED — not implemented. No step definitions exist for this file yet,
# and it is deliberately outside the "features/" directory godog scans (see
# features-planned/README.md), so it doesn't break `go test ./...`.
#
# From the feature-mapping discussion: the single highest-value item
# identified — generic, provider-agnostic detection of a likely secret
# (API key, token, password) embedded as a literal string anywhere in a
# scanned manifest, rather than something tied to one provider's schema the
# way every other rule today is. Modeled on the general "secret detection
# via regex/keyword/entropy" pattern other scanners use, scoped to what
# xscan can check without a network call or an external secret-scanning
# dependency: regex for known credential shapes (AWS access keys, generic
# bearer tokens) plus a
# high-entropy-string heuristic for anything else that looks like a secret
# but doesn't match a known pattern.

Feature: Generic secret detection
  As a platform engineer
  I want xscan to flag a likely secret embedded directly in any manifest field
  So that a committed API key or token gets caught regardless of which
  provider or field it's sitting in, not just the one Terraform-inline-HCL
  field the existing regex rule happened to cover

  Background:
    Given the rule "kubernetes/no-embedded-secret" is loaded

  Scenario: A literal high-entropy string in a Pod's env value is flagged
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: worker
      spec:
        containers:
          - name: worker
            image: worker:1.0.0
            env:
              - name: API_TOKEN
                value: "sk_live_9f8a7b6c5d4e3f2a1b0c9d8e7f6a5b4c3d2e1f0a"
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/no-embedded-secret"

  Scenario: A recognizable AWS access key literal is flagged by pattern, not just entropy
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: ConfigMap
      metadata:
        name: app-config
      data:
        AWS_ACCESS_KEY_ID: "AKIAIOSFODNN7EXAMPLE"
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/no-embedded-secret"

  Scenario: An ordinary, low-entropy config value is not flagged
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: ConfigMap
      metadata:
        name: app-config
      data:
        ENVIRONMENT: "production"
        LOG_LEVEL: "info"
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: A reference to a real Kubernetes Secret (not a literal value) is not flagged
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: worker
      spec:
        containers:
          - name: worker
            image: worker:1.0.0
            env:
              - name: API_TOKEN
                valueFrom:
                  secretKeyRef:
                    name: worker-secrets
                    key: api-token
      """
    When I scan the manifest
    Then the scan should report 0 violations
    # This is the correct, recommended way to supply a secret to a Pod —
    # flagging it would be pure noise and would actively discourage the
    # secure pattern in favor of the insecure one this rule exists to catch.

  Scenario: A Kubernetes Secret resource's own data is not flagged
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Secret
      metadata:
        name: worker-secrets
      type: Opaque
      data:
        api-token: c2tfbGl2ZV85ZjhhN2I2YzVkNGUzZjJhMWIwYzlkOGU3ZjZhNWI0YzNkMmUxZjBh
      """
    When I scan the manifest
    Then the scan should report 0 violations
    # A Secret object's entire purpose is to hold secret material (base64-
    # encoded, not encrypted — a separate, already-known Kubernetes
    # limitation). Flagging every Secret's data would be constant,
    # content-free noise; this rule needs an explicit exclusion for kind
    # Secret once implemented, not an oversight to fix later.
