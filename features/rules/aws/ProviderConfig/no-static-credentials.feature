Feature: Scan AWS ProviderConfig resources for static credentials

  Background:
    Given the rule "aws/ProviderConfig/no-static-credentials" is loaded

  Scenario: Detect a ProviderConfig using a static Secret credential
    Given the following Kubernetes manifest:
      """
      apiVersion: aws.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        credentials:
          source: Secret
          secretRef:
            namespace: crossplane-system
            name: aws-creds
            key: creds
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/ProviderConfig/no-static-credentials"
    And the violation severity should be "high"

  Scenario: Allow a ProviderConfig using EKS Pod Identity
    Given the following Kubernetes manifest:
      """
      apiVersion: aws.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        credentials:
          source: PodIdentity
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Allow a ProviderConfig using IRSA
    Given the following Kubernetes manifest:
      """
      apiVersion: aws.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        credentials:
          source: IRSA
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Allow a ProviderConfig using a web identity token
    Given the following Kubernetes manifest:
      """
      apiVersion: aws.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        credentials:
          source: WebIdentity
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Allow a ProviderConfig using Upbound identity
    Given the following Kubernetes manifest:
      """
      apiVersion: aws.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        credentials:
          source: Upbound
      """
    When I scan the manifest
    Then the scan should report 0 violations
