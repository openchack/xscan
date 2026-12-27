Feature: --check-status checks the observed state too
  As a platform engineer scanning what a cluster runs
  I want xscan to read status.atProvider when I ask for it
  So that a setting the cloud defaulted, which the spec never names, is found

  Background:
    Given a manifest file "rds.yaml":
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

  Scenario: Without the flag, only the spec is checked
    When I run xscan with args "files --resource Instance.rds.aws.upbound.io rds.yaml"
    Then the exit code should be 0

  Scenario: With the flag, the observed default is reported
    When I run xscan with args "files --check-status --resource Instance.rds.aws.upbound.io rds.yaml"
    Then the exit code should be 1
    And stdout should contain "storageEncrypted set to false (observed state)"

  Scenario: JSON output says where the finding was seen
    When I run xscan with args "files --check-status --format json --resource Instance.rds.aws.upbound.io rds.yaml"
    Then the exit code should be 1
    And stdout should contain "sources"
