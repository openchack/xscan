# ProviderConfig

How `provider-gcp`'s `ProviderConfig` (`gcp.upbound.io`) should be set up.

## Workload identity

**Checked by:** [`gcp/ProviderConfig/no-static-credentials`](https://github.com/openchack/xscan/blob/main/rules/gcp/ProviderConfig/no-static-credentials.yaml) (high)

Set `spec.credentials.source` to `InjectedIdentity`, so the provider authenticates with [GKE Workload Identity](https://cloud.google.com/kubernetes-engine/docs/concepts/workload-identity) instead of a stored service account key.

### Why

`Secret`, `Environment` and `Filesystem` all mean a long-lived service account key: in a Kubernetes Secret, in an env var on the provider pod, or in a mounted file. `AccessToken` is a token stored in a Secret the same way. They share the same weaknesses:

- A key doesn't expire on its own, so a leak (a dumped Secret, an overshared namespace, a backup that lands somewhere it shouldn't) grants standing access until someone notices and rotates it.
- Rotation is a manual, easy-to-forget task, not something Google Cloud or Kubernetes does for you.
- The key's service account is usually given broad permissions up front, since narrowing it later means touching the Secret again.

With Workload Identity, the provider pod's Kubernetes ServiceAccount acts as a Google service account, and the GKE metadata server hands the pod short-lived tokens. Nothing long-lived is stored in the cluster, and permissions are whatever you grant the Google service account.

xscan also accepts `ImpersonateServiceAccount` and `Upbound`, which are keyless too.

### How it fits together

Four pieces must agree, or the provider fails to authenticate:

| Piece | Where | Must match |
|---|---|---|
| Workload Identity on the cluster | GKE | `workloadIdentityConfig.workloadPool: <project>.svc.id.goog` |
| The GKE metadata server on the nodes | GKE | each node pool's `nodeConfig.workloadMetadataConfig.mode: GKE_METADATA` |
| A Google service account, with `roles/iam.workloadIdentityUser` granted to the Kubernetes ServiceAccount | Google Cloud | member `serviceAccount:<project>.svc.id.goog[<namespace>/<ServiceAccount name>]` |
| The provider's ServiceAccount | Kubernetes | annotation `iam.gke.io/gcp-service-account: <Google service account email>` |

GKE Workload Identity needs no pod label.

### How to migrate

Switching `source` is the last step, not the first. Flip it before Google Cloud trusts the provider's ServiceAccount and the provider stops authenticating at all.

The Google Cloud side can itself be Crossplane managed resources. Create them through the `ProviderConfig` you're migrating away from, while its key still works. You need the `provider-gcp-container` and `provider-gcp-cloudplatform` family members installed. The manifests below are checked against provider v3.2.1.

1. **Enable Workload Identity on the cluster and its node pools.** On the `Cluster` and every `NodePool` that runs Crossplane:

   ```yaml
   apiVersion: container.gcp.upbound.io/v1beta2
   kind: Cluster
   metadata:
     name: <cluster>
   spec:
     forProvider:
       # ...existing settings...
       location: <location>
       workloadIdentityConfig:
         workloadPool: <project>.svc.id.goog
   ---
   apiVersion: container.gcp.upbound.io/v1beta2
   kind: NodePool
   metadata:
     name: <node-pool>
   spec:
     forProvider:
       # ...existing settings...
       nodeConfig:
         workloadMetadataConfig:
           mode: GKE_METADATA
   ```

2. **Create a Google service account, grant it access, and let the provider's ServiceAccount act as it.** Crossplane names provider ServiceAccounts after the package revision by default, which changes on every upgrade. Step 3 pins the name to `provider-gcp`, so the binding stays valid across upgrades:

   ```yaml
   apiVersion: cloudplatform.gcp.upbound.io/v1beta1
   kind: ServiceAccount
   metadata:
     name: crossplane-provider-gcp
   spec:
     forProvider:
       displayName: Crossplane provider-gcp
   ---
   apiVersion: cloudplatform.gcp.upbound.io/v1beta2
   kind: ServiceAccountIAMMember
   metadata:
     name: crossplane-provider-gcp-workload-identity
   spec:
     forProvider:
       serviceAccountIdRef:
         name: crossplane-provider-gcp
       role: roles/iam.workloadIdentityUser
       member: serviceAccount:<project>.svc.id.goog[crossplane-system/provider-gcp]
   ---
   apiVersion: cloudplatform.gcp.upbound.io/v1beta2
   kind: ProjectIAMMember
   metadata:
     name: crossplane-provider-gcp
   spec:
     forProvider:
       project: <project>
       # Grant only what the provider needs.
       role: <role>
       member: serviceAccount:crossplane-provider-gcp@<project>.iam.gserviceaccount.com
   ```

   The Google service account's email is `<metadata.name>@<project>.iam.gserviceaccount.com`. Once it's ready, it's also in its status:

   ```sh
   kubectl get serviceaccount.cloudplatform crossplane-provider-gcp -o jsonpath='{.status.atProvider.email}'
   ```

3. **Annotate the provider's ServiceAccount** and pin its name with a `DeploymentRuntimeConfig`, then point each provider at it:

   ```yaml
   apiVersion: pkg.crossplane.io/v1beta1
   kind: DeploymentRuntimeConfig
   metadata:
     name: gcp-workload-identity
   spec:
     serviceAccountTemplate:
       metadata:
         name: provider-gcp
         annotations:
           iam.gke.io/gcp-service-account: crossplane-provider-gcp@<project>.iam.gserviceaccount.com
   ---
   apiVersion: pkg.crossplane.io/v1
   kind: Provider
   metadata:
     name: provider-gcp-storage
   spec:
     package: xpkg.upbound.io/upbound/provider-gcp-storage:<version>
     runtimeConfigRef:
       name: gcp-workload-identity
   ```

   Add the same `runtimeConfigRef` to every `provider-gcp-*` family member you install, including `provider-family-gcp`. They then all run as the one `provider-gcp` ServiceAccount, so one binding covers them all.

4. **Update the `ProviderConfig`.** `projectID` is required:

   ```yaml
   apiVersion: gcp.upbound.io/v1beta1
   kind: ProviderConfig
   metadata:
     name: default
   spec:
     projectID: <project>
     credentials:
       source: InjectedIdentity
   ```

5. **Clean up.** Once managed resources reconcile through the new identity, delete the Secret that held the key, and delete that key from the Google service account it belonged to.
