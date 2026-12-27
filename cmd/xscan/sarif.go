package main

import (
	"encoding/json"
	"io"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/openchack/xscan/internal/engine"
)

// SARIF 2.1.0 (https://docs.oasis-open.org/sarif/sarif/v2.1.0/), the subset
// GitHub code scanning reads: one run, the rules that fired, and a result
// per violation.

const sarifSchemaURL = "https://json.schemastore.org/sarif-2.1.0.json"

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version,omitempty"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID                   string              `json:"id"`
	Name                 string              `json:"name,omitempty"`
	ShortDescription     *sarifText          `json:"shortDescription,omitempty"`
	FullDescription      *sarifText          `json:"fullDescription,omitempty"`
	HelpURI              string              `json:"helpUri,omitempty"`
	Help                 *sarifHelp          `json:"help,omitempty"`
	DefaultConfiguration sarifConfiguration  `json:"defaultConfiguration"`
	Properties           sarifRuleProperties `json:"properties"`
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifHelp struct {
	Text     string `json:"text"`
	Markdown string `json:"markdown,omitempty"`
}

type sarifConfiguration struct {
	Level string `json:"level"`
}

type sarifRuleProperties struct {
	Tags []string `json:"tags"`
	// SecuritySeverity is GitHub's 0.0-10.0 score, which it shows as
	// Critical, High, Medium or Low on the Security tab.
	SecuritySeverity string `json:"security-severity,omitempty"`
}

type sarifResult struct {
	RuleID       string             `json:"ruleId"`
	RuleIndex    int                `json:"ruleIndex"`
	Level        string             `json:"level"`
	Message      sarifText          `json:"message"`
	Locations    []sarifLocation    `json:"locations,omitempty"`
	Suppressions []sarifSuppression `json:"suppressions,omitempty"`
}

type sarifLocation struct {
	PhysicalLocation *sarifPhysicalLocation `json:"physicalLocation,omitempty"`
	LogicalLocations []sarifLogicalLocation `json:"logicalLocations,omitempty"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           *sarifRegion          `json:"region,omitempty"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine int `json:"startLine"`
}

type sarifLogicalLocation struct {
	Name               string `json:"name"`
	FullyQualifiedName string `json:"fullyQualifiedName"`
	Kind               string `json:"kind"`
}

type sarifSuppression struct {
	Kind          string `json:"kind"`
	Status        string `json:"status"`
	Justification string `json:"justification,omitempty"`
}

// sarifLevel maps an xscan severity to a SARIF level: critical and high are
// errors, medium and low warnings, info a note.
func sarifLevel(severity string) string {
	switch severity {
	case "critical", "high":
		return "error"
	case "info":
		return "note"
	default:
		return "warning"
	}
}

// securitySeverity is the GitHub security-severity score for a severity,
// chosen inside the band GitHub shows it as; info has none.
var securitySeverity = map[string]string{
	"critical": "9.5",
	"high":     "8.0",
	"medium":   "5.5",
	"low":      "3.0",
}

// writeSARIF writes report as a SARIF 2.1.0 log. rules, when given, fill in
// each fired rule's title, description and remediation.
func writeSARIF(w io.Writer, report engine.Report, rules []*engine.Rule) error {
	byID := map[string]*engine.Rule{}
	for _, r := range rules {
		byID[r.ID] = r
	}

	run := sarifRun{
		Tool: sarifTool{Driver: sarifDriver{
			Name:           "xscan",
			Version:        version,
			InformationURI: engine.DocsSiteURL,
			Rules:          []sarifRule{},
		}},
		Results: []sarifResult{},
	}
	index := map[string]int{}
	for _, v := range report.Violations {
		i, ok := index[v.RuleID]
		if !ok {
			i = len(run.Tool.Driver.Rules)
			index[v.RuleID] = i
			run.Tool.Driver.Rules = append(run.Tool.Driver.Rules, sarifRuleFor(v, byID[v.RuleID]))
		}
		run.Results = append(run.Results, sarifResultFor(v, i))
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(sarifLog{Schema: sarifSchemaURL, Version: "2.1.0", Runs: []sarifRun{run}})
}

func sarifRuleFor(v engine.Violation, rule *engine.Rule) sarifRule {
	r := sarifRule{
		ID:                   v.RuleID,
		DefaultConfiguration: sarifConfiguration{Level: sarifLevel(v.Severity)},
		Properties:           sarifRuleProperties{Tags: []string{"security"}, SecuritySeverity: securitySeverity[v.Severity]},
	}
	// The first link is the rule's best-practice page, by convention.
	if len(v.Links) > 0 {
		r.HelpURI = v.Links[0]
	}
	if rule == nil {
		return r
	}
	if rule.Category != "" {
		r.Properties.Tags = append(r.Properties.Tags, rule.Category)
	}
	if rule.Title != "" {
		r.Name = rule.Title
		r.ShortDescription = &sarifText{Text: rule.Title}
	}
	if d := strings.TrimSpace(rule.Description); d != "" {
		r.FullDescription = &sarifText{Text: d}
	}
	// The remediation message is the finding's message template, so the
	// help is the description and the links that say how to fix it.
	if links := rule.Remediation.Links; len(links) > 0 {
		help := &sarifHelp{Text: "How to fix:", Markdown: "**How to fix:**\n"}
		if r.FullDescription != nil {
			help.Text = r.FullDescription.Text + "\n\n" + help.Text
			help.Markdown = r.FullDescription.Text + "\n\n" + help.Markdown
		}
		for _, link := range links {
			help.Text += "\n" + link
			help.Markdown += "\n- <" + link + ">"
		}
		r.Help = help
	}
	return r
}

func sarifResultFor(v engine.Violation, ruleIndex int) sarifResult {
	text := v.Message
	var loc sarifLocation
	if v.Resource != nil {
		text = v.Resource.String() + ": " + text
		loc.LogicalLocations = []sarifLogicalLocation{{
			Name:               v.Resource.Name,
			FullyQualifiedName: v.Resource.String(),
			Kind:               "resource",
		}}
	}
	if v.Location != nil {
		loc.PhysicalLocation = &sarifPhysicalLocation{ArtifactLocation: sarifArtifactLocation{URI: sarifURI(v.Location.File)}}
		if v.Location.Line > 0 {
			loc.PhysicalLocation.Region = &sarifRegion{StartLine: v.Location.Line}
		}
	}

	res := sarifResult{
		RuleID:    v.RuleID,
		RuleIndex: ruleIndex,
		Level:     sarifLevel(v.Severity),
		Message:   sarifText{Text: text},
	}
	if loc.PhysicalLocation != nil || loc.LogicalLocations != nil {
		res.Locations = []sarifLocation{loc}
	}
	if v.Acknowledged {
		justification := v.AckReason
		if v.AckLink != "" {
			justification = strings.TrimSpace(justification + " " + v.AckLink)
		}
		res.Suppressions = []sarifSuppression{{Kind: "external", Status: "accepted", Justification: justification}}
	}
	return res
}

// sarifURI is path as a URI reference: relative paths stay relative (GitHub
// resolves them against the checkout), absolute ones become file:// URIs.
// A Windows path such as C:\repo\x.yaml becomes file:///C:/repo/x.yaml.
func sarifURI(path string) string {
	abs := filepath.IsAbs(path)
	path = filepath.ToSlash(filepath.Clean(path))
	if abs && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if strings.HasPrefix(path, "/") {
		return (&url.URL{Scheme: "file", Path: path}).String()
	}
	return (&url.URL{Path: path}).String()
}
