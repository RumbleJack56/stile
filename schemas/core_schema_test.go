package schemas_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"stile/internal/core"
	"stile/internal/wire"
	"stile/schemas"
)

// mirrors maps each common.schema.json $def that mirrors a core struct to a zero value of that struct.
var mirrors = map[string]any{
	"Action":       core.Action{},
	"Anchor":       core.Anchor{},
	"ApplyCommit":  core.ApplyCommit{},
	"CheckRecord":  core.CheckRecord{},
	"CheckResult":  core.CheckResult{},
	"Directive":    core.Directive{},
	"Draft":        core.Draft{},
	"Event":        core.Event{},
	"Finding":      core.Finding{},
	"Grouping":     core.Grouping{},
	"Hunk":         core.Hunk{},
	"HunkDecision": core.HunkDecision{},
	"Item":         core.Item{},
	"LineRange":    core.LineRange{},
	"PlanReview":   core.PlanReview{},
	"Project":      core.Project{},
	"Proposal":     core.Proposal{},
	"ResearchRule": core.ResearchRule{},
	"Review":       core.Review{},
	"Revision":     core.Revision{},
	"RuleChange":   core.RuleChange{},
	"Session":      core.Session{},
	"StaleMark":    core.StaleMark{},
	"Step":         core.Step{},
	"StepPart":     core.StepPart{},
	"Subtask":      core.Subtask{},
	"Thread":       core.Thread{},
	"ThreadItem":   core.ThreadItem{},
}

// idPrefix maps each core ID type to the prefix its schema pattern requires.
var idPrefix = map[reflect.Type]string{
	reflect.TypeFor[core.SessionID]():    "s_",
	reflect.TypeFor[core.SubtaskID]():    "st_",
	reflect.TypeFor[core.RevisionID]():   "rev_",
	reflect.TypeFor[core.HunkID]():       "h_",
	reflect.TypeFor[core.ThreadID]():     "th_",
	reflect.TypeFor[core.ReviewID]():     "rv_",
	reflect.TypeFor[core.ItemID]():       "it_",
	reflect.TypeFor[core.DirectiveID]():  "dr_",
	reflect.TypeFor[core.ProposalID]():   "cp_",
	reflect.TypeFor[core.RuleChangeID](): "rc_",
	reflect.TypeFor[core.CheckRunID]():   "ck_",
}

// fieldValues fixes string fields whose schema constrains them beyond what their Go type says.
// Event.ID is a bare ULID with no prefix. The four inline enums below have no core type to take values from;
// their full value lists are pinned against the spec in TestInlineEnumsMatchSpec.
var fieldValues = map[string]string{
	"Event.ID":                "01ARZ3NDEKTSV4RRFFQ69G5FAV",
	"ResearchRule.Confidence": "high",
	"Finding.Type":            "traceability_gap",
	"Finding.Severity":        "blocker",
	"Proposal.State":          "pending",
}

// specInlineEnums pins the value lists of the schema's inline enums, copied from the spec.
// None of these has a core constant type, so TestCoreMatchesSchema cannot check them.
var specInlineEnums = []struct {
	def, prop string
	values    []string
	cite      string
}{
	{"Finding", "type", []string{"traceability_gap", "reuse_miss", "speculative_generality", "new_dependency", "other"},
		"Stile-Design-Spec.md:10379 (\"`type` is one of ...\"), also 5153"},
	{"Finding", "severity", []string{"blocker", "major", "minor"},
		"Stile-Design-Spec.md:10379 (\"`severity` is one of ...\"), also 5153"},
	{"ResearchRule", "confidence", []string{"high", "medium", "low"},
		"Stile-Design-Spec.md:10315 (\"`confidence` is exactly `high`, `medium` or `low`\")"},
	{"Proposal", "state", []string{"pending", "approved", "rejected"},
		"Stile-Design-Spec.md:524 and 1733 (\"State string /* pending|approved|rejected */\")"},
}

const validSHA = "0123456789abcdef0123456789abcdef01234567"

