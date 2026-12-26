package main

import (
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
