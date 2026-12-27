package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openchack/xscan/internal/engine"
)

func TestHugoPath(t *testing.T) {
	cases := map[string]string{
		"README.md":                         "",
		"docs/getting-started.md":           "getting-started/",
		"docs/guides/README.md":             "guides/",
		"docs/guides/ci-pipelines.md":       "guides/ci-pipelines/",
		"docs/contributing/README.md":       "contributing/",
		"docs/contributing/rules.md":        "contributing/rules/",
		"docs/reference/rule-schema.md":     "reference/rule-schema/",
		"docs/contributing/releasing.md":    "contributing/releasing/",
		"docs/contributing/CONTRIBUTING.md": "contributing/contributing/",
	}
	for src, want := range cases {
		if got := hugoPath(src); got != want {
			t.Errorf("hugoPath(%q) = %q, want %q", src, got, want)
		}
	}
}

// The root CONTRIBUTING.md is GitHub's entry point and only points into
// docs/contributing/; links to it must land on the site's contributing
// section, not 404.
func TestRewriteLinkRootContributing(t *testing.T) {
	if got := rewriteLink(".", "", "CONTRIBUTING.md"); got != "/contributing/" {
		t.Errorf("got %q, want /contributing/", got)
	}
}

func TestRewriteLinkArchitectureHTML(t *testing.T) {
	got := rewriteLink("docs/contributing", "contributing/architecture/", "architecture.html")
	if got != "../../architecture.html" {
		t.Errorf("got %q, want ../../architecture.html", got)
	}
}

// Images in docs/images/ are served by the site itself (site/hugo.toml
// mounts the folder at /images/), so the README's demos show on the site
// too, instead of linking to a github.com page about the file.
func TestRewriteLinkDocsImage(t *testing.T) {
	for _, tc := range []struct{ srcDir, dest, target, want string }{
		{".", "", "docs/images/demo-files.svg", "images/demo-files.svg"},
		{"docs", "getting-started/", "images/demo-files.svg", "../images/demo-files.svg"},
	} {
		if got := rewriteLink(tc.srcDir, tc.dest, tc.target); got != tc.want {
			t.Errorf("rewriteLink(%q, %q, %q) = %q, want %q", tc.srcDir, tc.dest, tc.target, got, tc.want)
		}
	}
}

func TestStripBadges(t *testing.T) {
	in := "\n[![CI](x)](y)\n[![Release](x)](y)\n\nxscan finds problems.\n"
	got := stripBadges(in)
	if strings.Contains(got, "[![") {
		t.Errorf("badges not stripped: %q", got)
	}
	if !strings.Contains(got, "xscan finds problems.") {
		t.Errorf("body lost: %q", got)
	}
}

func TestRuleCatalog(t *testing.T) {
	rules := []*engine.Rule{
		{ID: "kubernetes/Pod/no-latest-tag", Title: `Image must not use "latest"`, Severity: "medium", Description: "Pinning matters.\n"},
		{ID: "aws/s3/Bucket/no-public-acl", Title: "S3 bucket must not be public", Severity: "critical"},
		{ID: "aws/iam/Policy/no-wildcard-action", Title: "No wildcard | actions", Severity: "high"},
	}
	got := ruleCatalog(rules)

	for _, want := range []string{
		"## AWS",
		"## Kubernetes",
		"`aws/s3/Bucket/no-public-acl`",
		"S3 bucket must not be public",
		"critical",
		`No wildcard \| actions`, // pipes escaped so the table doesn't break
		"3 rules",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("catalog missing %q:\n%s", want, got)
		}
	}
	// Groups are alphabetical, and rules within a group are sorted by ID.
	if strings.Index(got, "## AWS") > strings.Index(got, "## Kubernetes") {
		t.Error("groups not sorted")
	}
	if strings.Index(got, "aws/iam/") > strings.Index(got, "aws/s3/") {
		t.Error("rules within group not sorted by ID")
	}
	// Rule IDs link to the rule's own docs page.
	if !strings.Contains(got, "[`aws/s3/Bucket/no-public-acl`](/reference/rules/aws/s3/bucket/no-public-acl/)") {
		t.Errorf("rule page link missing:\n%s", got)
	}
}

