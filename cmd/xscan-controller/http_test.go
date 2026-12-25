package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestWebUIHandler proves the controller serves the embedded report viewer
// itself at "/" — this is what makes it reachable at the same origin as
// /violations with zero configuration, the whole point of embedding it
// rather than leaving it a fully standalone static file.
func TestWebUIHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	webUIHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	if !strings.Contains(rec.Body.String(), "/violations") {
		t.Error("served page doesn't reference /violations")
	}
}
