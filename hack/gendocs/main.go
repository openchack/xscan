// Command gendocs regenerates site/content/ + site/static/ from docs/*.md
// and the root README.md/CONTRIBUTING.md — the docs site is built FROM
// these, never hand-duplicated. Run via `make docs-build`/`docs-serve`.
//
// The point of doing this in Go rather than a hand-maintained per-file
// link table: every internal markdown link is rewritten by resolving where
// it actually points in the repo and computing its site URL from that —
// not by matching a hardcoded pattern. Add a new doc, link to it normally
// (a relative path, like you would on GitHub), and it just works with no
// change here. The only thing that ever needs a manual touch below is nav
// order (weight) for a genuinely new top-level page — order is a judgment
// call the file tree can't express on its own.
package main

import (
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/openchack/xscan"
)

const repoURL = "https://github.com/openchack/xscan"

// weight is nav order for pages the file tree can't imply on its own,
// keyed by the page's site path (as produced by hugoPath below). Anything
// not listed sorts after these, alphabetically by title.
var weight = map[string]int{
	"":                              1, // home: what xscan is, the problem, how it solves it
	"getting-started/":              10,
	"guides/":                       20,
	"guides/ci-pipelines/":          1,
	"guides/cluster-monitoring/":    2,
	"guides/exceptions/":            3,
	"guides/custom-rules/":          4,
	"guides/ai-assistants/":         5,
	"reference/":                    30,
	"reference/rules/":              1,
	"reference/cli/":                2,
	"reference/controller/":         3,
	"reference/rule-schema/":        4,
	"limitations/":                  40,
	"security/":                     50,
	"recommendations/":              60, // just above contributing
	"recommendations/azure/":        1,
	"recommendations/aws/":          2,
	"recommendations/gcp/":          3,
	"contributing/":                 90, // developer docs live under this one section
	"contributing/rules/":           1,
	"contributing/cli/":             2,
	"contributing/controller/":      3,
	"contributing/web/":             4,
	"contributing/architecture/":    5,
	"contributing/dev-limitations/": 6,
	"contributing/releasing/":       7,
}

// collapsed sections get a fold toggle in the nav: they start folded unless
// the reader is on the section or one of its pages, so the sidebar shows
// the top-level sections at a glance instead of every page at once.
var collapsed = map[string]bool{
	"guides/":                true,
	"recommendations/":       true,
	"recommendations/azure/": true,
	"recommendations/aws/":   true,
	"recommendations/gcp/":   true,
	"reference/":             true,
	"contributing/":          true,
}

// aliases are old URLs a page must keep answering, as Hugo redirects.
// Released xscan binaries embed remediation links, so a moved page keeps
// its old URL here rather than 404ing for users on older versions.
var aliases = map[string][]string{
	"recommendations/": {"/guides/workload-identity/"},
}

// providerNames is how each top-level rules/ directory is titled in the
// generated rule catalog. Unlisted directories fall back to their own name.
var providerNames = map[string]string{
	"aws":        "AWS",
	"azure":      "Azure",
	"gcp":        "Google Cloud",
	"helm":       "Helm",
	"kubernetes": "Kubernetes",
	"vault":      "Vault",
}

