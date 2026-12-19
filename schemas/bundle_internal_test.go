package schemas

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestBundleKeepsLocalDefs checks that a local $defs entry wins over the common one of the same name,
// while other common definitions are merged with their transitive dependencies.
func TestBundleKeepsLocalDefs(t *testing.T) {
	src := []byte(`{
		"title": "Probe",
		"type": "object",
		"properties": {
			"tier": {"$ref": "../common.schema.json#/$defs/Tier"},
			"item": {"$ref": "../common.schema.json#/$defs/Item"}
		},
		"$defs": {"Tier": {"type": "string", "enum": ["localonly"]}}
	}`)
	out, err := bundle(src)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	defs := doc["$defs"].(map[string]any)
	wantTier := map[string]any{"type": "string", "enum": []any{"localonly"}}
	if !reflect.DeepEqual(defs["Tier"], wantTier) {
		t.Errorf("local Tier overwritten: got %v", defs["Tier"])
	}
	common, err := commonDefs()
	if err != nil {
		t.Fatal(err)
	}
	wantItem, err := json.Marshal(common["Item"])
	if err != nil {
		t.Fatal(err)
	}
	var wantItemValue any
	if err := json.Unmarshal(wantItem, &wantItemValue); err != nil {
		t.Fatal(err)
	}
	// Bundling strips goJSONSchema (codegen-only), so the expected def is the common one without it.
	walk(wantItemValue, func(m map[string]any) { delete(m, "goJSONSchema") })
	if !reflect.DeepEqual(defs["Item"], wantItemValue) {
		t.Errorf("common Item not merged unchanged (apart from goJSONSchema)")
	}
	for _, dep := range []string{"Anchor", "SubtaskID", "HunkID"} {
		if _, ok := defs[dep]; !ok {
			t.Errorf("transitive dependency %s not merged", dep)
		}
	}
	walk(doc, func(m map[string]any) {
		ref, ok := m["$ref"].(string)
		if !ok {
			return
		}
		name, local := strings.CutPrefix(ref, localRefPrefix)
		if _, found := defs[name]; !local || !found {
			t.Errorf("ref %q does not resolve in bundled $defs", ref)
		}
	})
}

// TestBundleUnresolvedRefsErrorIsStable checks that the error names every unresolved ref, sorted,
// and is identical on every call.
func TestBundleUnresolvedRefsErrorIsStable(t *testing.T) {
	src := []byte(`{
		"title": "Probe",
		"type": "object",
		"properties": {
			"a": {"$ref": "#/$defs/MissingB"},
			"b": {"$ref": "../common.schema.json#/$defs/MissingA"}
		}
	}`)
	_, firstErr := bundle(src)
	if firstErr == nil {
		t.Fatal("bundle with unresolved refs returned no error")
	}
	want := `unresolved refs ["#/$defs/MissingA" "#/$defs/MissingB"]`
	if firstErr.Error() != want {
		t.Errorf("error = %q, want %q", firstErr.Error(), want)
	}
	for i := range 50 {
		_, err := bundle(src)
		if err == nil || err.Error() != firstErr.Error() {
			t.Fatalf("call %d: error %v, want %q", i, err, firstErr.Error())
		}
	}
}

// TestBundleStripsGoJSONSchemaEveryCall bundles a definition that carries goJSONSchema hints twice
// and checks that both results are stripped and identical.
func TestBundleStripsGoJSONSchemaEveryCall(t *testing.T) {
	src := []byte(`{
		"title": "Probe",
		"type": "object",
		"properties": {"finding": {"$ref": "../common.schema.json#/$defs/Finding"}}
	}`)
	first, err := bundle(src)
	if err != nil {
		t.Fatal(err)
	}
	second, err := bundle(src)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Error("two bundles of the same schema differ")
	}
	for i, out := range []json.RawMessage{first, second} {
		var doc map[string]any
		if err := json.Unmarshal(out, &doc); err != nil {
			t.Fatal(err)
		}
		if _, ok := doc["$defs"].(map[string]any)["Finding"]; !ok {
			t.Fatalf("bundle %d: Finding not merged", i+1)
		}
		walk(doc, func(m map[string]any) {
			if _, ok := m["goJSONSchema"]; ok {
				t.Errorf("bundle %d: goJSONSchema key kept", i+1)
			}
		})
	}
}
