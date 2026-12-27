// Command demos renders the animated demos on the docs home page:
// docs/images/demo-{files,render,cluster}.svg from the terminal sessions in
// hack/demos/scenes, and docs/images/demo-dashboard.svg from the dashboard
// screenshots in hack/demos/dashboard. Each SVG animates with CSS only, so
// it plays in an <img> tag (on the docs site and on GitHub) and shows its
// final frame when the reader prefers reduced motion.
//
// The scenes and screenshots are captured from real runs; see
// hack/demos/README.md for how to record them again. Run from the repo
// root: go run ./hack/demos (or make docs-demos).
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Brand colours (https://openchack.com/brand/), on the dark theme.
const (
	night = "#0B1A2E" // terminal background
	ink   = "#13263F" // window title bar
	mist  = "#E6EEF6" // text
	haze  = "#9FB4CC" // secondary text
	slate = "#5A6B80" // window buttons
	teal  = "#35D0BA" // prompt and fix links
)

var severityColour = map[string]string{
	"critical": "#FF6B6B",
	"high":     "#F4A259",
	"medium":   "#F2C94C",
	"low":      "#7CC4FA",
	"info":     haze,
}

// Terminal layout, in SVG user units. The font is any monospace one; every
// line gets textLength = its length × charW, so columns line up whichever
// font the reader's system picks.
const (
	cols   = 92
	fontPx = 13.0
	charW  = 7.8 // 0.6em, the usual monospace advance
	lineH  = 20.0
	padX   = 20.0
	padTop = 18.0
	padBot = 18.0
	barH   = 32.0
)

// tempo stretches every time in the demos: typing, pauses and how long each
// screen stays up. At 1 the demos were too fast to follow the first time
// (issue #64); 3 is a third of that speed.
const tempo = 3.0

// typeCPS is the typing speed, in characters a second, before the
// small, human unevenness typingSchedule adds.
const typeCPS = 28.0 / tempo

// dashboardTotal is the dashboard demo's loop, in seconds.
const dashboardTotal = 15 * tempo

func main() {
	log.SetFlags(0)
	for _, name := range []string{"files", "render", "cluster"} {
		src := filepath.Join("hack", "demos", "scenes", name+".txt")
		data, err := os.ReadFile(src) // #nosec G304 -- fixed path under hack/demos
		if err != nil {
			log.Fatal(err)
		}
		svg := terminal(parseScene(string(data)))
		writeSVG(filepath.Join("docs", "images", "demo-"+name+".svg"), svg)
	}
	writeSVG(filepath.Join("docs", "images", "demo-dashboard.svg"), dashboard(filepath.Join("hack", "demos", "dashboard")))
}

func writeSVG(path, svg string) {
	if err := os.WriteFile(path, []byte(svg), 0o600); err != nil { // #nosec G306 -- a public docs image
		log.Fatal(err)
	}
	fmt.Println("wrote", path)
}

// scene is one terminal session: a title and the commands typed, each
// with the output it printed.
type scene struct {
	title string
	steps []step
}

type step struct {
	command string
	output  []string
}

// parseScene reads "# title: ..." metadata, "$ command" lines and the
// output lines after each command. An output line ending in a tab and "!"
// is shown emphasized, such as the field a finding is about.
func parseScene(src string) scene {
	var sc scene
	for _, line := range strings.Split(strings.TrimRight(src, "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "# title: "):
			sc.title = strings.TrimPrefix(line, "# title: ")
		case strings.HasPrefix(line, "$ "):
			sc.steps = append(sc.steps, step{command: strings.TrimPrefix(line, "$ ")})
		case len(sc.steps) > 0:
			last := &sc.steps[len(sc.steps)-1]
			last.output = append(last.output, line)
		}
	}
	return sc
}

// wrap breaks s into lines of at most width characters at spaces, the way
// a terminal of that width would show it; continuation lines are indented
// by indent spaces.
func wrap(s string, width, indent int) []string {
	if len(s) <= width {
		return []string{s}
	}
	var out []string
	prefix := ""
	for len(prefix)+len(s) > width {
		limit := width - len(prefix)
		cut := strings.LastIndex(s[:limit], " ")
		if cut <= 0 {
			cut = limit
		}
		out = append(out, prefix+s[:cut])
		s = strings.TrimLeft(s[cut:], " ")
		prefix = strings.Repeat(" ", indent)
	}
	return append(out, prefix+s)
}

// timeline collects one CSS animation per element, all sharing one loop.
type timeline struct {
	total float64 // seconds per loop
	css   strings.Builder
	n     int
}

// appear gives a fresh class that keeps an element hidden until at (seconds
// into the loop), shows it until the loop fades out, and returns the class.
// Without animation (prefers-reduced-motion) the element is simply shown.
func (t *timeline) appear(at float64) string {
	t.n++
	cls := fmt.Sprintf("a%d", t.n)
	p := pct(at, t.total)
	fmt.Fprintf(&t.css, ".%s{animation:k%d %.2fs linear infinite}@keyframes k%d{0%%,%.3f%%{opacity:0}%.3f%%,96%%{opacity:1}100%%{opacity:0}}\n",
		cls, t.n, t.total, t.n, max(p-0.001, 0), p)
	return cls
}

// window gives a class that shows an element only from from to to
// (seconds into the loop). Without animation it's hidden.
func (t *timeline) window(from, to float64) string {
	t.n++
	cls := fmt.Sprintf("a%d", t.n)
	fmt.Fprintf(&t.css, ".%s{opacity:0;animation:k%d %.2fs linear infinite}@keyframes k%d{0%%,%.3f%%{opacity:0}%.3f%%,%.3f%%{opacity:1}%.3f%%,100%%{opacity:0}}\n",
		cls, t.n, t.total, t.n, max(pct(from, t.total)-0.001, 0), pct(from, t.total), pct(to, t.total), pct(to, t.total)+0.001)
	return cls
}

// typing gives a class for the cover that slides off text as it's typed:
// from start, a chunk at a time, as typingSchedule says.
func (t *timeline) typing(start float64, text string) string {
	t.n++
	cls := fmt.Sprintf("a%d", t.n)
	at, _ := typingSchedule(text)
	fmt.Fprintf(&t.css, ".%s{animation:k%d %.2fs step-end infinite}@keyframes k%d{0%%{transform:translateX(0)}", cls, t.n, t.total, t.n)
	shown := 0
	for i, c := range typingChunks(text) {
		shown += len(c)
		fmt.Fprintf(&t.css, "%.3f%%{transform:translateX(%.1fpx)}", pct(start+at[i], t.total), float64(shown)*charW)
	}
	t.css.WriteString("}\n")
	return cls
}

func pct(at, total float64) float64 { return at / total * 100 }

// typingChunks splits text the way a person types it, so a demo shows it
// as readable pieces rather than one even stream of letters: a short word
// at a time, and a long one a sound at a time (in|stan|ces), breaking
// before punctuation (data|base|.yaml). A space goes with the word after
// it. The chunks join back to text.
func typingChunks(text string) []string {
	var out []string
	for i, word := range strings.SplitAfter(text, " ") {
		lead := ""
		if i > 0 {
			lead = " "
		}
		word = strings.TrimSuffix(word, " ")
		if word == "" {
			if lead != "" {
				out = append(out, lead)
			}
			continue
		}
		pieces := []string{word}
		if len(word) > 5 {
			pieces = nil
			for _, part := range splitBefore(word, "./=:") {
				if len(part) <= 5 {
					pieces = append(pieces, part)
					continue
				}
				pieces = append(pieces, sounds(part)...)
			}
		}
		pieces[0] = lead + pieces[0]
		out = append(out, pieces...)
	}
	return out
}

// splitBefore splits s before each byte in seps, except at the start.
func splitBefore(s, seps string) []string {
	var out []string
	start := 0
	for i := 1; i < len(s); i++ {
		if strings.IndexByte(seps, s[i]) >= 0 {
			out = append(out, s[start:i])
			start = i
		}
	}
	return append(out, s[start:])
}

func isVowel(c byte) bool { return strings.IndexByte("aeiouyAEIOUY", c) >= 0 }

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// sounds splits a word into rough syllables: before a lone consonant
// between vowels (da|ta), after the first of several (in|stan), then joins
// neighbours while they stay within four letters (data|base).
func sounds(w string) []string {
	lead := len(w) - len(strings.TrimLeftFunc(w, func(r rune) bool { return !isLetter(byte(r)) }))
	if lead > 0 {
		out := sounds(w[lead:])
		out[0] = w[:lead] + out[0]
		return out
	}
	var cuts []int
	for i := 1; i < len(w); i++ {
		if !isLetter(w[i]) || isVowel(w[i]) || !isVowel(w[i-1]) {
			continue
		}
		// w[i] starts a consonant run after a vowel.
		j := i
		for j < len(w) && isLetter(w[j]) && !isVowel(w[j]) {
			j++
		}
		if j == len(w) || !isLetter(w[j]) {
			continue
		}
		if j-i == 1 {
			cuts = append(cuts, i)
		} else {
			cuts = append(cuts, i+1)
		}
	}
	var syl []string
	prev := 0
	for _, c := range cuts {
		syl = append(syl, w[prev:c])
		prev = c
	}
	syl = append(syl, w[prev:])
	var out []string
	for _, s := range syl {
		if n := len(out); n > 0 && len(out[n-1])+len(s) <= 4 {
			out[n-1] += s
			continue
		}
		out = append(out, s)
	}
	return out
}

// typingSchedule says when each of text's typingChunks appears, in seconds
// after typing starts, and when the typing is done. A chunk takes as long
// as its letters at typeCPS, a little more for some (people don't type
// evenly), and a short beat comes before each new word.
func typingSchedule(text string) (at []float64, end float64) {
	t := 0.0
	for i, c := range typingChunks(text) {
		if strings.HasPrefix(c, " ") {
			t += 0.12 * tempo / 3
		}
		// A fixed pattern, so the demo renders the same every time.
		uneven := []float64{0, 0.18, 0.05, 0.25, 0.1}[i%5]
		t += float64(len(c)) / typeCPS * (1 + uneven)
		at = append(at, t)
	}
	return at, t
}

var severityRe = regexp.MustCompile(`^\[(critical|high|medium|low|info)\]`)

// emphasis marks a scene line to show emphasized.
const emphasis = "\t!"

// renderLine is one output line as SVG text: severity tags and fix links
// in colour, emphasized lines in the critical colour, the rest plain.
func renderLine(line string, emph bool, x, y float64, cls string) string {
	esc := html.EscapeString
	var body string
	colour := mist
	switch {
	case emph:
		body = fmt.Sprintf(`<tspan fill="%s" font-weight="700">%s</tspan>`, severityColour["critical"], esc(line))
	case severityRe.MatchString(line):
		m := severityRe.FindStringSubmatch(line)
		tag := m[0]
		body = fmt.Sprintf(`<tspan fill="%s" font-weight="700">%s</tspan>%s`, severityColour[m[1]], esc(tag), esc(line[len(tag):]))
	case strings.HasPrefix(strings.TrimSpace(line), "fix: "):
		i := strings.Index(line, "fix: ")
		url := line[i+len("fix: "):]
		body = fmt.Sprintf(`%s<tspan fill="%s">fix: </tspan><tspan fill="%s" text-decoration="underline">%s</tspan>`, esc(line[:i]), haze, teal, esc(url))
	case strings.HasPrefix(line, "score: "):
		body = fmt.Sprintf(`<tspan font-weight="700">%s</tspan>`, esc(line))
	default:
		body = esc(line)
		if strings.HasPrefix(line, "NAME") || strings.HasSuffix(line, ":") {
			colour = haze
		}
	}
	return fmt.Sprintf(`<text class="%s" x="%.1f" y="%.1f" fill="%s" textLength="%.1f" lengthAdjust="spacingAndGlyphs">%s</text>`+"\n",
		cls, x, y, colour, float64(len(line))*charW, body)
}

// terminal renders a scene as an animated terminal window: each command is
// typed, its output appears, the critical finding's fix link is
// highlighted, then the loop starts again.
// row is one line of a terminal demo.
type row struct {
	text    string
	emph    bool
	command bool
	at      float64 // seconds into the loop when it appears
	typing  float64 // seconds it takes to type, for command rows
	highlit bool    // the fix link to draw attention to
}

// layout times a scene: when each row appears, and how long the loop is.
func layout(sc scene) (rows []row, total float64) {
	t := 0.8 * tempo
	lastFix := -1
	for _, st := range sc.steps {
		cmd := wrap("$ "+st.command, cols, 4)
		for i, l := range cmd {
			typed := strings.TrimLeft(l, " ")
			if i == 0 {
				typed = l[2:] // the prompt is already there
			}
			_, d := typingSchedule(typed)
			rows = append(rows, row{text: l, command: true, at: t, typing: d})
			t += d
		}
		t += 0.6 * tempo // Enter, then the command runs
		critical := false
		for _, out := range st.output {
			emph := strings.HasSuffix(out, emphasis)
			out = strings.TrimSuffix(out, emphasis)
			for _, l := range wrap(out, cols, 2) {
				if strings.HasPrefix(l, "[critical]") {
					critical = true
				}
				r := row{text: l, emph: emph, at: t}
				if critical && strings.HasPrefix(strings.TrimSpace(l), "fix: ") {
					critical = false
					lastFix = len(rows)
				}
				rows = append(rows, r)
				t += 0.04 * tempo
			}
		}
		t += 1.2 * tempo
	}
	if lastFix >= 0 {
		rows[lastFix].highlit = true
	}
	return rows, highlightAt(t) + 6.5*tempo
}

// highlightAt is when the fix link lights up, given when the last step ended.
func highlightAt(end float64) float64 { return end - 0.6*tempo }

func terminal(sc scene) string {
	rows, total := layout(sc)
	tl := &timeline{total: total}
	hl := total - 6.5*tempo

	width := padX*2 + cols*charW
	height := barH + padTop + float64(len(rows))*lineH + padBot
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img" aria-labelledby="t">`+"\n", width, height, width, height)
	fmt.Fprintf(&b, "<title id=\"t\">%s</title>\n", html.EscapeString(sc.title+": "+describe(sc)))
	body := &strings.Builder{}
	fmt.Fprintf(body, `<rect width="%.0f" height="%.0f" rx="10" fill="%s"/>`+"\n", width, height, night)
	fmt.Fprintf(body, `<path d="M0 10a10 10 0 0 1 10-10h%.0fa10 10 0 0 1 10 10v%.0fH0z" fill="%s"/>`+"\n", width-20, barH-10, ink)
	for i := 0; i < 3; i++ {
		fmt.Fprintf(body, `<circle cx="%.0f" cy="%.0f" r="6" fill="%s"/>`+"\n", 20+float64(i)*20, barH/2, slate)
	}
	fmt.Fprintf(body, `<text x="%.0f" y="%.0f" fill="%s" font-size="12" text-anchor="middle">%s</text>`+"\n", width/2, barH/2+4, haze, html.EscapeString(sc.title))

	for i, r := range rows {
		y := barH + padTop + float64(i)*lineH + fontPx
		if r.highlit {
			cls := tl.appear(hl)
			fmt.Fprintf(body, `<rect class="%s" x="%.1f" y="%.1f" width="%.1f" height="%.0f" rx="4" fill="%s" fill-opacity="0.16" stroke="%s" stroke-opacity="0.7"/>`+"\n",
				cls, padX-6, y-fontPx-3, float64(len(r.text))*charW+12, lineH+2, teal, teal)
		}
		if !r.command {
			body.WriteString(renderLine(r.text, r.emph, padX, y, tl.appear(r.at)))
			continue
		}
		show := tl.appear(r.at - 0.25*tempo)
		cmdText := r.text
		x := padX
		if strings.HasPrefix(cmdText, "$ ") {
			fmt.Fprintf(body, `<text class="%s" x="%.1f" y="%.1f" fill="%s" font-weight="700">$</text>`+"\n", show, x, y, teal)
			cmdText = cmdText[2:]
			x += 2 * charW
		} else {
			cmdText = strings.TrimLeft(cmdText, " ")
			x += float64(len(r.text)-len(cmdText)) * charW
		}
		fmt.Fprintf(body, `<text class="%s" x="%.1f" y="%.1f" fill="%s" textLength="%.1f" lengthAdjust="spacingAndGlyphs">%s</text>`+"\n",
			show, x, y, mist, float64(len(cmdText))*charW, html.EscapeString(cmdText))
		// The cover hides what isn't typed yet and carries the cursor.
		cover := tl.typing(r.at, cmdText)
		visible := tl.window(r.at-0.25*tempo, r.at+r.typing+0.6*tempo)
		fmt.Fprintf(body, `<g class="%s"><g class="%s"><rect x="%.1f" y="%.1f" width="%.1f" height="%.0f" fill="%s"/><rect x="%.1f" y="%.1f" width="%.1f" height="%.0f" fill="%s" class="cursor"/></g></g>`+"\n",
			visible, cover, x, y-fontPx, float64(len(cmdText))*charW+charW*2, lineH, night, x, y-fontPx+1, charW, fontPx+4, teal)
	}
	fmt.Fprintf(&b, "<style>\ntext{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,'DejaVu Sans Mono',monospace;font-size:%.0fpx;white-space:pre}\n.cursor{animation:blink 1s steps(1) infinite}@keyframes blink{50%%{opacity:0}}\n%s@media (prefers-reduced-motion:reduce){*{animation:none!important}}\n</style>\n", fontPx, tl.css.String())
	b.WriteString(body.String())
	b.WriteString(outline(width, height, 10))
	b.WriteString("</svg>\n")
	return b.String()
}

// describe is the scene as plain text, for screen readers.
// outline draws a thin border around a window, on top of everything else.
// The windows' backgrounds match the docs site's dark background, so
// without it a demo has no visible edge there (issue #48). Slate on night
// is above 3:1, and the stroke sits inside the viewBox so none of it is
// clipped.
func outline(w, h, rx float64) string {
	const sw = 1.5
	return fmt.Sprintf(`<rect class="outline" x="%.2f" y="%.2f" width="%.1f" height="%.1f" rx="%.2f" fill="none" stroke="%s" stroke-width="%.1f"/>`+"\n",
		sw/2, sw/2, w-sw, h-sw, rx-sw/2, slate, sw)
}

func describe(sc scene) string {
	var parts []string
	for _, st := range sc.steps {
		parts = append(parts, "runs "+st.command)
		for _, o := range st.output {
			o = strings.TrimSuffix(o, emphasis)
			if severityRe.MatchString(o) || strings.HasPrefix(o, "score: ") || strings.HasPrefix(strings.TrimSpace(o), "fix: ") {
				parts = append(parts, strings.TrimSpace(o))
			}
		}
	}
	return strings.Join(parts, "; ")
}

// pointer positions captured with the screenshots (record/shots.mjs).
type box struct{ X, Y, W, H float64 }

// dashboard renders the dashboard demo: the controller's dashboard, hiding
// accepted findings, opening the critical finding's fix link, and the
// best-practice page it leads to, in a browser window.
func dashboard(dir string) string {
	img := func(name string) string {
		data, err := os.ReadFile(filepath.Join(dir, name)) // #nosec G304 -- fixed path under hack/demos
		if err != nil {
			log.Fatal(err)
		}
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pointer.json")) // #nosec G304 -- fixed path under hack/demos
	if err != nil {
		log.Fatal(err)
	}
	var ptr struct{ HideAck, FixLink box }
	if err := json.Unmarshal(raw, &ptr); err != nil {
		log.Fatal(err)
	}

	const w, h, bar = 1280.0, 720.0, 44.0
	tl := &timeline{total: dashboardTotal}
	var css, body strings.Builder

	// Frames: the full list, accepted findings hidden, then the fix page.
	f2 := tl.appear(4.2 * tempo)
	f3 := tl.appear(8.4 * tempo)
	urlDash := "localhost:8082"
	urlDoc := "xscan.openchack.com/recommendations/aws/rds-instance/#no-public-access"

	fmt.Fprintf(&body, `<rect width="%.0f" height="%.0f" rx="12" fill="%s"/>`+"\n", w, h+bar, ink)
	for i := 0; i < 3; i++ {
		fmt.Fprintf(&body, `<circle cx="%.0f" cy="%.0f" r="7" fill="%s"/>`+"\n", 24+float64(i)*22, bar/2, slate)
	}
	fmt.Fprintf(&body, `<rect x="110" y="9" width="%.0f" height="26" rx="13" fill="%s"/>`+"\n", w-220, night)
	fmt.Fprintf(&body, `<text x="130" y="27" fill="%s" class="url">%s</text>`+"\n", haze, urlDash)
	fmt.Fprintf(&body, `<rect class="%s" x="112" y="11" width="%.0f" height="22" rx="11" fill="%s"/><text class="%s" x="130" y="27" fill="%s">%s</text>`+"\n", f3, w-224, night, f3, haze, urlDoc)
	fmt.Fprintf(&body, `<g transform="translate(0 %.0f)">`+"\n", bar)
	fmt.Fprintf(&body, `<image href="%s" width="%.0f" height="%.0f"/>`+"\n", img("1-dashboard.jpg"), w, h)
	fmt.Fprintf(&body, `<image class="%s" href="%s" width="%.0f" height="%.0f"/>`+"\n", f2, img("2-open-findings.jpg"), w, h)
	fmt.Fprintf(&body, `<image class="%s" href="%s" width="%.0f" height="%.0f"/>`+"\n", f3, img("3-best-practice.jpg"), w, h)

	// The pointer: in from the right, clicks "Hide acknowledged", then the
	// critical finding's "how to fix" link, then rests on the fix page.
	ax, ay := ptr.HideAck.X+ptr.HideAck.W/2, ptr.HideAck.Y+ptr.HideAck.H/2
	fx, fy := ptr.FixLink.X+ptr.FixLink.W/2, ptr.FixLink.Y+ptr.FixLink.H/2
	at := func(s float64) float64 { return pct(s*tempo, tl.total) }
	fmt.Fprintf(&css, ".ptr{animation:ptr %.0fs infinite ease-in-out}@keyframes ptr{0%%,%.2f%%{transform:translate(%.0fpx,%.0fpx);opacity:0}%.2f%%{opacity:1}%.2f%%,%.2f%%{transform:translate(%.0fpx,%.0fpx);opacity:1}%.2f%%,%.2f%%{transform:translate(%.0fpx,%.0fpx);opacity:1}%.2f%%,100%%{transform:translate(%.0fpx,%.0fpx);opacity:0}}\n",
		tl.total, at(1.2), w-80, h-120, at(1.6), at(3.6), at(4.4), ax, ay, at(7.4), at(8.4), fx, fy, at(8.9), fx, fy)
	fmt.Fprintf(&css, ".click1,.click2{transform-box:fill-box;transform-origin:center;opacity:0}.click1{animation:c1 %.0fs infinite}.click2{animation:c2 %.0fs infinite}@keyframes c1{0%%,%.2f%%{transform:scale(.1);opacity:0}%.2f%%{transform:scale(.2);opacity:.9}%.2f%%,100%%{transform:scale(1);opacity:0}}@keyframes c2{0%%,%.2f%%{transform:scale(.1);opacity:0}%.2f%%{transform:scale(.2);opacity:.9}%.2f%%,100%%{transform:scale(1);opacity:0}}\n",
		tl.total, tl.total, at(4.0), at(4.05), at(4.6), at(8.0), at(8.05), at(8.6))
	fmt.Fprintf(&body, `<circle class="click1" cx="%.1f" cy="%.1f" r="24" fill="none" stroke="%s" stroke-width="3"/>`+"\n", ax, ay, teal)
	fmt.Fprintf(&body, `<circle class="click2" cx="%.1f" cy="%.1f" r="24" fill="none" stroke="%s" stroke-width="3"/>`+"\n", fx, fy, teal)
	fmt.Fprintf(&body, `<g class="ptr"><path d="M0 0v22l6-5 4 9 4-2-4-9h8z" fill="#fff" stroke="%s" stroke-width="1.5" stroke-linejoin="round"/></g>`+"\n", night)
	body.WriteString("</g>\n")

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img" aria-labelledby="t">`+"\n", w, h+bar, w, h+bar)
	b.WriteString("<title id=\"t\">The xscan dashboard in a cluster: hiding accepted findings leaves the publicly accessible orders-db database (critical) and a Pod using a latest image tag; its how-to-fix link opens the RDS Instance best-practice page.</title>\n")
	fmt.Fprintf(&b, "<style>\ntext{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;font-size:14px}\n%s%s.ptr{opacity:0}@media (prefers-reduced-motion:reduce){*{animation:none!important}}\n</style>\n", tl.css.String(), css.String())
	b.WriteString(body.String())
	b.WriteString(outline(w, h+bar, 12))
	b.WriteString("</svg>\n")
	return b.String()
}
