Feature: Scan Pods for containers allowing privilege escalation

  Background:
    Given the rule "kubernetes/Pod/no-privilege-escalation" is loaded

  Scenario: Detect a container allowing privilege escalation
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
              allowPrivilegeEscalation: true
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-privilege-escalation"
    And the violation severity should be "high"

  Scenario: Allow a container that disallows privilege escalation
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
              allowPrivilegeEscalation: false
      """
    When I scan the manifest
    Then the scan should report 0 violations
