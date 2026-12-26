Feature: Loading custom rules from ConfigMaps
  As a platform team running the Controller
  I want to add my own rules by applying labelled ConfigMaps
  So that I can check for things the built-in rules don't, without rebuilding the image or losing the built-in rules

  Each data key holds one rule file. The key names the rule: its rule ID
  with "." in place of "/", plus ".yaml". So the key
  "acme.Pod.require-team-label.yaml" holds the rule "acme/Pod/require-team-label".

  Background:
    Given the built-in rules are enabled

  Scenario: A ConfigMap rule is added to the built-in rules
    Given a ConfigMap "acme-rules" in namespace "xscan" with key "acme.Pod.require-team-label.yaml":
      """
      title: Pods must carry a team label
      severity: low
      resourceSelectors:
        - apiGroup: ""
          version: v1
          kind: Pod
      check:
        path: metadata.labels.team
        operator: notExists
      """
    When I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    Then the active rules should include "acme/Pod/require-team-label"
    And the active rules should include "kubernetes/Pod/no-latest-tag"
    And there should be no rule problems

  Scenario: With the built-in rules off, only the ConfigMap rules are active
    Given the built-in rules are disabled
    And a ConfigMap "acme-rules" in namespace "xscan" with key "acme.Pod.require-team-label.yaml":
      """
      title: Pods must carry a team label
      severity: low
      resourceSelectors:
        - { apiGroup: "", version: v1, kind: Pod }
      check: { path: metadata.labels.team, operator: notExists }
      """
    When I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    Then the active rules should be exactly:
      | id                          |
      | acme/Pod/require-team-label |

  Scenario: An invalid rule is reported, and the valid rule next to it still loads
    Given a ConfigMap "acme-rules" in namespace "xscan" with key "acme.Pod.good.yaml":
      """
      title: Good
      severity: low
      resourceSelectors:
        - { apiGroup: "", version: v1, kind: Pod }
      check: { path: metadata.labels.team, operator: notExists }
      """
    And a ConfigMap "acme-rules" in namespace "xscan" with key "acme.Pod.typo.yaml":
      """
      title: Typo
      servrity: low
      resourceSelectors:
        - { apiGroup: "", version: v1, kind: Pod }
      check: { path: metadata.labels.team, operator: notExists }
      """
    When I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    Then the active rules should include "acme/Pod/good"
    And the active rules should not include "acme/Pod/typo"
    And there should be a rule problem for ConfigMap "xscan/acme-rules" key "acme.Pod.typo.yaml" mentioning "schema"

  Scenario: A key that doesn't name a rule file is reported
    Given a ConfigMap "acme-rules" in namespace "xscan" with key "README":
      """
      These are our rules.
      """
    When I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    Then there should be a rule problem for ConfigMap "xscan/acme-rules" key "README" mentioning ".yaml"

  Scenario: A ConfigMap rule can't replace a built-in rule
    Given a ConfigMap "acme-rules" in namespace "xscan" with key "kubernetes.Pod.no-latest-tag.yaml":
      """
      title: Weaker latest-tag check
      severity: info
      resourceSelectors:
        - { apiGroup: "", version: v1, kind: Pod }
      check: { path: metadata.name, operator: equals, value: never }
      """
    When I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    Then the active rule "kubernetes/Pod/no-latest-tag" should have severity "medium"
    And there should be a rule problem for ConfigMap "xscan/acme-rules" key "kubernetes.Pod.no-latest-tag.yaml" mentioning "more than once"

  Scenario: Two ConfigMaps defining the same rule ID: the first by name wins, the second is reported
    Given a ConfigMap "a-rules" in namespace "xscan" with key "acme.Pod.dup.yaml":
      """
      title: From a-rules
      severity: low
      resourceSelectors:
        - { apiGroup: "", version: v1, kind: Pod }
      check: { path: metadata.labels.team, operator: notExists }
      """
    And a ConfigMap "b-rules" in namespace "xscan" with key "acme.Pod.dup.yaml":
      """
      title: From b-rules
      severity: high
      resourceSelectors:
        - { apiGroup: "", version: v1, kind: Pod }
      check: { path: metadata.labels.team, operator: notExists }
      """
    When I reconcile the rules ConfigMap "b-rules" in namespace "xscan"
    And I reconcile the rules ConfigMap "a-rules" in namespace "xscan"
    Then the active rule "acme/Pod/dup" should have severity "low"
    And there should be a rule problem for ConfigMap "xscan/b-rules" key "acme.Pod.dup.yaml" mentioning "more than once"

  Scenario: Deleting the ConfigMap removes its rules
    Given a ConfigMap "acme-rules" in namespace "xscan" with key "acme.Pod.require-team-label.yaml":
      """
      title: Pods must carry a team label
      severity: low
      resourceSelectors:
        - { apiGroup: "", version: v1, kind: Pod }
      check: { path: metadata.labels.team, operator: notExists }
      """
    When I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    And the ConfigMap "acme-rules" in namespace "xscan" is deleted
    And I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    Then the active rules should not include "acme/Pod/require-team-label"
    And there should be no rule problems

  Scenario: A ConfigMap that no longer carries the rules label stops contributing rules
    Given the rules ConfigMap selector is "xscan.openchack.com/rules=true"
    And a ConfigMap "acme-rules" in namespace "xscan" with key "acme.Pod.require-team-label.yaml":
      """
      title: Pods must carry a team label
      severity: low
      resourceSelectors:
        - { apiGroup: "", version: v1, kind: Pod }
      check: { path: metadata.labels.team, operator: notExists }
      """
    When I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    Then the active rules should not include "acme/Pod/require-team-label"

  Scenario: A ConfigMap carrying the rules label contributes its rules
    Given the rules ConfigMap selector is "xscan.openchack.com/rules=true"
    And a ConfigMap "acme-rules" in namespace "xscan" with key "acme.Pod.require-team-label.yaml":
      """
      title: Pods must carry a team label
      severity: low
      resourceSelectors:
        - { apiGroup: "", version: v1, kind: Pod }
      check: { path: metadata.labels.team, operator: notExists }
      """
    And the ConfigMap "acme-rules" in namespace "xscan" has label "xscan.openchack.com/rules=true"
    When I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    Then the active rules should include "acme/Pod/require-team-label"

  Scenario: A changed ConfigMap is reported as a change, an unchanged one is not
    Given a ConfigMap "acme-rules" in namespace "xscan" with key "acme.Pod.require-team-label.yaml":
      """
      title: Pods must carry a team label
      severity: low
      resourceSelectors:
        - { apiGroup: "", version: v1, kind: Pod }
      check: { path: metadata.labels.team, operator: notExists }
      """
    When I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    And I reconcile the rules ConfigMap "acme-rules" in namespace "xscan"
    Then the rules should have changed 1 time
