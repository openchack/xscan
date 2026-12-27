package engine

import (
	"io/fs"
	"strings"
	"testing"

	xscan "github.com/openchack/xscan"
)

const validRuleYAML = `
title: No foo label
severity: low
resourceSelectors:
  - provider: { name: kubernetes }
    apiGroup: ""
    version: v1
    kind: Pod
check:
  path: metadata.labels.foo
  operator: exists
`

func TestParseRuleSetsIDAndFields(t *testing.T) {
	rule, err := ParseRule("acme/Pod/no-foo", []byte(validRuleYAML))
	if err != nil {
		t.Fatalf("ParseRule: %v", err)
	}
	if rule.ID != "acme/Pod/no-foo" {
		t.Errorf("ID = %q, want acme/Pod/no-foo", rule.ID)
	}
	if rule.Title != "No foo label" || rule.Severity != "low" || len(rule.ResourceSelectors) != 1 {
		t.Errorf("unexpected rule: %+v", rule)
	}
}

// TestParseRuleRejectsSchemaViolations proves ParseRule validates against
// schemas/rule.schema.json rather than just unmarshaling: a typed decode
// would silently drop a misspelled field or accept a missing check.
func TestParseRuleRejectsSchemaViolations(t *testing.T) {
	tests := map[string]string{
		"misspelled field":  strings.Replace(validRuleYAML, "severity: low", "servrity: low", 1),
		"unknown severity":  strings.Replace(validRuleYAML, "severity: low", "severity: catastrophic", 1),
		"missing check":     validRuleYAML[:strings.Index(validRuleYAML, "check:")],
		"not yaml":          "title: [unclosed",
		"empty":             "",
		"bad regex":         strings.Replace(validRuleYAML, "operator: exists", "operator: matches\n  value: '(unclosed'", 1),
		"bad regex in when": strings.Replace(validRuleYAML, "    kind: Pod\n", "    kind: Pod\n    when:\n      - { path: kind, operator: notMatches, value: '[' }\n", 1),
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseRule("acme/Pod/no-foo", []byte(data)); err == nil {
				t.Errorf("expected an error for %s", name)
			}
		})
	}
}

// TestParseRuleAcceptsEveryBuiltinRule keeps ParseRule's validation in step
// with the built-in rules: if it rejected one, it'd be stricter than the
// schema the built-ins are tested against.
func TestParseRuleAcceptsEveryBuiltinRule(t *testing.T) {
	err := fs.WalkDir(xscan.DefaultRules(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return err
		}
		data, err := fs.ReadFile(xscan.DefaultRules(), path)
		if err != nil {
			return err
		}
		if _, err := ParseRule(strings.TrimSuffix(path, ".yaml"), data); err != nil {
			t.Errorf("%s: %v", path, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLooksLikeSecretIsNotAGuard(t *testing.T) {
	_, err := ParseRule("test/x/y", []byte(`title: t
severity: low
resourceSelectors:
  - apiGroup: ""
    version: v1
    kind: Pod
    when:
      - path: spec
        operator: looksLikeSecret
check:
  path: spec
  operator: exists
remediation:
  message: m
`))
	if err == nil || !strings.Contains(err.Error(), "not a guard") {
		t.Errorf("err = %v, want a not-a-guard error", err)
	}
}
