Feature: Scan AWS RDS Instance resources for public accessibility

  Background:
    Given the rule "aws/rds/Instance/no-public-access" is loaded

  Scenario: Detect a publicly accessible RDS instance
    Given the following Kubernetes manifest:
      """
      apiVersion: rds.aws.upbound.io/v1beta2
      kind: Instance
      metadata:
        name: my-db
      spec:
        forProvider:
          region: us-east-1
          instanceClass: db.t3.micro
          engine: postgres
          publiclyAccessible: true
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/rds/Instance/no-public-access"
    And the violation severity should be "critical"

  Scenario: Allow an RDS instance that is not publicly accessible
    Given the following Kubernetes manifest:
      """
      apiVersion: rds.aws.upbound.io/v1beta2
      kind: Instance
      metadata:
        name: my-db
      spec:
        forProvider:
          region: us-east-1
          instanceClass: db.t3.micro
          engine: postgres
          publiclyAccessible: false
      """
    When I scan the manifest
    Then the scan should report 0 violations
