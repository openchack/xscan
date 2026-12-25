Feature: Scan Pods for automounting the ServiceAccount token

  Background:
    Given the rule "kubernetes/Pod/no-automount-service-account-token" is loaded

  Scenario: Detect a Pod automounting its ServiceAccount token
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        automountServiceAccountToken: true
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-automount-service-account-token"
    And the violation severity should be "medium"

  Scenario: Allow a Pod that does not automount its ServiceAccount token
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        automountServiceAccountToken: false
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest
    Then the scan should report 0 violations
