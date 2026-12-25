Feature: Scan AWS SecurityGroupIngressRule resources for unrestricted RDP ingress

  Background:
    Given the rule "aws/ec2/SecurityGroupIngressRule/no-public-rdp-ingress" is loaded

  Scenario: Detect an ingress rule allowing RDP from anywhere
    Given the following Kubernetes manifest:
      """
      apiVersion: ec2.aws.upbound.io/v1beta1
      kind: SecurityGroupIngressRule
      metadata:
        name: allow-rdp-from-anywhere
      spec:
        forProvider:
          cidrIpv4: "0.0.0.0/0"
          fromPort: 3389
          toPort: 3389
          ipProtocol: tcp
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/ec2/SecurityGroupIngressRule/no-public-rdp-ingress"
    And the violation severity should be "critical"

  Scenario: Allow an RDP ingress rule scoped to a private range
    Given the following Kubernetes manifest:
      """
      apiVersion: ec2.aws.upbound.io/v1beta1
      kind: SecurityGroupIngressRule
      metadata:
        name: allow-rdp-from-vpc
      spec:
        forProvider:
          cidrIpv4: "10.0.0.0/16"
          fromPort: 3389
          toPort: 3389
          ipProtocol: tcp
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Ignore an unrestricted ingress rule that is not for port 3389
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
