Feature: Scan Azure Kubernetes Service cluster resources for RBAC

  Background:
    Given the rule "azure/containerservice/KubernetesCluster/rbac-required" is loaded

  Scenario: Detect an AKS cluster with Kubernetes RBAC disabled
    Given the following Kubernetes manifest:
      """
      apiVersion: containerservice.azure.upbound.io/v1beta2
      kind: KubernetesCluster
      metadata:
        name: myakscluster
      spec:
        forProvider:
          roleBasedAccessControlEnabled: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "azure/containerservice/KubernetesCluster/rbac-required"
    And the violation severity should be "high"

  Scenario: Allow an AKS cluster with Kubernetes RBAC enabled
    Given the following Kubernetes manifest:
      """
      apiVersion: containerservice.azure.upbound.io/v1beta2
      kind: KubernetesCluster
      metadata:
        name: myakscluster
      spec:
        forProvider:
          roleBasedAccessControlEnabled: true
      """
    When I scan the manifest
    Then the scan should report 0 violations
