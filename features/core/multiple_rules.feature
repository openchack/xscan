Feature: Evaluate multiple loaded rules against the same resource
  As a platform engineer
  I want every loaded rule checked against a resource, not just the first match
  So that a real scan (which always loads the full rule set) reports every issue at once

  Background:
    Given the rule "kubernetes/Pod/no-privileged-container" is loaded
    And the rule "kubernetes/Pod/no-latest-tag" is loaded

  Scenario: A privileged Pod running "latest" trips both rules at once
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: doubly-bad-pod
      spec:
        containers:
          - name: nginx
            image: nginx:latest
            securityContext:
              privileged: true
      """
    When I scan the manifest
    Then the scan should report 2 violations
    And the violation should reference rule "kubernetes/Pod/no-privileged-container"
    And the violation should reference rule "kubernetes/Pod/no-latest-tag"

  Scenario: A compliant Pod trips neither rule
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: clean-pod
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
            securityContext:
              privileged: false
      """
    When I scan the manifest
    Then the scan should report 0 violations
