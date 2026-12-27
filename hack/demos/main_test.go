package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The terminal and window backgrounds are the docs site's dark background,
// so without an outline the demos blend into the page (issue #48).
func TestDemosHaveVisibleOutline(t *testing.T) {
	want := `class="outline"`
	svgs := map[string]string{"dashboard": dashboard("dashboard")}
	for _, name := range []string{"files", "render", "cluster"} {
		data, err := os.ReadFile(filepath.Join("scenes", name+".txt")) // #nosec G304 -- fixed test path
		if err != nil {
			t.Fatal(err)
		}
		svgs[name] = terminal(parseScene(string(data)))
	}
	for name, svg := range svgs {
		i := strings.Index(svg, want)
		if i < 0 {
			t.Errorf("%s: no %s element", name, want)
			continue
		}
		// Drawn last, so nothing covers it, and with a stroke that stands out
		// from the night background.
		if strings.Contains(svg[i:], "<rect") || strings.Contains(svg[i:], "<image") {
			t.Errorf("%s: outline is not the last thing drawn", name)
		}
		el := svg[i : i+strings.Index(svg[i:], "/>")]
		if !strings.Contains(el, `fill="none"`) || !strings.Contains(el, `stroke="`+slate+`"`) {
			t.Errorf("%s: outline = %q, want an unfilled %s stroke", name, el, slate)
		}
	}
}
