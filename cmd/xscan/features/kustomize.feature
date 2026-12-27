Feature: Scanning Kustomize overlays
  As a platform engineer
  I want to point xscan at a directory with a kustomization.yaml
  So that I scan the manifests an overlay produces, not the raw base and
  patch fragments, which don't show what gets applied

  Background:
    Given a manifest file "base/pod.yaml":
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
    And a manifest file "base/kustomization.yaml":
      """
      resources:
        - pod.yaml
      """
    And a manifest file "overlay/kustomization.yaml":
      """
      resources:
        - ../base
      patches:
        - target:
            kind: Pod
            name: nginx
          patch: |-
            - op: replace
              path: /spec/containers/0/image
              value: nginx:latest
      """

  Scenario: A directory with a kustomization.yaml is rendered before scanning
    # The base is pinned and clean; only the rendered overlay has "latest".
    When I run xscan with args "files -format json overlay"
    Then the exit code should be 1
    And the report should have 1 violation
    And stdout should contain "kubernetes/Pod/no-latest-tag"

  Scenario: Pointing xscan at a kustomization.yaml file renders it too
    When I run xscan with args "files -format json overlay/kustomization.yaml"
    Then the exit code should be 1
    And the report should have 1 violation

  Scenario: The base renders clean on its own
    When I run xscan with args "files base"
    Then the exit code should be 0

  Scenario: A finding from an overlay points at its kustomization file
    When I run xscan with args "files -format json overlay"
    Then violation 1 should be located in "overlay/kustomization.yaml" at line 0

  Scenario: Walking a tree renders each kustomization once and skips its fragments
    # The overlay's patch would not parse as a manifest on its own; with the
    # overlay rendered, xscan scans the base and the overlay, each once.
    When I run xscan with args "files -format json ."
    Then the exit code should be 1
    And the report should have 1 violation

  Scenario: A directory without a kustomization.yaml scans as before
    Given a manifest file "manifests/pod.yaml":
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
    When I run xscan with args "files manifests"
    Then the exit code should be 1
    And stdout should contain "kubernetes/Pod/no-latest-tag"

  Scenario: A remote base is refused, so a scan never fetches anything
    Given a manifest file "remote/kustomization.yaml":
      """
      resources:
        - https://github.com/example/manifests//base?ref=main
      """
    When I run xscan with args "files remote"
    Then the exit code should be 2
    And stderr should contain "remote resource"
    And stderr should contain "kustomize build"

  Scenario: A kustomization that doesn't build is an error, not a clean scan
    Given a manifest file "broken/kustomization.yaml":
      """
      resources:
        - missing.yaml
      """
    When I run xscan with args "files broken"
    Then the exit code should be 2
    And stderr should contain "broken"
    And stderr should contain "missing.yaml"
