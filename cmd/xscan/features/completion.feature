Feature: Shell completion
  As someone typing xscan commands in bash, zsh or fish
  I want Tab to complete modes, flags, their values and rule IDs
  So that I don't have to look up a flag or a rule ID to type it

  # "I complete" runs the hidden completion command the shell scripts call
  # with the words typed so far; the last word is the one being completed.

  Scenario: The modes complete first
    When I complete "xscan "
    Then the completions should include "files", "cluster", "mcp", "rules", "version", "completion"
    And the completions should not include "__complete"

  Scenario: A partly typed mode completes to the modes it starts
    When I complete "xscan cl"
    Then the completions should be exactly "cluster"

  Scenario: A mode's flags complete, and only that mode's
    When I complete "xscan files --"
    Then the completions should include "--format", "--fail-on-severity", "--min-score", "--exceptions", "--resource", "--rules-dir"
    And the completions should not include "--namespace", "--context"

  Scenario: Cluster mode has its own flags too
    When I complete "xscan cluster --con"
    Then the completions should be exactly "--context"

  Scenario: A single-dash flag completes with a single dash
    When I complete "xscan files -min"
    Then the completions should be exactly "-min-score"

  Scenario: --format completes to the mode's formats
    When I complete "xscan rules --format "
    Then the completions should be exactly "text", "json"

  Scenario: --fail-on-severity completes to the severities
    When I complete "xscan files --fail-on-severity "
    Then the completions should be exactly "critical", "high", "medium", "low", "info"

  Scenario: A flag's value completes after an equals sign
    When I complete "xscan files --fail-on-severity=h"
    Then the completions should be exactly "--fail-on-severity=high"

  Scenario: --resource completes to the kinds the rules check
    When I complete "xscan files --resource ProviderC"
    Then the completions should include "ProviderConfig"

  Scenario: A rule ID completes in rules mode
    When I complete "xscan rules aws/s3/Bucket/no-pub"
    Then the completions should include "aws/s3/Bucket/no-public-acl"

  Scenario: Rule IDs from --rules-dir complete too
    Given a rule file "my-rules/kubernetes/ConfigMap/no-secrets.yaml":
      """
      title: ConfigMap must not hold secrets
      description: Secrets belong in a Secret.
      severity: high
      resourceSelectors:
        - apiGroup: ""
          version: v1
          kind: ConfigMap
      check:
        path: data.password
        operator: notExists
      remediation:
        message: ConfigMap holds a password.
      """
    When I complete "xscan rules --rules-dir my-rules kubernetes/ConfigMap/"
    Then the completions should include "kubernetes/ConfigMap/no-secrets"

  Scenario: Paths complete as files in files mode
    When I complete "xscan files --format json "
    Then the shell should complete file names

  Scenario: --exceptions completes file names
    When I complete "xscan files --exceptions "
    Then the shell should complete file names

  Scenario: --rules-dir completes directory names
    When I complete "xscan rules --rules-dir "
    Then the shell should complete directory names

  Scenario: --context completes to the kubeconfig's contexts
    Given a kubeconfig with contexts "kind-dev" and "production"
    When I complete "xscan cluster --context "
    Then the completions should be exactly "kind-dev", "production"

  Scenario: The completion mode offers the shells
    When I complete "xscan completion "
    Then the completions should be exactly "bash", "zsh", "fish"

  Scenario Outline: Each shell's completion script
    When I run xscan with args "completion <shell>"
    Then the exit code should be 0
    And stdout should contain "<marker>"

    Examples:
      | shell | marker                           |
      | bash  | complete -o default -F _xscan xscan |
      | zsh   | compdef _xscan xscan             |
      | fish  | complete -c xscan                |

  Scenario: An unknown shell is an error
    When I run xscan with args "completion powershell"
    Then the exit code should be 2
    And stderr should start with "xscan: unknown shell \"powershell\" (want bash, zsh or fish)"
