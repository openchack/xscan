Feature: Opt-in check of a managed resource's observed state
  As a platform engineer
  I want xscan to check status.atProvider as well as spec.forProvider
  So that a field left out of the spec, which the cloud then fills in with an
  insecure default, is still reported

  # A rule whose check path starts with spec.forProvider also runs against
  # the same field under status.atProvider, but only when the status check
  # is enabled. It is off by default: status is written by the provider, so
  # it is only there for resources read from a cluster.

  Background:
    Given the rule "aws/rds/Instance/encryption-at-rest-required" is loaded

  Scenario: Status is not checked by default
    Given the following Kubernetes manifest:
      """
      apiVersion: rds.aws.upbound.io/v1beta3
      kind: Instance
      metadata:
        name: orders
      spec:
        forProvider:
          region: eu-central-1
      status:
        atProvider:
          storageEncrypted: false
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: A field the spec leaves out is caught in the observed state
    Given status checks are enabled
    And the following Kubernetes manifest:
      """
      apiVersion: rds.aws.upbound.io/v1beta3
      kind: Instance
      metadata:
        name: orders
      spec:
        forProvider:
          region: eu-central-1
      status:
        atProvider:
          storageEncrypted: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should come from "status"
    And the violation message should contain "(observed state)"

  Scenario: Spec and status agree: one finding that names both
    Given status checks are enabled
    And the following Kubernetes manifest:
      """
      apiVersion: rds.aws.upbound.io/v1beta3
      kind: Instance
      metadata:
        name: orders
      spec:
        forProvider:
          storageEncrypted: false
      status:
        atProvider:
          storageEncrypted: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should come from "spec,status"
    And the violation message should contain "(spec and observed state)"

  Scenario: The spec is wrong but the provider has not observed the resource yet
    Given status checks are enabled
    And the following Kubernetes manifest:
      """
      apiVersion: rds.aws.upbound.io/v1beta3
      kind: Instance
      metadata:
        name: orders
      spec:
        forProvider:
          storageEncrypted: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should come from "spec"
    And the violation message should not contain "observed state"

  Scenario: A secure observed state reports nothing
    Given status checks are enabled
    And the following Kubernetes manifest:
      """
      apiVersion: rds.aws.upbound.io/v1beta3
      kind: Instance
      metadata:
        name: orders
      spec:
        forProvider:
          region: eu-central-1
      status:
        atProvider:
          storageEncrypted: true
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: A rule that asks for a field to be set is not run against status
    # A field missing from status only means the provider hasn't reported
    # it, so exists and notExists checks stay on the spec.
    Given the rule "aws/sns/Topic/encryption-required" is loaded
    And status checks are enabled
    And the following Kubernetes manifest:
      """
      apiVersion: sns.aws.upbound.io/v1beta1
      kind: Topic
      metadata:
        name: alerts
      spec:
        forProvider:
          region: eu-central-1
          kmsMasterKeyId: alias/alerts
      status:
        atProvider:
          region: eu-central-1
      """
    When I scan the manifest
    Then the scan should report 0 violations
