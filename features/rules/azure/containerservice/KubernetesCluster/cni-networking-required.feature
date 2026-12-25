Feature: Scan Azure Kubernetes Service cluster resources for security issues

  Background:
    Given the rule "azure/containerservice/KubernetesCluster/cni-networking-required" is loaded

  Scenario: Detect an AKS cluster not using Azure CNI networking
    Given the following Kubernetes manifest:
      """
      apiVersion: containerservice.azure.upbound.io/v1beta2
      kind: KubernetesCluster
      metadata:
        name: myakscluster
      spec:
        forProvider:
          networkProfile:
            networkPlugin: kubenet
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "azure/containerservice/KubernetesCluster/cni-networking-required"
    And the violation severity should be "medium"

  Scenario: Allow an AKS cluster using Azure CNI networking
    Given the following Kubernetes manifest:
      """
      apiVersion: containerservice.azure.upbound.io/v1beta2
      kind: KubernetesCluster
      metadata:
        name: myakscluster
      spec:
        forProvider:
          networkProfile:
            networkPlugin: azure
      """
    When I scan the manifest
    Then the scan should report 0 violations
