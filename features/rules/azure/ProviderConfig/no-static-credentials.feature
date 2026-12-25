Feature: Scan Azure ProviderConfig resources for static credentials

  Background:
    Given the rule "azure/ProviderConfig/no-static-credentials" is loaded

  Scenario: Detect a ProviderConfig using a static Secret credential
    Given the following Kubernetes manifest:
      """
      apiVersion: azure.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        credentials:
          source: Secret
          secretRef:
            namespace: crossplane-system
            name: azure-creds
            key: creds
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "azure/ProviderConfig/no-static-credentials"
    And the violation severity should be "high"

  Scenario: Allow a ProviderConfig using workload identity
    Given the following Kubernetes manifest:
      """
      apiVersion: azure.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        credentials:
          source: InjectedIdentity
      """
    When I scan the manifest
    Then the scan should report 0 violations
