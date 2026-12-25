Feature: Scan Pods for dangerous added Linux capabilities

  Background:
    Given the rule "kubernetes/Pod/no-dangerous-capabilities-added" is loaded

  Scenario: Detect a container adding a dangerous capability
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
              capabilities:
                add: ["SYS_ADMIN"]
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-dangerous-capabilities-added"
    And the violation severity should be "high"

  Scenario: Allow a container adding only a benign capability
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
              capabilities:
                add: ["CHOWN"]
      """
    When I scan the manifest
    Then the scan should report 0 violations
