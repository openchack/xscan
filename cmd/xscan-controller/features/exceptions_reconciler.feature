Feature: Reconciling exceptions ConfigMaps
  As the Controller
  I want each labeled ConfigMap's data turned into a flat list of exceptions
  So that any ConfigMap matching the exceptions selector works the same way, regardless of who created it

  Scenario: A ConfigMap with a valid exceptions key produces exceptions
    Given a ConfigMap "exc1" in namespace "ns-a" with key "exceptions.yaml":
      """
      exceptions:
        - ruleId: r1
          reason: accepted
      """
    When I reconcile the ConfigMap "exc1" in namespace "ns-a"
    Then the reconciled exceptions should be:
      | ruleId | reason   |
      | r1     | accepted |

  Scenario: A malformed key is skipped, but a good key in the same ConfigMap still produces its exceptions
    Given a ConfigMap "exc1" in namespace "ns-a" with key "good.yaml":
      """
      exceptions:
        - ruleId: r1
      """
    And a ConfigMap "exc1" in namespace "ns-a" with key "unrelated.yaml":
      """
      not: valid: yaml: [
      """
    When I reconcile the ConfigMap "exc1" in namespace "ns-a"
    Then the reconciled exceptions should be:
      | ruleId |
      | r1     |

  Scenario: Reconciling a deleted (nonexistent) ConfigMap reports zero exceptions
    When I reconcile the ConfigMap "does-not-exist" in namespace "ns-a"
    Then the reconciled exceptions should be empty

  Scenario: With a selector set, a ConfigMap whose label no longer matches contributes no exceptions
    Given the exceptions ConfigMap selector is "xscan.openchack.com/exceptions=true"
    And a ConfigMap "exc1" in namespace "ns-a" with key "exceptions.yaml":
      """
      exceptions:
        - ruleId: r1
      """
    When I reconcile the ConfigMap "exc1" in namespace "ns-a"
    Then the reconciled exceptions should be empty

  Scenario: With a selector set, a matching ConfigMap still contributes its exceptions
    Given the exceptions ConfigMap selector is "xscan.openchack.com/exceptions=true"
    And a ConfigMap "exc1" in namespace "ns-a" with key "exceptions.yaml":
      """
      exceptions:
        - ruleId: r1
      """
    And the ConfigMap "exc1" in namespace "ns-a" has label "xscan.openchack.com/exceptions=true"
    When I reconcile the ConfigMap "exc1" in namespace "ns-a"
    Then the reconciled exceptions should be:
      | ruleId |
      | r1     |
