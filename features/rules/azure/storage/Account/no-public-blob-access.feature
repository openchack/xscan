Feature: Scan Azure Storage Account resources for security issues

  Background:
    Given the rule "azure/storage/Account/no-public-blob-access" is loaded

  Scenario: Detect a storage account allowing public blob access
    Given the following Kubernetes manifest:
      """
      apiVersion: storage.azure.upbound.io/v1beta1
      kind: Account
      metadata:
        name: mystorageaccount
      spec:
        forProvider:
          allowNestedItemsToBePublic: true
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "azure/storage/Account/no-public-blob-access"
    And the violation severity should be "high"

  Scenario: Allow a storage account with public blob access disabled
    Given the following Kubernetes manifest:
      """
      apiVersion: storage.azure.upbound.io/v1beta1
      kind: Account
      metadata:
        name: mystorageaccount
      spec:
        forProvider:
          allowNestedItemsToBePublic: false
      """
    When I scan the manifest
    Then the scan should report 0 violations