// Every top-level nav section with child pages folds, so the sidebar
// shows just the section titles until the reader opens one.
func TestGenPageCollapsesTopSections(t *testing.T) {
	t.Chdir("../..") // source paths are repo-relative
	for _, src := range []string{"docs/guides/README.md", "docs/recommendations/README.md", "docs/recommendations/azure/README.md", "docs/recommendations/aws/README.md", "docs/recommendations/gcp/README.md", "docs/reference/README.md", "docs/contributing/README.md"} {
		content := t.TempDir()
		if err := genPage(src, content); err != nil {
			t.Fatalf("genPage(%q): %v", src, err)
		}
		out, err := os.ReadFile(filepath.Join(content, destFilePath(src)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), "\nbookCollapseSection: true\n") {
			t.Errorf("%s: front matter lacks bookCollapseSection: true", src)
		}
	}
}

// Released xscan binaries embed remediation links to the old
// /guides/workload-identity/ page, so that URL must keep resolving after
// the content moved to the per-cloud recommendations pages.
func TestGenPageKeepsOldWorkloadIdentityURL(t *testing.T) {
	t.Chdir("../..") // source paths are repo-relative
	content := t.TempDir()
	src := "docs/recommendations/README.md"
	if err := genPage(src, content); err != nil {
		t.Fatalf("genPage(%q): %v", src, err)
	}
	out, err := os.ReadFile(filepath.Join(content, destFilePath(src)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "\naliases: [\"/guides/workload-identity/\"]\n") {
		t.Errorf("front matter lacks alias for /guides/workload-identity/:\n%s", out)
	}
}

// Recommendations sits just above Contributing in the sidebar: after every
// other top-level page, before the developer docs.
func TestRecommendationsNavOrder(t *testing.T) {
	r := weight["recommendations/"]
	for p, w := range weight {
		if strings.Count(p, "/") != 1 || p == "recommendations/" {
			continue
		}
		if p == "contributing/" {
			if w <= r {
				t.Errorf("contributing/ (%d) should sort after recommendations/ (%d)", w, r)
			}
		} else if w >= r {
			t.Errorf("%s (%d) should sort before recommendations/ (%d)", p, w, r)
		}
	}
}

func TestPageDescription(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{
			name: "first prose paragraph, markdown stripped",
			body: "\n**xscan finds [misconfigurations](x.md) in `Crossplane` resources.**\n\n## What is xscan?\n\nMore.\n",
			want: "xscan finds misconfigurations in Crossplane resources.",
		},
		{
			name: "skips code blocks, headings, tables and lists",
			body: "```\nxscan [flags] <path>\n```\n\n## Usage\n\n| a | b |\n|---|---|\n\n- item\n\nScans files or directories.\n",
			want: "Scans files or directories.",
		},
		{
			name: "explicit override wins",
			body: "<!-- description: Run xscan in CI. -->\n\nSomething else entirely.\n",
			want: "Run xscan in CI.",
		},
		{
			name: "long text is cut at a sentence end",
			body: strings.Repeat("Alpha beta gamma delta. ", 5) + strings.Repeat("Epsilon zeta eta theta iota kappa. ", 5) + "\n",
			want: strings.TrimSpace(strings.Repeat("Alpha beta gamma delta. ", 5) + strings.Repeat("Epsilon zeta eta theta iota kappa. ", 1)),
		},
		{
			name: "no sentence end in range: cut at a word with an ellipsis",
			body: strings.Repeat("word ", 60) + "\n",
			want: strings.TrimSpace(strings.Repeat("word ", 32)) + "…",
		},
		{
			name: "nothing usable",
			body: "```\ncode only\n```\n",
			want: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := pageDescription(c.body)
			if got != c.want {
				t.Errorf("pageDescription() =\n  %q\nwant\n  %q", got, c.want)
			}
			if len([]rune(got)) > maxDescription {
				t.Errorf("description is %d chars, over %d", len([]rune(got)), maxDescription)
			}
		})
	}
}

