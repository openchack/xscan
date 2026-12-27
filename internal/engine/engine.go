package engine

import (
	"bytes"
	"path"
	"strings"
	"text/template"

	"github.com/openchack/xscan/internal/fieldpath"
	"github.com/openchack/xscan/internal/secrets"
)

type Violation struct {
	RuleID     string `json:"ruleId"`
	Severity   string `json:"severity"`
	Likelihood string `json:"likelihood"`
	Message    string `json:"message"`
	// Links are the rule's remediation links, best-practice page first by
	// convention, so every output (CLI, MCP, the Controller's API and
	// dashboard) can point to how to fix the finding.
	Links []string `json:"links,omitempty"`
	// Acknowledged, AckReason and AckLink are never set by Evaluate — they
	// are filled in afterwards by AcknowledgeViolations, against the
	// current exceptions: by the CLI after each file's scan (-exceptions),
	// and by the Controller at /violations read time (exceptions
	// ConfigMaps). A violation no exception matched leaves them at their
	// zero value, so they're omitted from JSON output (omitempty).
	Acknowledged bool   `json:"acknowledged,omitempty"`
	AckReason    string `json:"ackReason,omitempty"`
	AckLink      string `json:"ackLink,omitempty"`
	// Resource is the object the violation is about. Evaluate leaves it
	// nil; the CLI and the MCP server set it, since a report covering many
	// resources needs it (names often repeat across namespaces). The
	// Controller already reports namespace and name per result instead.
	Resource *ResourceRef `json:"resource,omitempty"`
	// Location is where the resource was read from: set by the CLI's files
	// mode, nil for stdin, a live cluster and the Controller.
	Location *Location `json:"location,omitempty"`
	// Sources says where the finding was seen when status checks are on
	// (EvalOptions.CheckStatus): "spec", "status" (the observed state,
	// status.atProvider), or both. It is empty otherwise.
	Sources []string `json:"sources,omitempty"`
}

// Location is a place in a manifest file: the file as it was given on the
// command line, and the line its YAML document starts on.
type Location struct {
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
}

// Report is the result of scanning one or more resources: every violation
// found, plus an overall score pipelines can gate merges on.
type Report struct {
	Violations []Violation `json:"violations"`
	Score      int         `json:"score"`
}

// impactWeight ranks severity (OWASP Risk Rating's "Impact" axis). Unknown
// severities rank 0.
var impactWeight = map[string]int{
	"critical": 5,
	"high":     4,
	"medium":   3,
	"low":      2,
	"info":     1,
}

// likelihoodWeight ranks a rule's likelihood (OWASP Risk Rating's
// "Likelihood" axis: how often/easily this class of issue is actually
// exploited or occurs). A rule that doesn't set likelihood is treated as
// "medium" so existing rules keep scoring without changes.
var likelihoodWeight = map[string]int{
	"high":   3,
	"medium": 2,
	"low":    1,
}

const defaultLikelihoodWeight = 2 // "medium"

// IsKnownSeverity reports whether s is one of the recognized severity levels.
func IsKnownSeverity(s string) bool {
	_, ok := impactWeight[s]
	return ok
}

// SeverityMeetsThreshold reports whether severity is at least as severe as
// threshold, ranked by the same weights used for scoring. False if either
// value is unrecognized.
func SeverityMeetsThreshold(severity, threshold string) bool {
	sevWeight, ok1 := impactWeight[severity]
	threshWeight, ok2 := impactWeight[threshold]
	return ok1 && ok2 && sevWeight >= threshWeight
}

// riskWeight is OWASP Risk Rating's Risk = Impact x Likelihood, applied to a
// single violation.
func riskWeight(v Violation) int {
	lw, ok := likelihoodWeight[v.Likelihood]
	if !ok {
		lw = defaultLikelihoodWeight
	}
	return impactWeight[v.Severity] * lw
}

func NewReport(violations []Violation) Report {
	score := 100
	for _, v := range violations {
		score -= riskWeight(v)
	}
	if score < 0 {
		score = 0
	}
	if violations == nil {
		violations = []Violation{}
	}
	return Report{Violations: violations, Score: score}
}

// EvalOptions changes what EvaluateWith checks.
type EvalOptions struct {
	// CheckStatus also runs a rule whose check path starts with
	// spec.forProvider against the same field under status.atProvider,
	// the state the provider observed. That catches a field the spec
	// leaves out and the cloud fills in with an insecure default. Rules
	// using exists or notExists stay on the spec: a field missing from
	// status only means the provider hasn't reported it.
	CheckStatus bool
	// Graph is the set of resources scanned together, for rules that check
	// a relationship between resources (refersTo, selects). Without it
	// those rules report nothing.
	Graph *Graph
}

