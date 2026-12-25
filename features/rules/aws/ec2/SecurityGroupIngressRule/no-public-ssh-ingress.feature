Feature: Scan AWS SecurityGroupIngressRule resources for unrestricted SSH ingress

  Background:
    Given the rule "aws/ec2/SecurityGroupIngressRule/no-public-ssh-ingress" is loaded

  Scenario: Detect an ingress rule allowing SSH from anywhere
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
    And the violation should reference rule "aws/ec2/SecurityGroupIngressRule/no-public-ssh-ingress"
    And the violation severity should be "critical"

  Scenario: Allow an SSH ingress rule scoped to a private range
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

  Scenario: Ignore an unrestricted ingress rule that is not for port 22
    Given the following Kubernetes manifest:
      """
      apiVersion: ec2.aws.upbound.io/v1beta1
      kind: SecurityGroupIngressRule
      metadata:
        name: allow-https-from-anywhere
      spec:
        forProvider:
          cidrIpv4: "0.0.0.0/0"
          fromPort: 443
          toPort: 443
          ipProtocol: tcp
      """
    When I scan the manifest
    Then the scan should report 0 violations
