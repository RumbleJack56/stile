// Package plugin embeds the Claude Code plugin assets and materializes them by content hash.
package plugin

import "embed"

//go:embed all:.claude-plugin all:agents all:skills
var files embed.FS

// Embedded returns the embedded plugin filesystem.
func Embedded() embed.FS {
	return files
}
