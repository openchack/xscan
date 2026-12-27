package engine

import "testing"

func TestNewReportScoring(t *testing.T) {
	tests := []struct {
		name       string
		violations []Violation
		wantScore  int
	}{
		{
			name:       "no violations scores 100",
			violations: nil,
			wantScore:  100,
		},
		{
			name:       "critical impact x high likelihood deducts 15",
			violations: []Violation{{Severity: "critical", Likelihood: "high"}},
			wantScore:  85,
		},
		{
			name:       "unset likelihood defaults to medium (weight 2)",
			violations: []Violation{{Severity: "medium", Likelihood: ""}},
			wantScore:  94, // impact 3 x default likelihood 2 = 6
		},
		{
			name:       "unknown severity contributes zero risk",
			violations: []Violation{{Severity: "bogus", Likelihood: "high"}},
			wantScore:  100,
		},
		{
			name: "score floors at zero rather than going negative",
			violations: []Violation{
				{Severity: "critical", Likelihood: "high"},
				{Severity: "critical", Likelihood: "high"},
				{Severity: "critical", Likelihood: "high"},
				{Severity: "critical", Likelihood: "high"},
				{Severity: "critical", Likelihood: "high"},
				{Severity: "critical", Likelihood: "high"},
				{Severity: "critical", Likelihood: "high"},
			},
			wantScore: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := NewReport(tt.violations)
			if report.Score != tt.wantScore {
				t.Errorf("score = %d, want %d", report.Score, tt.wantScore)
			}
		})
	}
}

func TestNewReportNeverReturnsNilViolations(t *testing.T) {
	report := NewReport(nil)
	if report.Violations == nil {
		t.Error("Report.Violations should be an empty slice, not nil, so JSON encodes it as [] rather than null")
	}
}

func TestIsKnownSeverity(t *testing.T) {
	for _, s := range []string{"critical", "high", "medium", "low", "info"} {
		if !IsKnownSeverity(s) {
			t.Errorf("IsKnownSeverity(%q) = false, want true", s)
		}
	}
	if IsKnownSeverity("bogus") {
		t.Error("IsKnownSeverity(\"bogus\") = true, want false")
	}
}

func TestSeverityMeetsThreshold(t *testing.T) {
	tests := []struct {
		severity  string
		threshold string
		want      bool
	}{
		{"critical", "high", true},
		{"high", "high", true},
		{"medium", "high", false},
		{"info", "low", false},
		{"critical", "bogus", false},
		{"bogus", "high", false},
	}

	for _, tt := range tests {
		got := SeverityMeetsThreshold(tt.severity, tt.threshold)
		if got != tt.want {
			t.Errorf("SeverityMeetsThreshold(%q, %q) = %v, want %v", tt.severity, tt.threshold, got, tt.want)
		}
	}
}

func TestViolationSummary(t *testing.T) {
	v := Violation{RuleID: "aws/s3/Bucket/no-public-acl", Severity: "high", Message: "Bucket is public."}
	if got := v.Summary(); got != "[high] aws/s3/Bucket/no-public-acl: Bucket is public." {
		t.Errorf("without resource: %q", got)
	}
	v.Resource = &ResourceRef{Kind: "Bucket", Name: "assets"}
	if got := v.Summary(); got != "[high] aws/s3/Bucket/no-public-acl (Bucket assets): Bucket is public." {
		t.Errorf("with resource: %q", got)
	}
}
