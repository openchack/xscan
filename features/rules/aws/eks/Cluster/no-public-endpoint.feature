Feature: Scan AWS EKS Cluster resources for public API endpoint access

  Background:
    Given the rule "aws/eks/Cluster/no-public-endpoint" is loaded

  Scenario: Detect an EKS cluster with a public API endpoint
    Given the following Kubernetes manifest:
      """
      apiVersion: eks.aws.upbound.io/v1beta1
      kind: Cluster
      metadata:
        name: my-cluster
      spec:
        forProvider:
          region: us-east-1
          roleArn: arn:aws:iam::123456789012:role/eks-cluster-role
          vpcConfig:
            - endpointPublicAccess: true
              endpointPrivateAccess: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/eks/Cluster/no-public-endpoint"
    And the violation severity should be "high"

  Scenario: Allow an EKS cluster with no public API endpoint
    Given the following Kubernetes manifest:
      """
      apiVersion: eks.aws.upbound.io/v1beta1
      kind: Cluster
      metadata:
        name: my-cluster
      spec:
        forProvider:
          region: us-east-1
          roleArn: arn:aws:iam::123456789012:role/eks-cluster-role
          vpcConfig:
            - endpointPublicAccess: false
              endpointPrivateAccess: true
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Detect a public API endpoint in v1beta2, where vpcConfig is an object
    Given the following Kubernetes manifest:
      """
      apiVersion: eks.aws.upbound.io/v1beta2
      kind: Cluster
      metadata:
        name: my-cluster
      spec:
        forProvider:
          region: us-east-1
          vpcConfig:
            endpointPublicAccess: true
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/eks/Cluster/no-public-endpoint"
