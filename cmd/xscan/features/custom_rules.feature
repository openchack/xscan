Feature: Adding custom rules to the built-in ones
  As a platform engineer with my own policies
  I want my rules to run alongside xscan's built-in rules
  So that adding one check doesn't mean copying every built-in rule

  Background:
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
            image: nginx:latest
      """

  Scenario: --rules-dir adds its rules to the built-in rules
    When I run xscan with args "files --rules-dir my-rules pod.yaml"
    Then the exit code should be 1
    And stdout should contain "kubernetes/Pod/no-default-service-account"
    And stdout should contain "kubernetes/Pod/no-latest-tag"

  Scenario: --no-builtin-rules runs only the custom rules
    When I run xscan with args "files --no-builtin-rules --rules-dir my-rules pod.yaml"
    Then the exit code should be 1
    And stdout should contain "kubernetes/Pod/no-default-service-account"
    And stdout should not contain "kubernetes/Pod/no-latest-tag"

  Scenario: --rules-dir can be repeated
    Given a rule file "more-rules/kubernetes/Pod/needs-team-label.yaml":
      """
      title: Pods must have a team label
      severity: low
      resourceSelectors:
        - apiGroup: ""
          version: v1
          kind: Pod
      check:
        path: metadata.labels.team
        operator: notExists
      remediation:
        message: 'Pod "{{ .resource.metadata.name }}" has no team label.'
      """
    When I run xscan with args "files --no-builtin-rules --rules-dir my-rules --rules-dir more-rules pod.yaml"
    Then the exit code should be 1
    And stdout should contain "kubernetes/Pod/no-default-service-account"
    And stdout should contain "kubernetes/Pod/needs-team-label"

  Scenario: --no-builtin-rules without a --rules-dir is an error
    When I run xscan with args "files --no-builtin-rules pod.yaml"
    Then the exit code should be 2
    And stderr should start with "xscan: --no-builtin-rules needs at least one --rules-dir"

  Scenario: A custom rule with a built-in rule's ID is an error
    Given a rule file "clash/kubernetes/Pod/no-latest-tag.yaml":
      """
      title: Shadows the built-in rule
      severity: info
      resourceSelectors:
        - apiGroup: ""
          version: v1
          kind: Pod
      check:
        path: metadata.name
        operator: exists
      remediation:
        message: 'shadowed'
      """
    When I run xscan with args "files --rules-dir clash pod.yaml"
    Then the exit code should be 2
    And stderr should start with "xscan: rule \"kubernetes/Pod/no-latest-tag\" is defined more than once"

  Scenario: A missing --rules-dir is an error
    When I run xscan with args "files --rules-dir does-not-exist pod.yaml"
    Then the exit code should be 2
    And stderr should contain "does-not-exist"

  Scenario: Cluster mode takes the same rule sources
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
            image: nginx:1.27.0
      """
    When I run xscan with args "cluster --no-builtin-rules --rules-dir my-rules"
    Then the exit code should be 1
    And stdout should contain "kubernetes/Pod/no-default-service-account"

  Scenario: "xscan rules" lists the custom rules with the built-in ones
    When I run xscan with args "rules --rules-dir my-rules --format json"
    Then the exit code should be 0
    And the rule list should include "kubernetes/Pod/no-default-service-account"
    And the rule list should include "kubernetes/Pod/no-latest-tag"

  Scenario: "xscan rules --no-builtin-rules" lists only the custom rules
    When I run xscan with args "rules --no-builtin-rules --rules-dir my-rules --format json"
    Then the exit code should be 0
    And the rule list should include "kubernetes/Pod/no-default-service-account"
    And the rule list should not include "kubernetes/Pod/no-latest-tag"

  Scenario: "xscan mcp" rejects --no-builtin-rules without a --rules-dir
    When I run xscan with args "mcp --no-builtin-rules"
    Then the exit code should be 2
    And stderr should start with "xscan: --no-builtin-rules needs at least one --rules-dir"
