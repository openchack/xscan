// Command badge writes a flat badge SVG to stdout, in the style of
// shields.io, so README badges can be served from this repo's "badges"
// branch. GitHub's image proxy gives up on slow third-party badges;
// files on raw.githubusercontent.com load fast.
//
//	go run ./hack/badge release v2.3.0   > release.svg
//	go run ./hack/badge coverage 87.9    > coverage.svg
//	go run ./hack/badge scorecard 7.4    > scorecard.svg
package main

import (
	"errors"
	"fmt"
	"html"
	"os"
	"strconv"
	"strings"
)

func main() {
	svg, err := render(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "badge:", err)
		os.Exit(2)
	}
	fmt.Print(svg)
}

func render(args []string) (string, error) {
	if len(args) != 2 {
		return "", errors.New("usage: badge release|coverage|scorecard VALUE")
	}
	kind, value := args[0], args[1]
	switch kind {
	case "release":
		return badge("release", value, "blue"), nil
	case "coverage":
		pct, err := strconv.ParseFloat(strings.TrimSuffix(value, "%"), 64)
		if err != nil {
			return "", fmt.Errorf("coverage %q is not a number", value)
		}
		return badge("coverage", value+"%", coverageColor(pct)), nil
	case "scorecard":
		score, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return "", fmt.Errorf("score %q is not a number", value)
		}
		return badge("openssf scorecard", value, scoreColor(score)), nil
	}
	return "", fmt.Errorf("unknown badge %q", kind)
}

func coverageColor(pct float64) string {
	switch {
	case pct >= 80:
		return "brightgreen"
	case pct >= 60:
		return "yellow"
	}
	return "red"
}

func scoreColor(score float64) string {
	switch {
	case score >= 8:
		return "brightgreen"
	case score >= 7:
		return "green"
	case score >= 6:
		return "yellow"
	case score >= 4:
		return "orange"
	}
	return "red"
}

var colors = map[string]string{
	"brightgreen": "#4c1",
	"green":       "#97ca00",
	"yellow":      "#dfb317",
	"orange":      "#fe7d37",
	"red":         "#e05d44",
	"blue":        "#007ec6",
	"grey":        "#555",
}

func color(name string) string {
	if c, ok := colors[name]; ok {
		return c
	}
	return name
}

// textWidth approximates the width in pixels of s in 11px Verdana, the
// font shields.io measures with. textLength in the SVG makes the text fit
// exactly, so a rough width only changes the padding a little.
func textWidth(s string) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case strings.ContainsRune("iIl.,:;!|'", r):
			w += 3.5
		case strings.ContainsRune("fjrt()[]- ", r):
			w += 4.1
		case strings.ContainsRune("mwMW", r):
			w += 9.7
		case r == '%':
			w += 12
		case r >= '0' && r <= '9':
			w += 7
		case r >= 'A' && r <= 'Z', r == '&':
			w += 7.4
		default:
			w += 6.3
		}
	}
	return w
}

func badge(label, message, colorName string) string {
	lw := textWidth(label) + 10
	mw := textWidth(message) + 10
	total := lw + mw
	esc := html.EscapeString
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }
	// Text is drawn at 10x scale, as shields.io does, for crisp rendering.
	return `<svg xmlns="http://www.w3.org/2000/svg" width="` + f(total) + `" height="20" role="img" aria-label="` + esc(label+": "+message) + `">` +
		`<title>` + esc(label+": "+message) + `</title>` +
		`<linearGradient id="s" x2="0" y2="100%"><stop offset="0" stop-color="#bbb" stop-opacity=".1"/><stop offset="1" stop-opacity=".1"/></linearGradient>` +
		`<clipPath id="r"><rect width="` + f(total) + `" height="20" rx="3" fill="#fff"/></clipPath>` +
		`<g clip-path="url(#r)"><rect width="` + f(lw) + `" height="20" fill="#555"/>` +
		`<rect x="` + f(lw) + `" width="` + f(mw) + `" height="20" fill="` + color(colorName) + `"/>` +
		`<rect width="` + f(total) + `" height="20" fill="url(#s)"/></g>` +
		`<g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" text-rendering="geometricPrecision" font-size="110">` +
		text(lw/2, label, lw-10, true) + text(lw/2, label, lw-10, false) +
		text(lw+mw/2, message, mw-10, true) + text(lw+mw/2, message, mw-10, false) +
		`</g></svg>` + "\n"
}

func text(x float64, s string, width float64, shadow bool) string {
	y, fill := "140", ""
	if shadow {
		y, fill = "150", ` fill="#010101" fill-opacity=".3" aria-hidden="true"`
	}
	return fmt.Sprintf(`<text x="%.0f" y="%s" transform="scale(.1)"%s textLength="%.0f">%s</text>`,
		x*10, y, fill, width*10, html.EscapeString(s))
}
