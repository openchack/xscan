Feature: Each finding links to how to fix it
  As a platform engineer reading xscan's findings
  I want each finding to link to its best-practice page
  So that I can fix it without searching for what the rule expects

  Background:
    Given a manifest file "database.yaml":
      """
      apiVersion: rds.aws.upbound.io/v1beta1
      kind: Instance
      metadata:
        name: orders-db
      spec:
        forProvider:
          region: eu-central-1
          publiclyAccessible: true
      """

  Scenario: Text output shows the fix link under the finding
    When I run xscan with args "files database.yaml"
    Then the exit code should be 1
    And stdout should contain "fix: https://xscan.openchack.com/recommendations/aws/rds-instance/#no-public-access"

  Scenario: JSON output lists every link of the rule
    When I run xscan with args "files -format json database.yaml"
    Then the violation of rule "aws/rds/Instance/no-public-access" should link to "https://xscan.openchack.com/recommendations/aws/rds-instance/#no-public-access"
    And the violation of rule "aws/rds/Instance/no-public-access" should link to "https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_VPC.html"

  Scenario: A rule with no links prints no fix line
    Given a rule file "my-rules/kubernetes/Pod/no-default-service-account.yaml":
      """
      title: Pods must not use the default ServiceAccount
      severity: medium
      resourceSelectors:
        - apiGroup: ""
          version: v1
          kind: Pod
      check:
        path: spec.serviceAccountName
        operator: notExists
      remediation:
        message: 'Pod "{{ .resource.metadata.name }}" uses the default ServiceAccount.'
      """
    And a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:1.27
      """
    When I run xscan with args "files --no-builtin-rules --rules-dir my-rules pod.yaml"
    Then the exit code should be 1
    And stdout should contain "kubernetes/Pod/no-default-service-account"
    And stdout should not contain "fix:"
