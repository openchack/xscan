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

  Scenario: Detect a ProviderConfig reading a static key from a file
    Given the following Kubernetes manifest:
      """
      apiVersion: azure.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        credentials:
          source: Filesystem
          fs:
            path: /var/run/secrets/azure/creds.json
      """
    When I scan the manifest
    Then the scan should report 1 violation

  Scenario: Allow a ProviderConfig using Azure Workload Identity
    Given the following Kubernetes manifest:
      """
      apiVersion: azure.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        subscriptionID: 00000000-0000-0000-0000-000000000000
        tenantID: 00000000-0000-0000-0000-000000000000
        clientID: 00000000-0000-0000-0000-000000000000
        credentials:
          source: OIDCTokenFile
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Allow a ProviderConfig using a user-assigned managed identity
    Given the following Kubernetes manifest:
      """
      apiVersion: azure.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        subscriptionID: 00000000-0000-0000-0000-000000000000
        tenantID: 00000000-0000-0000-0000-000000000000
        clientID: 00000000-0000-0000-0000-000000000000
        credentials:
          source: UserAssignedManagedIdentity
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Allow a ProviderConfig using a system-assigned managed identity
    Given the following Kubernetes manifest:
      """
      apiVersion: azure.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        subscriptionID: 00000000-0000-0000-0000-000000000000
        tenantID: 00000000-0000-0000-0000-000000000000
        credentials:
          source: SystemAssignedManagedIdentity
      """
    When I scan the manifest
    Then the scan should report 0 violations
