Feature: Scan Services for restricted LoadBalancer source ranges

  Background:
    Given the rule "kubernetes/Service/loadbalancer-source-ranges-required" is loaded

  Scenario: Detect a LoadBalancer Service with no source range restriction
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Service
      metadata:
        name: my-service
      spec:
        type: LoadBalancer
        ports:
          - port: 443
        selector:
          app: my-app
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Service/loadbalancer-source-ranges-required"
    And the violation severity should be "medium"

  Scenario: Allow a LoadBalancer Service with restricted source ranges
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Service
      metadata:
        name: my-service
      spec:
        type: LoadBalancer
        loadBalancerSourceRanges:
          - "10.0.0.0/8"
        ports:
          - port: 443
        selector:
          app: my-app
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Ignore a Service that is not of type LoadBalancer
    Given the following Kubernetes manifest:
      """
      apiVersion: v1
      kind: Service
      metadata:
        name: my-service
      spec:
        type: ClusterIP
        ports:
          - port: 443
        selector:
          app: my-app
      """
    When I scan the manifest
    Then the scan should report 0 violations
