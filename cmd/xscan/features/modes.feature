Feature: Choosing what to scan with a mode
  As a platform engineer
  I want each kind of scan to be its own mode with only its own flags
  So that a flag that doesn't apply is an error instead of silently ignored

  Scenario: "xscan help" lists the modes
    When I run xscan with args "help"
    Then the exit code should be 0
    And stdout should contain "xscan files"
    And stdout should contain "xscan cluster"
    And stdout should contain "xscan mcp"
    And stdout should contain "xscan rules"

  Scenario: "xscan -h" lists the modes
    When I run xscan with args "-h"
    Then the exit code should be 0
    And stdout should contain "xscan files"
    And stdout should contain "xscan rules"

  Scenario: Running with no arguments prints the modes and exits 2
    When I run xscan with args ""
    Then the exit code should be 2
    And stderr should contain "xscan files"
    And stderr should contain "xscan cluster"

  Scenario: A mode's --help lists only that mode's flags
    When I run xscan with args "files --help"
    Then the exit code should be 0
    And stdout should contain "-fail-on-severity"
    And stdout should contain "-rules-dir"
    And stdout should not contain "-namespace"
    And stdout should not contain "-context"

  Scenario: cluster --help lists the cluster flags
    When I run xscan with args "cluster --help"
    Then the exit code should be 0
    And stdout should contain "-namespace"
    And stdout should contain "-context"
    And stdout should contain "-resource"

  Scenario: mcp --help doesn't list the scan gates
    When I run xscan with args "mcp --help"
    Then the exit code should be 0
    And stdout should contain "-exceptions"
    And stdout should contain "-rules-dir"
    And stdout should not contain "-fail-on-severity"
    And stdout should not contain "-resource"

  Scenario: A flag from another mode is an error
    When I run xscan with args "files --namespace shop -"
    Then the exit code should be 2
    And stderr should start with "xscan files: flag provided but not defined: -namespace"

  Scenario: "xscan files" with no paths fails instead of reading stdin
    Given stdin contains:
      """
      apiVersion: v1
      kind: ConfigMap
      metadata:
        name: x
      """
    When I run xscan with args "files"
    Then the exit code should be 2
    And stderr should start with "xscan: no paths given; use - to read from stdin"

  Scenario: Flags may follow the paths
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
    When I run xscan with args "files pod.yaml --fail-on-severity critical"
    Then the exit code should be 0
    And stdout should contain "kubernetes/Pod/no-latest-tag"

  Scenario: "xscan cluster" takes no paths
    Given a manifest file "pod.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: web
      """
    When I run xscan with args "cluster pod.yaml"
    Then the exit code should be 2
    And stderr should start with "xscan: xscan cluster takes no paths; use xscan files to scan manifests"

  Scenario: An unknown --format is an error before anything is scanned
    When I run xscan with args "cluster --format xml"
    Then the exit code should be 2
    And stderr should start with "xscan: unknown format \"xml\" (want text, json or sarif)"

  Scenario: A mistyped mode is reported as one
    When I run xscan with args "clutser"
    Then the exit code should be 2
    And stderr should start with "xscan: unknown mode \"clutser\""

  Scenario: "xscan version" prints the version
    When I run xscan with args "version"
    Then the exit code should be 0
    And stdout should contain "xscan"

  Scenario: The old form without a mode still scans files, with a notice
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
    When I run xscan with args "--fail-on-severity critical pod.yaml"
    Then the exit code should be 0
    And stdout should contain "kubernetes/Pod/no-latest-tag"
    And stderr should start with "xscan: deprecated:"
    And stderr should contain "xscan files --fail-on-severity critical"

  Scenario: The old --cluster flag still scans the cluster, with a notice
    Given the cluster has objects:
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: assets
      spec:
        forProvider:
          acl: public-read
      """
    When I run xscan with args "--cluster --context staging"
    Then the exit code should be 1
    And stdout should contain "which allows public access"
    And the kube context used should be "staging"
    And stderr should start with "xscan: deprecated:"
    And stderr should contain "xscan cluster --context staging"

  Scenario: The old form still rejects --namespace without --cluster
    When I run xscan with args "--namespace shop -"
    Then the exit code should be 2
    And stderr should contain "flag provided but not defined: -namespace"
