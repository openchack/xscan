Feature: Scan Pods for use of the host network namespace

  Background:
    Given the rule "kubernetes/Pod/no-host-network" is loaded

  Scenario: Detect a Pod using the host network namespace
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        hostNetwork: true
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-host-network"
    And the violation severity should be "high"

  Scenario: Allow a Pod that does not use the host network namespace
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        hostNetwork: false
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest
    Then the scan should report 0 violations
