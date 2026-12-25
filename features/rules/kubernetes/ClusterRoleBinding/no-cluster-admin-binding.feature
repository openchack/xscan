Feature: Scan ClusterRoleBindings for bindings to cluster-admin

  Background:
    Given the rule "kubernetes/ClusterRoleBinding/no-cluster-admin-binding" is loaded

  Scenario: Detect a ClusterRoleBinding bound to cluster-admin
    Given the following Kubernetes manifest:
      """
      apiVersion: rbac.authorization.k8s.io/v1
      kind: ClusterRoleBinding
      metadata:
        name: my-binding
      subjects:
        - kind: ServiceAccount
          name: my-service-account
          namespace: default
      roleRef:
        apiGroup: rbac.authorization.k8s.io
        kind: ClusterRole
        name: cluster-admin
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/ClusterRoleBinding/no-cluster-admin-binding"
    And the violation severity should be "critical"

  Scenario: Allow a ClusterRoleBinding bound to a scoped role
    Given the following Kubernetes manifest:
      """
      apiVersion: rbac.authorization.k8s.io/v1
      kind: ClusterRoleBinding
      metadata:
        name: my-binding
      subjects:
        - kind: ServiceAccount
          name: my-service-account
          namespace: default
      roleRef:
        apiGroup: rbac.authorization.k8s.io
        kind: ClusterRole
        name: my-cluster-role
      """
    When I scan the manifest
    Then the scan should report 0 violations
