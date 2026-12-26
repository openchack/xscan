Feature: Scanning live objects in the current kubectl context
  As a platform engineer
  I want to point xscan at the cluster my kubeconfig already targets
  So that I can audit what's actually running, not just what's in git

  Scenario: --cluster scans live objects of every kind a rule selects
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
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          acl: public-read
      """
    When I run xscan with args "--cluster --fail-on-severity high"
    Then the exit code should be 1
    And stdout should contain "which allows public access"
    And stdout should contain "nginx:latest"

  Scenario: Kinds no rule selects are never listed
    Given the cluster has objects:
      """
      apiVersion: v1
      kind: ConfigMap
      metadata:
        name: settings
        namespace: shop
      """
    When I run xscan with args "--cluster"
    Then the exit code should be 0
    And stdout should contain "no issues found"
    And xscan should not have listed "configmaps"

  Scenario: A clean cluster passes
    Given the cluster has objects:
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          acl: private
      """
    When I run xscan with args "--cluster"
    Then the exit code should be 0
    And stdout should contain "no issues found"

  Scenario: --namespace limits the scan to one namespace and skips cluster-scoped kinds
    Given the cluster has objects:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: web
        namespace: other
      spec:
        containers:
          - name: web
            image: nginx:latest
      ---
      apiVersion: aws.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        credentials:
          source: Secret
      ---
      apiVersion: v1
      kind: ServiceAccount
      metadata:
        name: quiet
        namespace: shop
      automountServiceAccountToken: false
      """
    When I run xscan with args "--cluster --namespace shop -format json"
    Then the exit code should be 0
    And the report should have 0 violations
    And xscan should not have listed "providerconfigs"
    And xscan should have listed "pods" only in namespace "shop"

  Scenario: A refused list fails the scan instead of passing a partial one
    Given the cluster has objects:
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          acl: private
      """
    And the cluster denies listing "buckets"
    When I run xscan with args "--cluster"
    Then the exit code should be 2
    And stderr should start with "xscan: listing s3.aws.upbound.io/v1beta1, Kind=Bucket"

  Scenario: --context selects the kubeconfig context
    Given the cluster has objects:
      """
      apiVersion: v1
      kind: ConfigMap
      metadata:
        name: settings
        namespace: shop
      """
    When I run xscan with args "--cluster --context staging"
    Then the exit code should be 0
    And the kube context used should be "staging"

  Scenario: Exceptions apply to live objects by namespace and name
    Given the cluster has objects:
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          acl: public-read
      """
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: aws/s3/Bucket/no-public-acl
          name: assets
          reason: Public website bucket.
      """
    When I run xscan with args "--cluster --exceptions exceptions.yaml -format json"
    Then the exit code should be 0
    And violation 1 should be acknowledged with reason "Public website bucket." and link ""

  Scenario: --cluster can't be combined with paths
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: web
      """
    When I run xscan with args "--cluster pod.yaml"
    Then the exit code should be 2
    And stderr should start with "xscan: --cluster scans the cluster; don't pass paths too"

  Scenario: --namespace and --context need --cluster
    When I run xscan with args "--namespace shop -"
    Then the exit code should be 2
    And stderr should start with "xscan: --namespace and --context only apply with --cluster"
