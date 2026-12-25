Feature: Scan Pods for sharing the host's process namespace

  Background:
    Given the rule "kubernetes/Pod/no-host-pid" is loaded

  Scenario: Detect a Pod sharing the host's process namespace
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        hostPID: true
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-host-pid"
    And the violation severity should be "high"

  Scenario: Allow a Pod that does not share the host's process namespace
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        hostPID: false
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest
    Then the scan should report 0 violations
