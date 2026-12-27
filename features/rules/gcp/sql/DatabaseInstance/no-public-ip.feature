Feature: Scan GCP Cloud SQL DatabaseInstance resources for public IP access

  Background:
    Given the rule "gcp/sql/DatabaseInstance/no-public-ip" is loaded

  Scenario: Detect a Cloud SQL instance with a public IP enabled
    Given the following Kubernetes manifest:
      """
      apiVersion: sql.gcp.upbound.io/v1beta1
      kind: DatabaseInstance
      metadata:
        name: my-db
      spec:
        forProvider:
          region: us-central1
          databaseVersion: POSTGRES_15
          settings:
            - tier: db-f1-micro
              ipConfiguration:
                - ipv4Enabled: true
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "gcp/sql/DatabaseInstance/no-public-ip"
    And the violation severity should be "high"

  Scenario: Allow a Cloud SQL instance with no public IP
    Given the following Kubernetes manifest:
      """
      apiVersion: sql.gcp.upbound.io/v1beta1
      kind: DatabaseInstance
      metadata:
        name: my-db
      spec:
        forProvider:
          region: us-central1
          databaseVersion: POSTGRES_15
          settings:
            - tier: db-f1-micro
              ipConfiguration:
                - ipv4Enabled: false
      """
    When I scan the manifest
    Then the scan should report 0 violations

  Scenario: Detect a public IP in v1beta2, where settings and ipConfiguration are objects
    Given the following Kubernetes manifest:
      """
      apiVersion: sql.gcp.upbound.io/v1beta2
      kind: DatabaseInstance
      metadata:
        name: my-db
      spec:
        forProvider:
          region: us-central1
          databaseVersion: POSTGRES_15
          settings:
            tier: db-f1-micro
            ipConfiguration:
              ipv4Enabled: true
      """
    When I scan the manifest
    Then the scan should report 1 violation
    And the violation should reference rule "gcp/sql/DatabaseInstance/no-public-ip"
