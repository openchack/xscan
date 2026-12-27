Feature: Inline skip annotation
  As a platform engineer
  I want to suppress a specific rule directly on the resource that triggers it
  So the suppression is self-documenting and travels with the manifest,
  without needing a separate exceptions file or ConfigMap for a one-off case

  Scenario: An annotated Pod suppresses exactly the named rule
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the rule "kubernetes/Pod/seccomp-profile-required" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
        annotations:
          xscan.openchack.com/skip: kubernetes/Pod/no-latest-tag
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I scan the manifest
    # no-latest-tag is suppressed; seccomp-profile-required still fires —
    # the annotation names one rule, not every rule on the resource.
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/seccomp-profile-required"

  Scenario: A comma-separated list suppresses multiple named rules
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the rule "kubernetes/Pod/seccomp-profile-required" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
        annotations:
          xscan.openchack.com/skip: "kubernetes/Pod/no-latest-tag,kubernetes/Pod/seccomp-profile-required"
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: A wildcard suppresses every rule for that resource
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the rule "kubernetes/Pod/seccomp-profile-required" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: legacy-app
        annotations:
          xscan.openchack.com/skip: "*"
      spec:
        containers:
          - name: legacy-app
            image: legacy-app:latest
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: An unannotated resource in the same scan is unaffected
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the following Kubernetes manifests:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: skipped
        annotations:
          xscan.openchack.com/skip: "*"
      spec:
        containers:
          - name: skipped
            image: skipped:latest
      ---
      apiVersion: v1
      kind: Pod
      metadata:
        name: not-skipped
      spec:
        containers:
          - name: not-skipped
            image: not-skipped:latest
      """
    When I scan the manifests
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-latest-tag"

  Scenario: A skipped violation never appears in the report at all, unlike an exception
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
        annotations:
          xscan.openchack.com/skip: kubernetes/Pod/no-latest-tag
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I scan the manifest
    Then the scan should report 0 violations
    And the report score should be 100
    # Contrast with the exceptions system (features/core/exceptions.feature):
    # an exception-matched violation still appears in the report, marked
    # Acknowledged with a reason/link, just excluded from scoring by
    # default. A skip annotation produces no violation to begin with — there
    # is nothing to acknowledge, nothing to show. If an audit trail of *why*
    # something is skipped matters, that's what the exceptions system is
    # for; the skip annotation is for "this check is simply inapplicable
    # here" (e.g. a deliberately pinned "latest" tag on a dev-only scratch
    # Pod that gets rebuilt constantly by design).

  Scenario: A pattern skips every rule it matches
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the rule "kubernetes/Pod/seccomp-profile-required" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
        annotations:
          xscan.openchack.com/skip: "kubernetes/Pod/*"
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Spaces around the names in the list don't matter
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the rule "kubernetes/Pod/seccomp-profile-required" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
        annotations:
          xscan.openchack.com/skip: "kubernetes/Pod/no-latest-tag , kubernetes/Pod/seccomp-profile-required"
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: A rule the annotation doesn't name still fires
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
        annotations:
          xscan.openchack.com/skip: kubernetes/Pod/no-latest
      spec:
        containers:
          - name: nginx
            image: nginx:latest
      """
    When I scan the manifest
    # A rule ID must match exactly; a prefix is not a pattern.
    Then the scan should report 1 violation

  Scenario: The annotation on a provider-kubernetes Object skips the rule for the Pod it wraps
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: kubernetes.crossplane.io/v1alpha2
      kind: Object
      metadata:
        name: my-pod
        annotations:
          xscan.openchack.com/skip: kubernetes/Pod/no-latest-tag
      spec:
        forProvider:
          manifest:
            apiVersion: v1
            kind: Pod
            metadata:
              name: nginx
            spec:
              containers:
                - name: nginx
                  image: nginx:latest
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: The annotation on the wrapped Pod skips the rule too
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the following Kubernetes manifest:
      """
      apiVersion: kubernetes.crossplane.io/v1alpha2
      kind: Object
      metadata:
        name: my-pod
      spec:
        forProvider:
          manifest:
            apiVersion: v1
            kind: Pod
            metadata:
              name: nginx
              annotations:
                xscan.openchack.com/skip: kubernetes/Pod/no-latest-tag
            spec:
              containers:
                - name: nginx
                  image: nginx:latest
      """
    When I scan the manifest
    Then the scan should report 0 violations
