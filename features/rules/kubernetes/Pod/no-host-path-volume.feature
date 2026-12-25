Feature: Scan Pods for hostPath volume mounts

  Background:
    Given the rule "kubernetes/Pod/no-host-path-volume" is loaded

  Scenario: Detect a Pod mounting a hostPath volume
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
        volumes:
          - name: data
            hostPath:
              path: /data
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Pod/no-host-path-volume"
    And the violation severity should be "high"

  Scenario: Allow a Pod that does not mount a hostPath volume
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: nginx
      spec:
        containers:
          - name: nginx
            image: nginx:1.27.0
        volumes:
          - name: data
            emptyDir: {}
      """
    When I scan the manifest
    Then the scan should report 0 violations
