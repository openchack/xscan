package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/openchack/xscan/internal/engine"
)

// runRules is the CLI version of the MCP list_rules and explain_rule
// tools: with no ID it lists the loaded rules, with one it explains it.
// rulesOptions are rules mode's flags.
type rulesOptions struct {
	sources *ruleSources
	format  string
	filter  resourceFilter
}

func rulesFlags() (*flag.FlagSet, *rulesOptions) {
	fs := newModeFlagSet("xscan rules", modeUsage{
		synopsis:    "xscan rules [flags] [id]",
		description: "Lists the rules xscan loads, or with a rule ID explains that rule: why it matters,\nthe field it checks and how to fix a finding.",
	})
	o := &rulesOptions{sources: addRuleSourceFlags(fs)}
	fs.StringVar(&o.format, "format", "text", "output format: text or json")
	fs.Var(&o.filter, "resource", "list only the rules that check this `kind`, as Kind or Kind.group (e.g. ProviderConfig or ProviderConfig.aws.upbound.io); repeat it or separate kinds with commas")
	return fs, o
}

func runRules(args []string, stdout, stderr io.Writer) int {
	fs, opts := rulesFlags()
	ids, code, ok := parseModeFlags(fs, args, stdout, stderr)
	if !ok {
		return code
	}
	if len(ids) > 1 {
		_, _ = fmt.Fprintln(stderr, "xscan: xscan rules takes at most one rule ID")
		return 2
	}
	if len(ids) == 1 && len(opts.filter) > 0 {
		_, _ = fmt.Fprintln(stderr, "xscan: --resource filters the rule list; don't combine it with a rule ID")
		return 2
	}
	if err := checkFormat(opts.format, rulesFormats...); err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}
	rules, err := opts.sources.load()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}

	if len(ids) == 0 {
		if err := opts.filter.validate(rules); err != nil {
			_, _ = fmt.Fprintln(stderr, "xscan:", err)
			return 2
		}
		var wanted []*engine.Rule
		for _, r := range rules {
			if opts.filter.matchesRule(r) {
				wanted = append(wanted, r)
			}
		}
		out := listRules(wanted, "", "")
		if opts.format == "json" {
			return writeJSON(stdout, stderr, out)
		}
		printRuleList(stdout, out)
		return 0
	}

	rule := findRule(rules, ids[0])
	if rule == nil {
		_, _ = fmt.Fprintf(stderr, "xscan: no rule %q; run xscan rules to list them\n", ids[0])
		return 2
	}
	out := explainRule(rule)
	if opts.format == "json" {
		return writeJSON(stdout, stderr, out)
	}
	printRuleExplanation(stdout, out)
	return 0
}

func findRule(rules []*engine.Rule, id string) *engine.Rule {
	for _, r := range rules {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func writeJSON(stdout, stderr io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}
	return 0
}

func printRuleList(w io.Writer, out listRulesOutput) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ID\tSEVERITY\tTITLE")
	for _, r := range out.Rules {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", r.ID, r.Severity, r.Title)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintf(w, "\n%d rule(s). Run \"xscan rules <id>\" to explain one.\n", out.Count)
}

func printRuleExplanation(w io.Writer, r explainRuleOutput) {
	_, _ = fmt.Fprintf(w, "%s\n%s\n\n", r.ID, r.Title)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(tw, "Severity:\t%s\n", r.Severity)
	if r.Likelihood != "" {
		_, _ = fmt.Fprintf(tw, "Likelihood:\t%s\n", r.Likelihood)
	}
	if r.Category != "" {
		_, _ = fmt.Fprintf(tw, "Category:\t%s\n", r.Category)
	}
	targets := make([]string, 0, len(r.Targets))
	for _, t := range r.Targets {
		targets = append(targets, t.Kind+" ("+groupName(t.APIGroup)+")")
	}
	_, _ = fmt.Fprintf(tw, "Applies to:\t%s\n", strings.Join(targets, ", "))
	_, _ = fmt.Fprintf(tw, "Checks:\t%s\n", describeCheck(r.Check))
	_ = tw.Flush()

	if r.Description != "" {
		_, _ = fmt.Fprintf(w, "\n%s\n", r.Description)
	}
	if msg := oneLine(r.Remediation.Message); msg != "" {
		_, _ = fmt.Fprintf(w, "\nHow to fix: %s\n", msg)
	}
	for _, link := range r.Remediation.Links {
		_, _ = fmt.Fprintf(w, "  %s\n", link)
	}
	_, _ = fmt.Fprintf(w, "\nDocs:   %s\nSource: %s\n", r.DocsURL, r.SourceURL)
}

// groupName is how an API group reads in text: the core group is "".
func groupName(group string) string {
	if group == "" {
		return "core"
	}
	return group
}

// describeCheck renders a rule's check as "<path> <operator> <value>",
// the value as JSON so strings and lists read unambiguously.
func describeCheck(c ruleCheck) string {
	s := c.Path + " " + c.Operator
	if c.Value != nil {
		if data, err := json.Marshal(c.Value); err == nil {
			s += " " + string(data)
		}
	}
	return s
}
