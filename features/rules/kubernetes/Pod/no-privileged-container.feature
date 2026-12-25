Feature: Scan Pods for privileged containers

  Background:
    Given the rule "kubernetes/Pod/no-privileged-container" is loaded

  Scenario: Detect a privileged container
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
            securityContext:
              privileged: true
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-privileged-container"
    And the violation severity should be "critical"

  Scenario: Allow a container that isn't privileged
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
            securityContext:
              privileged: false
      """
    When I scan the manifest
    Then the scan should report 0 violations
