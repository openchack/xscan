Feature: Report scoring
  As a platform engineer
  I want the report score to reflect OWASP-style Risk = Impact x Likelihood per violation
  So that --min-score gating (see docs/cli.md) reflects actual, weighted risk

  Background:
    Given the rule "kubernetes/Pod/no-privileged-container" is loaded
    And the rule "kubernetes/Pod/no-latest-tag" is loaded

  Scenario: A clean resource scores 100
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
      """
    When I scan the manifest
    Then the report score should be 100

  Scenario: One critical/medium violation and one medium/medium violation deduct 16 points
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
    Then the report score should be 84