var linkRe = regexp.MustCompile(`\]\(([^)]+)\)`)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run assumes it's invoked from the repo root (`go run ./hack/gendocs`,
// which `go run` executes from the caller's cwd, not the package's dir).
func run() error {
	content := filepath.Join("site", "content")
	static := filepath.Join("site", "static")
	if err := os.RemoveAll(content); err != nil {
		return err
	}
	if err := os.RemoveAll(static); err != nil {
		return err
	}
	if err := os.MkdirAll(content, 0o750); err != nil {
		return err
	}
	if err := os.MkdirAll(static, 0o750); err != nil {
		return err
	}

	// The root CONTRIBUTING.md only points GitHub visitors at
	// docs/contributing/, which is the real (site) contributing section.
	srcs := []string{"README.md"}
	err := filepath.WalkDir("docs", func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			srcs = append(srcs, p)
		}
		return nil
	})
	if err != nil {
		return err
	}

	for _, src := range srcs {
		if err := genPage(src, content); err != nil {
			return fmt.Errorf("%s: %w", src, err)
		}
	}

	if err := copyFile(filepath.Join("docs", "contributing", "architecture.html"), filepath.Join(static, "architecture.html")); err != nil {
		return err
	}

	// The rule catalog is generated from rules/ itself, so the list of what
	// xscan checks can never drift from what it actually ships.
	rules, err := xscan.LoadRules(xscan.DefaultRules())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(content, "reference"), 0o750); err != nil {
		return err
	}
	catalogBody := ruleCatalog(rules)
	catalogDescription := fmt.Sprintf("All %d xscan security rules for Crossplane on AWS, Azure and GCP, and for Kubernetes, Helm and Vault, with severity and what each checks.", len(rules))
	catalog := fmt.Sprintf("---\ntitle: %q\nweight: %d\ndescription: %q\n---\n\n%s", "Rule catalog", weight["reference/rules/"], catalogDescription, catalogBody)
	if err := os.WriteFile(filepath.Join(content, "reference", "rules.md"), []byte(catalog), 0o600); err != nil { // #nosec G703 -- fixed path under site/content
		return err
	}

	// The live demo: web/index.html itself (so the docs site always runs the
	// exact same viewer xscan-controller embeds, not a hand-kept copy),
	// served with its bundled example data via its own ?demo= query-param
	// support (see web/index.html) rather than a live controller.
	if err := os.MkdirAll(filepath.Join(static, "demo"), 0o750); err != nil {
		return err
	}
	if err := copyFile(filepath.Join("web", "index.html"), filepath.Join(static, "demo", "index.html")); err != nil {
		return err
	}
	if err := copyFile(filepath.Join("web", "demo-violations.json"), filepath.Join(static, "demo", "violations.json")); err != nil {
		return err
	}

	// CNAME tells GitHub Pages which custom domain to serve the published
	// site under (see .github/workflows/docs.yml's deploy-pages step).
	// Written here, not committed directly under site/static/, because this
	// function os.RemoveAll(static)s the whole directory on every run.
	if err := os.WriteFile(filepath.Join(static, "CNAME"), []byte("xscan.openchack.com\n"), 0o600); err != nil { // #nosec G304 G703 -- destination is a fixed, hardcoded path, never external input
		return err
	}

	fmt.Printf("generated %s and %s\n", content, static)
	return nil
}

// genPage renders one source markdown file into its Hugo content page.
func genPage(src, content string) error {
	data, err := os.ReadFile(src) // #nosec G304 -- src always comes from this file's own WalkDir("docs") or the fixed README.md/CONTRIBUTING.md list, never external input
	if err != nil {
		return err
	}
	lines := strings.SplitN(string(data), "\n", 2)
	title := strings.TrimPrefix(lines[0], "# ")
	body := ""
	if len(lines) > 1 {
		body = lines[1]
	}

	if src == "README.md" {
		// Badges are for the GitHub repo page; on the site they're noise
		// above the first sentence a new user reads.
		body = stripBadges(body)
	}

	description := pageDescription(body)
	body = stripDescriptionComment(body)

	dest := hugoPath(src)
	destFile := filepath.Join(content, destFilePath(src))

	srcDir := path.Dir(src)
	body = linkRe.ReplaceAllStringFunc(body, func(m string) string {
		target := linkRe.FindStringSubmatch(m)[1]
		return "](" + rewriteLink(srcDir, dest, target) + ")"
	})

	if err := os.MkdirAll(filepath.Dir(destFile), 0o750); err != nil {
		return err
	}
	// sourcePath lets layouts/_partials/docs/inject/toc-after.html link
	// "View page source" straight at the doc's real source file, not the
	// generated copy under site/content/ (which isn't committed at all).
	front := fmt.Sprintf("title: %q\nweight: %d\nsourcePath: %q\n", title, weight[dest], src)
	if description != "" {
		front += fmt.Sprintf("description: %q\n", description)
	}
	if collapsed[dest] {
		front += "bookCollapseSection: true\n"
	}
	if a := aliases[dest]; len(a) > 0 {
		quoted := make([]string, len(a))
		for i, u := range a {
			quoted[i] = fmt.Sprintf("%q", u)
		}
		front += "aliases: [" + strings.Join(quoted, ", ") + "]\n"
	}
	out := "---\n" + front + "---\n\n" + body
	return os.WriteFile(destFile, []byte(out), 0o600) // #nosec G304 G703 -- destFile is computed from src by destFilePath, rooted under site/content, never external input
}

