Feature: Scan Pods for a configured seccomp profile

  Background:
    Given the rule "kubernetes/Pod/seccomp-profile-required" is loaded

  Scenario: Detect a Pod with no seccomp profile set
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/seccomp-profile-required"
    And the violation severity should be "medium"

  Scenario: Allow a Pod with a seccomp profile set
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        securityContext:
          seccompProfile:
            type: RuntimeDefault
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest
    Then the scan should report 0 violations
