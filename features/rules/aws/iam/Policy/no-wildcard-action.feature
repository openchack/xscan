Feature: Scan AWS IAM Policy resources for wildcard actions

  Background:
    Given the rule "aws/iam/Policy/no-wildcard-action" is loaded

  Scenario: Detect an IAM policy granting a wildcard action
    Given the following Kubernetes manifest:
      """
      apiVersion: iam.aws.upbound.io/v1beta1
      kind: Policy
      metadata:
        name: my-policy
      spec:
        forProvider:
          name: my-policy
          policy: |
            {
              "Version": "2012-10-17",
              "Statement": [
                {
                  "Effect": "Allow",
                  "Action": "*",
                  "Resource": "*"
                }
              ]
            }
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/iam/Policy/no-wildcard-action"
    And the violation severity should be "critical"

  Scenario: Allow an IAM policy granting specific actions
    Given the following Kubernetes manifest:
      """
      apiVersion: iam.aws.upbound.io/v1beta1
      kind: Policy
      metadata:
        name: my-policy
      spec:
        forProvider:
          name: my-policy
          policy: |
            {
              "Version": "2012-10-17",
              "Statement": [
                {
                  "Effect": "Allow",
                  "Action": "s3:GetObject",
                  "Resource": "arn:aws:s3:::my-bucket/*"
                }
              ]
            }
      """
    When I scan the manifest
    Then the scan should report 0 violations
