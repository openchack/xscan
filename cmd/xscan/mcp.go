package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	xscan "github.com/openchack/xscan"
)

// mcpInstructions tells a connected AI assistant what xscan is for and when
// to reach for it.
const mcpInstructions = `xscan finds security misconfigurations in Crossplane managed resources (AWS, Azure, GCP), provider credentials, Helm releases, Vault mounts and Kubernetes objects (Pods, RBAC, Services, Ingresses).

Use scan_manifests on Crossplane or Kubernetes YAML you write, edit or review, before suggesting it is done, and fix what it reports. Use explain_rule to see exactly which field a finding is about and how to fix it. Use list_rules to see what xscan checks for a provider or kind. Use scan_cluster to audit what is already running in the user's current kubectl context; it only reads.`

// resourceRef identifies the object a finding is about.
type resourceRef struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace,omitempty"`
	Name       string `json:"name"`
}

// finding is one violation as the MCP tools report it: the CLI's
// violation plus which resource it's about and where to read about the fix.
type finding struct {
	RuleID       string      `json:"ruleId"`
	Severity     string      `json:"severity"`
	Likelihood   string      `json:"likelihood"`
	Message      string      `json:"message"`
	Resource     resourceRef `json:"resource"`
	Links        []string    `json:"links,omitempty" jsonschema:"remediation docs for this rule"`
	Acknowledged bool        `json:"acknowledged,omitempty" jsonschema:"an exception accepted this finding; it doesn't count toward the score"`
	AckReason    string      `json:"ackReason,omitempty"`
}

type scanOutput struct {
	Findings         []finding `json:"findings"`
	Score            int       `json:"score" jsonschema:"0 to 100; 100 means no counted findings"`
	ResourcesScanned int       `json:"resourcesScanned"`
}

type scanManifestsInput struct {
	YAML string `json:"yaml" jsonschema:"one or more Kubernetes or Crossplane manifests as YAML, documents separated by ---"`
}

type scanClusterInput struct {
	Namespace string `json:"namespace,omitempty" jsonschema:"scan only this namespace (cluster-scoped kinds are then skipped); empty scans all namespaces"`
	Context   string `json:"context,omitempty" jsonschema:"kubeconfig context to use; empty uses the current context"`
}

type ruleTarget struct {
	APIGroup string `json:"apiGroup"`
	Kind     string `json:"kind"`
}

type ruleSummary struct {
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	Severity string       `json:"severity"`
	Category string       `json:"category,omitempty"`
	Targets  []ruleTarget `json:"targets"`
}

type listRulesInput struct {
	Provider string `json:"provider,omitempty" jsonschema:"only rules under this provider, the first part of the rule ID: aws, azure, gcp, kubernetes, helm or vault"`
	Kind     string `json:"kind,omitempty" jsonschema:"only rules that check this kind, e.g. Bucket or Pod (case-insensitive)"`
}

type listRulesOutput struct {
	Rules []ruleSummary `json:"rules"`
	Count int           `json:"count"`
}

type explainRuleInput struct {
	ID string `json:"id" jsonschema:"rule ID, e.g. aws/s3/Bucket/no-public-acl, as returned in findings or by list_rules"`
}

type ruleCheck struct {
	Path     string `json:"path" jsonschema:"the field checked, as a dotted path"`
	Operator string `json:"operator"`
	Value    any    `json:"value,omitempty"`
}

type ruleRemediation struct {
	Message string   `json:"message"`
	Links   []string `json:"links,omitempty"`
}

type explainRuleOutput struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Severity    string          `json:"severity"`
	Likelihood  string          `json:"likelihood,omitempty"`
	Category    string          `json:"category,omitempty"`
	Targets     []ruleTarget    `json:"targets"`
	Check       ruleCheck       `json:"check" jsonschema:"the condition that, when it matches, is a finding"`
	Remediation ruleRemediation `json:"remediation"`
	SourceURL   string          `json:"sourceUrl"`
}

