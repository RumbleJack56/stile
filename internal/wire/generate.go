// Package wire contains generated API and MCP wire structs (from schemas/) plus normalization helpers.
// It imports no internal Stile packages.
package wire

//go:generate sh -c "go tool go-jsonschema --only-models --struct-name-from-title -p wire --tags json --capitalization ID --capitalization IDs --capitalization SHA --capitalization URL --capitalization OID --capitalization MS --capitalization OK --capitalization TOML --capitalization USD --capitalization API -o schema.gen.go ../../schemas/common.schema.json ../../schemas/agent/*.json ../../schemas/api/*.json"
