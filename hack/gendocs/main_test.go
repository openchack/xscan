package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openchack/xscan"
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
	rules := []*xscan.Rule{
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
	// Rule IDs link to the rule's source file.
	if !strings.Contains(got, repoURL+"/blob/main/rules/aws/s3/Bucket/no-public-acl.yaml") {
		t.Error("rule source link missing")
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
