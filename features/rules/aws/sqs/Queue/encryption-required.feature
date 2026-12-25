Feature: Scan AWS SQS Queue resources for server-side encryption

  Background:
    Given the rule "aws/sqs/Queue/encryption-required" is loaded

  Scenario: Detect an SQS queue without server-side encryption
    Given the following Kubernetes manifest:
      """
      apiVersion: sqs.aws.upbound.io/v1beta1
      kind: Queue
      metadata:
        name: my-queue
      spec:
        forProvider:
          region: us-east-1
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/sqs/Queue/encryption-required"
    And the violation severity should be "medium"

  Scenario: Allow an SQS queue with server-side encryption enabled
    Given the following Kubernetes manifest:
      """
      apiVersion: sqs.aws.upbound.io/v1beta1
      kind: Queue
      metadata:
        name: my-queue
      spec:
        forProvider:
          region: us-east-1
          kmsMasterKeyId: alias/aws/sqs
      """
    When I scan the manifest
    Then the scan should report 0 violations
