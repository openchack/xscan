Feature: Scan Vault Mount resources for seal wrap

  Background:
    Given the rule "vault/Mount/seal-wrap-required" is loaded

  Scenario: Detect a secrets mount without seal wrap enabled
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
          sealWrap: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "vault/Mount/seal-wrap-required"
    And the violation severity should be "low"

  Scenario: Allow a secrets mount with seal wrap enabled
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
          sealWrap: true
      """
    When I scan the manifest
    Then the scan should report 0 violations
