Feature: Exceptions merged from multiple ConfigMaps
  As a platform engineer
  I want more than one ConfigMap to contribute exceptions
  So that different teams can manage their own risk acceptances independently, as separate ConfigMaps/groups

  Scenario: Two ConfigMaps' exceptions are both visible, and removing one leaves the other intact
    Given exceptions ConfigMap "cm1" in namespace "ns-a" has these exceptions:
      | ruleId |
      | r1     |
    And exceptions ConfigMap "cm2" in namespace "ns-b" has these exceptions:
      | ruleId |
      | r2     |
    Then the exception store should have these exceptions:
      | ruleId |
      | r1     |
      | r2     |
    When exceptions ConfigMap "cm1" in namespace "ns-a" is removed
    Then the exception store should have these exceptions:
      | ruleId |
      | r2     |
