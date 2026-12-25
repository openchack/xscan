Feature: Scan ClusterRoles for wildcard verb access

  Background:
    Given the rule "kubernetes/ClusterRole/no-wildcard-verbs" is loaded

  Scenario: Detect a ClusterRole granting all verbs
    Given the following Kubernetes manifest:
      """
      apiVersion: rbac.authorization.k8s.io/v1
      kind: ClusterRole
      metadata:
        name: my-cluster-role
      rules:
        - apiGroups: [""]
          resources: ["pods"]
          verbs: ["*"]
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/ClusterRole/no-wildcard-verbs"
    And the violation severity should be "high"

  Scenario: Allow a ClusterRole scoped to specific verbs
    Given the following Kubernetes manifest:
      """
      apiVersion: rbac.authorization.k8s.io/v1
      kind: ClusterRole
      metadata:
        name: my-cluster-role
      rules:
        - apiGroups: [""]
          resources: ["pods"]
          verbs: ["get", "list"]
      """
    When I scan the manifest
    Then the scan should report 0 violations
