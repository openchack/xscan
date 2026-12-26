package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	xscan "github.com/openchack/xscan"
)

func TestVersionFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-version"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	if got := stdout.String(); !strings.Contains(got, "xscan") {
		t.Errorf("stdout = %q, want it to mention xscan", got)
	}
}

func TestGated(t *testing.T) {
	var clean []xscan.Violation
	oneHigh := []xscan.Violation{{Severity: "high"}}

	tests := []struct {
		name           string
		countable      []xscan.Violation
		score          int
		minScore       int
		failOnSeverity string
		want           bool
	}{
		{"no gates, clean report passes", clean, 100, -1, "", false},
		{"no gates, any violation fails", oneHigh, 88, -1, "", true},
		{"min-score gate: below threshold fails", oneHigh, 88, 90, "", true},
		{"min-score gate: at/above threshold passes", oneHigh, 88, 80, "", false},
		{"fail-on-severity gate: meets threshold fails", oneHigh, 88, -1, "high", true},
		{"fail-on-severity gate: below threshold passes", oneHigh, 88, -1, "critical", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := gated(tt.score, tt.countable, tt.minScore, tt.failOnSeverity)
			if got != tt.want {
				t.Errorf("gated(...) = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCollectManifestFiles(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.yaml"), "a")
	mustWrite(t, filepath.Join(dir, "b.yml"), "b")
	mustWrite(t, filepath.Join(dir, "notes.txt"), "ignore me")
	mustMkdir(t, filepath.Join(dir, "nested"))
	mustWrite(t, filepath.Join(dir, "nested", "c.yaml"), "c")

	otherDir := t.TempDir()
	singleFile := filepath.Join(otherDir, "solo.yaml")
	mustWrite(t, singleFile, "solo")

	files, err := collectManifestFiles([]string{dir, singleFile})
	if err != nil {
		t.Fatalf("collectManifestFiles: %v", err)
	}

	want := map[string]bool{
		filepath.Join(dir, "a.yaml"):           true,
		filepath.Join(dir, "b.yml"):            true,
		filepath.Join(dir, "nested", "c.yaml"): true,
		singleFile:                             true,
	}
	if len(files) != len(want) {
		t.Fatalf("got %d files, want %d: %v", len(files), len(want), files)
	}
	for _, f := range files {
		if !want[f] {
			t.Errorf("unexpected file collected: %s", f)
		}
	}
}

func TestCollectManifestFilesMissingPath(t *testing.T) {
	if _, err := collectManifestFiles([]string{"/no/such/path"}); err == nil {
		t.Error("expected an error for a nonexistent path, got nil")
	}
}

func TestPrintReportText(t *testing.T) {
	report := xscan.NewReport([]xscan.Violation{
		{RuleID: "kubernetes/Pod/no-latest-tag", Severity: "medium", Message: "bad image"},
	})

	var buf bytes.Buffer
	if err := printReport(&buf, report, "text"); err != nil {
		t.Fatalf("printReport: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "kubernetes/Pod/no-latest-tag") || !strings.Contains(out, "bad image") {
		t.Errorf("text report missing expected content: %s", out)
	}
	if !strings.Contains(out, "score:") {
		t.Errorf("text report missing score line: %s", out)
	}
}

func TestPrintReportCleanText(t *testing.T) {
	var buf bytes.Buffer
	if err := printReport(&buf, xscan.NewReport(nil), "text"); err != nil {
		t.Fatalf("printReport: %v", err)
	}
	if !strings.Contains(buf.String(), "no issues found") {
		t.Errorf("expected a clean report to say so, got: %s", buf.String())
	}
}

func TestPrintReportJSON(t *testing.T) {
	report := xscan.NewReport([]xscan.Violation{
		{RuleID: "aws/s3/Bucket/no-public-acl", Severity: "high", Message: "public bucket"},
	})

	var buf bytes.Buffer
	if err := printReport(&buf, report, "json"); err != nil {
		t.Fatalf("printReport: %v", err)
	}

	var decoded xscan.Report
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("output isn't valid JSON: %v\n%s", err, buf.String())
	}
	if decoded.Score != report.Score || len(decoded.Violations) != 1 {
		t.Errorf("decoded report = %+v, want %+v", decoded, report)
	}
}

func TestPrintReportUnknownFormat(t *testing.T) {
	var buf bytes.Buffer
	if err := printReport(&buf, xscan.NewReport(nil), "xml"); err == nil {
		t.Error("expected an error for an unknown format, got nil")
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
}
