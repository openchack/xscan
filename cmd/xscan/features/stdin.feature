Feature: Scanning manifests piped on stdin
  As a platform engineer rendering manifests in a pipeline
  I want to pipe rendered YAML straight into xscan with "-"
  So that I can run "crossplane render ... | xscan files -" without a temp file

  Scenario: "-" reads a multi-document stream from stdin
    Given stdin contains:
      """
      apiVersion: example.org/v1alpha1
      kind: XBucket
      metadata:
        name: assets
      ---
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          region: us-east-1
          acl: public-read
      """
    When I run xscan with args "files -"
    Then the exit code should be 1
    And stdout should contain "which allows public access"

  Scenario: "-" can be combined with file paths
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    And stdin contains:
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          acl: public-read
      """
    When I run xscan with args "files pod.yaml -"
    Then the exit code should be 1
    And stdout should contain "which allows public access"
    And stdout should contain "nginx"

  Scenario: Empty stdin is an error, not a clean pass
    Given stdin contains:
      """
      """
    When I run xscan with args "files -"
    Then the exit code should be 2
    And stderr should start with "xscan: no input on stdin"

  Scenario: Invalid YAML on stdin is reported as <stdin>
    Given stdin contains:
      """
      kind: [
      """
    When I run xscan with args "files -"
    Then the exit code should be 2
    And stderr should start with "xscan: <stdin>: parse resource"

  Scenario: Passing "-" more than once is an error
    Given stdin contains:
      """
      apiVersion: v1
      kind: ConfigMap
      metadata:
        name: x
      """
    When I run xscan with args "files - -"
    Then the exit code should be 2
    And stderr should start with "xscan: stdin (-) given more than once"

  Scenario: The old form "xscan -" still reads stdin, with a notice
    Given stdin contains:
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          acl: public-read
      """
    When I run xscan with args "-"
    Then the exit code should be 1
    And stdout should contain "which allows public access"
    And stderr should contain "xscan files -"
