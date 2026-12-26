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

	xscan "github.com/openchack/xscan"
)

// version is overridden at build time via -ldflags "-X main.version=...";
// see .goreleaser.yaml, which sets it to the release tag.
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "mcp" {
		return runMCP(args[1:], stdin, stdout, stderr)
	}

	flagSet := flag.NewFlagSet("xscan", flag.ContinueOnError)
	showVersion := flagSet.Bool("version", false, "print the xscan version and exit")
	format := flagSet.String("format", "text", "output format: text or json")
	minScore := flagSet.Int("min-score", -1, "minimum passing score (0-100); scan fails if below. -1 disables this gate")
	failOnSeverity := flagSet.String("fail-on-severity", "", "block if any violation is at or above this severity (critical, high, medium, low, info)")
	rulesDir := flagSet.String("rules-dir", "", "load rules from this directory instead of the built-in rule set")
	exceptionsFile := flagSet.String("exceptions", "", "path to a local exceptions/risk-acceptance YAML file (same format as a Controller exceptions ConfigMap's data value); empty disables the exceptions feature entirely")
	exceptionsAffectScore := flagSet.Bool("exceptions-affect-score", false, "if set, an acknowledged (exception-matched) violation still counts toward the score and the pass/fail gate; by default it's excluded from both but still shown in the report")
	cluster := flagSet.Bool("cluster", false, "scan live objects in the current kubeconfig context instead of files: every kind a loaded rule selects, across all namespaces")
	namespace := flagSet.String("namespace", "", "with -cluster, scan only this namespace (cluster-scoped kinds are skipped)")
	kubeContext := flagSet.String("context", "", "with -cluster, the kubeconfig context to use instead of the current one")
	flagSet.SetOutput(stderr)
	flagSet.Usage = func() {
		// Best-effort: nothing sensible to do if a diagnostic write to
		// stderr itself fails right before exiting non-zero anyway.
		_, _ = fmt.Fprintln(stderr, "usage: xscan [flags] <file-or-dir> [file-or-dir ...]\n       xscan [flags] -cluster [-namespace ns] [-context name]\n       xscan mcp [-rules-dir dir] [-exceptions file]\n\nUse - to read manifests from stdin, e.g. crossplane render ... | xscan -")
		flagSet.PrintDefaults()
	}
	if err := flagSet.Parse(args); err != nil {
		return 2
	}

	if *showVersion {
		_, _ = fmt.Fprintln(stdout, "xscan", version)
		return 0
	}

	paths := flagSet.Args()
	switch {
	case *cluster && len(paths) > 0:
		_, _ = fmt.Fprintln(stderr, "xscan: --cluster scans the cluster; don't pass paths too")
		return 2
	case !*cluster && (*namespace != "" || *kubeContext != ""):
		_, _ = fmt.Fprintln(stderr, "xscan: --namespace and --context only apply with --cluster")
		return 2
	case !*cluster && len(paths) == 0:
		flagSet.Usage()
		return 2
	}

	if *failOnSeverity != "" && !xscan.IsKnownSeverity(*failOnSeverity) {
		_, _ = fmt.Fprintf(stderr, "xscan: unknown severity %q for -fail-on-severity\n", *failOnSeverity)
		return 2
	}

	rules, exceptions, err := loadRulesAndExceptions(*rulesDir, *exceptionsFile)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}

	var resources []xscan.Resource
	if *cluster {
		resources, err = clusterResources(rules, *kubeContext, *namespace)
	} else {
		resources, err = fileResources(paths, stdin)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}

	now := time.Now()

	var violations []xscan.Violation
	for _, resource := range resources {
		violations = append(violations, evaluateResource(rules, resource, exceptions, now)...)
	}

	scoringViolations := xscan.ScoringViolations(violations, *exceptionsAffectScore)
	report := xscan.Report{Violations: violations, Score: xscan.NewReport(scoringViolations).Score}
	if report.Violations == nil {
		report.Violations = []xscan.Violation{}
	}
	if err := printReport(stdout, report, *format); err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}

	if gated(report.Score, scoringViolations, *minScore, *failOnSeverity) {
		return 1
	}
	return 0
}

