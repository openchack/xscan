# PLANNED — not implemented. No step definitions exist for this file yet,
# and it is deliberately outside the "features/" directory godog scans (see
# features-planned/README.md), so it doesn't break `go test ./...`.
#
# From the feature-mapping discussion: Kustomize is YAML/Kubernetes-
# native (a kustomization.yaml plus overlay YAML, resolving to final plain
# manifests), unlike Terraform/OpenTofu (HCL, explicitly out of scope — see
# docs/limitations.md) or Dockerfile (a different DSL entirely, not pursued
# for the same reason). This is coverage breadth that stays inside xscan's
# actual identity as a YAML/Kubernetes-native tool, not scope creep into a
# different IaC format.
#
# The CLI currently has no templating support at all (docs/limitations.md:
# "No templating support... helm template | xscan - is not supported
# either"). This spec covers Kustomize specifically; Helm rendering is a
# separate, already-partially-covered case (xscan already has Helm-aware
# rules under rules/helm/Release/ for the Crossplane Helm provider, which is
# a different thing from "render a local Helm chart before scanning it" —
# worth keeping that distinction in mind if this and a Helm-rendering
# feature are ever scoped together).

Feature: Kustomize overlay scanning
  As a platform engineer
  I want to point xscan at a directory containing a kustomization.yaml
  So I can scan the manifests an overlay actually produces, not just the
  raw base/patch fragments that don't reflect what gets applied to a cluster

  Scenario: A directory with a kustomization.yaml is rendered before scanning
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And a Kustomize base at "base/pod.yaml":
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
    And a Kustomize overlay "overlay/kustomization.yaml" referencing the base with a patch:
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
    When I scan the directory "overlay/"
    # The base image is pinned and clean on its own, but the overlay patch
    # changes it to "latest" — only the rendered result reflects that, so
    # this only passes once xscan actually runs `kustomize build` (or
    # equivalent) rather than treating overlay/kustomization.yaml or the
    # raw base/pod.yaml as manifests to scan directly.
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-latest-tag"

  Scenario: A directory without a kustomization.yaml scans exactly as it does today
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And the following Kubernetes manifest in file "manifests/pod.yaml":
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
    When I scan the directory "manifests/"
    Then the scan should report 1 violation
    # No behavior change for the existing, common case — Kustomize
    # rendering only kicks in when a kustomization.yaml is actually present.

  Scenario: Pointing xscan directly at a kustomization.yaml file also triggers rendering
    Given the rule "kubernetes/Pod/no-latest-tag" is loaded
    And a Kustomize base at "base/pod.yaml":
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
    And a Kustomize overlay "overlay/kustomization.yaml" referencing the base with a patch:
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
    When I scan the file "overlay/kustomization.yaml"
    Then the scan should report 1 violation
