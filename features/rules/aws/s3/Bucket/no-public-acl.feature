Feature: Scan AWS S3 Bucket resources for security issues

  Background:
    Given the rule "aws/s3/Bucket/no-public-acl" is loaded

  Scenario: Detect a public-read ACL on an S3 Bucket
    Given the following Kubernetes manifest:
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: my-bucket
      spec:
        forProvider:
          acl: public-read
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/s3/Bucket/no-public-acl"
    And the violation severity should be "high"

  Scenario: Allow a private ACL on an S3 Bucket
    Given the following Kubernetes manifest:
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: my-bucket
      spec:
        forProvider:
          acl: private
      """
    When I scan the manifest
    Then the scan should report 0 violations
