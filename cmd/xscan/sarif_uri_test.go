package main

import (
	"runtime"
	"testing"
)

// sarifURI keeps relative paths relative and turns absolute ones into
// file:// URIs, on Windows too, where an absolute path starts with a drive
// letter rather than a slash.
func TestSarifURI(t *testing.T) {
	cases := map[string]string{
		"manifests/db.yaml":    "manifests/db.yaml",
		"./manifests/db.yaml":  "manifests/db.yaml",
		"/repo/my manifests/x": "file:///repo/my%20manifests/x",
	}
	if runtime.GOOS == "windows" {
		cases[`manifests\db.yaml`] = "manifests/db.yaml"
		cases[`C:\repo\db.yaml`] = "file:///C:/repo/db.yaml"
	}
	for in, want := range cases {
		if got := sarifURI(in); got != want {
			t.Errorf("sarifURI(%q) = %q, want %q", in, got, want)
		}
	}
}
