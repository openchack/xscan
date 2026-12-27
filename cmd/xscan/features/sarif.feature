Feature: SARIF output format
  As a developer with xscan wired into a GitHub Actions pipeline
  I want violations in SARIF format
  So that GitHub's code scanning (the Security tab and PR annotations) shows
  them as native findings instead of CI log text

  Scenario: A violation produces a valid SARIF result
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        securityContext:
          seccompProfile:
            type: RuntimeDefault
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I run xscan with args "files -format sarif pod.yaml"
    Then the exit code should be 1
    And the output should be a valid SARIF 2.1.0 document
    And it should contain exactly 1 result
    And result 1's ruleId should be "kubernetes/Pod/no-latest-tag"
    # Severity-to-level mapping: critical/high -> error, medium/low ->
    # warning, info -> note. no-latest-tag is medium.
    And result 1's level should be "warning"
    And result 1's location should reference file "pod.yaml" at line 1

  Scenario: A result points at the document it came from in a multi-document file
    Given a manifest file "pods.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: pinned
      spec:
        securityContext:
          seccompProfile:
            type: RuntimeDefault
        containers:
          - name: app
            image: nginx:1.27.0
      ---
      apiVersion: v1
      kind: Pod
      metadata:
        name: floating
      spec:
        securityContext:
          seccompProfile:
            type: RuntimeDefault
        containers:
          - name: app
            image: nginx:latest
      """
    When I run xscan with args "files -format sarif pods.yaml"
    Then the output should be a valid SARIF 2.1.0 document
    And it should contain exactly 1 result
    And result 1's location should reference file "pods.yaml" at line 13

  Scenario: The rule's best-practice page is the result's help link
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        securityContext:
          seccompProfile:
            type: RuntimeDefault
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I run xscan with args "files -format sarif pod.yaml"
    Then the output should be a valid SARIF 2.1.0 document
    And rule "kubernetes/Pod/no-latest-tag" should have a help link

  Scenario: An acknowledged finding is reported as suppressed
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
        namespace: shop
      spec:
        securityContext:
          seccompProfile:
            type: RuntimeDefault
        containers:
          - name: nginx
            image: nginx:latest
      """
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: kubernetes/Pod/no-latest-tag
          name: nginx
          reason: Accepted by the platform team.
      """
    When I run xscan with args "files -format sarif -exceptions exceptions.yaml pod.yaml"
    Then the exit code should be 0
    And the output should be a valid SARIF 2.1.0 document
    And it should contain exactly 1 result
    And result 1 should be suppressed with justification "Accepted by the platform team."

  Scenario: A clean scan produces a valid SARIF document with zero results
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        securityContext:
          seccompProfile:
            type: RuntimeDefault
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I run xscan with args "files -format sarif pod.yaml"
    Then the exit code should be 0
    And the output should be a valid SARIF 2.1.0 document
    And it should contain exactly 0 results
    # Not an omitted or null results field: GitHub's upload action rejects
    # a malformed document.

  Scenario: Every severity maps to its documented SARIF level
    Given violations of severity "critical", "high", "medium", "low", and "info"
    When I convert them to SARIF
    Then the SARIF levels should be "error", "error", "warning", "warning", "note" respectively