func TestStripDescriptionComment(t *testing.T) {
	got := stripDescriptionComment("<!-- description: Run xscan in CI. -->\n\nBody.\n")
	if strings.Contains(got, "description:") || !strings.Contains(got, "Body.") {
		t.Errorf("got %q", got)
	}
}

func TestGenPageWritesDescription(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("docs/guides", 0o750); err != nil {
		t.Fatal(err)
	}
	src := "# Scan in CI\n\n<!-- description: Block risky manifests in CI. -->\n\nRunning xscan on every pull request.\n"
	if err := os.WriteFile("docs/guides/ci.md", []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := genPage("docs/guides/ci.md", "out"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("out/guides/ci.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "description: \"Block risky manifests in CI.\"\n") {
		t.Errorf("front matter has no description:\n%s", got)
	}
	if strings.Contains(string(got), "<!-- description") {
		t.Errorf("override comment leaked into the page:\n%s", got)
	}
}

const sampleFeature = `Feature: Scan AWS S3 Bucket resources

  Background:
    Given the rule "aws/s3/Bucket/no-public-acl" is loaded

  Scenario: Detect a public-read ACL on an S3 Bucket
    Given the following Kubernetes manifest:
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: my-bucket
      spec:
        forProvider:
          acl: public-read
      """
    When I scan the manifest
    Then the scan should report 1 violation

  Scenario: Allow a private ACL on an S3 Bucket
    Given the following Kubernetes manifest:
      """
      apiVersion: s3.aws.upbound.io/v1beta1
      kind: Bucket
      metadata:
        name: my-bucket
      spec:
        forProvider:
          acl: private
      """
    When I scan the manifest
    Then the scan should report 0 violations
`

func TestParseFeatureExamples(t *testing.T) {
	got := parseFeatureExamples(sampleFeature)
	if len(got) != 2 {
		t.Fatalf("got %d examples, want 2: %+v", len(got), got)
	}
	if got[0].Name != "Detect a public-read ACL on an S3 Bucket" || got[0].Violations != 1 {
		t.Errorf("first example = %+v", got[0])
	}
	if got[1].Violations != 0 || !strings.Contains(got[1].YAML, "acl: private") {
		t.Errorf("second example = %+v", got[1])
	}
	// The docstring's Gherkin indentation is removed, the YAML's own kept.
	if !strings.HasPrefix(got[0].YAML, "apiVersion: s3.aws.upbound.io/v1beta1\nkind: Bucket\n") || !strings.Contains(got[0].YAML, "\n  name: my-bucket\n") {
		t.Errorf("YAML not de-indented correctly:\n%s", got[0].YAML)
	}
}

func TestRulePage(t *testing.T) {
	rule := &engine.Rule{
		ID:          "aws/s3/Bucket/no-public-acl",
		Title:       "S3 Bucket must not use a public-read ACL",
		Description: "A publicly readable bucket ACL exposes objects to anyone.\n",
		Severity:    "high",
		Likelihood:  "high",
		Category:    "access-control",
		ResourceSelectors: []engine.ResourceSelector{
			{ApiGroup: "s3.aws.upbound.io", Version: "*", Kind: "Bucket"},
		},
		Check: engine.Check{Path: "spec.forProvider.acl", Operator: "in", Value: []interface{}{"public-read", "public-read-write"}},
		Remediation: engine.Remediation{
			Message: `Bucket "{{ .resource.metadata.name }}" has ACL "{{ .value }}", which allows public access.`,
			Links:   []string{"https://xscan.openchack.com/recommendations/aws/providerconfig/#workload-identity", "https://docs.aws.amazon.com/s3/"},
		},
	}
	page := rulePage(rule, parseFeatureExamples(sampleFeature))

	for _, want := range []string{
		"title: \"S3 Bucket must not use a public-read ACL\"",
		"bookHidden: true",
		"description: ",
		"`aws/s3/Bucket/no-public-acl`",
		"**Severity:** high",
		"A publicly readable bucket ACL exposes objects to anyone.",
		"`Bucket` (`s3.aws.upbound.io`)",
		"`spec.forProvider.acl`",
		"is one of `public-read`, `public-read-write`",
		"## Example that fails",
		"acl: public-read",
		// The output shown is what xscan really prints for the example.
		"[high] aws/s3/Bucket/no-public-acl (Bucket my-bucket): Bucket \"my-bucket\" has ACL \"public-read\", which allows public access.",
		"## Example that passes",
		"acl: private",
		// Links to this site become site paths; others stay absolute.
		"](/recommendations/aws/providerconfig/#workload-identity)",
		"](https://docs.aws.amazon.com/s3/)",
		"--fail-on-severity high",
		"ruleId: aws/s3/Bucket/no-public-acl",
		repoURL + "/blob/main/rules/aws/s3/Bucket/no-public-acl.yaml",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rule page missing %q:\n%s", want, page)
		}
	}
}

func TestRulePageWithoutExamples(t *testing.T) {
	rule := &engine.Rule{ID: "x/Y/z", Title: "T", Severity: "low", Check: engine.Check{Path: "a.b", Operator: "exists"}}
	page := rulePage(rule, nil)
	if strings.Contains(page, "## Example") {
		t.Errorf("no examples, but the page has an example section:\n%s", page)
	}
	if !strings.Contains(page, "is set") {
		t.Errorf("exists operator not described:\n%s", page)
	}
}

func TestRuleURL(t *testing.T) {
	if got := ruleURL("aws/s3/Bucket/no-public-acl"); got != "/reference/rules/aws/s3/bucket/no-public-acl/" {
		t.Errorf("ruleURL = %q", got)
	}
}

func TestDescribeCheck(t *testing.T) {
	cases := map[string]engine.Check{
		"equals `true`":                 {Operator: "equals", Value: true},
		"is anything other than `x`":    {Operator: "notEquals", Value: "x"},
		"is one of `a`, `b`":            {Operator: "in", Value: []interface{}{"a", "b"}},
		"is not one of `a`":             {Operator: "notIn", Value: []interface{}{"a"}},
		"is set":                        {Operator: "exists"},
		"is not set":                    {Operator: "notExists"},
		"matches the pattern `^x`":      {Operator: "matches", Value: "^x"},
		"doesn't match the pattern `y`": {Operator: "notMatches", Value: "y"},
	}
	for want, c := range cases {
		if got := describeCondition(c.Operator, c.Value); got != want {
			t.Errorf("describeCondition(%s, %v) = %q, want %q", c.Operator, c.Value, got, want)
		}
	}
}

// The README's title is an HTML <h1> holding the logo (for GitHub). On the
// site the top bar already shows the logo, so the home page takes its
// title from the image's alt text and drops the HTML heading.
func TestSplitTitleHTMLHeading(t *testing.T) {
	src := "<h1><a href=\"https://xscan.openchack.com/\"><picture>\n" +
		"  <source media=\"(prefers-color-scheme: dark)\" srcset=\"docs/images/xscan-logo-dark.svg\">\n" +
		"  <img src=\"docs/images/xscan-logo.svg\" height=\"48\" alt=\"xscan\">\n" +
		"</picture></a></h1>\n\nSecurity scanner.\n"
	title, body := splitTitle(src)
	if title != "xscan" {
		t.Errorf("title = %q, want xscan", title)
	}
	if body != "\nSecurity scanner.\n" {
		t.Errorf("body = %q, want the text after the heading", body)
	}
}

func TestSplitTitleMarkdownHeading(t *testing.T) {
	title, body := splitTitle("# Scan in CI\n\nRun it.\n")
	if title != "Scan in CI" || body != "\nRun it.\n" {
		t.Errorf("got %q, %q", title, body)
	}
}

// The real README, end to end: the home page's front matter title is plain
// "xscan" and no raw heading HTML reaches the page.
func TestGenPageReadmeTitle(t *testing.T) {
	t.Chdir("../..") // source paths are repo-relative
	content := t.TempDir()
	if err := genPage("README.md", content); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(filepath.Join(content, "_index.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "---\ntitle: \"xscan\"\n") {
		t.Errorf("front matter title is not \"xscan\":\n%.300s", out)
	}
	for _, s := range []string{"<h1", "<picture", "</h1>"} {
		if strings.Contains(string(out), s) {
			t.Errorf("home page contains %q:\n%.300s", s, out)
		}
	}
}
