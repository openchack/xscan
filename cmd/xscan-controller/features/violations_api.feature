Feature: The /violations report API
  As the web UI (or any other client)
  I want to GET the controller's current scan results and score as JSON
  So that I can show what's wrong across the cluster right now

  Scenario: A watched resource's violations are served with a computed score
    Given the store has these violations for namespace "ns-a" named "pod1":
      | ruleId                       | severity | message   |
      | kubernetes/Pod/no-latest-tag | medium   | bad image |
    When I GET /violations with exceptions-affect-score false
    Then the response status should be 200
    And the response header "Content-Type" should be "application/json"
    And the response header "Access-Control-Allow-Origin" should be "*"
    And the response should have 1 result
    And result 1 should be for namespace "ns-a" named "pod1"
    And violation 1 should reference rule "kubernetes/Pod/no-latest-tag"
    And the response score should be 94

  Scenario: An empty store reports no results and a perfect score
    When I GET /violations with exceptions-affect-score false
    Then the response status should be 200
    And the response should have 0 results
    And the response score should be 100

  Scenario: A matching exception acknowledges a violation and excludes it from the score by default
    Given the store has these violations for namespace "ns-a" named "pod1":
      | ruleId                       | severity | message   |
      | kubernetes/Pod/no-latest-tag | medium   | bad image |
    And exceptions ConfigMap "acks" in namespace "xscan" has these exceptions:
      | ruleId                       | namespace | name | reason        | link                           |
      | kubernetes/Pod/no-latest-tag | ns-a      | pod1 | accepted risk | https://wiki.example.com/RA-1 |
    When I GET /violations with exceptions-affect-score false
    Then violation 1 should be acknowledged with reason "accepted risk" and link "https://wiki.example.com/RA-1"
    And the response score should be 100

  Scenario: exceptions-affect-score keeps an acknowledged violation counted against the score
    Given the store has these violations for namespace "ns-a" named "pod1":
      | ruleId                       | severity | message   |
      | kubernetes/Pod/no-latest-tag | medium   | bad image |
    And exceptions ConfigMap "acks" in namespace "xscan" has these exceptions:
      | ruleId                       | namespace | name |
      | kubernetes/Pod/no-latest-tag | ns-a      | pod1 |
    When I GET /violations with exceptions-affect-score true
    Then violation 1 should be acknowledged
    And the response score should be 94

  Scenario: An expired exception no longer acknowledges a violation
    Given the store has these violations for namespace "ns-a" named "pod1":
      | ruleId                       | severity | message   |
      | kubernetes/Pod/no-latest-tag | medium   | bad image |
    And exceptions ConfigMap "acks" in namespace "xscan" has these exceptions:
      | ruleId                       | namespace | name | expires    |
      | kubernetes/Pod/no-latest-tag | ns-a      | pod1 | 2000-01-01 |
    When I GET /violations with exceptions-affect-score false
    Then violation 1 should not be acknowledged
    And the response score should be 94

  Scenario: Custom rules the controller couldn't load are served as ruleErrors
    Given the controller has these rule problems:
      | configMap        | key                | ruleId        | error                        |
      | xscan/acme-rules | acme.Pod.typo.yaml | acme/Pod/typo | does not match the rule schema |
    When I GET /violations with exceptions-affect-score false
    Then the response should have 1 rule error
    And rule error 1 should be for ConfigMap "xscan/acme-rules" key "acme.Pod.typo.yaml"

  Scenario: With every rule loaded, ruleErrors is left out
    When I GET /violations with exceptions-affect-score false
    Then the response should have 0 rule errors
    And the response body should not contain "ruleErrors"
