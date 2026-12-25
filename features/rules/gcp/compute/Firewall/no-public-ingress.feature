Feature: Scan GCP Firewall resources for security issues

  Background:
    Given the rule "gcp/compute/Firewall/no-public-ingress" is loaded

  Scenario: Detect a firewall rule allowing ingress from anywhere
    Given the following Kubernetes manifest:
      """
      apiVersion: compute.gcp.upbound.io/v1beta1
      kind: Firewall
      metadata:
        name: allow-all
      spec:
        forProvider:
          sourceRanges:
            - "0.0.0.0/0"
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "gcp/compute/Firewall/no-public-ingress"
    And the violation severity should be "high"

  Scenario: Allow a firewall rule scoped to a private range
    Given the following Kubernetes manifest:
      """
      apiVersion: compute.gcp.upbound.io/v1beta1
      kind: Firewall
      metadata:
        name: allow-internal
      spec:
        forProvider:
          sourceRanges:
            - "10.0.0.0/8"
      """
    When I scan the manifest
    Then the scan should report 0 violations
