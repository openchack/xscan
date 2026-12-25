Feature: Scan Azure Key Vault resources for purge protection

  Background:
    Given the rule "azure/keyvault/Vault/purge-protection-required" is loaded

  Scenario: Detect a Key Vault without purge protection enabled
    Given the following Kubernetes manifest:
      """
      apiVersion: keyvault.azure.upbound.io/v1beta1
      kind: Vault
      metadata:
        name: my-vault
      spec:
        forProvider:
          location: East US
          resourceGroupName: my-rg
          skuName: standard
          tenantId: 00000000-0000-0000-0000-000000000000
          purgeProtectionEnabled: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "azure/keyvault/Vault/purge-protection-required"
    And the violation severity should be "medium"

  Scenario: Allow a Key Vault with purge protection enabled
    Given the following Kubernetes manifest:
      """
      apiVersion: keyvault.azure.upbound.io/v1beta1
      kind: Vault
      metadata:
        name: my-vault
      spec:
        forProvider:
          location: East US
          resourceGroupName: my-rg
          skuName: standard
          tenantId: 00000000-0000-0000-0000-000000000000
          purgeProtectionEnabled: true
      """
    When I scan the manifest
    Then the scan should report 0 violations
