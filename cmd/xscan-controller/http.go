package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	xscan "github.com/openchack/xscan"
	"github.com/openchack/xscan/internal/engine"
)

// violationsResponse is the /violations response body: the current score
// plus every watched object's results. This replaces the previous bare
// []Result array — an intentional, breaking API shape change so the score
// (computed here, after exceptions are applied) can be reported alongside
// the results it was computed from.
type violationsResponse struct {
	Score   int      `json:"score"`
	Results []Result `json:"results"`
	// RuleErrors lists custom rules the controller couldn't load or watch
	// for. Left out when there are none.
	RuleErrors []RuleProblem `json:"ruleErrors,omitempty"`
}

// violationsHandler serves the store's current results, annotated with any
// matching exceptions, plus the resulting score, as JSON — the report API
// the web/ report viewer reads from. It's a read-only endpoint with no
// auth/cookies involved, so allowing any origin is a reasonable default;
// CORS is what lets the viewer also run standalone, on a different origin,
// for local dev (see webUIHandler for the normal case).
//
// exceptions may be nil (the feature is disabled via
// -exceptions-configmap-selector) — equivalent to no exception ever
// matching. affectScore controls whether an acknowledged violation still
// counts toward the score (-exceptions-affect-score; defaults to false,
// i.e. excluded). rules may be nil, meaning no rule problems to report.
func violationsHandler(store *Store, exceptions *ExceptionStore, affectScore bool, rules *RuleStatus) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		score, results := buildReport(store, exceptions, affectScore, time.Now())
		_, ruleErrors := rules.Get()

		resp := violationsResponse{
			Score:      score,
			Results:    results,
			RuleErrors: ruleErrors,
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
}

// buildReport computes the current score and per-object results, annotated
// against exceptions as of now — the one place this computation happens, so
// violationsHandler and the OTel metrics callbacks (see otel.go) can't drift
// apart. exceptions may be nil (the feature is disabled), equivalent to no
// exception ever matching. affectScore controls whether an acknowledged
// violation still counts toward the score.
func buildReport(store *Store, exceptions *ExceptionStore, affectScore bool, now time.Time) (score int, results []Result) {
	results = store.All()

	var excList []engine.Exception
	if exceptions != nil {
		excList = exceptions.All()
	}

	var allViolations []engine.Violation
	for ri := range results {
		// Copy the violations slice before mutating: results[ri].Violations
		// shares its backing array with Store's own internal map entry
		// (Store.All returns the slice as stored, not a deep copy), so
		// writing through it directly would permanently graft
		// Acknowledged/AckReason/AckLink onto the Store's canonical
		// data — including a stale "acknowledged" bit that never clears
		// if the matching exception is later removed, since nothing
		// would reset it back to false on a future request.
		violations := make([]engine.Violation, len(results[ri].Violations))
		copy(violations, results[ri].Violations)
		results[ri].Violations = violations

		engine.AcknowledgeViolations(violations, excList, results[ri].Namespace, results[ri].Name, now)
		allViolations = append(allViolations, violations...)
	}

	score = engine.NewReport(engine.ScoringViolations(allViolations, affectScore)).Score
	return score, results
}

// webUIHandler serves the embedded report viewer at "/" — same origin as
// /violations, so its default fetch needs no configured URL at all.
func webUIHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := w.Write(xscan.WebUIIndexHTML); err != nil {
			log.Printf("xscan-controller: writing web UI response: %v", err)
		}
	})
}
