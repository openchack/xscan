package xscan

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
)

// TestDefaultRules guards the rules/ embed: rule IDs resolve from the
// root of the returned FS, and only rule YAML is in it.
func TestDefaultRules(t *testing.T) {
	rules := DefaultRules()
	if _, err := fs.Stat(rules, "kubernetes/Pod/no-latest-tag.yaml"); err != nil {
		t.Errorf("kubernetes/Pod/no-latest-tag.yaml: %v", err)
	}
	count := 0
	err := fs.WalkDir(rules, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !strings.HasSuffix(path, ".yaml") {
			t.Errorf("%s is embedded but isn't a rule file", path)
		}
		count++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Error("DefaultRules() is empty")
	}
}

// TestRuleSchemaJSON guards the schemas/ embed.
func TestRuleSchemaJSON(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal(RuleSchemaJSON, &schema); err != nil {
		t.Fatalf("RuleSchemaJSON isn't JSON: %v", err)
	}
	props, _ := schema["properties"].(map[string]any)
	if _, ok := props["check"]; !ok {
		t.Error("RuleSchemaJSON has no check property — wrong file embedded?")
	}
}

// TestWebUIIndexHTMLEmbedded guards the go:embed wiring the same way
// TestDefaultRules guards rules/ — it's easy for a rename to silently
// ship a binary with an empty or stale page.
func TestWebUIIndexHTMLEmbedded(t *testing.T) {
	if len(WebUIIndexHTML) == 0 {
		t.Fatal("WebUIIndexHTML is empty")
	}
	if !strings.Contains(string(WebUIIndexHTML), "/violations") {
		t.Error("WebUIIndexHTML doesn't reference /violations — wrong file embedded?")
	}
}

// TestWebUIShowsRuleErrors guards the dashboard's banner for custom rules
// the controller couldn't load: without it, a broken rules ConfigMap is
// only visible in the controller's logs.
func TestWebUIShowsRuleErrors(t *testing.T) {
	page := string(WebUIIndexHTML)
	for _, want := range []string{"payload.ruleErrors", `id="ruleErrors"`} {
		if !strings.Contains(page, want) {
			t.Errorf("web UI doesn't contain %q", want)
		}
	}
}

// TestWebUILinksEachFindingToItsFix guards the dashboard's Fix column: each
// finding links to its rule's first remediation link (the best-practice
// page), checked with isSafeLink like the ack link, since a custom rule's
// links come from whoever can write a rules ConfigMap.
func TestWebUILinksEachFindingToItsFix(t *testing.T) {
	page := string(WebUIIndexHTML)
	for _, want := range []string{"<th>Fix</th>", "r.links", "isSafeLink(fix)"} {
		if !strings.Contains(page, want) {
			t.Errorf("web UI doesn't contain %q", want)
		}
	}
}
