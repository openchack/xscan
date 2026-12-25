# Rules

Rules are the "truth" xscan scans against — what counts as a security issue, and why. There's no separate policy engine or DSL: each rule is one YAML file describing what it matches, what condition makes it a violation, and how severe that is.

## Where they live

`rules/`, one file per rule, in a directory that encodes what it targets:

```
rules/
  <provider>/<kind>/<rule-id>.yaml                    # standalone provider, e.g. helm/Release/pinned-chart-version.yaml
  <family>/<provider>/<kind>/<rule-id>.yaml           # provider family, e.g. aws/s3/Bucket/no-public-acl.yaml
  kubernetes/<kind>/<rule-id>.yaml                    # native Kubernetes objects
```

A rule's ID is its path minus `rules/` and `.yaml` — e.g. `aws/s3/Bucket/no-public-acl`. Today's set spans five providers/families (`aws`, `azure`, `gcp`, `helm`, `kubernetes`) with 8 rules; `go test ./...` (`TestDefaultRulesLoad`) is the source of truth for the current list.

## How they're used

Both binaries share the same rule set, `go:embed`'d at compile time (`embed.go`) — the CLI (`xscan`) can also load an arbitrary directory instead via `--rules-dir`. Either way, every rule runs through the same `xscan.Evaluate()`: match a resource against `resourceSelectors` (apiGroup/version/kind, with optional guards), and if it matches, apply `check` (a path + operator + value) to decide whether it's a violation. A violation's `severity` × `likelihood` feeds into the overall report score.

## Where to go next

- **Adding or changing a rule**: [CONTRIBUTING.md](CONTRIBUTING.md) — setup (just Go, no cluster tooling), directory convention, a worked example, and how to test it.
- **Full schema reference**: [docs/rule-schema.md](../../rule-schema.md) — every field, every operator, exact defaults and scoring math.