func TestCoreMatchesSchema(t *testing.T) {
	defs := closedCommonDefs(t)

	t.Run("mirror table covers every core struct that has a def", func(t *testing.T) {
		for _, name := range coreStructNames(t) {
			if _, hasDef := defs[name]; hasDef {
				if _, mirrored := mirrors[name]; !mirrored {
					t.Errorf("%s: common.schema.json has a def named like a core struct, but it is not in mirrors", name)
				}
			}
		}
	})

	for name, zero := range mirrors {
		t.Run(name, func(t *testing.T) {
			def, ok := defs[name].(map[string]any)
			if !ok {
				t.Fatalf("common.schema.json has no $def %q", name)
			}
			raw := encodeFilled(t, zero)
			if err := validateDef(t, defs, name, raw); err != nil {
				t.Errorf("$def %s: encoded core value does not validate (the validator reports the first error only):\n%v\njson: %s", name, err, raw)
			}
			keysMatchProperties(t, def, raw)
		})
	}

	t.Run("negative control: closed defs reject extra keys", func(t *testing.T) {
		project := encodeFilled(t, core.Project{})
		if err := validateDef(t, defs, "Project", project); err != nil {
			t.Fatalf("valid Project must validate before the negative check means anything: %v", err)
		}
		if err := validateDef(t, defs, "Project", withExtraKey(t, project, nil, "bogus")); err == nil {
			t.Error("closed Project def accepted an extra top-level key \"bogus\"")
		}

		step := encodeFilled(t, core.Step{})
		if err := validateDef(t, defs, "Step", step); err != nil {
			t.Fatalf("valid Step must validate before the negative check means anything: %v", err)
		}
		if err := validateDef(t, defs, "Step", withExtraKey(t, step, []string{"parts", "0"}, "bogus")); err == nil {
			t.Error("closed StepPart (reached by $ref from Step.parts) accepted an extra key \"bogus\"")
		}
	})
}

// TestInlineEnumsMatchSpec checks each inline enum in common.schema.json against the value list pinned from the spec.
func TestInlineEnumsMatchSpec(t *testing.T) {
	defs := closedCommonDefs(t)
	for _, e := range specInlineEnums {
		t.Run(e.def+"."+e.prop, func(t *testing.T) {
			def, ok := defs[e.def].(map[string]any)
			if !ok {
				t.Fatalf("common.schema.json has no $def %q", e.def)
			}
			props, _ := def["properties"].(map[string]any)
			prop, _ := props[e.prop].(map[string]any)
			raw, _ := prop["enum"].([]any)
			if len(raw) == 0 {
				t.Fatalf("%s.%s has no inline enum in common.schema.json", e.def, e.prop)
			}
			got := make([]string, 0, len(raw))
			for _, v := range raw {
				s, ok := v.(string)
				if !ok {
					t.Fatalf("%s.%s enum value %v is not a string", e.def, e.prop, v)
				}
				got = append(got, s)
			}
			if missing := setDiff(e.values, got); len(missing) > 0 {
				t.Errorf("spec value(s) %v missing from schema enum %v (spec: %s)", missing, got, e.cite)
			}
			if extra := setDiff(got, e.values); len(extra) > 0 {
				t.Errorf("schema enum has value(s) %v not in the spec (spec: %s)", extra, e.cite)
			}
		})
	}
}

