Feature: Scan GCP GKE Cluster resources for private nodes

  Background:
    Given the rule "gcp/container/Cluster/private-cluster-required" is loaded

  Scenario: Detect a GKE cluster without private nodes enabled
    Given the following Kubernetes manifest:
      """
      apiVersion: container.gcp.upbound.io/v1beta1
      kind: Cluster
      metadata:
        name: my-cluster
      spec:
        forProvider:
          location: us-central1
          privateClusterConfig:
            - enablePrivateNodes: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "gcp/container/Cluster/private-cluster-required"
    And the violation severity should be "high"

  Scenario: Allow a GKE cluster with private nodes enabled
    Given the following Kubernetes manifest:
      """
      apiVersion: container.gcp.upbound.io/v1beta1
      kind: Cluster
      metadata:
        name: my-cluster
      spec:
        forProvider:
          location: us-central1
          privateClusterConfig:
            - enablePrivateNodes: true
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Detect public nodes in v1beta2, where privateClusterConfig is an object
    Given the following Kubernetes manifest:
      """
      apiVersion: container.gcp.upbound.io/v1beta2
      kind: Cluster
      metadata:
        name: my-cluster
      spec:
        forProvider:
          location: us-central1
          privateClusterConfig:
            enablePrivateNodes: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "gcp/container/Cluster/private-cluster-required"
