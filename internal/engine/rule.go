package engine

import (
	"fmt"
	"io/fs"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Rule is the in-memory representation of a "truth" file under rules/.
type Rule struct {
	ID          string `yaml:"-"`
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Severity    string `yaml:"severity"`
	// Likelihood is how often/easily this class of issue is actually
	// exploited or occurs (OWASP Risk Rating's "Likelihood" axis: low,
	// medium, or high). Rules that omit it score as "medium".
	Likelihood        string             `yaml:"likelihood"`
	Category          string             `yaml:"category"`
	ResourceSelectors []ResourceSelector `yaml:"resourceSelectors"`
	Check             Check              `yaml:"check"`
	Remediation       Remediation        `yaml:"remediation"`
	References        []Reference        `yaml:"references"`
}

type Provider struct {
	Family string `yaml:"family"`
	Name   string `yaml:"name"`
}

// ResourceSelector matches a rule against a resource's apiGroup/version/kind.
// BasePath and When let a selector re-root and guard the check for wrapper
// resources (e.g. provider-kubernetes' Object wrapping an embedded manifest).
type ResourceSelector struct {
	Provider Provider    `yaml:"provider"`
	ApiGroup string      `yaml:"apiGroup"`
	Version  string      `yaml:"version"`
	Kind     string      `yaml:"kind"`
	BasePath string      `yaml:"basePath"`
	When     []Condition `yaml:"when"`
	// CheckPath, when set, is the field checked for resources this selector
	// matches, in place of check.path: for a field a provider renamed
	// between API versions.
	CheckPath string `yaml:"checkPath"`
}

// Condition is a guard evaluated before a selector's check runs.
type Condition struct {
	Path     string      `yaml:"path"`
	Operator string      `yaml:"operator"`
	Value    interface{} `yaml:"value"`
}

// Check describes the condition that, if matched, is a violation.
type Check struct {
	Path     string      `yaml:"path"`
	Operator string      `yaml:"operator"`
	Value    interface{} `yaml:"value"`
}

type Remediation struct {
	Message string   `yaml:"message"`
	Links   []string `yaml:"links"`
}

type Reference struct {
	Source string `yaml:"source"`
	ID     string `yaml:"id"`
}

// LoadRule reads <rulesDir>/<id>.yaml from disk, where id is a slash-separated
// path such as "kubernetes/Pod/no-latest-tag". The rule's ID is set to id.
func LoadRule(rulesDir, id string) (*Rule, error) {
	return LoadRuleFS(os.DirFS(rulesDir), id)
}

// LoadRuleFS reads <id>.yaml from fsys. id is always slash-separated,
// matching fs.FS path conventions regardless of host OS.
func LoadRuleFS(fsys fs.FS, id string) (*Rule, error) {
	data, err := fs.ReadFile(fsys, id+".yaml")
	if err != nil {
		return nil, fmt.Errorf("load rule %q: %w", id, err)
	}

	var rule Rule
	if err := yaml.Unmarshal(data, &rule); err != nil {
		return nil, fmt.Errorf("parse rule %q: %w", id, err)
	}
	rule.ID = id

	return &rule, nil
}

// LoadRules walks fsys and loads every "*.yaml" file as a Rule, deriving
// each rule's ID from its path relative to fsys.
func LoadRules(fsys fs.FS) ([]*Rule, error) {
	var rules []*Rule
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return nil
		}
		rule, err := LoadRuleFS(fsys, strings.TrimSuffix(path, ".yaml"))
		if err != nil {
			return err
		}
		rules = append(rules, rule)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("load rules: %w", err)
	}
	return rules, nil
}

// DocsSiteURL is where xscan's documentation is published.
const DocsSiteURL = "https://xscan.openchack.com"

// RuleDocsURL is the documentation page for the rule with this ID, e.g.
// https://xscan.openchack.com/reference/rules/aws/s3/bucket/no-public-acl/.
// The path is lowercased because the docs site (Hugo) lowercases URLs.
func RuleDocsURL(id string) string {
	return DocsSiteURL + "/reference/rules/" + strings.ToLower(id) + "/"
}

// MergeRules combines rule sets, such as the built-in rules and a directory
// of custom ones, keeping their order. Two rules with the same ID are an
// error rather than one replacing the other, so a custom rule file can't
// silently shadow a built-in check.
func MergeRules(sets ...[]*Rule) ([]*Rule, error) {
	merged := []*Rule{}
	seen := map[string]bool{}
	for _, set := range sets {
		for _, rule := range set {
			if seen[rule.ID] {
				return nil, fmt.Errorf("rule %q is defined more than once; give the custom rule its own ID (its path under the rules directory)", rule.ID)
			}
			seen[rule.ID] = true
			merged = append(merged, rule)
		}
	}
	return merged, nil
}
