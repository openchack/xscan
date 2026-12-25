Feature: Scan Pods for containers explicitly running as root

  Background:
    Given the rule "kubernetes/Pod/run-as-non-root" is loaded

  Scenario: Detect a container explicitly allowed to run as root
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
              runAsNonRoot: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/run-as-non-root"
    And the violation severity should be "high"

  Scenario: Allow a container that explicitly runs as non-root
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
              runAsNonRoot: true
      """
    When I scan the manifest
    Then the scan should report 0 violations