// runMCP serves the MCP tools over stdio until the client disconnects.
func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flagSet := flag.NewFlagSet("xscan mcp", flag.ContinueOnError)
	rulesDir := flagSet.String("rules-dir", "", "load rules from this directory instead of the built-in rule set")
	exceptionsFile := flagSet.String("exceptions", "", "path to a local exceptions file; matching findings are reported as acknowledged")
	flagSet.SetOutput(stderr)
	flagSet.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "usage: xscan mcp [-rules-dir dir] [-exceptions file]\n\nServes xscan's tools to an AI assistant over the Model Context Protocol (stdio).")
		flagSet.PrintDefaults()
	}
	if err := flagSet.Parse(args); err != nil {
		return 2
	}

	rules, exceptions, err := loadRulesAndExceptions(*rulesDir, *exceptionsFile)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "xscan:", err)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	transport := &mcp.IOTransport{Reader: io.NopCloser(stdin), Writer: nopWriteCloser{stdout}}
	if err := newMCPServer(rules, exceptions).Run(ctx, transport); err != nil && !isClosedConnection(err) && ctx.Err() == nil {
		_, _ = fmt.Fprintln(stderr, "xscan mcp:", err)
		return 1
	}
	return 0
}

// isClosedConnection reports whether err just means the client went away,
// which is how every stdio session ends.
func isClosedConnection(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, mcp.ErrConnectionClosed)
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// newMCPServer builds the xscan MCP server with its four read-only tools.
func newMCPServer(rules []*xscan.Rule, exceptions []xscan.Exception) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:       "xscan",
		Title:      "xscan",
		Version:    version,
		WebsiteURL: "https://xscan.openchack.com",
	}, &mcp.ServerOptions{Instructions: mcpInstructions})

	byID := make(map[string]*xscan.Rule, len(rules))
	for _, r := range rules {
		byID[r.ID] = r
	}
	scan := func(resources []xscan.Resource) scanOutput {
		return scanForMCP(rules, byID, exceptions, resources, time.Now())
	}
	closedWorld := false

	mcp.AddTool(server, &mcp.Tool{
		Name:        "scan_manifests",
		Title:       "Scan manifests",
		Description: "Scan Kubernetes or Crossplane YAML for security misconfigurations. Returns each finding with the resource it's about, its severity, what's wrong and links to the fix, plus a 0-100 score.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closedWorld},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in scanManifestsInput) (*mcp.CallToolResult, scanOutput, error) {
		resources, err := xscan.ParseResources([]byte(in.YAML))
		if err != nil {
			return nil, scanOutput{}, err
		}
		if len(resources) == 0 {
			// Empty input must not look like a clean scan.
			return nil, scanOutput{}, errors.New("no Kubernetes resources found in yaml")
		}
		return nil, scan(resources), nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "scan_cluster",
		Title:       "Scan the current cluster",
		Description: "Scan live objects in the user's kubectl context for security misconfigurations: every kind an xscan rule checks, across all namespaces or one. Read-only: it only lists objects.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in scanClusterInput) (*mcp.CallToolResult, scanOutput, error) {
		mapper, client, err := newClusterClient(in.Context)
		if err != nil {
			return nil, scanOutput{}, err
		}
		resources, err := listClusterResources(ctx, mapper, client, rules, in.Namespace)
		if err != nil {
			return nil, scanOutput{}, err
		}
		return nil, scan(resources), nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_rules",
		Title:       "List rules",
		Description: "List xscan's security rules, optionally only those for a provider (aws, azure, gcp, kubernetes, helm, vault) or a kind (e.g. Bucket, Pod).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closedWorld},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in listRulesInput) (*mcp.CallToolResult, listRulesOutput, error) {
		out := listRulesOutput{Rules: []ruleSummary{}}
		for _, r := range rules {
			if in.Provider != "" && !strings.HasPrefix(r.ID, strings.ToLower(in.Provider)+"/") {
				continue
			}
			targets := ruleTargets(r)
			if in.Kind != "" && !targetsKind(targets, in.Kind) {
				continue
			}
			out.Rules = append(out.Rules, ruleSummary{ID: r.ID, Title: oneLine(r.Title), Severity: r.Severity, Category: r.Category, Targets: targets})
		}
		sort.Slice(out.Rules, func(i, j int) bool { return out.Rules[i].ID < out.Rules[j].ID })
		out.Count = len(out.Rules)
		return nil, out, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "explain_rule",
		Title:       "Explain a rule",
		Description: "Explain one xscan rule: why it matters, the exact field and condition it checks, and how to fix a finding.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closedWorld},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in explainRuleInput) (*mcp.CallToolResult, explainRuleOutput, error) {
		r, ok := byID[in.ID]
		if !ok {
			return nil, explainRuleOutput{}, fmt.Errorf("no rule %q; call list_rules for the available IDs", in.ID)
		}
		return nil, explainRuleOutput{
			ID:          r.ID,
			Title:       oneLine(r.Title),
			Description: oneLine(r.Description),
			Severity:    r.Severity,
			Likelihood:  r.Likelihood,
			Category:    r.Category,
			Targets:     ruleTargets(r),
			Check:       ruleCheck{Path: r.Check.Path, Operator: r.Check.Operator, Value: r.Check.Value},
			Remediation: ruleRemediation{Message: r.Remediation.Message, Links: r.Remediation.Links},
			SourceURL:   ruleSourceURL(r.ID),
		}, nil
	})

	return server
}

