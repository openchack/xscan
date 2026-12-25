Feature: Scan AWS KMS Key resources for automatic key rotation

  Background:
    Given the rule "aws/kms/Key/key-rotation-required" is loaded

  Scenario: Detect a KMS key without automatic rotation
    Given the following Kubernetes manifest:
      """
      apiVersion: kms.aws.upbound.io/v1beta1
      kind: Key
      metadata:
        name: my-key
      spec:
        forProvider:
          region: us-east-1
          description: my key
          enableKeyRotation: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/kms/Key/key-rotation-required"
    And the violation severity should be "medium"

  Scenario: Allow a KMS key with automatic rotation enabled
    Given the following Kubernetes manifest:
      """
      apiVersion: kms.aws.upbound.io/v1beta1
      kind: Key
      metadata:
        name: my-key
      spec:
        forProvider:
          region: us-east-1
          description: my key
          enableKeyRotation: true
      """
    When I scan the manifest
    Then the scan should report 0 violations
