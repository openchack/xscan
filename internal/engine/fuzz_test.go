package engine

import (
	"io/fs"
	"strings"
	"testing"
	"time"

	xscan "github.com/openchack/xscan"
)

// Fuzz tests for the inputs xscan reads from outside: manifests (from disk,
// stdin or a cluster), rule files (custom rules, including ConfigMaps in the
// controller) and exceptions files. A scanner must never crash on hostile
// or malformed YAML: a panic would hide every finding in the same run.
//
// `go test` runs only the seeds below. To search for new failures, run one
// target at a time, e.g.
//
//	go test -run '^$' -fuzz '^FuzzParseAndEvaluate$' -fuzztime 1m .

// seedManifests are realistic manifests, plus the awkward shapes YAML
// allows: several documents, empty documents, scalars and lists at the top
// level, and fields holding the wrong type.
var seedManifests = []string{
	"apiVersion: v1\nkind: Pod\nmetadata: {name: web, namespace: shop}\nspec:\n  containers:\n  - {name: app, image: nginx:latest}\n",
	"apiVersion: s3.aws.upbound.io/v1beta1\nkind: Bucket\nmetadata: {name: assets}\nspec: {forProvider: {region: eu-west-1}}\n",
	"apiVersion: aws.upbound.io/v1beta1\nkind: ProviderConfig\nmetadata: {name: default}\nspec: {credentials: {source: Secret}}\n",
	"---\n---\napiVersion: v1\nkind: Pod\n---\n",
	"- a\n- b\n",
	"just a string\n",
	"apiVersion: v1\nkind: Pod\nmetadata: 5\nspec: {containers: {name: x}}\n",
	"apiVersion: v1\nkind: Pod\nspec:\n  containers:\n  - securityContext: [1, 2]\n    image: [nested]\n",
	"a: &x [*x]\n",
	"",
}

// FuzzParseAndEvaluate parses arbitrary bytes as a manifest file and runs
// every built-in rule against each resource found, the way `xscan files`
// does.
func FuzzParseAndEvaluate(f *testing.F) {
	rules, err := LoadRules(xscan.DefaultRules())
	if err != nil {
		f.Fatalf("loading built-in rules: %v", err)
	}
	for _, s := range seedManifests {
		f.Add([]byte(s))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		resources, err := ParseResources(data)
		if err != nil {
			return
		}
		for _, res := range resources {
			ResourceRefOf(res)
			ResourceNamespaceName(res)
			for _, rule := range rules {
				for _, v := range Evaluate(rule, res) {
					if v.RuleID != rule.ID {
						t.Fatalf("violation from rule %q has RuleID %q", rule.ID, v.RuleID)
					}
					v.Summary()
				}
			}
		}
	})
}

// FuzzParseRule parses arbitrary bytes as a rule file, as the controller
// does for each key of a rules ConfigMap, and runs any rule that parses
// against the seed manifests.
func FuzzParseRule(f *testing.F) {
	err := fs.WalkDir(xscan.DefaultRules(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".yaml") {
			return err
		}
		data, err := fs.ReadFile(xscan.DefaultRules(), path)
		if err != nil {
			return err
		}
		f.Add(data)
		return nil
	})
	if err != nil {
		f.Fatalf("seeding from the built-in rules: %v", err)
	}
	f.Add([]byte("title: t\nseverity: low\nresourceSelectors: []\ncheck: {path: '', operator: matches, value: '('}\n"))

	var resources []Resource
	for _, s := range seedManifests {
		if rs, err := ParseResources([]byte(s)); err == nil {
			resources = append(resources, rs...)
		}
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		rule, err := ParseRule("fuzz/Kind/rule", data)
		if err != nil {
			return
		}
		if rule.ID != "fuzz/Kind/rule" {
			t.Fatalf("ParseRule set ID %q", rule.ID)
		}
		for _, res := range resources {
			Evaluate(rule, res)
		}
	})
}

// FuzzParseExceptions parses arbitrary text as an exceptions file and
// matches what parses against a violation.
func FuzzParseExceptions(f *testing.F) {
	f.Add("exceptions:\n- ruleId: kubernetes/Pod/no-latest-tag\n  namespace: shop\n  name: web\n  reason: accepted\n  expires: \"2030-01-01\"\n")
	f.Add("exceptions:\n- ruleId: x\n  expires: not-a-date\n")
	f.Add("exceptions: 5\n")
	f.Add("")

	f.Fuzz(func(t *testing.T, data string) {
		exceptions, err := ParseExceptions(data)
		if err != nil {
			return
		}
		for _, e := range exceptions {
			if e.RuleID == "" {
				t.Fatalf("ParseExceptions accepted an entry with no ruleId: %+v", e)
			}
		}
		violations := []Violation{{RuleID: "kubernetes/Pod/no-latest-tag", Severity: "medium"}}
		AcknowledgeViolations(violations, exceptions, "shop", "web", time.Now())
		ScoringViolations(violations, false)
	})
}
