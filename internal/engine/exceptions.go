package engine

import (
	"fmt"
	"log"
	"time"

	"gopkg.in/yaml.v3"
)

// Exception records a risk-acceptance for violations matching its fields —
// loaded from a label-selected ConfigMap by the Controller (see
// cmd/xscan-controller/exceptions_reconciler.go), or from a local YAML file
// by the CLI (see cmd/xscan/main.go).
type Exception struct {
	RuleID         string `yaml:"ruleId"`    // required; "*" = any rule
	Namespace      string `yaml:"namespace"` // "" or "*" = any namespace
	Name           string `yaml:"name"`      // "" or "*" = any resource name
	Reason         string `yaml:"reason"`
	Link           string `yaml:"link"`
	AcknowledgedBy string `yaml:"acknowledgedBy"`
	// Expires is the raw "YYYY-MM-DD" string as parsed from YAML, kept
	// verbatim for display/debugging. Empty means the exception never
	// expires.
	Expires string `yaml:"expires"`
}

// expiresDateLayout is the expected format of Exception.Expires.
const expiresDateLayout = "2006-01-02"

// Matches reports whether this exception covers a violation of ruleID on
// the resource identified by namespace/name, as of now. RuleID must match
// exactly or be "*"; Namespace and Name match exactly, or "" / "*" match
// anything. An expired exception (now past the end of its Expires day)
// never matches. A malformed Expires also never matches — fail safe, so a
// typo in the date can't silently grant a permanent exception; malformed
// values are logged when the exception is first parsed (see
// ParseExceptions), not here.
func (e Exception) Matches(ruleID, namespace, name string, now time.Time) bool {
	if e.RuleID != "*" && e.RuleID != ruleID {
		return false
	}
	if e.Namespace != "" && e.Namespace != "*" && e.Namespace != namespace {
		return false
	}
	if e.Name != "" && e.Name != "*" && e.Name != name {
		return false
	}
	if e.Expires == "" {
		return true
	}

	expires, err := time.Parse(expiresDateLayout, e.Expires)
	if err != nil {
		return false
	}
	// An exception applies through the end of its Expires day: compare
	// against the start of the following day rather than the parsed
	// (midnight) instant itself.
	return now.Before(expires.Add(24 * time.Hour))
}

// exceptionsFile is the top-level YAML shape ParseExceptions expects. The
// "exceptions" wrapper key leaves room for a sibling schema-version key
// later without a breaking format change.
type exceptionsFile struct {
	Exceptions []Exception `yaml:"exceptions"`
}

// ParseExceptions unmarshals data (the value of one ConfigMap data key, or
// the contents of a local exceptions file for the CLI) as the exceptions
// YAML shape and validates every entry has a non-empty RuleID. A malformed
// Expires on an otherwise-valid entry is not a parse error — the exception
// is kept (so the rest of the entry's fields are still visible/debuggable)
// but logged as a warning, and it will never match (see Exception.Matches'
// fail-safe behavior).
func ParseExceptions(data string) ([]Exception, error) {
	var file exceptionsFile
	if err := yaml.Unmarshal([]byte(data), &file); err != nil {
		return nil, fmt.Errorf("parse exceptions: %w", err)
	}

	for i, e := range file.Exceptions {
		if e.RuleID == "" {
			return nil, fmt.Errorf("parse exceptions: entry %d: ruleId is required", i)
		}
		if e.Expires != "" {
			if _, err := time.Parse(expiresDateLayout, e.Expires); err != nil {
				log.Printf("exceptions: entry %d (ruleId %q): malformed expires %q (want YYYY-MM-DD), this exception will never match", i, e.RuleID, e.Expires)
			}
		}
	}

	return file.Exceptions, nil
}

// AcknowledgeViolations mutates violations in place, setting Acknowledged/
// AckReason/AckLink on every one matched by an exception. namespace/name
// identify the single resource all of violations came from (the Controller
// derives this from its reconcile request; the CLI from
// ResourceNamespaceName). First matching exception wins — which one "wins"
// among several matches doesn't matter since they'd all acknowledge the
// same violation the same way in practice. This is the one place either
// binary checks a violation against the loaded exceptions, so CLI and
// Controller behave identically.
func AcknowledgeViolations(violations []Violation, exceptions []Exception, namespace, name string, now time.Time) {
	for i := range violations {
		v := &violations[i]
		for _, exc := range exceptions {
			if exc.Matches(v.RuleID, namespace, name, now) {
				v.Acknowledged = true
				v.AckReason = exc.Reason
				v.AckLink = exc.Link
				break
			}
		}
	}
}

// ScoringViolations returns the subset of violations that should count
// toward a score/gate: all of them if affectScore is true (an acknowledged
// violation still has teeth), otherwise only the ones that aren't
// Acknowledged — the default, so an accepted risk doesn't keep dragging the
// score/gate down after it's been signed off.
func ScoringViolations(violations []Violation, affectScore bool) []Violation {
	if affectScore {
		return violations
	}

	var scoring []Violation
	for _, v := range violations {
		if !v.Acknowledged {
			scoring = append(scoring, v)
		}
	}
	return scoring
}
