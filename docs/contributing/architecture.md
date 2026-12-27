# Architecture

A visual, diagram-based version of this document (Mermaid flowcharts + a sequence diagram) lives at [architecture diagram](architecture.html) — open it directly in a browser (it loads Mermaid from a CDN to render, so it needs internet access; everything else about the page is self-contained). This page is the text-based reference.

## Module layout

One Go module (`github.com/openchack/xscan`), two binaries, one shared engine:

```
xscan/
  embed.go                  # root package `xscan`: only the go:embed'd data below
  rules/                    # the "truth": one YAML file per rule, go:embed'd into both binaries
  schemas/                  # the rule file JSON Schema, go:embed'd for ParseRule
  web/                      # the report viewer (static HTML/JS), go:embed'd into xscan-controller
  internal/engine/          # package `engine` — the shared engine (see below)
  internal/fieldpath/       # resolves a rule's dot paths, e.g. spec.containers[*].image
  internal/secrets/         # finds values that look like credentials, for looksLikeSecret
  internal/discover/        # maps the rules' kinds to a cluster's served resources
  cmd/xscan/                # the CLI, one-shot and light
  cmd/xscan-controller/     # the Controller, in-cluster and continuous
  charts/xscan-controller/  # Helm chart for installing the Controller
  build/                    # Dockerfiles for both images
  features/                 # BDD (godog) specs for the shared engine
```

## The shared engine (`internal/engine`)

- **`rule.go`** — `Rule`/`ResourceSelector`/`Check`/`Condition` types; `LoadRule`/`LoadRules` (from any `fs.FS`, disk or embedded).
- **`resource.go`** — parses YAML into the generic `Resource` (`map[string]interface{}`) the rest of the engine operates on; `ParseResources` splits multi-document files.
- **`operator.go`** — the 8 check/guard operators (`equals`, `notEquals`, `matches`, `notMatches`, `in`, `notIn`, `exists`, `notExists`).
- **`engine.go`** — `Evaluate(rule, resource)`: matches selectors, applies `basePath`/`when` guards, runs the check, renders the remediation message; `NewReport(violations)`: OWASP-style severity × likelihood scoring.

It uses leaf packages that know nothing about rules:

- **`internal/fieldpath`** — `Resolve`: dot-path resolution with `[*]`/`[N]` array support.
- **`internal/secrets`** — `Find`: the fields that look like literal credentials, for the `looksLikeSecret` operator.

The data it works from is embedded in the root package, `embed.go`, because `go:embed` can't reach parent directories:

- **`DefaultRules()`** — the `go:embed`'d rule set both binaries ship with.
- **`RuleSchemaJSON`** — `schemas/rule.schema.json`, which `engine.ParseRule` validates rule files against.
- **`WebUIIndexHTML`** — the `go:embed`'d report viewer (`web/index.html`) `xscan-controller` serves. `cmd/xscan` never references this — it has no HTTP server to serve it from.

Neither binary depends on the other's package — `cmd/xscan` has zero Kubernetes client dependencies, and `cmd/xscan-controller` pulls in `controller-runtime` only within its own package. This keeps the CLI's image genuinely light (no k8s client libs compiled in).