// hugoPath maps a repo-relative doc source path to its site *URL* path
// (trailing slash, "" for home) — the one mechanical rule everything else
// is built on: README.md is its directory's index, CONTRIBUTING.md is a
// "contributing/" child of it, anything else keeps its own name.
func hugoPath(repoPath string) string {
	switch {
	case repoPath == "README.md":
		return ""
	case repoPath == "CONTRIBUTING.md":
		return "contributing/"
	case strings.HasPrefix(repoPath, "docs/"):
		p := strings.TrimPrefix(repoPath, "docs/")
		dir := dirPrefix(p)
		base := path.Base(p)
		switch base {
		case "README.md":
			return dir
		case "CONTRIBUTING.md":
			return dir + "contributing/"
		default:
			return dir + strings.TrimSuffix(base, ".md") + "/"
		}
	}
	return ""
}

// destFilePath is hugoPath's counterpart for where the generated *file*
// actually lives — distinct from the URL because loose reference docs
// (docs/getting-started.md) and section homes (docs/guides/README.md) produce
// the same *kind* of URL but need different files (rule-schema.md vs.
// rules/_index.md).
func destFilePath(repoPath string) string {
	switch {
	case repoPath == "README.md":
		return "_index.md"
	case repoPath == "CONTRIBUTING.md":
		return "contributing.md"
	case strings.HasPrefix(repoPath, "docs/"):
		p := strings.TrimPrefix(repoPath, "docs/")
		dir := dirPrefix(p)
		switch base := path.Base(p); base {
		case "README.md":
			return dir + "_index.md"
		case "CONTRIBUTING.md":
			return dir + "contributing.md"
		default:
			return dir + base
		}
	}
	return ""
}

// dirPrefix is p's directory with a trailing slash, or "" if p has none.
func dirPrefix(p string) string {
	dir := path.Dir(p)
	if dir == "." {
		return ""
	}
	return dir + "/"
}

// rewriteLink resolves target (as written in the markdown source, relative
// to srcDir) against the repo tree and returns what it should point at on
// the site: another doc page becomes a site path, anything else becomes a
// github.com blob/tree URL. destPath is the *linking* page's own site path,
// needed only for the one link that points at a same-site static asset.
func rewriteLink(srcDir, destPath, target string) string {
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "#") {
		return target
	}
	file, anchor, _ := strings.Cut(target, "#")
	if anchor != "" {
		anchor = "#" + anchor
	}
	if file == "" {
		return target // pure same-page anchor
	}
	isDir := strings.HasSuffix(file, "/")
	resolved := path.Clean(path.Join(srcDir, file))

	// docs/contributing/architecture.html is the one non-markdown doc — a static asset,
	// linked relative to the *linking* page's own URL depth (a leading "/"
	// link isn't baseURL-prefixed by Hugo, which breaks under a subpath
	// like GitHub Pages' /xscan/).
	if resolved == "docs/contributing/architecture.html" {
		return strings.Repeat("../", urlDepth(destPath)) + "architecture.html" + anchor
	}

	if resolved == "README.md" || resolved == "CONTRIBUTING.md" || strings.HasPrefix(resolved, "docs/") && strings.HasSuffix(resolved, ".md") {
		return "/" + hugoPath(resolved) + anchor
	}

	if isDir {
		return repoURL + "/tree/main/" + resolved + anchor
	}
	return repoURL + "/blob/main/" + resolved + anchor
}

// urlDepth is how many "../" it takes to reach the site root from p's
// rendered URL — a section's own index page doesn't add a path segment for
// itself, a regular page does.
func urlDepth(p string) int {
	p = strings.TrimSuffix(p, "/")
	if p == "" {
		return 0
	}
	return strings.Count(p, "/") + 1
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src) // #nosec G304 -- src/dst are always hardcoded paths passed by run() (docs/contributing/architecture.html, web/index.html, web/demo-violations.json), never external input
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o600) // #nosec G703
}

// stripBadges drops the README's badge lines ("[![...") and the blank lines
// left directly above the first real paragraph.
func stripBadges(body string) string {
	var kept []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "[![") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.TrimLeft(strings.Join(kept, "\n"), "\n")
}

