Feature: Scan GCP Storage Bucket resources for uniform bucket-level access

  Background:
    Given the rule "gcp/storage/Bucket/uniform-bucket-level-access-required" is loaded

  Scenario: Detect a GCS bucket without uniform bucket-level access
    Given the following Kubernetes manifest:
      """
      apiVersion: storage.gcp.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: my-bucket
      spec:
        forProvider:
          location: US
          uniformBucketLevelAccess: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "gcp/storage/Bucket/uniform-bucket-level-access-required"
    And the violation severity should be "medium"

  Scenario: Allow a GCS bucket with uniform bucket-level access enabled
    Given the following Kubernetes manifest:
      """
      apiVersion: storage.gcp.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: my-bucket
      spec:
        forProvider:
          location: US
          uniformBucketLevelAccess: true
      """
    When I scan the manifest
    Then the scan should report 0 violations
