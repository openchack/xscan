Feature: Scan Vault Mount resources for audit log field exclusions

  Background:
    Given the rule "vault/Mount/no-audit-log-exclusion" is loaded

  Scenario: Detect a secrets mount excluding fields from audit HMAC hashing
    Given the following Kubernetes manifest:
      """
      apiVersion: vault.vault.m.upbound.io/v1alpha1
      kind: Mount
      metadata:
        name: my-mount
      spec:
        forProvider:
          path: secret/myapp
          type: kv
          auditNonHmacRequestKeys: ["password"]
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "vault/Mount/no-audit-log-exclusion"
    And the violation severity should be "high"

  Scenario: Allow a secrets mount that does not exclude fields from audit HMAC hashing
    Given the following Kubernetes manifest:
      """
      apiVersion: vault.vault.m.upbound.io/v1alpha1
      kind: Mount
      metadata:
        name: my-mount
      spec:
        forProvider:
          path: secret/myapp
          type: kv
      """
    When I scan the manifest
    Then the scan should report 0 violations
