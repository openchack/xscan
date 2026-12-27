package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/openchack/xscan/internal/engine"
)

// version is overridden at build time via -ldflags "-X main.version=...";
// see .goreleaser.yaml, which sets it to the release tag.
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// modesHelp is what "xscan help" prints.
const modesHelp = `xscan is a security scanner for Crossplane. It finds misconfigurations in
Crossplane and Kubernetes resources: in CI, rendered compositions and live clusters.

Usage:
  xscan files   [flags] <path|->...   scan manifests on disk, or from stdin with -
  xscan cluster [flags]               scan live objects in a cluster
  xscan mcp     [flags]               serve the checks to AI assistants over MCP
  xscan rules   [flags] [id]          list the rules, or explain one
  xscan completion bash|zsh|fish      print a shell completion script
  xscan version                       print the version

Run "xscan <mode> -h" to see a mode's flags.
Docs: https://xscan.openchack.com/reference/cli/
`

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, modesHelp)
		return 2
	}
	switch args[0] {
	case "files":
		return runFiles(args[1:], stdin, stdout, stderr)
	case "cluster":
		return runCluster(args[1:], stdout, stderr)
	case "mcp":
		return runMCP(args[1:], stdin, stdout, stderr)
	case "rules":
		return runRules(args[1:], stdout, stderr)
	case "completion":
		return runCompletion(args[1:], stdout, stderr)
	case completeCommand:
		return runComplete(args[1:], stdout)
	case "help", "-h", "-help", "--help":
		_, _ = fmt.Fprint(stdout, modesHelp)
		return 0
	case "version", "-version", "--version":
		_, _ = fmt.Fprintln(stdout, "xscan", version)
		return 0
	}
	return runLegacy(args, stdin, stdout, stderr)
}

// runLegacy keeps the forms from before modes working, with a notice of
// what to run instead: bare "xscan <paths>" is files mode, and
// "xscan --cluster ..." is cluster mode.
func runLegacy(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	rest, cluster := stripClusterFlag(args)
	if cluster {
		deprecated(stderr, "cluster", rest, "--cluster")
		return runCluster(rest, stdout, stderr)
	}
	if looksLikeMode(args[0]) {
		_, _ = fmt.Fprintf(stderr, "xscan: unknown mode %q; run xscan help to list the modes\n", args[0])
		return 2
	}
	deprecated(stderr, "files", args, "running xscan without a mode")
	return runFiles(args, stdin, stdout, stderr)
}

// stripClusterFlag removes the old --cluster flag from args, reporting
// whether it was set. Everything after "--" is left alone.
func stripClusterFlag(args []string) (rest []string, cluster bool) {
	for i, arg := range args {
		switch arg {
		case "--":
			return append(rest, args[i:]...), cluster
		case "-cluster", "--cluster", "-cluster=true", "--cluster=true":
			cluster = true
		case "-cluster=false", "--cluster=false":
		default:
			rest = append(rest, arg)
		}
	}
	return rest, cluster
}

