package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	xscan "github.com/openchack/xscan"
)

// version is overridden at build time via -ldflags "-X main.version=...";
// see .goreleaser.yaml, which sets it to the release tag.
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flagSet := flag.NewFlagSet("xscan", flag.ContinueOnError)
	showVersion := flagSet.Bool("version", false, "print the xscan version and exit")
	format := flagSet.String("format", "text", "output format: text or json")
	minScore := flagSet.Int("min-score", -1, "minimum passing score (0-100); scan fails if below. -1 disables this gate")
	failOnSeverity := flagSet.String("fail-on-severity", "", "block if any violation is at or above this severity (critical, high, medium, low, info)")
	rulesDir := flagSet.String("rules-dir", "", "load rules from this directory instead of the built-in rule set")
	exceptionsFile := flagSet.String("exceptions", "", "path to a local exceptions/risk-acceptance YAML file (same format as a Controller exceptions ConfigMap's data value); empty disables the exceptions feature entirely")
	exceptionsAffectScore := flagSet.Bool("exceptions-affect-score", false, "if set, an acknowledged (exception-matched) violation still counts toward the score and the pass/fail gate; by default it's excluded from both but still shown in the report")
	flagSet.SetOutput(stderr)
	flagSet.Usage = func() {
		// Best-effort: nothing sensible to do if a diagnostic write to
		// stderr itself fails right before exiting non-zero anyway.
		_, _ = fmt.Fprintln(stderr, "usage: xscan [flags] <file-or-dir> [file-or-dir ...]")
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
	if len(paths) == 0 {
		flagSet.Usage()
		return 2
	}

	if *failOnSeverity != "" && !xscan.IsKnownSeverity(*failOnSeverity) {
		_, _ = fmt.Fprintf(stderr, "xscan: unknown severity %q for -fail-on-severity\n", *failOnSeverity)
		return 2
	}

	rulesFS := xscan.DefaultRules()
	if *rulesDir != "" {
		rulesFS = os.DirFS(*rulesDir)
	}

	rules, err := xscan.LoadRules(rulesFS)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}

	var exceptions []xscan.Exception
	if *exceptionsFile != "" {
		data, err := os.ReadFile(*exceptionsFile)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "xscan:", err)
			return 2
		}
		exceptions, err = xscan.ParseExceptions(string(data))
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "xscan:", err)
			return 2
		}
	}

	files, err := collectManifestFiles(paths)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}

	now := time.Now()

	var violations []xscan.Violation
	for _, path := range files {
		data, err := os.ReadFile(path) // #nosec G304 -- path is exactly what the user passed on the command line; reading an arbitrary user-specified file is this CLI's whole purpose
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "xscan:", err)
			return 2
		}

		resources, err := xscan.ParseResources(data)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "xscan: %s: %v\n", path, err)
			return 2
		}

		for _, resource := range resources {
			namespace, name := xscan.ResourceNamespaceName(resource)

			var resourceViolations []xscan.Violation
			for _, rule := range rules {
				resourceViolations = append(resourceViolations, xscan.Evaluate(rule, resource)...)
			}
			xscan.AcknowledgeViolations(resourceViolations, exceptions, namespace, name, now)
			violations = append(violations, resourceViolations...)
		}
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

// collectManifestFiles expands paths into a flat list of files, walking any
// directories and keeping only .yaml/.yml files found within them.
func collectManifestFiles(paths []string) ([]string, error) {
	var files []string
	for _, p := range paths {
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
				_, _ = fmt.Fprintf(w, "[%s] %s: %s%s\n", v.Severity, v.RuleID, v.Message, ackSuffix(v))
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
