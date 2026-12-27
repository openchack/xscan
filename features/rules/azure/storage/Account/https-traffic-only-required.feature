Feature: Scan Azure Storage Account resources for HTTPS-only traffic

  Background:
    Given the rule "azure/storage/Account/https-traffic-only-required" is loaded

  Scenario: Detect a Storage Account that allows non-HTTPS traffic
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
          enableHttpsTrafficOnly: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "azure/storage/Account/https-traffic-only-required"
    And the violation severity should be "high"

  Scenario: Allow a Storage Account that requires HTTPS traffic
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
          enableHttpsTrafficOnly: true
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Detect plain HTTP allowed in v1beta3, where the field is httpsTrafficOnlyEnabled
    Given the following Kubernetes manifest:
      """
      apiVersion: storage.azure.upbound.io/v1beta3
      kind: Account
      metadata:
        name: mystorageaccount
      spec:
        forProvider:
          location: westeurope
          httpsTrafficOnlyEnabled: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "azure/storage/Account/https-traffic-only-required"

  Scenario: Allow HTTPS-only in v1beta3
    Given the following Kubernetes manifest:
      """
      apiVersion: storage.azure.upbound.io/v1beta3
      kind: Account
      metadata:
        name: mystorageaccount
      spec:
        forProvider:
          location: westeurope
          httpsTrafficOnlyEnabled: true
      """
    When I scan the manifest
    Then the scan should report 0 violations