// ruleCatalog renders every rule as a markdown table per provider (the
// first segment of the rule ID), groups and rows both sorted.
func ruleCatalog(rules []*xscan.Rule) string {
	groups := map[string][]*xscan.Rule{}
	for _, r := range rules {
		top, _, _ := strings.Cut(r.ID, "/")
		groups[top] = append(groups[top], r)
	}
	names := make([]string, 0, len(groups))
	for g := range groups {
		names = append(names, g)
	}
	displayName := func(g string) string {
		if n, ok := providerNames[g]; ok {
			return n
		}
		return g
	}
	sort.Slice(names, func(i, j int) bool { return displayName(names[i]) < displayName(names[j]) })

	var b strings.Builder
	fmt.Fprintf(&b, "Every check xscan runs, built into both the CLI and the Controller. %d rules across %d providers.\n\n", len(rules), len(groups))
	b.WriteString("This page is generated from the [`rules/`](" + repoURL + "/tree/main/rules) directory on every docs build, so it always matches what xscan ships. Click a rule ID to see its full definition, including the exact field it checks and how to fix it.\n\n")
	b.WriteString("Severity is the impact if the issue is exploited: `critical`, `high`, `medium`, `low` or `info`. Use it with `--fail-on-severity` to choose what blocks a pipeline.\n")

	for _, g := range names {
		rs := groups[g]
		sort.Slice(rs, func(i, j int) bool { return rs[i].ID < rs[j].ID })
		fmt.Fprintf(&b, "\n## %s\n\n| Rule | Severity | What it checks |\n|---|---|---|\n", displayName(g))
		for _, r := range rs {
			fmt.Fprintf(&b, "| [`%s`](%s/blob/main/rules/%s.yaml) | %s | %s |\n",
				r.ID, repoURL, r.ID, r.Severity, tableCell(r.Title))
		}
	}
	return b.String()
}

// tableCell makes s safe inside a single markdown table cell.
func tableCell(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.ReplaceAll(s, "|", `\|`)
}

// maxDescription is the longest page description gendocs writes: about
// what search engines show in a result snippet before truncating it.
const maxDescription = 160

// descriptionCommentRe is the optional per-page override, written in the
// markdown source as <!-- description: ... --> so GitHub doesn't render it.
var descriptionCommentRe = regexp.MustCompile(`(?m)^<!--\s*description:\s*(.*?)\s*-->\s*\n?`)

var (
	mdLinkRe   = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	mdEmphRe   = regexp.MustCompile(`\*\*([^*]+)\*\*|\*([^*]+)\*|__([^_]+)__`)
	mdCodeRe   = regexp.MustCompile("`([^`]*)`")
	nonProseRe = regexp.MustCompile(`^(#|\||[-*+] |\d+\. |>|<|!\[|\[!\[)`)
)

// pageDescription is the meta description for a page body: its
// <!-- description: --> override if it has one, otherwise its first prose
// paragraph (skipping code, headings, tables, lists, quotes and HTML) as
// plain text, cut to maxDescription. Hugo's own fallback (.Summary) runs
// straight into headings and code blocks, which reads badly in a search
// result.
func pageDescription(body string) string {
	if m := descriptionCommentRe.FindStringSubmatch(body); m != nil {
		return truncateDescription(m[1])
	}

	inFence := false
	var para []string
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if trimmed == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		if len(para) == 0 && nonProseRe.MatchString(trimmed) {
			continue
		}
		para = append(para, trimmed)
	}
	return truncateDescription(plainText(strings.Join(para, " ")))
}

// plainText strips the inline markdown a description might contain.
func plainText(s string) string {
	s = mdLinkRe.ReplaceAllString(s, "$1")
	s = mdEmphRe.ReplaceAllString(s, "$1$2$3")
	s = mdCodeRe.ReplaceAllString(s, "$1")
	return strings.Join(strings.Fields(s), " ")
}

// truncateDescription cuts s to maxDescription runes: at the last sentence
// end if one falls in the back half, otherwise at a word, with an ellipsis.
func truncateDescription(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= maxDescription {
		return s
	}
	head := string(runes[:maxDescription])
	if i := strings.LastIndex(head+" ", ". "); i >= maxDescription/2 {
		return head[:i+1]
	}
	limit := maxDescription - 1 // room for the ellipsis
	cut := limit
	if runes[limit] != ' ' {
		cut = strings.LastIndex(string(runes[:limit]), " ")
		if cut < 0 {
			cut = limit
		}
		cut = len([]rune(string(runes[:limit])[:cut]))
	}
	return strings.TrimSpace(string(runes[:cut])) + "…"
}

// stripDescriptionComment removes the <!-- description: --> override from
// a page body, so it isn't carried into the generated page.
func stripDescriptionComment(body string) string {
	return descriptionCommentRe.ReplaceAllString(body, "")
}
