Feature: One violation per matching element
  As a platform engineer
  I want each array element a check matches (via "[*]") to produce its own violation
  So that a Pod with several bad containers doesn't get silently under-reported as one issue

  Background:
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded

  Scenario: A Pod with three containers, two on "latest", reports two violations
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: multi-container-pod
      spec:
        containers:
          - name: sidecar-a
            image: nginx:latest
          - name: app
            image: myapp:1.4.2
          - name: sidecar-b
            image: envoy:latest
      """
    When I scan the manifest
    Then the scan should report 2 violations
    And the violation should reference rule "kubernetes/Pod/no-latest-tag"