// scanForMCP evaluates resources the same way the CLI does, keeping track
// of which resource each finding came from.
func scanForMCP(rules []*xscan.Rule, byID map[string]*xscan.Rule, exceptions []xscan.Exception, resources []xscan.Resource, now time.Time) scanOutput {
	out := scanOutput{Findings: []finding{}, ResourcesScanned: len(resources)}
	var all []xscan.Violation
	for _, resource := range resources {
		ref := resourceRefOf(resource)
		violations := evaluateResource(rules, resource, exceptions, now)
		all = append(all, violations...)
		for _, v := range violations {
			f := finding{
				RuleID: v.RuleID, Severity: v.Severity, Likelihood: v.Likelihood, Message: v.Message,
				Resource: ref, Acknowledged: v.Acknowledged, AckReason: v.AckReason,
			}
			if r, ok := byID[v.RuleID]; ok {
				f.Links = r.Remediation.Links
			}
			out.Findings = append(out.Findings, f)
		}
	}
	out.Score = xscan.NewReport(xscan.ScoringViolations(all, false)).Score
	return out
}

func resourceRefOf(resource xscan.Resource) resourceRef {
	namespace, name := xscan.ResourceNamespaceName(resource)
	apiVersion, _ := resource["apiVersion"].(string)
	kind, _ := resource["kind"].(string)
	return resourceRef{APIVersion: apiVersion, Kind: kind, Namespace: namespace, Name: name}
}

func ruleTargets(r *xscan.Rule) []ruleTarget {
	targets := []ruleTarget{}
	seen := map[ruleTarget]bool{}
	for _, sel := range r.ResourceSelectors {
		t := ruleTarget{APIGroup: sel.ApiGroup, Kind: sel.Kind}
		if !seen[t] {
			seen[t] = true
			targets = append(targets, t)
		}
	}
	return targets
}

func targetsKind(targets []ruleTarget, kind string) bool {
	for _, t := range targets {
		if strings.EqualFold(t.Kind, kind) {
			return true
		}
	}
	return false
}

func ruleSourceURL(id string) string {
	return "https://github.com/openchack/xscan/blob/main/rules/" + id + ".yaml"
}

// oneLine collapses the folded-YAML line breaks in rule titles and
// descriptions.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
