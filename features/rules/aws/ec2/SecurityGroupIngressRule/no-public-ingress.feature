Feature: Scan AWS SecurityGroupIngressRule resources for security issues

  Background:
    Given the rule "aws/ec2/SecurityGroupIngressRule/no-public-ingress" is loaded

  Scenario: Detect an ingress rule allowing traffic from anywhere
    Given the following Kubernetes manifest:
      """
      apiVersion: ec2.aws.upbound.io/v1beta1
      kind: SecurityGroupIngressRule
      metadata:
        name: allow-ssh-from-anywhere
      spec:
        forProvider:
          cidrIpv4: "0.0.0.0/0"
          fromPort: 22
          toPort: 22
          ipProtocol: tcp
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/ec2/SecurityGroupIngressRule/no-public-ingress"
    And the violation severity should be "high"

  Scenario: Allow an ingress rule scoped to a private range
    Given the following Kubernetes manifest:
      """
      apiVersion: ec2.aws.upbound.io/v1beta1
      kind: SecurityGroupIngressRule
      metadata:
        name: allow-ssh-from-vpc
      spec:
        forProvider:
          cidrIpv4: "10.0.0.0/16"
          fromPort: 22
          toPort: 22
          ipProtocol: tcp
      """
    When I scan the manifest
    Then the scan should report 0 violations
