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

// Commands are typed the way a person types: a short word at a time, long
// words a sound at a time, never one even stream of letters (issue #64).
func TestTypingChunks(t *testing.T) {
	cases := map[string][]string{
		"xscan files database.yaml": {"xscan", " files", " data", "base", ".yaml"},
		"kubectl get instances":     {"ku", "bectl", " get", " in", "stan", "ces"},
		"--format sarif":            {"--for", "mat", " sarif"},
		"inputs/database.yaml":      {"in", "puts", "/data", "base", ".yaml"},
		"a":                         {"a"},
	}
	for in, want := range cases {
		got := typingChunks(in)
		if strings.Join(got, "") != in {
			t.Errorf("typingChunks(%q) = %q, which doesn't join back to the input", in, got)
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("typingChunks(%q) = %q, want %q", in, got, want)
		}
	}
}

// Each chunk appears whole, later than the one before, and typing takes
// about as long as a person would: no faster than the old 28 characters a
// second slowed 3 times.
func TestTypingSchedule(t *testing.T) {
	cmd := "xscan files database.yaml --format sarif"
	at, end := typingSchedule(cmd)
	if len(at) != len(typingChunks(cmd)) {
		t.Fatalf("%d times for %d chunks", len(at), len(typingChunks(cmd)))
	}
	if at[0] <= 0 {
		t.Errorf("first chunk at %.2fs, want after the typing starts", at[0])
	}
	for i := 1; i < len(at); i++ {
		if at[i] <= at[i-1] {
			t.Errorf("chunk %d at %.2fs, not after chunk %d at %.2fs", i, at[i], i-1, at[i-1])
		}
	}
	if min := float64(len(cmd)) / 28 * 3; end < min {
		t.Errorf("typing %d characters takes %.2fs, want at least %.2fs", len(cmd), end, min)
	}
}

// The whole demo plays about 3 times as long as it did (issue #64).
func TestDemosPlayThreeTimesSlower(t *testing.T) {
	for _, name := range []string{"files", "render", "cluster"} {
		data, err := os.ReadFile(filepath.Join("scenes", name+".txt")) // #nosec G304 -- fixed test path
		if err != nil {
			t.Fatal(err)
		}
		_, total := layout(parseScene(string(data)))
		before := oldTotal(parseScene(string(data)))
		if r := total / before; r < 2.7 || r > 3.6 {
			t.Errorf("%s: loop %.1fs, %.1f times the old %.1fs; want about 3 times", name, total, r, before)
		}
	}
	if r := dashboardTotal / 15; r != 3 {
		t.Errorf("dashboard: loop %.0fs, %.1f times the old 15s; want 3 times", dashboardTotal, r)
	}
}

// oldTotal is how long a scene's loop lasted at the old speed: 28
// characters a second, 0.6s for Enter, 0.04s a line, 1.2s after each step
// and 6.5s on the finding at the end.
func oldTotal(sc scene) float64 {
	t := 0.8
	for _, st := range sc.steps {
		for i, l := range wrap("$ "+st.command, cols, 4) {
			n := len(l)
			if i == 0 {
				n -= 2
			}
			t += float64(n) / 28
		}
		t += 0.6
		for _, out := range st.output {
			t += 0.04 * float64(len(wrap(strings.TrimSuffix(out, emphasis), cols, 2)))
		}
		t += 1.2
	}
	return t - 0.6 + 6.5
}
