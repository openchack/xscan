Feature: Scan Helm Release resources for security issues

  Background:
    Given the rule "helm/Release/pinned-chart-version" is loaded

  Scenario: Detect a Helm Release without a pinned chart version
    Given the following Kubernetes manifest:
      """
      apiVersion: helm.crossplane.io/v1beta1
      kind: Release
      metadata:
        name: my-release
      spec:
        forProvider:
          chart:
            name: mychart
            repository: https://charts.example.com
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "helm/Release/pinned-chart-version"
    And the violation severity should be "medium"

  Scenario: Allow a Helm Release with a pinned chart version
    Given the following Kubernetes manifest:
      """
      apiVersion: helm.crossplane.io/v1beta1
      kind: Release
      metadata:
        name: my-release
      spec:
        forProvider:
          chart:
            name: mychart
            repository: https://charts.example.com
            version: 1.2.3
      """
    When I scan the manifest
    Then the scan should report 0 violations
