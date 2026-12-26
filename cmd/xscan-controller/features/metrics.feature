Feature: OpenTelemetry violation metrics
  As the product owner
  I want the Controller's exported metrics to reflect its actual security state
  So that dashboards and alerts built on them are trustworthy, not just whatever
  the code happens to compute

  Scenario: Metrics reflect current violations, their severities, and acknowledgement
    Given the store has these violations for namespace "default" named "widget":
      | ruleId        | severity |
      | rule-critical | critical |
      | rule-medium   | medium   |
    And exceptions ConfigMap "team-exceptions" in namespace "xscan-system" has these exceptions:
      | ruleId      |
      | rule-medium |
    When metrics are collected with exceptions-affect-score false
    # 100 - (critical impact 5 * default-likelihood weight 2) = 90; the
    # acknowledged medium violation is excluded from scoring by default.
    Then metric "xscan.score" should be 90
    And metric "xscan.violations" with severity "critical" should be 1
    And metric "xscan.violations" with severity "medium" should be 1
    And metric "xscan.violations.acknowledged" with severity "medium" should be 1
    # The critical violation isn't acknowledged, so it must not show up under
    # the acknowledged gauge at all — this is the check that would actually
    # catch a bug where every violation gets reported as acknowledged.
    And metric "xscan.violations.acknowledged" with severity "critical" should not be reported
    And metric "xscan.exceptions" should be 1
    And metric "xscan.watched_objects" should be 1

  Scenario: With nothing watched and no exceptions loaded, metrics report a clean baseline
    When metrics are collected with exceptions-affect-score false
    Then metric "xscan.score" should be 100
    And metric "xscan.exceptions" should be 0
    And metric "xscan.watched_objects" should be 0

  Scenario: Rule metrics count the active rules and the ones that failed to load
    Given the controller has 3 active rules and these rule problems:
      | configMap        | key                | error |
      | xscan/acme-rules | acme.Pod.typo.yaml | bad   |
    When metrics are collected with exceptions-affect-score false
    Then metric "xscan.rules" should be 3
    And metric "xscan.rules.errors" should be 1
