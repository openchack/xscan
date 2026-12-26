Feature: Exceptions on the command line
  As a platform engineer
  I want to pass a local exceptions/risk-acceptance file to xscan
  So that signed-off violations stop failing the pipeline without disappearing from the report

  Scenario: Without a matching exception, a violation fails the scan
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
    When I run xscan with args "files -format json pod.yaml"
    Then the exit code should be 1

  Scenario: An exception acknowledges a violation and excludes it from scoring by default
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
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: kubernetes/Pod/no-latest-tag
          name: nginx
          reason: "Known issue, accepted by platform team."
          link: https://wiki.example.com/RA-1
          acknowledgedBy: platform-team
      """
    When I run xscan with args "files -format json -exceptions exceptions.yaml pod.yaml"
    Then the exit code should be 0
    And the report should have 1 violation
    And violation 1 should be acknowledged with reason "Known issue, accepted by platform team." and link "https://wiki.example.com/RA-1"
    And the report score should be 100

  Scenario: -exceptions-affect-score keeps an acknowledged violation counted, failing the scan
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
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: kubernetes/Pod/no-latest-tag
          name: nginx
      """
    When I run xscan with args "files -exceptions exceptions.yaml -exceptions-affect-score=true pod.yaml"
    Then the exit code should be 1

  Scenario: With exceptions, a privileged-container violation at the fail-on-severity threshold passes by default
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
            securityContext:
              privileged: true
      """
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: kubernetes/Pod/no-privileged-container
          name: nginx
      """
    When I run xscan with args "files -fail-on-severity critical -exceptions exceptions.yaml pod.yaml"
    Then the exit code should be 0

  Scenario: With -exceptions-affect-score enabled, the same violation trips the fail-on-severity gate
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
            securityContext:
              privileged: true
      """
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: kubernetes/Pod/no-privileged-container
          name: nginx
      """
    When I run xscan with args "files -fail-on-severity critical -exceptions exceptions.yaml -exceptions-affect-score=true pod.yaml"
    Then the exit code should be 1

  Scenario: With exceptions, the -min-score gate passes by default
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
            securityContext:
              privileged: true
      """
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: kubernetes/Pod/no-privileged-container
          name: nginx
      """
    When I run xscan with args "files -min-score 95 -exceptions exceptions.yaml pod.yaml"
    Then the exit code should be 0

  Scenario: With -exceptions-affect-score enabled, the -min-score gate fails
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
            securityContext:
              privileged: true
      """
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: kubernetes/Pod/no-privileged-container
          name: nginx
      """
    When I run xscan with args "files -min-score 95 -exceptions exceptions.yaml -exceptions-affect-score=true pod.yaml"
    Then the exit code should be 1

  Scenario: A malformed exceptions file exits 2 with an "xscan:"-prefixed error
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    And an exceptions file "bad.yaml":
      """
      not: valid: yaml: [
      """
    When I run xscan with args "files -exceptions bad.yaml pod.yaml"
    Then the exit code should be 2
    And stderr should start with "xscan:"

  Scenario: A missing exceptions file exits 2 with an "xscan:"-prefixed error
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
      """
    When I run xscan with args "files -exceptions does-not-exist.yaml pod.yaml"
    Then the exit code should be 2
    And stderr should start with "xscan:"

  Scenario: A non-matching exception leaves the violation unacknowledged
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
            securityContext:
              privileged: true
      """
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: some/other/rule
      """
    When I run xscan with args "files -format json -exceptions exceptions.yaml pod.yaml"
    Then the exit code should be 1
    And the report should have 1 violation
    And violation 1 should not be acknowledged

  Scenario: Text output marks an acknowledged violation with its reason and link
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
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: kubernetes/Pod/no-latest-tag
          name: nginx
          reason: "Accepted by platform team."
          link: https://wiki.example.com/RA-1
      """
    When I run xscan with args "files -exceptions exceptions.yaml pod.yaml"
    Then the exit code should be 0
    And stdout should contain "kubernetes/Pod/no-latest-tag (Pod nginx): Container image "
    And stdout should contain "(acknowledged: Accepted by platform team. https://wiki.example.com/RA-1)"
    And stdout should contain "score: 100/100 (1 violation(s), 1 acknowledged)"

  Scenario: Text output marks an acknowledged violation that has no reason or link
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
    And an exceptions file "exceptions.yaml":
      """
      exceptions:
        - ruleId: kubernetes/Pod/no-latest-tag
      """
    When I run xscan with args "files -exceptions exceptions.yaml pod.yaml"
    Then the exit code should be 0
    And stdout should contain "not pinned to a specific, non-latest tag. (acknowledged)"