// Evaluate matches rule's resourceSelectors against resource and returns one
// Violation per value that satisfies the rule's check.
func Evaluate(rule *Rule, resource Resource) []Violation {
	return EvaluateWith(rule, resource, EvalOptions{})
}

// EvaluateWith is Evaluate with options.
func EvaluateWith(rule *Rule, resource Resource, opts EvalOptions) []Violation {
	group, version := splitAPIVersion(toString(resource["apiVersion"]))
	kind := toString(resource["kind"])
	if Skips(resource, rule.ID) {
		return nil
	}

	var violations []Violation
	for _, sel := range rule.ResourceSelectors {
		if !selectorMatches(sel, group, version, kind) {
			continue
		}

		root := resolveBase(resource, sel.BasePath)
		if root == nil || !guardPasses(root, sel.When) {
			continue
		}
		// A wrapped manifest, such as a provider-kubernetes Object's, can
		// carry its own skip annotation.
		if wrapped, ok := root.(map[string]interface{}); ok && sel.BasePath != "" && Skips(wrapped, rule.ID) {
			continue
		}

		path := rule.Check.Path
		if sel.CheckPath != "" {
			path = sel.CheckPath
		}
		if IsGraphOperator(rule.Check.Operator) {
			violations = append(violations, graphViolations(rule, resource, root, path, opts.Graph)...)
			continue
		}
		if rule.Check.Operator == operatorLooksLikeSecret {
			for _, base := range fieldpath.Resolve(root, path) {
				for _, f := range secrets.Find(base, path) {
					violations = append(violations, Violation{
						RuleID:     rule.ID,
						Severity:   rule.Severity,
						Likelihood: rule.Likelihood,
						// The value is never shown: it's the secret.
						Message: renderMessageWith(rule.Remediation.Message, map[string]interface{}{
							"value": f.Path, "path": f.Path, "reason": f.Reason, "resource": resource,
						}),
						Links: rule.Remediation.Links,
					})
				}
			}
			continue
		}
		found := checkAt(rule, resource, root, path)
		statusPath, ok := statusPathFor(path, rule.Check.Operator)
		if !opts.CheckStatus || !ok {
			violations = append(violations, found...)
			continue
		}
		violations = append(violations, withStatus(found, checkAt(rule, resource, root, statusPath))...)
	}
	return violations
}

// graphViolations runs a graph check: one violation per reference or
// selector at path that nothing in graph satisfies.
func graphViolations(rule *Rule, resource Resource, root interface{}, path string, graph *Graph) []Violation {
	if graph == nil {
		return nil
	}
	targets, err := graphTargets(rule.Check.Value)
	if err != nil {
		return nil // ParseRule rejects such a rule.
	}
	subject, _ := root.(map[string]interface{})
	namespace, _ := ResourceNamespaceName(subject)
	var violations []Violation
	for _, f := range graph.missing(rule.Check.Operator, targets, root, path, namespace) {
		violations = append(violations, Violation{
			RuleID:     rule.ID,
			Severity:   rule.Severity,
			Likelihood: rule.Likelihood,
			Message:    renderMessage(rule.Remediation.Message, f.value, resource),
			Links:      rule.Remediation.Links,
		})
	}
	return violations
}

// checkAt runs rule's check against path in root.
func checkAt(rule *Rule, resource Resource, root interface{}, path string) []Violation {
	var violations []Violation
	for _, v := range matchOperator(fieldpath.Resolve(root, path), rule.Check.Operator, rule.Check.Value) {
		violations = append(violations, Violation{
			RuleID:     rule.ID,
			Severity:   rule.Severity,
			Likelihood: rule.Likelihood,
			Message:    renderMessage(rule.Remediation.Message, v, resource),
			Links:      rule.Remediation.Links,
		})
	}
	return violations
}

const (
	specProviderPath   = "spec.forProvider"
	statusProviderPath = "status.atProvider"
)

// statusPathFor maps a check path under spec.forProvider to the same field
// under status.atProvider. ok is false for any other path, and for exists
// and notExists, whose answer an unobserved status would get wrong.
func statusPathFor(path, operator string) (statusPath string, ok bool) {
	if operator == "exists" || operator == "notExists" {
		return "", false
	}
	rest, found := strings.CutPrefix(path, specProviderPath)
	if !found || (rest != "" && rest[0] != '.' && rest[0] != '[') {
		return "", false
	}
	return statusProviderPath + rest, true
}

