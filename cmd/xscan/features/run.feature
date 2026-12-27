Feature: Scanning manifests from the command line
  As a platform engineer running xscan in a pipeline
  I want clear exit codes and gates
  So that a build fails exactly when it should and passes otherwise

  Scenario: An unknown -fail-on-severity value exits 2
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I run xscan with args "files -fail-on-severity bogus pod.yaml"
    Then the exit code should be 2

  Scenario: A violation fails the scan by default, with no gate flags set
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I run xscan with args "files pod.yaml"
    Then the exit code should be 1
    And stdout should contain "kubernetes/Pod/no-latest-tag"

  Scenario: A high enough -min-score gate passes despite a violation
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I run xscan with args "files -min-score 50 pod.yaml"
    Then the exit code should be 0

  Scenario: A violation below the -fail-on-severity threshold passes
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I run xscan with args "files -fail-on-severity critical pod.yaml"
    Then the exit code should be 0

  Scenario: A clean manifest exits 0 and reports no issues found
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
    When I run xscan with args "files pod.yaml"
    Then the exit code should be 0
    And stdout should contain "no issues found"

  Scenario: The JSON report says which file and line each finding came from
    Given a manifest file "pod.yaml":
      """
      # A pod with an unpinned image.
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
    Then the report should have 1 violation
    And violation 1 should be located in "pod.yaml" at line 2

  Scenario: A finding read from stdin has no location
    Given stdin contains:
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
    When I run xscan with args "files -format json -"
    Then the report should have 1 violation
    And violation 1 should have no location
