// Package schemas embeds the JSON Schema source of truth for API and MCP wire types.
package schemas

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

//go:embed common.schema.json agent/*.json api/*.json
var FS embed.FS

const (
	commonRefPrefix = "../common.schema.json#/$defs/"
	localRefPrefix  = "#/$defs/"
)

// AgentTool returns the input and output schemas of one MCP tool, each self-contained:
// common definitions it needs are copied into its root $defs and goJSONSchema hints are removed.
func AgentTool(name string) (in, out json.RawMessage, err error) {
	inRaw, err := fs.ReadFile(FS, "agent/"+name+".in.json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fmt.Errorf("unknown agent tool %q", name)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read agent tool %q: %w", name, err)
	}
	outRaw, err := fs.ReadFile(FS, "agent/"+name+".out.json")
	if err != nil {
		return nil, nil, fmt.Errorf("read agent tool %q: %w", name, err)
	}
	if in, err = bundle(inRaw); err != nil {
		return nil, nil, fmt.Errorf("agent tool %q input: %w", name, err)
	}
	if out, err = bundle(outRaw); err != nil {
		return nil, nil, fmt.Errorf("agent tool %q output: %w", name, err)
	}
	return in, out, nil
}

// commonDefs returns the $defs of common.schema.json, freshly decoded so callers may mutate it.
func commonDefs() (map[string]any, error) {
	raw, err := fs.ReadFile(FS, "common.schema.json")
	if err != nil {
		return nil, fmt.Errorf("read common schema: %w", err)
	}
	doc, err := decode(raw)
	if err != nil {
		return nil, fmt.Errorf("parse common schema: %w", err)
	}
	defs, ok := doc["$defs"].(map[string]any)
	if !ok {
		return nil, errors.New("common schema has no $defs object")
	}
	return defs, nil
}

// bundle merges into raw's root $defs every common definition it reaches, transitively.
// Each call decodes its own copies of both documents, so bundles never share state.
func bundle(raw []byte) (json.RawMessage, error) {
	doc, err := decode(raw)
	if err != nil {
		return nil, fmt.Errorf("parse schema: %w", err)
	}
	common, err := commonDefs()
	if err != nil {
		return nil, err
	}
	walk(doc, func(m map[string]any) {
		if s, ok := m["$ref"].(string); ok {
			if name, found := strings.CutPrefix(s, commonRefPrefix); found {
				m["$ref"] = localRefPrefix + name
			}
		}
	})
	defs, ok := doc["$defs"].(map[string]any)
	if !ok {
		defs = map[string]any{}
		doc["$defs"] = defs
	}
	pending, err := refNames(doc)
	if err != nil {
		return nil, err
	}
	missing := map[string]bool{}
	for len(pending) > 0 {
		name := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if _, local := defs[name]; local {
			continue
		}
		def, ok := common[name]
		if !ok {
			missing[localRefPrefix+name] = true
			continue
		}
		defs[name] = def
		more, err := refNames(def)
		if err != nil {
			return nil, err
		}
		pending = append(pending, more...)
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("unresolved refs %q", slices.Sorted(maps.Keys(missing)))
	}
	walk(doc, func(m map[string]any) {
		delete(m, "goJSONSchema")
	})
	return json.Marshal(doc)
}

// refNames returns the definition names referenced by every $ref under v.
// A $ref that is not local to the schema document is an error; all such refs are listed sorted.
func refNames(v any) ([]string, error) {
	var names, nonLocal []string
	walk(v, func(m map[string]any) {
		s, ok := m["$ref"].(string)
		if !ok {
			return
		}
		if name, local := strings.CutPrefix(s, localRefPrefix); local {
			names = append(names, name)
		} else {
			nonLocal = append(nonLocal, s)
		}
	})
	if len(nonLocal) > 0 {
		slices.Sort(nonLocal)
		return nil, fmt.Errorf("refs not local to the schema %q", slices.Compact(nonLocal))
	}
	return names, nil
}

// walk calls fn on every JSON object under v, including v itself.
func walk(v any, fn func(map[string]any)) {
	switch t := v.(type) {
	case map[string]any:
		fn(t)
		for _, child := range t {
			walk(child, fn)
		}
	case []any:
		for _, child := range t {
			walk(child, fn)
		}
	}
}

func decode(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	return doc, nil
}
