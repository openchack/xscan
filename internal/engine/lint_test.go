package engine

import (
	"testing"

	xscan "github.com/openchack/xscan"
)

func TestLintRulePath(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		rule    *Rule
		wantErr bool
	}{
		{
			name: "valid 3-segment path (standalone provider)",
			id:   "helm/Release/pinned-chart-version",
			rule: &Rule{ResourceSelectors: []ResourceSelector{
				{Provider: Provider{Name: "helm"}, Kind: "Release"},
			}},
			wantErr: false,
		},
		{
			name: "valid 4-segment path (provider family)",
			id:   "aws/s3/Bucket/no-public-acl",
			rule: &Rule{ResourceSelectors: []ResourceSelector{
				{Provider: Provider{Family: "aws", Name: "s3"}, Kind: "Bucket"},
			}},
			wantErr: false,
		},
		{
			name: "valid core path",
			id:   "core/Pod/no-latest-tag",
			rule: &Rule{ResourceSelectors: []ResourceSelector{
				{Provider: Provider{Name: "core"}, Kind: "Pod"},
			}},
			wantErr: false,
		},
		{
			name: "mismatched kind",
			id:   "helm/Release/pinned-chart-version",
			rule: &Rule{ResourceSelectors: []ResourceSelector{
				{Provider: Provider{Name: "helm"}, Kind: "Deployment"},
			}},
			wantErr: true,
		},
		{
			name: "mismatched provider name",
			id:   "helm/Release/pinned-chart-version",
			rule: &Rule{ResourceSelectors: []ResourceSelector{
				{Provider: Provider{Name: "kubernetes"}, Kind: "Release"},
			}},
			wantErr: true,
		},
		{
			name: "mismatched family",
			id:   "aws/s3/Bucket/no-public-acl",
			rule: &Rule{ResourceSelectors: []ResourceSelector{
				{Provider: Provider{Family: "gcp", Name: "s3"}, Kind: "Bucket"},
			}},
			wantErr: true,
		},
		{
			name: "3-segment path but selector declares a family",
			id:   "helm/Release/pinned-chart-version",
			rule: &Rule{ResourceSelectors: []ResourceSelector{
				{Provider: Provider{Family: "helm-family", Name: "helm"}, Kind: "Release"},
			}},
			wantErr: true,
		},
		{
			name:    "no resourceSelectors at all",
			id:      "core/Pod/no-latest-tag",
			rule:    &Rule{ResourceSelectors: nil},
			wantErr: true,
		},
		{
			name: "path too shallow",
			id:   "Pod/no-latest-tag",
			rule: &Rule{ResourceSelectors: []ResourceSelector{
				{Provider: Provider{Name: "core"}, Kind: "Pod"},
			}},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := lintRulePath(tt.id, tt.rule)
			if (err != nil) != tt.wantErr {
				t.Errorf("lintRulePath(%q) error = %v, wantErr %v", tt.id, err, tt.wantErr)
			}
		})
	}
}

// TestAllEmbeddedRulesPassLint enforces the convention across the real rule
// set, not just synthetic cases — this is what actually catches a misfiled
// rule in CI. Only the canonical (first) selector is checked; see
// docs/reference/rule-schema.md on multi-selector rules.
func TestAllEmbeddedRulesPassLint(t *testing.T) {
	rules, err := LoadRules(xscan.DefaultRules())
	if err != nil {
		t.Fatalf("LoadRules(xscan.DefaultRules()): %v", err)
	}

	for _, rule := range rules {
		if err := lintRulePath(rule.ID, rule); err != nil {
			t.Errorf("rule %q failed path lint: %v", rule.ID, err)
		}
	}
}
