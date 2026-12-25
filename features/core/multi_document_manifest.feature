Feature: Scan a multi-document manifest file
  As a platform engineer
  I want a single file with several "---"-separated resources scanned as a whole
  So that scanning matches how real manifest files (and `xscan`'s own file scanning) work

  Background:
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded

  Scenario: A violation in the second document of a multi-document file is still found
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: good-pod
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
      ---
      apiVersion: v1
      kind: Pod
      metadata:
        name: bad-pod
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-latest-tag"

  Scenario: A multi-document file with no violations reports none
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: good-pod-1
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
      ---
      apiVersion: v1
      kind: Pod
      metadata:
        name: good-pod-2
      spec:
        containers:
          - name: nginx
            image: nginx:1.28.0
      """
    When I scan the manifest
    Then the scan should report 0 violations
