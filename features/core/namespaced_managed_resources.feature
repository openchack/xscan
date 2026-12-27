Feature: Namespaced and cluster-scoped managed resources
  As a platform engineer on Crossplane v2
  I want a provider rule to check a managed resource whether it's namespaced or cluster-scoped
  So that moving to namespaced managed resources doesn't make a scan pass silently

  # Crossplane v2 providers serve most managed resources twice: cluster-scoped
  # in the classic API group (kms.aws.upbound.io) and namespaced in the same
  # group with .m. added (kms.aws.m.upbound.io).

  Scenario: A rule checks a namespaced managed resource
    Given the rule "aws/kms/Key/key-rotation-required" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: kms.aws.m.upbound.io/v1beta1
      kind: Key
      metadata:
        name: my-key
        namespace: payments
      spec:
        forProvider:
          region: us-east-1
          enableKeyRotation: false
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "aws/kms/Key/key-rotation-required"

  Scenario: The same rule still checks the cluster-scoped form
    Given the rule "aws/kms/Key/key-rotation-required" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: kms.aws.upbound.io/v1beta1
      kind: Key
      metadata:
        name: my-key
      spec:
        forProvider:
          region: us-east-1
          enableKeyRotation: false
      """
    When I scan the manifest
    Then the scan should report 1 violation

  Scenario: A Vault rule checks the cluster-scoped Mount too
    Given the rule "vault/Mount/seal-wrap-required" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: vault.vault.upbound.io/v1alpha1
      kind: Mount
      metadata:
        name: secrets
      spec:
        forProvider:
          path: secrets
          type: kv-v2
          sealWrap: false
      """
    When I scan the manifest
    Then the scan should report 1 violation

  Scenario: A namespaced ProviderConfig with static credentials is flagged
    Given the rule "aws/ProviderConfig/no-static-credentials" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: aws.m.upbound.io/v1beta1
      kind: ProviderConfig
      metadata:
        name: default
        namespace: payments
      spec:
        credentials:
          source: Secret
          secretRef:
            name: aws-creds
            key: credentials
      """
    When I scan the manifest
    Then the scan should report 1 violation

  Scenario: A ClusterProviderConfig with static credentials is flagged
    Given the rule "gcp/ProviderConfig/no-static-credentials" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: gcp.m.upbound.io/v1beta1
      kind: ClusterProviderConfig
      metadata:
        name: default
      spec:
        projectID: my-project
        credentials:
          source: Secret
          secretRef:
            namespace: crossplane-system
            name: gcp-creds
            key: credentials
      """
    When I scan the manifest
    Then the scan should report 1 violation
