package xscan

import (
	"strings"
	"testing"
)

// TestWebUIIndexHTMLEmbedded guards the go:embed wiring the same way
// TestDefaultRulesLoad guards rules/ — it's easy for a rename to silently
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
