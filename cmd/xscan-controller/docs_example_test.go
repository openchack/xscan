package main

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/types"
)

// TestDeployGuideRulesConfigMapExampleLoads keeps the rules ConfigMap
// example in docs/guides/deploy-to-cluster.md working: it must carry the
// chart's default rules label and load as exactly one rule, with no
// problems.
func TestDeployGuideRulesConfigMapExampleLoads(t *testing.T) {
	doc, err := os.ReadFile("../../docs/guides/deploy-to-cluster.md")
	if err != nil {
		t.Fatal(err)
	}

	var example string
	for _, block := range strings.Split(string(doc), "```yaml\n")[1:] {
		block = block[:strings.Index(block, "```")]
		if strings.Contains(block, "kind: ConfigMap") {
			example = block
			break
		}
	}
	if example == "" {
		t.Fatal("no ConfigMap example found in the deploy guide")
	}

	var cm struct {
		Kind     string `yaml:"kind"`
		Metadata struct {
			Name      string            `yaml:"name"`
			Namespace string            `yaml:"namespace"`
			Labels    map[string]string `yaml:"labels"`
		} `yaml:"metadata"`
		Data map[string]string `yaml:"data"`
	}
	if err := yaml.Unmarshal([]byte(example), &cm); err != nil {
		t.Fatalf("parsing the example: %v", err)
	}
	if cm.Metadata.Labels["xscan.openchack.com/rules"] != "true" {
		t.Errorf("example labels = %v, want xscan.openchack.com/rules: \"true\"", cm.Metadata.Labels)
	}

	rules, problems := parseRulesConfigMap(types.NamespacedName{Namespace: cm.Metadata.Namespace, Name: cm.Metadata.Name}, cm.Data)
	if len(problems) != 0 {
		t.Fatalf("example has problems: %+v", problems)
	}
	if len(rules) != 1 || rules[0].ID != "acme/Pod/require-team-label" {
		t.Fatalf("example rules = %+v, want acme/Pod/require-team-label", rules)
	}
}
