package xscan

import _ "embed"

// WebUIIndexHTML is the report viewer (web/index.html), embedded so
// xscan-controller can serve it directly from the same HTTP server as
// /violations — same origin means the page's default fetch needs no
// configured URL at all.
//
//go:embed web/index.html
var WebUIIndexHTML []byte
