# Home page demos

`go run ./hack/demos` (or `make docs-demos`) turns the recordings in this
folder into the animated SVGs that the README and the docs home page show:

| Demo | Recording | Output |
| --- | --- | --- |
| A manifest in Git | `scenes/files.txt` | `docs/images/demo-files.svg` |
| `crossplane render` piped in | `scenes/render.txt` | `docs/images/demo-render.svg` |
| A live cluster | `scenes/cluster.txt` | `docs/images/demo-cluster.svg` |
| The xscan-controller dashboard | `dashboard/*.jpg`, `dashboard/pointer.json` | `docs/images/demo-dashboard.svg` |

Commands are typed a word at a time (a long one in pieces at its
punctuation), at a person's uneven pace,
and every pause is stretched by `tempo` in `main.go` (3: a third of the
first speed, so the demos can be followed the first time). The SVGs animate
with CSS only, so they play in an `<img>` tag on GitHub and
on the docs site, and show their final frame to readers who prefer reduced
motion.

Every demo shows the same finding: a public RDS instance
(`aws/rds/Instance/no-public-access`), with the fix link to its
[best-practice page](../../docs/recommendations/aws/rds-instance.md#no-public-access).

## Scene format

A scene is the text of a real terminal session:

```text
# title: xscan files          window title
$ xscan files database.yaml   a command, typed out
[critical] ...                its output, shown at once
    publiclyAccessible: true	!
```

An output line that ends in a tab and `!` is emphasized, such as the field a
finding is about. Long lines wrap with a hanging indent.

Paste real output only. When xscan's output changes (a new rule, a reworded
message), record the scenes again rather than editing them by hand.

## Recording again

Use the files in `inputs/`. The terminal scenes need a build of `xscan`
from this repo on your `PATH`.

### files and render

```sh
cd hack/demos/inputs
xscan files database.yaml
crossplane render render/xr.yaml render/composition.yaml render/functions.yaml | xscan files -
```

`crossplane render` runs the function in Docker (or Podman, through
`DOCKER_HOST`). In the scene, the command is shown run from inside
`render/`.

### cluster and dashboard

1. Create a kind cluster and install the RDS `Instance` CRD from
   [provider-aws-rds](https://marketplace.upbound.io/providers/upbound/provider-aws-rds),
   so the cluster accepts the two databases without running the provider:

   ```sh
   kind create cluster --name xscan-demo
   kubectl apply -f <the provider's rds.aws.upbound.io_instances CRD>
   kubectl apply -f hack/demos/inputs/cluster-dbs.yaml
   ```

2. Run `xscan cluster --resource Instance` for the cluster scene.

3. Install the controller from this repo, watching only the demo namespace
   so kind's own Pods don't fill the dashboard (cluster-scoped objects are
   scanned whatever the filter):

   ```sh
   make image-controller   # then kind load the image
   helm install xscan charts/xscan-controller \
     --set image.repository=localhost/xscan-controller --set image.tag=dev \
     --set image.pullPolicy=Never --set 'namespaceRegex=^shop$'
   ```

4. Acknowledge the built-in ClusterRoles and bindings, so the dashboard shows
   an exception being used:

   ```sh
   kubectl create configmap platform-exceptions --from-file=hack/demos/inputs/exceptions.yaml
   kubectl label configmap platform-exceptions xscan.openchack.com/exceptions=true
   ```

5. Port-forward the dashboard and capture the frames with headless Chrome
   (Node 22 or newer):

   ```sh
   kubectl port-forward svc/xscan-xscan-controller 8082:8082 &
   node hack/demos/record/shots.mjs http://localhost:8082/ \
     https://xscan.openchack.com/recommendations/aws/rds-instance/#no-public-access \
     hack/demos/dashboard
   ```

   This writes the three frames and `pointer.json`, where the animated
   pointer clicks.

6. Run `make docs-demos` and look at the SVGs in a browser before you commit.

Delete the cluster afterwards with `kind delete cluster --name xscan-demo`.
