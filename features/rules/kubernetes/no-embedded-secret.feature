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
                value: "tok_c85e1767e6eb6bac3ca927b0dfd99fef50669fdba7a2"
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
        api-token: dG9rX2M4NWUxNzY3ZTZlYjZiYWMzY2E5MjdiMGRmZDk5ZmVmNTA2NjlmZGJhN2Ey
      """
    When I scan the manifest
    Then the scan should report 0 violations
    # A Secret object's entire purpose is to hold secret material (base64-
    # encoded, not encrypted — a separate, already-known Kubernetes
    # limitation). Flagging every Secret's data would be constant,
    # content-free noise; this rule needs an explicit exclusion for kind
    # Secret once implemented, not an oversight to fix later.

  Scenario: The finding names the field, never the secret itself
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
    Then the violation message should contain "data.AWS_ACCESS_KEY_ID"
    And the violation message should not contain "AKIAIOSFODNN7EXAMPLE"

  Scenario: A password in a connection URL is flagged in any field of a managed resource
    Given the following Kubernetes manifest:
      """
      apiVersion: helm.crossplane.io/v1beta1
      kind: Release
      metadata:
        name: orders
      spec:
        forProvider:
          chart:
            name: orders
            version: 1.4.2
          values:
            database:
              url: postgres://orders:Zx81kQp2vLm7@orders-db:5432/orders
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation message should contain "spec.forProvider.values.database.url"

  Scenario: A literal password in a namespaced managed resource is flagged
    Given the following Kubernetes manifest:
      """
      apiVersion: rds.aws.m.upbound.io/v1beta1
      kind: Instance
      metadata:
        name: orders-db
        namespace: payments
      spec:
        forProvider:
          region: us-east-1
          masterPassword: "q7Vn2Lx9Pd4Rk8Wz"
      """
    When I scan the manifest
    Then the scan should report 1 violation

  Scenario: Digests, checksums and placeholders are not secrets
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: worker
        annotations:
          checksum/config: 3f2a9c4e8b1d7f6a0e5c2b9d8a7f6e5d4c3b2a1f0e9d8c7b6a5f4e3d2c1b0a9f
      spec:
        containers:
          - name: worker
            image: worker@sha256:9b2a7c4e1d8f3a6b5c0e7d2f9a4b1c8e3d6f5a2b7c0e9d4f1a8b3c6e5d2f7a0b
            env:
              - name: DB_PASSWORD
                value: "${DB_PASSWORD}"
              - name: TOKEN_FILE
                value: /var/run/secrets/tokens/api-token
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: A SealedSecret's encrypted data is not flagged
    Given the following Kubernetes manifest:
      """
      apiVersion: bitnami.com/v1alpha1
      kind: SealedSecret
      metadata:
        name: worker-secrets
      spec:
        encryptedData:
          api-token: AgBy3i4OJSWK+PiTySYZZA9rO43cGDEq7Kx2LmPq9Wv8Nz1Rt5Ys6Uh3Jb4Fd0Gc
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: The observed status of a resource is not scanned
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: ConfigMap
      metadata:
        name: app-config
      data:
        LOG_LEVEL: info
      status:
        token: "c85e1767e6eb6bac3ca927b0dfd99fef50669fdba7a2"
      """
    When I scan the manifest
    Then the scan should report 0 violations
