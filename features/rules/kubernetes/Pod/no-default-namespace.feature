Feature: Scan resources for deployment to the default namespace

  Background:
    Given the rule "kubernetes/Pod/no-default-namespace" is loaded

  Scenario: Detect a Pod deployed to the default namespace
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
        namespace: default
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-default-namespace"
    And the violation severity should be "low"

  Scenario: Allow a Pod deployed to a non-default namespace
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
        namespace: production
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I scan the manifest
    Then the scan should report 0 violations
