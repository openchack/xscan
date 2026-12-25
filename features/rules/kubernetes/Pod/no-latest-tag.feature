Feature: Scan Kubernetes manifests for security issues
  As a platform engineer
  I want to scan Kubernetes/Crossplane manifests against xscan's rule set
  So that I can catch security issues before they reach the cluster

  Background:
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded

  Scenario: Detect a container image pinned to the "latest" tag
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-latest-tag"
    And the violation severity should be "medium"

  Scenario: Allow a container image pinned to a specific tag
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
    Then the scan should report 0 violations

  Scenario: Detect a "latest" tag in a Pod wrapped by provider-kubernetes' Object
    Given the following Kubernetes manifest:
      """
      apiVersion: kubernetes.crossplane.io/v1alpha2
      kind: Object
      metadata:
        name: my-pod
      spec:
        forProvider:
          manifest:
            apiVersion: v1
            kind: Pod
            metadata:
              name: nginx
            spec:
              containers:
                - name: nginx
                  image: nginx:latest
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-latest-tag"
    And the violation severity should be "medium"

  Scenario: Ignore an Object wrapping a manifest that isn't a Pod
    Given the following Kubernetes manifest:
      """
      apiVersion: kubernetes.crossplane.io/v1alpha2
      kind: Object
      metadata:
        name: my-configmap
      spec:
        forProvider:
          manifest:
            apiVersion: v1
            kind: ConfigMap
            metadata:
              name: cm
            data:
              image: nginx:latest
      """
    When I scan the manifest
    Then the scan should report 0 violations
