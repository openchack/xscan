Feature: Scan ServiceAccounts for default token automounting

  Background:
    Given the rule "kubernetes/ServiceAccount/no-automount-token" is loaded

  Scenario: Detect a ServiceAccount that automounts its token by default
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: ServiceAccount
      metadata:
        name: my-service-account
      automountServiceAccountToken: true
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/ServiceAccount/no-automount-token"
    And the violation severity should be "medium"

  Scenario: Allow a ServiceAccount that does not automount its token by default
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: ServiceAccount
      metadata:
        name: my-service-account
      automountServiceAccountToken: false
      """
    When I scan the manifest
    Then the scan should report 0 violations
