Feature: Scan GCP Compute Instance resources for public IP access

  Background:
    Given the rule "gcp/compute/Instance/no-public-ip" is loaded

  Scenario: Detect a Compute instance with a public IP configured
    Given the following Kubernetes manifest:
      """
      apiVersion: compute.gcp.upbound.io/v1beta1
      kind: Instance
      metadata:
        name: my-instance
      spec:
        forProvider:
          zone: us-central1-a
          machineType: e2-medium
          networkInterface:
            - network: default
              accessConfig:
                - {}
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "gcp/compute/Instance/no-public-ip"
    And the violation severity should be "medium"

  Scenario: Allow a Compute instance with no public IP
    Given the following Kubernetes manifest:
      """
      apiVersion: compute.gcp.upbound.io/v1beta1
      kind: Instance
      metadata:
        name: my-instance
      spec:
        forProvider:
          zone: us-central1-a
          machineType: e2-medium
          networkInterface:
            - network: default
      """
    When I scan the manifest
    Then the scan should report 0 violations
