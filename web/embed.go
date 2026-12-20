// Package web embeds the single-page big-screen frontend into the Go binary so
// the whole product ships as one container with no external static files.
package web

import "embed"

// FS holds index.html and the assets/ directory.
//
//go:embed index.html assets
var FS embed.FS
