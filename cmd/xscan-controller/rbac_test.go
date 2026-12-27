package main

import (
	"os"
	"strings"
	"testing"

	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/engine"
	"gopkg.in/yaml.v3"
)

// TestClusterRoleCoversBuiltinRules checks the chart's ClusterRole lets the
// controller watch every kind a built-in rule selects. RBAC is static, so
// a kind missing here can't be watched, and its resources are never
// scanned.
func TestClusterRoleCoversBuiltinRules(t *testing.T) {
	data, err := os.ReadFile("../../charts/xscan-controller/templates/clusterrole.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// Keep the static rules: drop template lines and the conditional
	// blocks at the end.
	var static []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "{{- if") || strings.Contains(line, "{{- range") {
			break
		}
		if !strings.Contains(line, "{{") {
			static = append(static, line)
		}
	}
	var role struct {
		Rules []struct {
			APIGroups []string `yaml:"apiGroups"`
			Resources []string `yaml:"resources"`
			Verbs     []string `yaml:"verbs"`
		} `yaml:"rules"`
	}
	if err := yaml.Unmarshal([]byte(strings.Join(static, "\n")), &role); err != nil {
		t.Fatal(err)
	}
	granted := map[string]bool{}
	for _, r := range role.Rules {
		for _, g := range r.APIGroups {
			for _, res := range r.Resources {
				granted[g+"/"+res] = true
			}
		}
	}

	rules, err := engine.LoadRules(xscan.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rules {
		if r.IsGraph() {
			continue // only xscan files --graph runs it; nothing watches its kinds
		}
		for _, sel := range r.ResourceSelectors {
			if sel.IsWildcard() {
				continue // checks what other rules watch; watches nothing itself
			}
			want := sel.ApiGroup + "/" + plural(sel.Kind)
			if !granted[want] {
				t.Errorf("%s selects %s, which the ClusterRole doesn't grant (%s)", r.ID, sel.Kind, want)
			}
		}
	}
}

// plural is the resource name Kubernetes gives kind, for the kinds the
// built-in rules select.
func plural(kind string) string {
	k := strings.ToLower(kind)
	switch {
	case strings.HasSuffix(k, "y") && !strings.ContainsAny(k[len(k)-2:len(k)-1], "aeiou"):
		return strings.TrimSuffix(k, "y") + "ies"
	case strings.HasSuffix(k, "s"):
		return k + "es"
	}
	return k + "s"
}
