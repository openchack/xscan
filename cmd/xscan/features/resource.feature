Feature: Findings say which resource they're about
  As a platform engineer reading a scan of many resources
  I want every finding to name its resource's kind, namespace and name
  So that I can find the object to fix, even when names repeat across namespaces

  Scenario: Text output names the resource, with its namespace
    Given a manifest file "pods.yaml":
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
      apiVersion: v1
      kind: Pod
      metadata:
        name: web
        namespace: blog
      spec:
        containers:
          - name: web
            image: nginx:latest
      """
    When I run xscan with args "files pods.yaml"
    Then the exit code should be 1
    And stdout should contain "kubernetes/Pod/no-latest-tag (Pod shop/web): "
    And stdout should contain "kubernetes/Pod/no-latest-tag (Pod blog/web): "

  Scenario: A cluster-scoped resource has no namespace
    Given a manifest file "bucket.yaml":
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          acl: public-read
      """
    When I run xscan with args "files bucket.yaml"
    Then stdout should contain "aws/s3/Bucket/no-public-acl (Bucket assets): "

  Scenario: JSON output carries the resource on each violation
    Given a manifest file "bucket.yaml":
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          acl: public-read
      """
    When I run xscan with args "files -format json bucket.yaml"
    Then the report should have 1 violation
    And violation 1 should be about "s3.aws.upbound.io/v1beta1" "Bucket" "" "assets"