// loadRulesAndExceptions loads the built-in rules, or those in rulesDir,
// and the exceptions in exceptionsFile (none if it's empty).
func loadRulesAndExceptions(rulesDir, exceptionsFile string) ([]*xscan.Rule, []xscan.Exception, error) {
	rulesFS := xscan.DefaultRules()
	if rulesDir != "" {
		rulesFS = os.DirFS(rulesDir)
	}
	rules, err := xscan.LoadRules(rulesFS)
	if err != nil {
		return nil, nil, err
	}

	if exceptionsFile == "" {
		return rules, nil, nil
	}
	data, err := os.ReadFile(exceptionsFile) // #nosec G304 -- the user's own -exceptions path
	if err != nil {
		return nil, nil, err
	}
	exceptions, err := xscan.ParseExceptions(string(data))
	if err != nil {
		return nil, nil, err
	}
	return rules, exceptions, nil
}

// evaluateResource runs every rule against resource and marks the
// violations an exception accepts. The CLI and the MCP tools both use it,
// so they always agree on a resource's findings.
func evaluateResource(rules []*xscan.Rule, resource xscan.Resource, exceptions []xscan.Exception, now time.Time) []xscan.Violation {
	namespace, name := xscan.ResourceNamespaceName(resource)
	var violations []xscan.Violation
	for _, rule := range rules {
		violations = append(violations, xscan.Evaluate(rule, resource)...)
	}
	xscan.AcknowledgeViolations(violations, exceptions, namespace, name, now)
	ref := xscan.ResourceRefOf(resource)
	for i := range violations {
		violations[i].Resource = &ref
	}
	return violations
}

// fileResources reads and parses every manifest under paths (stdinPath
// meaning stdin).
func fileResources(paths []string, stdin io.Reader) ([]xscan.Resource, error) {
	files, err := collectManifestFiles(paths)
	if err != nil {
		return nil, err
	}

	var resources []xscan.Resource
	for _, path := range files {
		data, err := readManifest(path, stdin)
		if err != nil {
			return nil, err
		}
		parsed, err := xscan.ParseResources(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		resources = append(resources, parsed...)
	}
	return resources, nil
}

// clusterResources lists the live objects -cluster scans, from kubeContext
// (or the current context). Ctrl-C cancels in-flight requests.
func clusterResources(rules []*xscan.Rule, kubeContext, namespace string) ([]xscan.Resource, error) {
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
// xscan.ScoringViolations; an acknowledged violation is excluded unless
// -exceptions-affect-score is set). With neither gate flag set, any
// countable violation fails the scan; otherwise only the configured
// gate(s) apply.
func gated(score int, countable []xscan.Violation, minScore int, failOnSeverity string) bool {
	if minScore < 0 && failOnSeverity == "" {
		return len(countable) > 0
	}

	if minScore >= 0 && score < minScore {
		return true
	}
	if failOnSeverity != "" {
		for _, v := range countable {
			if xscan.SeverityMeetsThreshold(v.Severity, failOnSeverity) {
				return true
			}
		}
	}
	return false
}

// stdinPath is the path argument that means "read manifests from stdin",
// following the usual Unix convention (crossplane render ... | xscan -).
const stdinPath = "-"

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
// directories and keeping only .yaml/.yml files found within them. stdinPath
// is passed through as-is (at most once) for readManifest to handle.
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

func printReport(w io.Writer, report xscan.Report, format string) error {
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	case "text":
		if len(report.Violations) == 0 {
			_, _ = fmt.Fprintln(w, "xscan: no issues found")
		} else {
			for _, v := range report.Violations {
				_, _ = fmt.Fprintf(w, "[%s] %s%s: %s%s\n", v.Severity, v.RuleID, resourceSuffix(v), v.Message, ackSuffix(v))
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
		return fmt.Errorf("unknown format %q (want text or json)", format)
	}
}

// resourceSuffix is the text-format marker for which resource a violation
// is about, e.g. " (Pod shop/web)". Empty if the violation has none.
func resourceSuffix(v xscan.Violation) string {
	if v.Resource == nil {
		return ""
	}
	return " (" + v.Resource.String() + ")"
}

// ackSuffix is the text-format marker for a violation an exception matched,
// e.g. " (acknowledged: Accepted by platform team. https://wiki/RA-1)", so a
// human reading CI logs can tell it apart from one that's actually failing
// the run. Empty for an unacknowledged violation.
func ackSuffix(v xscan.Violation) string {
	if !v.Acknowledged {
		return ""
	}
	detail := strings.TrimSpace(v.AckReason + " " + v.AckLink)
	if detail == "" {
		return " (acknowledged)"
	}
	return " (acknowledged: " + detail + ")"
}
