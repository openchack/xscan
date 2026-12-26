# ProviderConfig

How `provider-gcp`'s `ProviderConfig` (`gcp.upbound.io`) should be set up.

## Workload identity

**Checked by:** [`gcp/ProviderConfig/no-static-credentials`](https://github.com/openchack/xscan/blob/main/rules/gcp/ProviderConfig/no-static-credentials.yaml) (high)

Set `spec.credentials.source` to `InjectedIdentity`, so the provider authenticates with GKE Workload Identity instead of a stored key.

### Why

The other three sources are static: `Secret` (a long-lived key sitting in a Kubernetes Secret), `Environment` (the same key, as an env var on the provider pod) and `Filesystem` (the same key, as a mounted file). All three share the same weaknesses:

- The credential doesn't expire on its own, so a leak (a dumped Secret, an overshared namespace, a backup that lands somewhere it shouldn't) grants standing access until someone notices and rotates it.
- Rotation is a manual, easy-to-forget task, not something Google Cloud or Kubernetes does for you.
- The credential is usually provisioned with broad permissions up front, since narrowing it later means touching the Secret again.

With `InjectedIdentity`, the provider pod authenticates as a federated identity tied to its Kubernetes ServiceAccount. Google Cloud issues short-lived tokens automatically, no long-lived secret is stored in the cluster, and permissions are scoped by the cloud-side identity the ServiceAccount is federated to.

### How to migrate

Switching `source` to `InjectedIdentity` is the last step, not the first: it only works once Google Cloud trusts the provider pod's ServiceAccount. Flip it before that's wired up and the provider stops authenticating at all.

1. Federate via GKE Workload Identity: an IAM binding lets the provider's ServiceAccount act as a Google service account. The setup changes over time, so follow the vendor's current docs: [GKE Workload Identity](https://cloud.google.com/kubernetes-engine/docs/concepts/workload-identity).
2. Update the `ProviderConfig`:

   ```yaml
   apiVersion: gcp.upbound.io/v1beta1
   kind: ProviderConfig
   metadata:
     name: default
   spec:
     credentials:
       source: InjectedIdentity
   ```

3. Once the provider authenticates successfully through the new identity, remove the now-unused `secretRef` (or env var, or mounted file) and delete the Secret holding the static key.
