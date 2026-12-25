Feature: Scan ClusterRoles for wildcard resource access

  Background:
    Given the rule "kubernetes/ClusterRole/no-wildcard-resources" is loaded

  Scenario: Detect a ClusterRole granting access to all resources
    Given the following Kubernetes manifest:
      """
      apiVersion: rbac.authorization.k8s.io/v1
      kind: ClusterRole
      metadata:
        name: my-cluster-role
      rules:
        - apiGroups: [""]
          resources: ["*"]
          verbs: ["get", "list"]
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/ClusterRole/no-wildcard-resources"
    And the violation severity should be "high"

  Scenario: Allow a ClusterRole scoped to specific resources
    Given the following Kubernetes manifest:
      """
      apiVersion: rbac.authorization.k8s.io/v1
      kind: ClusterRole
      metadata:
        name: my-cluster-role
      rules:
        - apiGroups: [""]
          resources: ["pods", "configmaps"]
          verbs: ["get", "list"]
      """
    When I scan the manifest
    Then the scan should report 0 violations
