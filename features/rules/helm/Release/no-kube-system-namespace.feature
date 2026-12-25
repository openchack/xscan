Feature: Scan Helm Releases for targeting kube-system

  Background:
    Given the rule "helm/Release/no-kube-system-namespace" is loaded

  Scenario: Detect a Helm Release targeting kube-system
    Given the following Kubernetes manifest:
      """
      apiVersion: helm.crossplane.io/v1beta1
      kind: Release
      metadata:
        name: my-release
      spec:
        forProvider:
          namespace: kube-system
          chart:
            name: mychart
            repository: https://charts.example.com
            version: 1.2.3
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "helm/Release/no-kube-system-namespace"
    And the violation severity should be "medium"

  Scenario: Allow a Helm Release targeting another namespace
    Given the following Kubernetes manifest:
      """
      apiVersion: helm.crossplane.io/v1beta1
      kind: Release
      metadata:
        name: my-release
      spec:
        forProvider:
          namespace: my-app
          chart:
            name: mychart
            repository: https://charts.example.com
            version: 1.2.3
      """
    When I scan the manifest
    Then the scan should report 0 violations
