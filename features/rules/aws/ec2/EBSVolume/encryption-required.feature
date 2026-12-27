Feature: Scan AWS EBS Volume resources for encryption

  Background:
    Given the rule "aws/ec2/EBSVolume/encryption-required" is loaded

  Scenario: Detect an unencrypted EBS volume
    Given the following Kubernetes manifest:
      """
      apiVersion: ec2.aws.upbound.io/v1beta1
      kind: EBSVolume
      metadata:
        name: my-volume
      spec:
        forProvider:
          region: us-east-1
          availabilityZone: us-east-1a
          size: 100
          encrypted: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/ec2/EBSVolume/encryption-required"
    And the violation severity should be "high"

  Scenario: Allow an encrypted EBS volume
    Given the following Kubernetes manifest:
      """
      apiVersion: ec2.aws.upbound.io/v1beta1
      kind: EBSVolume
      metadata:
        name: my-volume
      spec:
        forProvider:
          region: us-east-1
          availabilityZone: us-east-1a
          size: 100
          encrypted: true
      """
    When I scan the manifest
    Then the scan should report 0 violations
