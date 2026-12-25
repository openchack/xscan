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
