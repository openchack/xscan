package main

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestBadgeIsValidSVGWithLabelAndMessage(t *testing.T) {
	svg := badge("release", "v2.3.0", "blue")
	if err := xml.Unmarshal([]byte(svg), new(struct{})); err != nil {
		t.Fatalf("not valid XML: %v\n%s", err, svg)
	}
	for _, want := range []string{`<svg xmlns="http://www.w3.org/2000/svg"`, `aria-label="release: v2.3.0"`, ">release<", ">v2.3.0<", `fill="#007ec6"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("badge lacks %q:\n%s", want, svg)
		}
	}
}

func TestBadgeEscapesText(t *testing.T) {
	svg := badge("a<b", "x&y", "red")
	if strings.Contains(svg, "a<b") || !strings.Contains(svg, "a&lt;b") || !strings.Contains(svg, "x&amp;y") {
		t.Errorf("text not escaped:\n%s", svg)
	}
}

func TestLongerTextMakesAWiderBadge(t *testing.T) {
	if textWidth("openssf scorecard") <= textWidth("release") {
		t.Error("longer label should be wider")
	}
	if textWidth("iiii") >= textWidth("MMMM") {
		t.Error("narrow letters should be narrower than wide ones")
	}
}

func TestColors(t *testing.T) {
	for name, hex := range map[string]string{"brightgreen": "#4c1", "yellow": "#dfb317", "red": "#e05d44", "blue": "#007ec6", "#123456": "#123456"} {
		if got := color(name); got != hex {
			t.Errorf("color(%q) = %q, want %q", name, got, hex)
		}
	}
}

func TestScorecardColor(t *testing.T) {
	for score, want := range map[float64]string{9.1: "brightgreen", 8: "brightgreen", 7.4: "green", 6: "yellow", 4.5: "orange", 2: "red"} {
		if got := scoreColor(score); got != want {
			t.Errorf("scoreColor(%v) = %q, want %q", score, got, want)
		}
	}
}

func TestCoverageColor(t *testing.T) {
	for pct, want := range map[float64]string{87.9: "brightgreen", 80: "brightgreen", 70: "yellow", 59.9: "red"} {
		if got := coverageColor(pct); got != want {
			t.Errorf("coverageColor(%v) = %q, want %q", pct, got, want)
		}
	}
}

func TestRunArgs(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"release", "v2.3.0"}, `aria-label="release: v2.3.0"`},
		{[]string{"coverage", "87.9"}, `aria-label="coverage: 87.9%"`},
		{[]string{"scorecard", "7.4"}, `aria-label="openssf scorecard: 7.4"`},
	}
	for _, c := range cases {
		got, err := render(c.args)
		if err != nil || !strings.Contains(got, c.want) {
			t.Errorf("render(%q) = %v, %q; want %q", c.args, err, got, c.want)
		}
	}
	for _, bad := range [][]string{nil, {"release"}, {"coverage", "lots"}, {"scorecard", "x"}, {"nope", "1"}} {
		if _, err := render(bad); err == nil {
			t.Errorf("render(%q) should fail", bad)
		}
	}
}
