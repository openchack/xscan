# ProviderConfig

How `provider-aws`'s `ProviderConfig` (`aws.upbound.io`) should be set up.

## Workload identity

**Checked by:** [`aws/ProviderConfig/no-static-credentials`](https://github.com/openchack/xscan/blob/main/rules/aws/ProviderConfig/no-static-credentials.yaml) (high)

Set `spec.credentials.source` to `PodIdentity` ([EKS Pod Identity](https://docs.aws.amazon.com/eks/latest/userguide/pod-identities.html)) or `IRSA` ([IAM roles for service accounts](https://docs.aws.amazon.com/eks/latest/userguide/iam-roles-for-service-accounts.html)), so the provider assumes an IAM role instead of using a stored access key.

### Why

`Secret` means a long-lived IAM access key sitting in a Kubernetes Secret. It has the usual weaknesses of a static key:

- The key doesn't expire on its own, so a leak (a dumped Secret, an overshared namespace, a backup that lands somewhere it shouldn't) grants standing access until someone notices and rotates it.
- Rotation is a manual, easy-to-forget task, not something AWS or Kubernetes does for you.
- The key's IAM user is usually given broad permissions up front, since narrowing it later means touching the Secret again.

With Pod Identity or IRSA, the provider pod assumes an IAM role tied to its Kubernetes ServiceAccount and gets short-lived credentials from STS. Nothing long-lived is stored in the cluster, and permissions are whatever you attach to the role.

xscan also accepts `WebIdentity` and `Upbound`, which are keyless too.

### Pod Identity or IRSA

Both work. Pod Identity is the newer option, and AWS recommends it for EKS:

| | Pod Identity | IRSA |
|---|---|---|
| Cluster needs | the `eks-pod-identity-agent` add-on | an IAM OIDC provider for the cluster's issuer |
| Role trusts | the `pods.eks.amazonaws.com` service | the cluster's OIDC provider, for one ServiceAccount |
| ServiceAccount annotation | none | `eks.amazonaws.com/role-arn: <role ARN>` |
| Link between role and ServiceAccount | a `PodIdentityAssociation` | the role's trust policy condition |
| `ProviderConfig` source | `PodIdentity` | `IRSA` |

Neither needs a pod label.

### How to migrate

Switching `source` is the last step, not the first. Flip it before AWS trusts the provider's ServiceAccount and the provider stops authenticating at all.

The AWS side can itself be Crossplane managed resources. Create them through the `ProviderConfig` you're migrating away from, while its key still works. You need the `provider-aws-iam` and `provider-aws-eks` family members installed. The manifests below are checked against provider v2.11.0.

Crossplane names provider ServiceAccounts after the package revision by default, which changes on every upgrade. Both options pin the name to `provider-aws`, so the role's trust (or the association) stays valid across upgrades.

#### Option A: Pod Identity

1. **Install the Pod Identity agent, create the role, and associate it** with the provider's ServiceAccount:

   ```yaml
   apiVersion: eks.aws.upbound.io/v1beta1
   kind: Addon
   metadata:
     name: eks-pod-identity-agent
   spec:
     forProvider:
       region: <region>
       clusterName: <cluster>
       addonName: eks-pod-identity-agent
   ---
   apiVersion: iam.aws.upbound.io/v1beta1
   kind: Role
   metadata:
     name: crossplane-provider-aws
   spec:
     forProvider:
       assumeRolePolicy: |
         {
           "Version": "2012-10-17",
           "Statement": [{
             "Effect": "Allow",
             "Principal": { "Service": "pods.eks.amazonaws.com" },
             "Action": ["sts:AssumeRole", "sts:TagSession"]
           }]
         }
   ---
   apiVersion: iam.aws.upbound.io/v1beta1
   kind: RolePolicyAttachment
   metadata:
     name: crossplane-provider-aws
   spec:
     forProvider:
       roleRef:
         name: crossplane-provider-aws
       # Attach only what the provider needs.
       policyArn: <policy-arn>
   ---
   apiVersion: eks.aws.upbound.io/v1beta1
   kind: PodIdentityAssociation
   metadata:
     name: crossplane-provider-aws
   spec:
     forProvider:
       region: <region>
       clusterName: <cluster>
       namespace: crossplane-system
       serviceAccount: provider-aws
       roleArnRef:
         name: crossplane-provider-aws
   ```

2. **Pin the provider's ServiceAccount name** with a `DeploymentRuntimeConfig`, then point each provider at it. Pod Identity needs no annotation:

   ```yaml
   apiVersion: pkg.crossplane.io/v1beta1
   kind: DeploymentRuntimeConfig
   metadata:
     name: aws-workload-identity
   spec:
     serviceAccountTemplate:
       metadata:
         name: provider-aws
   ---
   apiVersion: pkg.crossplane.io/v1
   kind: Provider
   metadata:
     name: provider-aws-s3
   spec:
     package: xpkg.upbound.io/upbound/provider-aws-s3:<version>
     runtimeConfigRef:
       name: aws-workload-identity
   ```

   Add the same `runtimeConfigRef` to every `provider-aws-*` family member you install, including `provider-family-aws`. They then all run as the one `provider-aws` ServiceAccount, so one association covers them all.

3. **Update the `ProviderConfig`:**

   ```yaml
   apiVersion: aws.upbound.io/v1beta1
   kind: ProviderConfig
   metadata:
     name: default
   spec:
     credentials:
       source: PodIdentity
   ```

#### Option B: IRSA

1. **Register the cluster's OIDC issuer with IAM.** Read the issuer URL from the EKS `Cluster`, then create the OIDC provider:

   ```sh
   kubectl get cluster.eks <cluster> -o jsonpath='{.status.atProvider.identity[0].oidc[0].issuer}'
   ```

   ```yaml
   apiVersion: iam.aws.upbound.io/v1beta1
   kind: OpenIDConnectProvider
   metadata:
     name: <cluster>-oidc
   spec:
     forProvider:
       url: <oidc-issuer-url>
       clientIdList:
         - sts.amazonaws.com
   ```

2. **Create the role, trusting only the provider's ServiceAccount**, and attach its permissions. In the trust policy, `<oidc-issuer>` is the issuer URL without `https://`:

   ```yaml
   apiVersion: iam.aws.upbound.io/v1beta1
   kind: Role
   metadata:
     name: crossplane-provider-aws
   spec:
     forProvider:
       assumeRolePolicy: |
         {
           "Version": "2012-10-17",
           "Statement": [{
             "Effect": "Allow",
             "Principal": { "Federated": "arn:aws:iam::<account-id>:oidc-provider/<oidc-issuer>" },
             "Action": "sts:AssumeRoleWithWebIdentity",
             "Condition": {
               "StringEquals": {
                 "<oidc-issuer>:sub": "system:serviceaccount:crossplane-system:provider-aws",
                 "<oidc-issuer>:aud": "sts.amazonaws.com"
               }
             }
           }]
         }
   ---
   apiVersion: iam.aws.upbound.io/v1beta1
   kind: RolePolicyAttachment
   metadata:
     name: crossplane-provider-aws
   spec:
     forProvider:
       roleRef:
         name: crossplane-provider-aws
       # Attach only what the provider needs.
       policyArn: <policy-arn>
   ```

3. **Annotate the provider's ServiceAccount with the role** and pin its name, then point each provider at the runtime config, as in Option A:

   ```yaml
   apiVersion: pkg.crossplane.io/v1beta1
   kind: DeploymentRuntimeConfig
   metadata:
     name: aws-workload-identity
   spec:
     serviceAccountTemplate:
       metadata:
         name: provider-aws
         annotations:
           eks.amazonaws.com/role-arn: arn:aws:iam::<account-id>:role/crossplane-provider-aws
   ```

4. **Update the `ProviderConfig`:**

   ```yaml
   apiVersion: aws.upbound.io/v1beta1
   kind: ProviderConfig
   metadata:
     name: default
   spec:
     credentials:
       source: IRSA
   ```

#### Clean up

Once managed resources reconcile through the role, delete the Secret that held the access key, and deactivate and delete that access key in IAM.
