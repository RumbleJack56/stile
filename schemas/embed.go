// Package schemas embeds the JSON Schema source of truth for API and MCP wire types.
package schemas

import "embed"

//go:embed common.schema.json agent/*.json api/*.json
var FS embed.FS
