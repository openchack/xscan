Feature: Exceptions (risk acceptances)
  As a platform engineer
  I want to record accepted risks against specific rules/resources
  So that signed-off violations stop failing gates without disappearing from the report

  Scenario: Parsing a valid exceptions file captures every field
    Given the following exceptions YAML:
      """
      exceptions:
        - ruleId: kubernetes/ClusterRole/no-wildcard-verbs
          namespace: kube-system
          name: "system:kubelet-api-admin"
          reason: "Built-in cluster role; accepted by platform team."
          link: https://wiki.example.com/risk-acceptances/RA-123
          acknowledgedBy: platform-team
          expires: "2027-06-30"
      """
    When I parse the exceptions
    Then parsing should succeed
    And there should be 1 exception
    And exception 1 should have ruleId "kubernetes/ClusterRole/no-wildcard-verbs"
    And exception 1 should have namespace "kube-system"
    And exception 1 should have name "system:kubelet-api-admin"
    And exception 1 should have reason "Built-in cluster role; accepted by platform team."
    And exception 1 should have link "https://wiki.example.com/risk-acceptances/RA-123"
    And exception 1 should have acknowledgedBy "platform-team"
    And exception 1 should have expires "2027-06-30"

  Scenario: Parsing malformed YAML fails
    Given the following exceptions YAML:
      """
      not: valid: yaml: [
      """
    When I parse the exceptions
    Then parsing should fail

  Scenario: Parsing an exception missing a ruleId fails
    Given the following exceptions YAML:
      """
      exceptions:
        - namespace: kube-system
          reason: "no ruleId set"
      """
    When I parse the exceptions
    Then parsing should fail

  Scenario: An empty exceptions list is fine
    Given the following exceptions YAML:
      """
      exceptions: []
      """
    When I parse the exceptions
    Then parsing should succeed
    And there should be 0 exceptions

  Scenario: An exception matches only its exact rule, namespace and name
    Given an exception for rule "r1" in namespace "ns-a" named "pod1"
    Then it should match rule "r1" in namespace "ns-a" named "pod1"
    And it should not match rule "r1" in namespace "ns-b" named "pod1"
    And it should not match rule "r1" in namespace "ns-a" named "pod2"
    And it should not match rule "r2" in namespace "ns-a" named "pod1"

  Scenario: An empty namespace is a wildcard that matches any namespace
    Given an exception for rule "r1" in namespace "" named "pod1"
    Then it should match rule "r1" in namespace "any-namespace" named "pod1"

  Scenario: A "*" namespace is a wildcard that matches any namespace
    Given an exception for rule "r1" in namespace "*" named "pod1"
    Then it should match rule "r1" in namespace "any-namespace" named "pod1"

  Scenario: An empty name is a wildcard that matches any name
    Given an exception for rule "r1" in namespace "ns-a" named ""
    Then it should match rule "r1" in namespace "ns-a" named "any-name"

  Scenario: A "*" name is a wildcard that matches any name
    Given an exception for rule "r1" in namespace "ns-a" named "*"
    Then it should match rule "r1" in namespace "ns-a" named "any-name"

  Scenario: A "*" ruleId is a wildcard that matches any rule
    Given an exception for rule "*" in namespace "ns-a" named "pod1"
    Then it should match rule "any/rule/id" in namespace "ns-a" named "pod1"

  Scenario: An exception still applies on its expiry date
    Given an exception for rule "r1" that expires "2027-06-30"
    And the current time is "2027-06-30T23:00:00Z"
    Then it should match rule "r1" in namespace "ns-a" named "pod1"

  Scenario: An exception no longer applies the day after expiry
    Given an exception for rule "r1" that expires "2027-06-30"
    And the current time is "2027-07-01T00:00:01Z"
    Then it should not match rule "r1" in namespace "ns-a" named "pod1"

  Scenario: A malformed expiry date never matches, fail safe
    Given an exception for rule "r1" that expires "not-a-date"
    Then it should not match rule "r1" in namespace "ns-a" named "pod1"

  Scenario: Acknowledging violations annotates only the matching one
    Given the following violations for namespace "ns-a" named "pod1":
      | ruleId |
      | r1     |
      | r2     |
    And an exception for rule "r1" with reason "accepted risk" and link "https://wiki.example.com/RA-1"
    When I acknowledge the violations
    Then violation 1 should be acknowledged with reason "accepted risk" and link "https://wiki.example.com/RA-1"
    And violation 2 should not be acknowledged

  Scenario: With no exceptions loaded, acknowledging is a no-op
    Given the following violations for namespace "ns-a" named "pod1":
      | ruleId |
      | r1     |
    When I acknowledge the violations
    Then violation 1 should not be acknowledged

  Scenario: Acknowledged violations are excluded from scoring by default
    Given the following violations, with acknowledgement:
      | ruleId | acknowledged |
      | r1     | true         |
      | r2     | false        |
    When I compute the scoring violations without affecting score
    Then the scoring violations should be exactly:
      | ruleId |
      | r2     |

  Scenario: Acknowledged violations still count toward scoring when affect-score is enabled
    Given the following violations, with acknowledgement:
      | ruleId | acknowledged |
      | r1     | true         |
      | r2     | false        |
    When I compute the scoring violations affecting score
    Then the scoring violations should be exactly:
      | ruleId |
      | r1     |
      | r2     |
