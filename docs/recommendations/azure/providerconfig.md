# ProviderConfig

How `provider-azure`'s `ProviderConfig` (`azure.upbound.io`) should be set up.

## Workload identity

**Checked by:** [`azure/ProviderConfig/no-static-credentials`](https://github.com/openchack/xscan/blob/main/rules/azure/ProviderConfig/no-static-credentials.yaml) (high)

Set `spec.credentials.source` to `OIDCTokenFile`, so the provider authenticates with [Azure Workload Identity](https://learn.microsoft.com/en-us/azure/aks/workload-identity-overview) instead of a stored service principal key.

### Why

`Secret` and `Filesystem` both mean a long-lived service principal key: in a Kubernetes Secret, or in a file mounted into the provider pod. They share the same weaknesses:

- The key doesn't expire on its own, so a leak (a dumped Secret, an overshared namespace, a backup that lands somewhere it shouldn't) grants standing access until someone notices and rotates it.
- Rotation is a manual, easy-to-forget task, not something Azure or Kubernetes does for you.
- The key is usually provisioned with broad permissions up front, since narrowing it later means touching the Secret again.

With Workload Identity, the provider pod gets a short-lived Kubernetes ServiceAccount token, which Microsoft Entra ID exchanges for an Azure access token through a federated credential. Nothing long-lived is stored in the cluster, and permissions are whatever you grant the managed identity.

xscan also accepts `SystemAssignedManagedIdentity` and `UserAssignedManagedIdentity`, which use the node's managed identity, and `Upbound`. These are keyless too, but a managed identity is shared by every pod on the node, so Workload Identity is the better scope.

### How it fits together

Four pieces must agree, or the provider fails to authenticate:

| Piece | Where | Must match |
|---|---|---|
| A user-assigned managed identity | Azure | its **client ID** goes on the ServiceAccount and in the `ProviderConfig` |
| A federated credential on that identity | Azure | **issuer** = the cluster's OIDC issuer URL; **subject** = `system:serviceaccount:<namespace>:<ServiceAccount name>` |
| The provider's ServiceAccount | Kubernetes | annotation `azure.workload.identity/client-id: <client ID>` |
| The provider's pods | Kubernetes | label `azure.workload.identity/use: "true"` |

The pod label is what makes the Workload Identity webhook act on the pod. Without it, no token is mounted, even if everything else is right. The label goes on the **pod template**, not the Deployment or the ServiceAccount.

### How to migrate

Switching `source` is the last step, not the first. Flip it before the Azure side trusts the provider's ServiceAccount and the provider stops authenticating at all.

The Azure side can itself be Crossplane managed resources. Create them through the `ProviderConfig` you're migrating away from, while its key still works. You need the `provider-azure-containerservice`, `provider-azure-managedidentity` and `provider-azure-authorization` family members installed. The manifests below are checked against provider v3.0.1.

1. **Enable Workload Identity on the cluster.** On the `KubernetesCluster` that runs Crossplane, set both flags, then read its OIDC issuer URL once it has reconciled:

   ```yaml
   apiVersion: containerservice.azure.upbound.io/v1beta3
   kind: KubernetesCluster
   metadata:
     name: <cluster>
   spec:
     forProvider:
       # ...existing settings...
       oidcIssuerEnabled: true # the default since provider v3.0.0
       workloadIdentityEnabled: true
   ```

   ```sh
   kubectl get kubernetescluster <cluster> -o jsonpath='{.status.atProvider.oidcIssuerUrl}'
   ```

2. **Create a managed identity, federate it with the provider's ServiceAccount, and grant it access.** Crossplane names provider ServiceAccounts after the package revision by default, which changes on every upgrade. Step 3 pins the name to `provider-azure`, so the federated credential's subject stays stable:

   ```yaml
   apiVersion: managedidentity.azure.upbound.io/v1beta1
   kind: UserAssignedIdentity
   metadata:
     name: crossplane-provider-azure
   spec:
     forProvider:
       name: crossplane-provider-azure
       location: <location>
       resourceGroupName: <resource-group>
   ---
   apiVersion: managedidentity.azure.upbound.io/v1beta2
   kind: FederatedIdentityCredential
   metadata:
     name: crossplane-provider-azure
   spec:
     forProvider:
       userAssignedIdentityIdRef:
         name: crossplane-provider-azure
       issuer: <oidc-issuer-url>
       subject: system:serviceaccount:crossplane-system:provider-azure
       audience:
         - api://AzureADTokenExchange
   ```

   Once the identity is ready, read its IDs. The client ID goes on the ServiceAccount and in the `ProviderConfig`, and the principal ID goes in the role assignment:

   ```sh
   kubectl get userassignedidentity crossplane-provider-azure \
     -o jsonpath='{.status.atProvider.clientId}{"\n"}{.status.atProvider.principalId}{"\n"}'
   ```

   ```yaml
   apiVersion: authorization.azure.upbound.io/v1beta1
   kind: RoleAssignment
   metadata:
     name: crossplane-provider-azure
   spec:
     forProvider:
       principalId: <principal-id>
       principalType: ServicePrincipal
       # Grant only what the provider needs, scoped as narrowly as you can.
       roleDefinitionName: Contributor
       scope: /subscriptions/<subscription-id>/resourceGroups/<resource-group>
   ```

   `RoleAssignment` can't reference the identity directly, which is why the principal ID is copied by hand. In a Composition, patch it from the identity's `status.atProvider.principalId` instead.

3. **Label the provider pods and annotate their ServiceAccount** with a `DeploymentRuntimeConfig`, then point each provider at it:

   ```yaml
   apiVersion: pkg.crossplane.io/v1beta1
   kind: DeploymentRuntimeConfig
   metadata:
     name: azure-workload-identity
   spec:
     deploymentTemplate:
       spec:
         selector: {}
         template:
           metadata:
             labels:
               azure.workload.identity/use: "true"
     serviceAccountTemplate:
       metadata:
         name: provider-azure
         annotations:
           azure.workload.identity/client-id: <client-id>
   ---
   apiVersion: pkg.crossplane.io/v1
   kind: Provider
   metadata:
     name: provider-azure-storage
   spec:
     package: xpkg.upbound.io/upbound/provider-azure-storage:<version>
     runtimeConfigRef:
       name: azure-workload-identity
   ```

   Add the same `runtimeConfigRef` to every `provider-azure-*` family member you install, including `provider-family-azure`. They then all run as the one `provider-azure` ServiceAccount, so one federated credential covers them all. Check the pods have restarted with the label and a projected token: `kubectl -n crossplane-system get pods -l azure.workload.identity/use=true`.

4. **Update the `ProviderConfig`.** `OIDCTokenFile` requires all three IDs. The token path defaults to the one the webhook mounts, so you don't need to set it:

   ```yaml
   apiVersion: azure.upbound.io/v1beta1
   kind: ProviderConfig
   metadata:
     name: default
   spec:
     subscriptionID: <subscription-id>
     tenantID: <tenant-id>
     clientID: <client-id>
     credentials:
       source: OIDCTokenFile
   ```

5. **Clean up.** Once managed resources reconcile through the new identity, delete the Secret that held the service principal key, and remove or rotate that service principal's client secret in Entra ID.
