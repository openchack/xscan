Feature: Scan AWS SNS Topic resources for server-side encryption

  Background:
    Given the rule "aws/sns/Topic/encryption-required" is loaded

  Scenario: Detect an SNS topic without server-side encryption
    Given the following Kubernetes manifest:
      """
      apiVersion: sns.aws.upbound.io/v1beta1
      kind: Topic
      metadata:
        name: my-topic
      spec:
        forProvider:
          region: us-east-1
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/sns/Topic/encryption-required"
    And the violation severity should be "medium"

  Scenario: Allow an SNS topic with server-side encryption enabled
    Given the following Kubernetes manifest:
      """
      apiVersion: sns.aws.upbound.io/v1beta1
      kind: Topic
      metadata:
        name: my-topic
      spec:
        forProvider:
          region: us-east-1
          kmsMasterKeyId: alias/aws/sns
      """
    When I scan the manifest
    Then the scan should report 0 violations
