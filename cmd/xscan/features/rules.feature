Feature: Listing and explaining rules
  As a platform engineer
  I want to see which rules xscan runs and what one of them checks
  So that I can understand a finding without opening the source

  Scenario: "xscan rules" lists every rule with its severity and title
    When I run xscan with args "rules"
    Then the exit code should be 0
    And stdout should contain "aws/s3/Bucket/no-public-acl"
    And stdout should contain "high"
    And stdout should contain "kubernetes/Pod/no-latest-tag"

  Scenario: "xscan rules --format json" lists rules as JSON
    When I run xscan with args "rules --format json"
    Then the exit code should be 0
    And the rule list should include "aws/s3/Bucket/no-public-acl"

  Scenario: "xscan rules <id>" explains one rule
    When I run xscan with args "rules aws/s3/Bucket/no-public-acl"
    Then the exit code should be 0
    And stdout should contain "aws/s3/Bucket/no-public-acl"
    And stdout should contain "spec.forProvider.acl"
    And stdout should contain "https://xscan.openchack.com/reference/rules/aws/s3/bucket/no-public-acl/"

  Scenario: "xscan rules <id> --format json" explains one rule as JSON
    When I run xscan with args "rules aws/s3/Bucket/no-public-acl --format json"
    Then the exit code should be 0
    And the explained rule should be "aws/s3/Bucket/no-public-acl" with docs "https://xscan.openchack.com/reference/rules/aws/s3/bucket/no-public-acl/"

  Scenario: An unknown rule ID is an error
    When I run xscan with args "rules aws/s3/Bucket/nope"
    Then the exit code should be 2
    And stderr should start with "xscan: no rule \"aws/s3/Bucket/nope\"; run xscan rules to list them"

  Scenario: More than one rule ID is an error
    When I run xscan with args "rules a b"
    Then the exit code should be 2
    And stderr should start with "xscan: xscan rules takes at most one rule ID"

  Scenario: SARIF is a scan format, not a rule-list format
    When I run xscan with args "rules --format sarif"
    Then the exit code should be 2
    And stderr should start with "xscan: unknown format \"sarif\" (want text or json)"
