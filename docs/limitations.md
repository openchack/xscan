# Known limitations

xscan is in early alpha. Read this page before relying on it: these are the things it doesn't do yet, or doesn't do by design.

## What xscan can check

- **Relationships between resources are checked only in files mode.** With `xscan files --graph`, rules can check that what a manifest refers to is among the resources scanned with it: a Pod's ServiceAccount, an Ingress's Service, a Service's Pods. Only what was scanned counts, so a namespace's implicit `default` ServiceAccount is missing unless its manifest is there. `xscan cluster` and the controller don't run these rules yet, and Crossplane references (such as `bucketRef`) aren't checked yet.
- **Each rule checks one condition.** A rule can't say "this field is missing *or* set to the wrong value". Where a provider has an insecure default when a field is omitted, the rule may catch only one of the two cases.
- **No numeric comparisons.** Rules like "at least 3 replicas" or "TLS 1.2 or newer, as a number" can't be expressed directly.
- **Pod rules don't look inside workload templates yet.** Pod rules check standalone `Pod` manifests and Pods wrapped in a provider-kubernetes `Object`. They don't yet check the Pod template inside a `Deployment`, `StatefulSet`, `DaemonSet`, `Job` or `CronJob`, which is how most Pods are actually created. In a cluster, the controller sees the Pods those workloads create, so this mainly affects CLI scans.
- **Terraform and OpenTofu are out of scope.** xscan checks Kubernetes-style YAML. It doesn't read HCL, including the Crossplane Terraform and OpenTofu providers.
- **Provider coverage.** Rules cover Kubernetes, Helm, the AWS, Azure and GCP provider families, and Vault. There are no rules yet for `provider-azapi`, `provider-azuread`, `provider-databricks`, `provider-family-oci` or `provider-upbound`. See the [rule catalog](https://xscan.openchack.com/reference/rules/) for exactly what's covered.

## CLI

- **Plain YAML and local Kustomize only.** xscan builds a directory's local kustomization itself, but doesn't render Helm charts, Crossplane Compositions or Kustomize overlays with remote bases. Render them first and pipe the output in, for example `helm template ... | xscan files -`, `crossplane render ... | xscan files -` or `kustomize build ... | xscan files -`.
- **No URLs or OCI bundles.** The CLI reads files, directories, standard input, or (with `xscan cluster`) live objects. For continuous monitoring of a cluster, use the controller.
- **`xscan cluster` scans one point in time.** It lists objects once and doesn't watch for changes. It also doesn't read exception ConfigMaps from the cluster; pass `--exceptions` with a local file.
- **Files are scanned one at a time.** This is fine for a repository of manifests, but slower for very large trees.

## Controller

- **Run one replica.** There's no leader election, and each replica keeps its own report in memory. Two replicas behind one Service give inconsistent results.
- **Reports, never blocks.** The controller tells you about insecure resources after they exist. It isn't an admission webhook and can't reject them. Pair it with a `ValidatingAdmissionPolicy` or admission controller if you need enforcement.
- **No history.** A finding that's fixed disappears from the report. Export metrics if you need trends.
- **New CRDs need a restart.** The controller decides what to watch at startup, and again whenever a rules ConfigMap changes. After installing a new Crossplane provider, restart the controller so it watches the new resource kinds.
- **A kind stays watched until a restart.** If you delete the last custom rule for a kind, the controller clears that rule's findings but keeps watching the kind until it restarts.
- **No authentication on the dashboard or API.** Anyone who can reach the Service can read every finding. Keep it inside the cluster network, or put an authenticating proxy in front.
- **Custom rules must live in the controller's namespace.** Whoever can write ConfigMaps there decides what is checked.
- **Exceptions must live in the controller's namespace.** Teams need write access to that namespace to add exceptions there.
- **Metrics are sent without TLS.** Use a collector on the same trusted network.

## Helm chart

- **No Ingress.** The chart creates only an internal `ClusterIP` Service. Use `kubectl port-forward`, or add your own Ingress or Gateway (with authentication).

## Dashboard

- **No pagination.** The page downloads the full report every 10 seconds and filters it in the browser. This is fine for normal clusters, but it gets slow with very large numbers of findings.