// encodeFilled returns the JSON of zero's type with every field filled, encoded through wire.Normalize.
func encodeFilled(t *testing.T, zero any) []byte {
	t.Helper()
	value := reflect.New(reflect.TypeOf(zero)).Elem()
	fill(t, value, "")
	raw, err := json.Marshal(wire.Normalize(value.Interface()))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// withExtraKey returns raw with key added to the object at path (object keys, then array indexes as strings).
func withExtraKey(t *testing.T, raw []byte, path []string, key string) []byte {
	t.Helper()
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	node := doc
	for _, p := range path {
		switch n := node.(type) {
		case map[string]any:
			node = n[p]
		case []any:
			idx := 0
			for _, c := range p {
				idx = idx*10 + int(c-'0')
			}
			if idx >= len(n) {
				t.Fatalf("path element %q is out of range in %s", p, raw)
			}
			node = n[idx]
		default:
			t.Fatalf("path element %q does not lead to an object in %s", p, raw)
		}
	}
	obj, ok := node.(map[string]any)
	if !ok {
		t.Fatalf("path %v does not lead to an object in %s", path, raw)
	}
	obj[key] = 1
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// closedCommonDefs decodes common.schema.json's $defs and sets additionalProperties to false on every object schema.
func closedCommonDefs(t *testing.T) map[string]any {
	t.Helper()
	raw, err := fs.ReadFile(schemas.FS, "common.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs map[string]any `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	closeObjects(doc.Defs)
	return doc.Defs
}

func closeObjects(v any) {
	switch t := v.(type) {
	case map[string]any:
		if t["type"] == "object" {
			if _, ok := t["properties"]; ok {
				t["additionalProperties"] = false
			}
		}
		for _, child := range t {
			closeObjects(child)
		}
	case []any:
		for _, child := range t {
			closeObjects(child)
		}
	}
}

// validateDef validates raw against the $def name, with every $ref resolved inside defs.
// It returns the validator's error (the first one it finds), or nil when raw is valid.
func validateDef(t *testing.T, defs map[string]any, name string, raw []byte) error {
	t.Helper()
	schemaDoc, err := json.Marshal(map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$ref":    "#/$defs/" + name,
		"$defs":   defs,
	})
	if err != nil {
		t.Fatal(err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(schemaDoc, &s); err != nil {
		t.Fatal(err)
	}
	resolved, err := s.Resolve(&jsonschema.ResolveOptions{})
	if err != nil {
		t.Fatalf("resolve $def %s: %v", name, err)
	}
	var instance any
	if err := json.Unmarshal(raw, &instance); err != nil {
		t.Fatal(err)
	}
	return resolved.Validate(instance)
}

// keysMatchProperties checks the top-level object in both directions: every schema property appears in the
// encoded JSON, and every encoded key is a schema property. It catches a core field whose JSON key is dropped
// (even when the schema does not require it) and a core field the schema does not describe.
func keysMatchProperties(t *testing.T, def map[string]any, raw []byte) {
	t.Helper()
	props, ok := def["properties"].(map[string]any)
	if !ok || len(props) == 0 {
		t.Fatal("def has no properties object")
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	for name := range props {
		if _, ok := obj[name]; !ok {
			t.Errorf("schema property %q has no key in the encoded core value: %s", name, raw)
		}
	}
	for key := range obj {
		if _, ok := props[key]; !ok {
			t.Errorf("encoded core key %q has no schema property: %s", key, raw)
		}
	}
}

// fill sets every exported field reachable from v to a non-zero value that the schema accepts.
// field is the "Struct.Field" name of the field that holds v, used by fieldValues.
func fill(t *testing.T, v reflect.Value, field string) {
	t.Helper()
	switch {
	case v.Type() == reflect.TypeFor[time.Time]():
		v.Set(reflect.ValueOf(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)))
		return
	case v.Type() == reflect.TypeFor[json.RawMessage]():
		v.SetBytes([]byte("{}"))
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(t, v.Elem(), field)
	case reflect.Struct:
		for i := range v.NumField() {
			if sf := v.Type().Field(i); sf.IsExported() {
				fill(t, v.Field(i), v.Type().Name()+"."+sf.Name)
			}
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(t, v.Index(0), field)
	case reflect.String:
		v.SetString(stringValue(v.Type(), field))
	case reflect.Int, reflect.Int64:
		v.SetInt(1)
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Float64:
		v.SetFloat(1.5)
	default:
		t.Fatalf("fill: unsupported kind %s at %s", v.Kind(), field)
	}
}

// stringValue picks a schema-valid string: a fixed value for the field, an ID with its prefix,
// the SHA pattern, the first core constant of the enum named like the type, or the field name as text.
// Enum values come from core, not from the schema, so a schema enum that drops a core value fails here.
func stringValue(t reflect.Type, field string) string {
	if s, ok := fieldValues[field]; ok {
		return s
	}
	if prefix, ok := idPrefix[t]; ok {
		return core.NewID(prefix)
	}
	if t == reflect.TypeFor[core.SHA]() {
		return validSHA
	}
	if values, ok := coreEnums[t.Name()]; ok {
		return values[0]
	}
	return field
}

// coreStructNames returns the exported struct type names declared in internal/core's non-test sources.
func coreStructNames(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir("../internal/core")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	fset := token.NewFileSet()
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join("../internal/core", e.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if _, isStruct := ts.Type.(*ast.StructType); isStruct && ts.Name.IsExported() {
				names = append(names, ts.Name.Name)
			}
			return true
		})
	}
	if len(names) == 0 {
		t.Fatal("no core struct types found")
	}
	return names
}
