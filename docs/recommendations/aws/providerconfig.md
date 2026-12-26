# ProviderConfig

How `provider-aws`'s `ProviderConfig` (`aws.upbound.io`) should be set up.

## Workload identity

**Checked by:** [`aws/ProviderConfig/no-static-credentials`](https://github.com/openchack/xscan/blob/main/rules/aws/ProviderConfig/no-static-credentials.yaml) (high)

Set `spec.credentials.source` to `InjectedIdentity`, so the provider authenticates with IAM Roles for Service Accounts (IRSA) or EKS Pod Identity instead of a stored key.

### Why

The other three sources are static: `Secret` (a long-lived key sitting in a Kubernetes Secret), `Environment` (the same key, as an env var on the provider pod) and `Filesystem` (the same key, as a mounted file). All three share the same weaknesses:

- The credential doesn't expire on its own, so a leak (a dumped Secret, an overshared namespace, a backup that lands somewhere it shouldn't) grants standing access until someone notices and rotates it.
- Rotation is a manual, easy-to-forget task, not something AWS or Kubernetes does for you.
- The credential is usually provisioned with broad permissions up front, since narrowing it later means touching the Secret again.

With `InjectedIdentity`, the provider pod authenticates as a federated identity tied to its Kubernetes ServiceAccount. AWS issues short-lived tokens automatically, no long-lived secret is stored in the cluster, and permissions are scoped by the cloud-side identity the ServiceAccount is federated to.

### How to migrate

Switching `source` to `InjectedIdentity` is the last step, not the first: it only works once AWS trusts the provider pod's ServiceAccount. Flip it before that's wired up and the provider stops authenticating at all.

1. Federate via IAM Roles for Service Accounts (IRSA) on EKS, or EKS Pod Identity: an IAM role trusts the provider's ServiceAccount. The setup changes over time, so follow the vendor's current docs: [IAM roles for service accounts](https://docs.aws.amazon.com/eks/latest/userguide/iam-roles-for-service-accounts.html).
2. Update the `ProviderConfig`:

   ```yaml
   apiVersion: aws.upbound.io/v1beta1
   kind: ProviderConfig
   metadata:
     name: default
   spec:
     credentials:
       source: InjectedIdentity
   ```

3. Once the provider authenticates successfully through the new identity, remove the now-unused `secretRef` (or env var, or mounted file) and delete the Secret holding the static key.
