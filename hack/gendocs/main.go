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
	"strings"
)

const repoURL = "https://github.com/openchack/xscan"

// weight is nav order for pages the file tree can't imply on its own,
// keyed by the page's site path (as produced by hugoPath below). Anything
// not listed sorts after these, alphabetically by title.
var weight = map[string]int{
	"":                          1, // home
	"components/":               10,
	"components/rules/":         1,
	"components/cli/":           2,
	"components/controller/":    3,
	"components/web/":           4,
	"guides/workload-identity/": 45,
	"rule-schema/":              50,
	"architecture/":             60,
	"limitations/":              70,
	"releasing/":                80,
	"contributing/":             90,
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

	srcs := []string{"README.md", "CONTRIBUTING.md"}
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

	if err := copyFile(filepath.Join("docs", "architecture.html"), filepath.Join(static, "architecture.html")); err != nil {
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
	out := fmt.Sprintf("---\ntitle: %q\nweight: %d\n---\n\n%s", title, weight[dest], body)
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
// (docs/rule-schema.md) and section homes (docs/rules/README.md) produce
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

	// docs/architecture.html is the one non-markdown doc — a static asset,
	// linked relative to the *linking* page's own URL depth (a leading "/"
	// link isn't baseURL-prefixed by Hugo, which breaks under a subpath
	// like GitHub Pages' /xscan/).
	if resolved == "docs/architecture.html" {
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
	data, err := os.ReadFile(src) // #nosec G304 -- src/dst are always hardcoded paths passed by run() (docs/architecture.html, web/index.html, web/demo-violations.json), never external input
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o600) // #nosec G703
}
