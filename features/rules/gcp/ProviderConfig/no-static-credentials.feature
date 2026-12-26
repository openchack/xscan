Feature: Scan GCP ProviderConfig resources for static credentials

  Background:
    Given the rule "gcp/ProviderConfig/no-static-credentials" is loaded

  Scenario: Detect a ProviderConfig using a static Secret credential
    Given the following Kubernetes manifest:
      """
      apiVersion: gcp.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        credentials:
          source: Secret
          secretRef:
            namespace: crossplane-system
            name: gcp-creds
            key: creds
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "gcp/ProviderConfig/no-static-credentials"
    And the violation severity should be "high"

  Scenario: Detect a ProviderConfig reading a key from an environment variable
    Given the following Kubernetes manifest:
      """
      apiVersion: gcp.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        projectID: my-project
        credentials:
          source: Environment
          env:
            name: GOOGLE_CREDENTIALS
      """
    When I scan the manifest
    Then the scan should report 1 violation

  Scenario: Detect a ProviderConfig reading a key from a file
    Given the following Kubernetes manifest:
      """
      apiVersion: gcp.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        projectID: my-project
        credentials:
          source: Filesystem
          fs:
            path: /var/run/secrets/gcp/key.json
      """
    When I scan the manifest
    Then the scan should report 1 violation

  Scenario: Detect a ProviderConfig using a stored access token
    Given the following Kubernetes manifest:
      """
      apiVersion: gcp.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        projectID: my-project
        credentials:
          source: AccessToken
          secretRef:
            namespace: crossplane-system
            name: gcp-token
            key: token
      """
    When I scan the manifest
    Then the scan should report 1 violation

  Scenario: Allow a ProviderConfig using GKE Workload Identity
    Given the following Kubernetes manifest:
      """
      apiVersion: gcp.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        projectID: my-project
        credentials:
          source: InjectedIdentity
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Allow a ProviderConfig impersonating a service account
    Given the following Kubernetes manifest:
      """
      apiVersion: gcp.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        projectID: my-project
        credentials:
          source: ImpersonateServiceAccount
          impersonateServiceAccount:
            name: crossplane@my-project.iam.gserviceaccount.com
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Allow a ProviderConfig using Upbound identity
    Given the following Kubernetes manifest:
      """
      apiVersion: gcp.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
      spec:
        projectID: my-project
        credentials:
          source: Upbound
      """
    When I scan the manifest
    Then the scan should report 0 violations
