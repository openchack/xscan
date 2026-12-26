Feature: Limiting a scan to some kinds with --resource
  As a platform engineer
  I want to scan only the kinds I care about right now
  So that I can check, say, every ProviderConfig without the noise of everything else

  Background:
    Given a manifest file "mixed.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      ---
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          acl: public-read
      ---
      apiVersion: aws.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: aws-default
      spec:
        credentials:
          source: Secret
      ---
      apiVersion: azure.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: azure-default
      spec:
        credentials:
          source: Secret
      """

  Scenario: --resource Kind scans only that kind
    When I run xscan with args "files --resource Bucket mixed.yaml"
    Then the exit code should be 1
    And stdout should contain "aws/s3/Bucket/no-public-acl"
    And stdout should not contain "kubernetes/Pod/no-latest-tag"
    And stdout should not contain "ProviderConfig"

  Scenario: The kind is matched case-insensitively
    When I run xscan with args "files --resource bucket mixed.yaml"
    Then the exit code should be 1
    And stdout should contain "aws/s3/Bucket/no-public-acl"
    And stdout should not contain "kubernetes/Pod/no-latest-tag"

  Scenario: A bare kind matches it in every API group
    When I run xscan with args "files --resource ProviderConfig mixed.yaml"
    Then the exit code should be 1
    And stdout should contain "aws/ProviderConfig/no-static-credentials"
    And stdout should contain "azure/ProviderConfig/no-static-credentials"
    And stdout should not contain "aws/s3/Bucket/no-public-acl"

  Scenario: Kind.group picks one API group's kind
    When I run xscan with args "files --resource ProviderConfig.aws.upbound.io mixed.yaml"
    Then the exit code should be 1
    And stdout should contain "aws/ProviderConfig/no-static-credentials"
    And stdout should not contain "azure/ProviderConfig/no-static-credentials"

  Scenario: --resource can be repeated or comma-separated
    When I run xscan with args "files --resource Bucket,Pod --resource ProviderConfig.azure.upbound.io mixed.yaml"
    Then the exit code should be 1
    And stdout should contain "aws/s3/Bucket/no-public-acl"
    And stdout should contain "kubernetes/Pod/no-latest-tag"
    And stdout should contain "azure/ProviderConfig/no-static-credentials"
    And stdout should not contain "aws/ProviderConfig/no-static-credentials"

  Scenario: A kind no rule checks is an error, so a typo doesn't pass silently
    When I run xscan with args "files --resource Bukcet mixed.yaml"
    Then the exit code should be 2
    And stderr should start with "xscan: --resource \"Bukcet\" is not a kind any loaded rule checks; run xscan rules to see them"

  Scenario: A group no rule checks the kind in is an error
    When I run xscan with args "files --resource ProviderConfig.aws.example.com mixed.yaml"
    Then the exit code should be 2
    And stderr should start with "xscan: --resource \"ProviderConfig.aws.example.com\" is not a kind any loaded rule checks"

  Scenario: An empty --resource is an error
    When I run xscan with args "files --resource , mixed.yaml"
    Then the exit code should be 2
    And stderr should contain "invalid value"

  Scenario: Only matching kinds are scanned, so a clean kind passes
    When I run xscan with args "files --resource Service mixed.yaml"
    Then the exit code should be 0
    And stdout should contain "no issues found"

  Scenario: In cluster mode, only the wanted kinds are listed
    Given the cluster has objects:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: web
        namespace: shop
      spec:
        containers:
          - name: web
            image: nginx:latest
      ---
      apiVersion: aws.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: aws-default
      spec:
        credentials:
          source: Secret
      ---
      apiVersion: azure.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: azure-default
      spec:
        credentials:
          source: Secret
      """
    When I run xscan with args "cluster --resource ProviderConfig.aws.upbound.io"
    Then the exit code should be 1
    And stdout should contain "aws/ProviderConfig/no-static-credentials"
    And stdout should not contain "azure/ProviderConfig/no-static-credentials"
    And xscan should not have listed "pods"
    And xscan should not have listed "providerconfigs.azure.upbound.io"

  Scenario: In cluster mode, a typo fails before the cluster is contacted
    When I run xscan with args "cluster --resource Bukcet"
    Then the exit code should be 2
    And stderr should start with "xscan: --resource \"Bukcet\" is not a kind any loaded rule checks"
    And xscan should not have contacted the cluster

  Scenario: --resource filters "xscan rules"
    When I run xscan with args "rules --resource Bucket --format json"
    Then the exit code should be 0
    And the rule list should include "aws/s3/Bucket/no-public-acl"
    And the rule list should not include "kubernetes/Pod/no-latest-tag"

  Scenario: --resource with Kind.group filters "xscan rules" by group
    When I run xscan with args "rules --resource ProviderConfig.azure.upbound.io --format json"
    Then the exit code should be 0
    And the rule list should include "azure/ProviderConfig/no-static-credentials"
    And the rule list should not include "aws/ProviderConfig/no-static-credentials"

  Scenario: --resource doesn't combine with a rule ID
    When I run xscan with args "rules --resource Bucket aws/s3/Bucket/no-public-acl"
    Then the exit code should be 2
    And stderr should start with "xscan: --resource filters the rule list; don't combine it with a rule ID"