**Rule, not just description: any feature-level decision shared between the two binaries lives here, once.** Rule evaluation, scoring, and exceptions/acknowledgement matching are all `internal/engine` functions that both binaries call — never two independent implementations of the same decision living separately in `cmd/xscan/main.go` and `cmd/xscan-controller/http.go`. See [the contributing overview](README.md#core-logic-lives-in-one-place) for why this is enforced rather than just a convention.

## CLI (`cmd/xscan`) — one-shot, linear

`run()` in `cmd/xscan/main.go`:

1. Parse flags and positional file/dir arguments.
2. `collectManifestFiles` — walk any directories, keep `.yaml`/`.yml` files.
3. For each file, `ParseResources` (multi-document split), then `Evaluate` every loaded rule against every resource.
4. `NewReport(violations)` — compute the score.
5. `printReport` — text or JSON to stdout.
6. `gated()` — decide the exit code from `--min-score`/`--fail-on-severity` (default: any violation fails).

Exit codes are the pipeline-facing contract: `0` clean, `1` gated failure, `2` usage/IO error. See [the CLI reference](../reference/cli.md#exit-codes).

## Controller (`cmd/xscan-controller`) — continuous, event-driven

Unlike the CLI, this doesn't run once — it's a `controller-runtime` manager that reacts to Kubernetes watch events for the lifetime of the process.

**Startup** (`main.go`):
1. Load the built-in rules (same `engine.LoadRules(xscan.DefaultRules())` as the CLI), unless `-no-builtin-rules` is set.
2. `rulePlanner.Refresh` (`planner.go`) merges them with any custom rules (`RuleStore`, `rules.go`) and hands the result to `Watcher.Apply` (`watcher.go`). That derives every (apiGroup, kind) pair any rule targets, optionally narrowed by `-apigroup-regex`, and resolves each to a concrete served version via the cluster's `RESTMapper` (`internal/discover`). A candidate whose CRD isn't installed is skipped with a log line, not a startup failure — not every rule's target kind exists in every cluster. A kind the controller may not list and watch (checked with a `SelfSubjectAccessReview`, `access.go`) is skipped and reported too: a watch without RBAC never syncs, and controller-runtime then stops the whole manager.
3. `Watcher.Apply` registers one controller per resolved GVK, all sharing the same `Reconciler` logic, the same `Store` and the same `RuleSet`, which each reconcile reads afresh.
4. If `-rules-configmap-selector` is set, register `RulesReconciler` (`rules_reconciler.go`) for rules ConfigMaps in `-rules-namespace`.
5. Start the manager: the watch loop, the `/healthz`+`/readyz` endpoints, and the report server (`/violations` JSON + `/` serving the embedded web UI) all run for as long as the process does.

**When a rules ConfigMap changes**: `RulesReconciler` parses each data key (`ruleIDFromConfigMapKey` maps `acme.Pod.x.yaml` to `acme/Pod/x`; `engine.ParseRule` validates against the schema) into the `RuleStore`, and if the ConfigMap's data actually changed, calls `rulePlanner.Refresh` again. `Watcher.Apply` then swaps in the new `RuleSet`, starts controllers for newly needed kinds on the running manager, and sends a `GenericEvent` for every cached object of the kinds already watched (each controller also watches a `source.Channel`), so every result is recomputed against the new rules. A kind no rule needs any more stays watched — controller-runtime can't remove a controller from a running manager — and its objects simply evaluate against no rules. Invalid keys, duplicate IDs (`engine.MergeRules`, first wins), unpermitted and unserved kinds become `RuleProblem`s in `RuleStatus`, served as `ruleErrors` and counted in `xscan.rules.errors`.

**Per-event** (`reconciler.go`, `Reconciler.Reconcile`):
1. `NamespaceRegex`/`NamespaceLabelSelector` filters (if configured) — the label selector costs an extra `Get` on the `Namespace` object.
2. `Get` the object as `unstructured.Unstructured` (not a typed struct) — this is what lets it plug directly into `engine.Evaluate`'s generic `Resource` type, and is what lets the `Watcher` (`watcher.go`) generalize to arbitrary CRDs without per-kind Go types.
3. `Evaluate` every loaded rule against it.
4. `OnResult` fires **unconditionally** — even with zero violations, even if the object was deleted. That's what lets `Store` (`store.go`) clear a stale entry instead of it lingering forever; a naive "only call back on violations" design would leave fixed/deleted objects stuck in the report forever, since controller-runtime reconciles the same object multiple times across its lifecycle.

**Report API + web UI** (`http.go`, `store.go`): `Store` is a `map[NamespacedName][]Violation` behind a mutex, overwritten (not appended to) on every reconcile. `GET /violations` serializes its current contents as JSON. `GET /` (and everything else, via the mux's catch-all pattern) serves the embedded `web/index.html` report viewer — same origin, same port, same server as `/violations`. That's deliberate: the viewer's default fetch is a relative path (`fetch("/violations")`), so viewing it via a port-forward or Ingress on this Service connects automatically, with no API URL to configure. `Access-Control-Allow-Origin: *` on `/violations` is what additionally lets the viewer run *standalone*, on a different origin, for frontend-only dev (`make web`) — there, the default same-origin fetch fails clearly and the page's URL-override field (stored in `localStorage`) takes over.

## Deployment (Helm)

`charts/xscan-controller/` installs the Controller: a `Deployment` (hardened security context matching the `scratch`-based image — non-root, read-only root filesystem, all capabilities dropped), a `ClusterRole`/`ClusterRoleBinding` scoped to exactly the kinds the built-in rules target, and a `Service` exposing the report port. RBAC is necessarily static and must grant the full potential set of kinds any rule could target, regardless of what `-apigroup-regex` narrows at runtime or which CRDs happen to be installed — see the comment in `templates/clusterrole.yaml`. `templates/NOTES.txt` prints the port-forward command and the URL to open, right after `helm install`/`helm upgrade`.