// withStatus merges the findings from the spec and from the observed state
// into one finding per problem: a status finding with the same message as a
// spec finding is the same problem seen in both places.
func withStatus(spec, status []Violation) []Violation {
	inStatus := map[string]bool{}
	for _, v := range status {
		inStatus[v.Message] = true
	}
	inSpec := map[string]bool{}
	merged := make([]Violation, 0, len(spec)+len(status))
	for _, v := range spec {
		inSpec[v.Message] = true
		if inStatus[v.Message] {
			v.Sources = []string{"spec", "status"}
			v.Message = noteSource(v.Message, "spec and observed state")
		} else {
			v.Sources = []string{"spec"}
		}
		merged = append(merged, v)
	}
	for _, v := range status {
		if inSpec[v.Message] {
			continue
		}
		v.Sources = []string{"status"}
		v.Message = noteSource(v.Message, "observed state")
		merged = append(merged, v)
	}
	return merged
}

// noteSource adds where a finding was seen to its message, before the final
// full stop.
func noteSource(message, source string) string {
	trimmed := strings.TrimSuffix(message, ".")
	note := trimmed + " (" + source + ")"
	if trimmed != message {
		note += "."
	}
	return note
}

// SkipAnnotation names the rules a resource opts out of, as a
// comma-separated list of rule IDs or path.Match patterns, such as
// "kubernetes/Pod/no-latest-tag" or "kubernetes/Pod/*"; "*" alone skips
// every rule. A skipped rule is not evaluated, so it yields no violation at
// all, unlike an exception, which reports the finding as acknowledged.
const SkipAnnotation = "xscan.openchack.com/skip"

// Skips reports whether resource's skip annotation names ruleID.
func Skips(resource map[string]interface{}, ruleID string) bool {
	metadata, _ := resource["metadata"].(map[string]interface{})
	annotations, _ := metadata["annotations"].(map[string]interface{})
	value, _ := annotations[SkipAnnotation].(string)
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if entry == "*" || entry == ruleID {
			return true
		}
		if ok, err := path.Match(entry, ruleID); err == nil && ok {
			return true
		}
	}
	return false
}

// IsWildcard reports whether sel matches every kind ("*"). Such a selector
// checks whatever is scanned, but names no kind to list or watch, so
// cluster mode and the Controller don't list every kind because of it.
func (sel ResourceSelector) IsWildcard() bool {
	return sel.Kind == "*"
}

func selectorMatches(sel ResourceSelector, group, version, kind string) bool {
	if sel.IsWildcard() {
		return sel.ApiGroup == "*" || sel.ApiGroup == group
	}
	if sel.ApiGroup != group {
		return false
	}
	if sel.Version != "*" && sel.Version != version {
		return false
	}
	return sel.Kind == kind
}

func resolveBase(resource Resource, basePath string) interface{} {
	if basePath == "" {
		return resource
	}
	vals := fieldpath.Resolve(resource, basePath)
	if len(vals) == 0 {
		return nil
	}
	return vals[0]
}

func guardPasses(root interface{}, when []Condition) bool {
	for _, cond := range when {
		vals := fieldpath.Resolve(root, cond.Path)
		if len(matchOperator(vals, cond.Operator, cond.Value)) == 0 {
			return false
		}
	}
	return true
}

func splitAPIVersion(apiVersion string) (group, version string) {
	if i := strings.LastIndex(apiVersion, "/"); i >= 0 {
		return apiVersion[:i], apiVersion[i+1:]
	}
	return "", apiVersion
}

func renderMessage(tmpl string, value interface{}, resource Resource) string {
	return renderMessageWith(tmpl, map[string]interface{}{"value": value, "resource": resource})
}

// renderMessageWith renders tmpl with ctx as its data.
func renderMessageWith(tmpl string, ctx map[string]interface{}) string {
	t, err := template.New("remediation").Parse(tmpl)
	if err != nil {
		return sanitizeMessage(tmpl)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, ctx); err != nil {
		return sanitizeMessage(tmpl)
	}
	return sanitizeMessage(buf.String())
}

// sanitizeMessage strips carriage returns and newlines from a rendered
// message. value/resource (interpolated above) come straight from the
// scanned resource with no validation — a field like a container image tag
// or an annotation can legally contain "\n" — so without this, a crafted
// manifest could inject fake log lines wherever Violation.Message is later
// written to a plain-text stream (the CLI's text output, the Controller's
// stdout log line in cmd/xscan-controller/main.go). JSON output already
// escapes control characters on its own and isn't affected either way.
func sanitizeMessage(s string) string {
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
}

// Summary is the one-line text form of a violation, as the CLI prints it:
// "[high] rule-id (Pod shop/web): message". The resource part is left out
// if Resource is nil.
func (v Violation) Summary() string {
	resource := ""
	if v.Resource != nil {
		resource = " (" + v.Resource.String() + ")"
	}
	return "[" + v.Severity + "] " + v.RuleID + resource + ": " + v.Message
}
