Feature: --graph checks references between the files scanned together
  As a platform engineer
  I want xscan files to check that what my manifests refer to is there
  So that a ServiceAccount, Service or Pod left out of a release is found
  before it is applied

  Background:
    Given a manifest file "app/worker.yaml":
      """
      apiVersion: v1
      kind: Pod
      metadata:
        name: worker
      spec:
        serviceAccountName: worker-sa
        automountServiceAccountToken: false
        securityContext:
          runAsNonRoot: true
          seccompProfile:
            type: RuntimeDefault
        containers:
          - name: worker
            image: worker:1.0.0
            securityContext:
              allowPrivilegeEscalation: false
      """

  Scenario: Without --graph, references aren't checked
    When I run xscan with args "files --resource Pod app"
    Then stdout should not contain "service-account-must-exist"

  Scenario: With --graph, a reference to a missing resource is reported
    When I run xscan with args "files --graph --resource Pod app"
    Then the exit code should be 1
    And stdout should contain "which is not in the scanned manifests"

  Scenario: The referenced resource can be in another file, of a kind --resource leaves out
    Given a manifest file "app/sa.yaml":
      """
      apiVersion: v1
      kind: ServiceAccount
      metadata:
        name: worker-sa
      automountServiceAccountToken: false
      """
    When I run xscan with args "files --graph --resource Pod app"
    Then the exit code should be 0

  Scenario: cluster mode doesn't take --graph
    When I run xscan with args "cluster --graph"
    Then the exit code should be 2
    And stderr should contain "flag provided but not defined: -graph"