// looksLikeMode reports whether arg is more likely a mistyped mode than a
// path: a bare word that isn't a flag and names nothing on disk.
func looksLikeMode(arg string) bool {
	if strings.HasPrefix(arg, "-") || strings.ContainsAny(arg, `/.\`) {
		return false
	}
	_, err := os.Stat(arg) // #nosec G703 -- arg is a command-line argument; only checks whether the user named an existing path
	return err != nil
}

// deprecated prints the notice for an old form: what to run instead.
func deprecated(stderr io.Writer, mode string, args []string, old string) {
	replacement := strings.TrimSpace("xscan " + mode + " " + strings.Join(args, " "))
	_, _ = fmt.Fprintf(stderr, "xscan: deprecated: %s will be removed in a later release; run \"%s\" instead\n", old, replacement)
}

func filesFlags() (*flag.FlagSet, *scanOptions) {
	fs := newModeFlagSet("xscan files", modeUsage{
		synopsis:    "xscan files [flags] <path|->...",
		description: "Scans manifest files and directories (recursively, .yaml and .yml). Use - to read\nmanifests from stdin, e.g. crossplane render ... | xscan files -",
	})
	o := addScanFlags(fs)
	fs.BoolVar(&o.graph, "graph", false, "also check references between the resources scanned together, such as a Pod's ServiceAccount or an Ingress's Service")
	return fs, o
}

func runFiles(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs, opts := filesFlags()
	paths, code, ok := parseModeFlags(fs, args, stdout, stderr)
	if !ok {
		return code
	}
	if len(paths) == 0 {
		_, _ = fmt.Fprintln(stderr, "xscan: no paths given; use - to read from stdin")
		return 2
	}
	return opts.scan(stdout, stderr, func([]*engine.Rule) ([]engine.Resource, []*engine.Location, error) {
		return fileResources(paths, stdin)
	})
}

// clusterOptions are cluster mode's flags: the scan flags, plus where to
// connect.
type clusterOptions struct {
	*scanOptions
	namespace, kubeContext string
}

func clusterFlags() (*flag.FlagSet, *clusterOptions) {
	fs := newModeFlagSet("xscan cluster", modeUsage{
		synopsis:    "xscan cluster [flags]",
		description: "Scans live objects in a cluster, from your kubeconfig: every kind a loaded rule\nchecks, across all namespaces. It only reads.",
	})
	o := &clusterOptions{scanOptions: addScanFlags(fs)}
	fs.StringVar(&o.namespace, "namespace", "", "scan only this namespace (cluster-scoped kinds are then skipped)")
	fs.StringVar(&o.kubeContext, "context", "", "the kubeconfig context to use instead of the current one")
	return fs, o
}

func runCluster(args []string, stdout, stderr io.Writer) int {
	fs, opts := clusterFlags()
	positional, code, ok := parseModeFlags(fs, args, stdout, stderr)
	if !ok {
		return code
	}
	if len(positional) > 0 {
		_, _ = fmt.Fprintln(stderr, "xscan: xscan cluster takes no paths; use xscan files to scan manifests")
		return 2
	}
	return opts.scan(stdout, stderr, func(rules []*engine.Rule) ([]engine.Resource, []*engine.Location, error) {
		resources, err := clusterResources(rules, opts.kubeContext, opts.namespace)
		return resources, nil, err
	})
}

// scan is the part of files and cluster mode after the flags: load the
// rules and exceptions, get the resources of the wanted kinds, report and
// gate. resourcesFor also returns where each resource was read from, or
// nil locations when that isn't a file.
func (o *scanOptions) scan(stdout, stderr io.Writer, resourcesFor func([]*engine.Rule) ([]engine.Resource, []*engine.Location, error)) int {
	if err := o.validate(); err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}
	rules, err := o.rules.load()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}
	if err := o.resources.validate(rules); err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}
	exceptions, err := loadExceptions(o.exceptionsFile)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}
	// resourcesFor gets only the rules' selectors for the wanted kinds, so
	// cluster mode lists nothing else; every rule still evaluates them.
	resources, locations, err := resourcesFor(o.resources.narrow(rules))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}

	now := time.Now()
	opts := engine.EvalOptions{CheckStatus: o.checkStatus}
	if o.graph {
		// Every resource read is in the graph, whatever --resource keeps.
		opts.Graph = engine.NewGraph(resources)
	}
	var violations []engine.Violation
	for i, resource := range resources {
		if !o.resources.keeps(resource) {
			continue
		}
		found := evaluateResource(rules, resource, exceptions, now, opts)
		if locations != nil {
			for j := range found {
				found[j].Location = locations[i]
			}
		}
		violations = append(violations, found...)
	}

	scoringViolations := engine.ScoringViolations(violations, o.exceptionsAffectScore)
	report := engine.Report{Violations: violations, Score: engine.NewReport(scoringViolations).Score}
	if report.Violations == nil {
		report.Violations = []engine.Violation{}
	}
	if err := printReport(stdout, report, rules, o.format); err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}

	if gated(report.Score, scoringViolations, o.minScore, o.failOnSeverity) {
		return 1
	}
	return 0
}

// evaluateResource runs every rule against resource and marks the
// violations an exception accepts. The CLI and the MCP tools both use it,
// so they always agree on a resource's findings.
func evaluateResource(rules []*engine.Rule, resource engine.Resource, exceptions []engine.Exception, now time.Time, opts engine.EvalOptions) []engine.Violation {
	namespace, name := engine.ResourceNamespaceName(resource)
	var violations []engine.Violation
	for _, rule := range rules {
		violations = append(violations, engine.EvaluateWith(rule, resource, opts)...)
	}
	engine.AcknowledgeViolations(violations, exceptions, namespace, name, now)
	ref := engine.ResourceRefOf(resource)
	for i := range violations {
		violations[i].Resource = &ref
	}
	return violations
}

// fileResources reads and parses every manifest under paths (stdinPath
// meaning stdin), and returns where each resource starts: nil for one read
// from stdin.
func fileResources(paths []string, stdin io.Reader) ([]engine.Resource, []*engine.Location, error) {
	files, err := collectManifestFiles(paths)
	if err != nil {
		return nil, nil, err
	}

	var resources []engine.Resource
	var locations []*engine.Location
	for _, path := range files {
		if path != stdinPath && isKustomizationFile(path) {
			data, err := buildKustomization(filepath.Dir(path))
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", filepath.Dir(path), err)
			}
			parsed, err := engine.ParseResources(data)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", filepath.Dir(path), err)
			}
			resources = append(resources, parsed...)
			// Rendered output has no lines of its own to point at.
			for range parsed {
				locations = append(locations, &engine.Location{File: path})
			}
			continue
		}
		data, err := readManifest(path, stdin)
		if err != nil {
			return nil, nil, err
		}
		parsed, lines, err := engine.ParseResourcesWithLines(data)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", sourceName(path), err)
		}
		resources = append(resources, parsed...)
		for _, line := range lines {
			var loc *engine.Location
			if path != stdinPath {
				loc = &engine.Location{File: path, Line: line}
			}
			locations = append(locations, loc)
		}
	}
	return resources, locations, nil
}

// clusterResources lists the live objects cluster mode scans, from kubeContext
// (or the current context). Ctrl-C cancels in-flight requests.
func clusterResources(rules []*engine.Rule, kubeContext, namespace string) ([]engine.Resource, error) {
	mapper, client, err := newClusterClient(kubeContext)
	if err != nil {
		return nil, err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return listClusterResources(ctx, mapper, client, rules, namespace)
}

// gated reports whether the scan should fail the pipeline, based on score
// (already computed from countable) and countable — the subset of
// violations that count toward scoring/gating (see
// engine.ScoringViolations; an acknowledged violation is excluded unless
// -exceptions-affect-score is set). With neither gate flag set, any
// countable violation fails the scan; otherwise only the configured
// gate(s) apply.
func gated(score int, countable []engine.Violation, minScore int, failOnSeverity string) bool {
	if minScore < 0 && failOnSeverity == "" {
		return len(countable) > 0
	}

	if minScore >= 0 && score < minScore {
		return true
	}
	if failOnSeverity != "" {
		for _, v := range countable {
			if engine.SeverityMeetsThreshold(v.Severity, failOnSeverity) {
				return true
			}
		}
	}
	return false
}

// stdinPath is the path argument that means "read manifests from stdin",
// following the usual Unix convention (crossplane render ... | xscan files -).
const stdinPath = "-"

// sourceName is how messages name path: stdin is "<stdin>", not "-".
func sourceName(path string) string {
	if path == stdinPath {
		return "<stdin>"
	}
	return path
}

// readManifest returns the contents of path, or all of stdin for stdinPath.
// Empty stdin is an error rather than a clean scan: it almost always means
// the command feeding the pipe failed (and without `set -o pipefail` the
// shell wouldn't notice), so passing would hide a broken pipeline.
func readManifest(path string, stdin io.Reader) ([]byte, error) {
	if path != stdinPath {
		return os.ReadFile(path) // #nosec G304 -- path is exactly what the user passed on the command line; reading an arbitrary user-specified file is this CLI's whole purpose
	}
	data, err := io.ReadAll(stdin)
	if err != nil {
		return nil, fmt.Errorf("reading stdin: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("no input on stdin (did the command piping into xscan fail?)")
	}
	return data, nil
}

// collectManifestFiles expands paths into a flat list of files, walking any
// directories and keeping only .yaml/.yml files found within them. A
// directory with a kustomization file is listed as that file, and its
// other files are left to the build. stdinPath is passed through as-is (at
// most once) for readManifest to handle.
func collectManifestFiles(paths []string) ([]string, error) {
	var files []string
	stdinSeen := false
	for _, p := range paths {
		if p == stdinPath {
			if stdinSeen {
				return nil, errors.New("stdin (-) given more than once")
			}
			stdinSeen = true
			files = append(files, p)
			continue
		}

		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}

		if !info.IsDir() {
			files = append(files, p)
			continue
		}

		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if k := kustomizationIn(path); k != "" {
					files = append(files, k)
					return filepath.SkipDir
				}
				return nil
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".yaml", ".yml":
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

func printReport(w io.Writer, report engine.Report, rules []*engine.Rule, format string) error {
	switch format {
	case "sarif":
		return writeSARIF(w, report, rules)
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	case "text":
		if len(report.Violations) == 0 {
			_, _ = fmt.Fprintln(w, "xscan: no issues found")
		} else {
			for _, v := range report.Violations {
				_, _ = fmt.Fprintln(w, v.Summary()+ackSuffix(v))
				// The first link is the rule's best-practice page, by
				// convention; JSON output lists them all.
				if len(v.Links) > 0 {
					_, _ = fmt.Fprintln(w, "  fix: "+v.Links[0])
				}
			}
		}
		acked := 0
		for _, v := range report.Violations {
			if v.Acknowledged {
				acked++
			}
		}
		if acked > 0 {
			_, _ = fmt.Fprintf(w, "\nscore: %d/100 (%d violation(s), %d acknowledged)\n", report.Score, len(report.Violations), acked)
		} else {
			_, _ = fmt.Fprintf(w, "\nscore: %d/100 (%d violation(s))\n", report.Score, len(report.Violations))
		}
		return nil
	default:
		return fmt.Errorf("unknown format %q (want text, json or sarif)", format)
	}
}

// ackSuffix is the text-format marker for a violation an exception matched,
// e.g. " (acknowledged: Accepted by platform team. https://wiki/RA-1)", so a
// human reading CI logs can tell it apart from one that's actually failing
// the run. Empty for an unacknowledged violation.
func ackSuffix(v engine.Violation) string {
	if !v.Acknowledged {
		return ""
	}
	detail := strings.TrimSpace(v.AckReason + " " + v.AckLink)
	if detail == "" {
		return " (acknowledged)"
	}
	return " (acknowledged: " + detail + ")"
}
