Feature: Scan Ingresses for configured TLS

  Background:
    Given the rule "kubernetes/Ingress/tls-required" is loaded

  Scenario: Detect an Ingress with no TLS configured
    Given the following Kubernetes manifest:
      """
      apiVersion: networking.k8s.io/v1
      kind: Ingress
      metadata:
        name: my-ingress
      spec:
        rules:
          - host: example.com
            http:
              paths:
                - path: /
                  pathType: Prefix
                  backend:
                    service:
                      name: my-service
                      port:
                        number: 80
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "kubernetes/Ingress/tls-required"
    And the violation severity should be "medium"

  Scenario: Allow an Ingress with TLS configured
    Given the following Kubernetes manifest:
      """
      apiVersion: networking.k8s.io/v1
      kind: Ingress
      metadata:
        name: my-ingress
      spec:
        tls:
          - hosts:
              - example.com
            secretName: example-tls
        rules:
          - host: example.com
            http:
              paths:
                - path: /
                  pathType: Prefix
                  backend:
                    service:
                      name: my-service
                      port:
                        number: 80
      """
    When I scan the manifest
    Then the scan should report 0 violations
