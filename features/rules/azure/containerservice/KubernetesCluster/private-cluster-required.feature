Feature: Scan Azure Kubernetes Service cluster resources for private API server access

  Background:
    Given the rule "azure/containerservice/KubernetesCluster/private-cluster-required" is loaded

  Scenario: Detect an AKS cluster with a publicly reachable API server
    Given the following Kubernetes manifest:
      """
      apiVersion: containerservice.azure.upbound.io/v1beta2
      kind: KubernetesCluster
      metadata:
        name: myakscluster
      spec:
        forProvider:
          privateClusterEnabled: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "azure/containerservice/KubernetesCluster/private-cluster-required"
    And the violation severity should be "medium"

  Scenario: Allow an AKS cluster with a private API server
    Given the following Kubernetes manifest:
      """
      apiVersion: containerservice.azure.upbound.io/v1beta2
      kind: KubernetesCluster
      metadata:
        name: myakscluster
      spec:
        forProvider:
          privateClusterEnabled: true
      """
    When I scan the manifest
    Then the scan should report 0 violations
