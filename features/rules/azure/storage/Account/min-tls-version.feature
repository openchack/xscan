Feature: Scan Azure Storage Account resources for minimum TLS version

  Background:
    Given the rule "azure/storage/Account/min-tls-version" is loaded

  Scenario: Detect a Storage Account allowing an outdated minimum TLS version
    Given the following Kubernetes manifest:
      """
      apiVersion: storage.azure.upbound.io/v1beta1
      kind: Account
      metadata:
        name: mystorageaccount
      spec:
        forProvider:
          location: East US
          resourceGroupName: my-rg
          accountTier: Standard
          accountReplicationType: LRS
          minTlsVersion: TLS1_0
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "azure/storage/Account/min-tls-version"
    And the violation severity should be "high"

  Scenario: Allow a Storage Account requiring a modern minimum TLS version
    Given the following Kubernetes manifest:
      """
      apiVersion: storage.azure.upbound.io/v1beta1
      kind: Account
      metadata:
        name: mystorageaccount
      spec:
        forProvider:
          location: East US
          resourceGroupName: my-rg
          accountTier: Standard
          accountReplicationType: LRS
          minTlsVersion: TLS1_2
      """
    When I scan the manifest
    Then the scan should report 0 violations
