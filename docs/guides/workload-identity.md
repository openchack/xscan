# Use workload identity instead of static ProviderConfig credentials

Every Crossplane/Upbound cloud provider (`provider-aws`, `provider-azure`,
`provider-gcp`) authenticates to the cloud through its `ProviderConfig`'s
`spec.credentials.source`. Three sources are static: `Secret` (a long-lived
access key sitting in a Kubernetes Secret), `Environment` (the same key, as
an env var on the provider pod), and `Filesystem` (the same key, as a
mounted file). All three share the same weaknesses:

- The credential doesn't expire on its own, so a leak (a dumped Secret, an
  overshared namespace, a backup that lands somewhere it shouldn't) grants
  standing access until someone notices and rotates it.
- Rotation is a manual, easy-to-forget operational task, not something the
  cloud or Kubernetes does for you.
- The credential is usually provisioned with broad permissions up front,
  since narrowing it later means touching the Secret again.

The fourth source, `InjectedIdentity`, avoids all three: the provider pod
authenticates as a federated identity tied to its Kubernetes
ServiceAccount. The cloud issues short-lived tokens automatically, there's
no long-lived secret stored in the cluster at all, and the permissions are
scoped by the cloud-side role/identity the ServiceAccount is federated to.

xscan's `*/ProviderConfig/no-static-credentials` rules (one per provider:
[aws](https://github.com/openchack/xscan/blob/main/rules/aws/ProviderConfig/no-static-credentials.yaml),
[azure](https://github.com/openchack/xscan/blob/main/rules/azure/ProviderConfig/no-static-credentials.yaml),
[gcp](https://github.com/openchack/xscan/blob/main/rules/gcp/ProviderConfig/no-static-credentials.yaml))
all check the same thing: that `spec.credentials.source` is
`InjectedIdentity`, and flag anything else.

## Migrating, per provider

Switching `source` to `InjectedIdentity` is the last step, not the first —
it only works once the cloud side trusts the provider pod's ServiceAccount.
Flip it before that's wired up and the provider starts failing to
authenticate at all. The federation setup itself is cloud-specific and
changes over time, so follow each vendor's current docs rather than a
copy-paste snippet here. Once the ServiceAccount is federated on the cloud
side, update that provider's `ProviderConfig` as shown below, then remove
the now-unused `secretRef` (or env var / mounted file) along with the
Secret holding the static key, once you've confirmed the provider
authenticates successfully through the new identity.

### AWS

Federate via IAM Roles for Service Accounts (IRSA) on EKS, or EKS Pod
Identity. See
[IAM roles for service accounts](https://docs.aws.amazon.com/eks/latest/userguide/iam-roles-for-service-accounts.html).

```yaml
apiVersion: aws.upbound.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: InjectedIdentity
```

### Azure

Federate via Azure Workload Identity (an AKS add-on; a federated
credential links the ServiceAccount to a Managed Identity or App
Registration). See
[Azure Workload Identity overview](https://learn.microsoft.com/en-us/azure/aks/workload-identity-overview).

```yaml
apiVersion: azure.upbound.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: InjectedIdentity
```

### GCP

Federate via GKE Workload Identity (binding the ServiceAccount to a Google
service account via IAM). See
[GKE Workload Identity](https://cloud.google.com/kubernetes-engine/docs/concepts/workload-identity).

```yaml
apiVersion: gcp.upbound.io/v1beta1
kind: ProviderConfig
metadata:
  name: default
spec:
  credentials:
    source: InjectedIdentity
```
