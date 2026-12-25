Feature: Scan AWS RDS Instance resources for encryption at rest

  Background:
    Given the rule "aws/rds/Instance/encryption-at-rest-required" is loaded

  Scenario: Detect an RDS instance without encryption at rest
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
          storageEncrypted: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/rds/Instance/encryption-at-rest-required"
    And the violation severity should be "high"

  Scenario: Allow an RDS instance with encryption at rest enabled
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
          storageEncrypted: true
      """
    When I scan the manifest
    Then the scan should report 0 violations
