// Package webui exposes the built single-page app.
package webui

import "embed"

//go:embed all:dist
var Dist embed.FS
