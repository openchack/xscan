// Package xscan holds the data built into both binaries: the rule set
// (rules/), the rule schema (schemas/) and the Controller's report viewer
// (web/). It's here, at the module root, because go:embed can't reach
// parent directories. The engine that uses it is internal/engine.
package xscan

import (
	"embed"
	"io/fs"
)

//go:embed rules
var embeddedRules embed.FS

// DefaultRules returns the rule set built into the binary, rooted so that
// rule IDs (e.g. "kubernetes/Pod/no-latest-tag") resolve directly.
func DefaultRules() fs.FS {
	sub, err := fs.Sub(embeddedRules, "rules")
	if err != nil {
		panic(err)
	}
	return sub
}

// RuleSchemaJSON is schemas/rule.schema.json, the JSON Schema every rule
// file must match.
//
//go:embed schemas/rule.schema.json
var RuleSchemaJSON []byte

// WebUIIndexHTML is the report viewer (web/index.html), embedded so
// xscan-controller can serve it directly from the same HTTP server as
// /violations — same origin means the page's default fetch needs no
// configured URL at all.
//
//go:embed web/index.html
var WebUIIndexHTML []byte
