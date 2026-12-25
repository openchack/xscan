# PLANNED — not implemented. No step definitions exist for this file yet, and
# it is deliberately outside the "features/" directory godog scans (see
# features-planned/README.md), so it doesn't break `go test ./...`.
#
# This is the target spec for a graph/cross-resource check capability, the
# gap tracked in docs/limitations.md under "Single-resource checks only — no
# cross-resource/graph checks." Modeled on the general graph-check pattern
# used by other IaC scanners (nodes = resources, edges = connections between
# them), scoped down to
# connection types xscan can derive from fields already on Kubernetes/
# Crossplane resources: label selectors, ownerReferences, and name
# references — not full Terraform-style graph resolution.
#
# When this is implemented, move the scenarios below into features/core/ (or
# a new features/graph/) and write the matching step definitions; delete
# this file and features-planned/ once nothing references it anymore.

Feature: Cross-resource (graph) checks
  As a platform engineer
  I want rules that can assert a relationship between two different resources
  So that I can catch misconfigurations no single-resource check can see —
  like a Service that selects nothing, or a Pod referencing a ServiceAccount
  that was never created.

  Background:
    Given graph checks are enabled

  Scenario: A Service's label selector matches at least one Pod
    Given the rule "kubernetes/Service/selector-must-match-a-pod" is loaded
    And the following Kubernetes manifests:
      """
      apiVersion: v1
      kind: Service
      metadata:
        name: web
        namespace: default
      spec:
        selector:
          app: web
        ports:
          - port: 80
      ---
      apiVersion: v1
      kind: Pod
      metadata:
        name: web-1
        namespace: default
        labels:
          app: web
      spec:
        containers:
          - name: web
            image: web:1.0.0
      """
    When I scan the manifests as a connected graph
    Then the scan should report 0 violations

  Scenario: A Service's label selector matches no Pod in the same manifest set
    Given the rule "kubernetes/Service/selector-must-match-a-pod" is loaded
    And the following Kubernetes manifests:
      """
      apiVersion: v1
      kind: Service
      metadata:
        name: web
        namespace: default
      spec:
        selector:
          app: web
        ports:
          - port: 80
      """
    When I scan the manifests as a connected graph
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Service/selector-must-match-a-pod"
    And the violation should explain that no Pod matches the Service's selector

  Scenario: A Pod's serviceAccountName references a ServiceAccount that doesn't exist
    Given the rule "kubernetes/Pod/service-account-must-exist" is loaded
    And the following Kubernetes manifests:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: worker
        namespace: default
      spec:
        serviceAccountName: worker-sa
        containers:
          - name: worker
            image: worker:1.0.0
      """
    When I scan the manifests as a connected graph
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/service-account-must-exist"

  Scenario: A Pod's serviceAccountName references a ServiceAccount that exists
    Given the rule "kubernetes/Pod/service-account-must-exist" is loaded
    And the following Kubernetes manifests:
      """
      apiVersion: v1
      kind: ServiceAccount
      metadata:
        name: worker-sa
        namespace: default
      ---
      apiVersion: v1
      kind: Pod
      metadata:
        name: worker
        namespace: default
      spec:
        serviceAccountName: worker-sa
        containers:
          - name: worker
            image: worker:1.0.0
      """
    When I scan the manifests as a connected graph
    Then the scan should report 0 violations

  Scenario: An Ingress backend references a Service that doesn't exist
    Given the rule "kubernetes/Ingress/backend-service-must-exist" is loaded
    And the following Kubernetes manifests:
      """
      apiVersion: networking.k8s.io/v1
      kind: Ingress
      metadata:
        name: site
        namespace: default
      spec:
        rules:
          - http:
              paths:
                - path: /
                  pathType: Prefix
                  backend:
                    service:
                      name: web
                      port:
                        number: 80
      """
    When I scan the manifests as a connected graph
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Ingress/backend-service-must-exist"

  Scenario: A graph check only considers resources within the same scan, not the live cluster
    Given the rule "kubernetes/Pod/service-account-must-exist" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: worker
        namespace: default
      spec:
        serviceAccountName: default
        containers:
          - name: worker
            image: worker:1.0.0
      """
    When I scan the manifest as a connected graph
    Then the scan should report 1 violation
    # Even though every namespace has an implicit "default" ServiceAccount in
    # a real cluster, the CLI's graph is built only from the files it was
    # given — this documents that as expected behavior, not a bug, and is
    # exactly why the Controller's version of this check (which does have
    # access to the live cluster via its watch cache) may need to behave
    # differently. See docs/limitations.md once this ships.
