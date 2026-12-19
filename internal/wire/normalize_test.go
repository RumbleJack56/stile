package wire_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"stile/internal/wire"
)

// responseCases pairs each response type with its schema file, relative to ../../schemas.
var responseCases = []struct {
	value  any
	schema string
}{
	{wire.GetStatusOut{}, "agent/get_status.out.json"},
	{wire.GetReviewOut{}, "agent/get_review.out.json"},
	{wire.CommitSubtaskOut{}, "agent/commit_subtask.out.json"},
	{wire.SubmitForReviewOut{}, "agent/submit_for_review.out.json"},
	{wire.QueryEventsOut{}, "agent/query_events.out.json"},
	{wire.GetCheckResultsOut{}, "agent/get_check_results.out.json"},
	{wire.SessionDetail{}, "api/SessionDetail.json"},
	{wire.Tree{}, "api/Tree.json"},
	{wire.StepsOut{}, "api/StepsOut.json"},
	{wire.DiffOut{}, "api/DiffOut.json"},
	{wire.FileOut{}, "api/FileOut.json"},
	{wire.HealthOut{}, "api/HealthOut.json"},
	{wire.Settings{}, "api/Settings.json"},
	{wire.SSEFrame{}, "api/SSEFrame.json"},
}

// marshalNormalized returns the JSON of Normalize(v).
func marshalNormalized(t *testing.T, v any) []byte {
	t.Helper()
	body, err := json.Marshal(wire.Normalize(v))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// checkNoNullList walks the Go type of a decoded JSON value and reports every
// slice or map field that is encoded as null. Fields named replacement or base
// and raw byte fields may be null.
func checkNoNullList(t *testing.T, path string, typ reflect.Type, val any) {
	t.Helper()
	if typ.Kind() == reflect.Pointer {
		if val == nil {
			return
		}
		typ = typ.Elem()
	}
	if typ.Implements(marshalerType) || reflect.PointerTo(typ).Implements(marshalerType) {
		return // encoded by its own MarshalJSON, e.g. time.Time
	}
	switch typ.Kind() {
	case reflect.Struct:
		obj, ok := val.(map[string]any)
		if !ok {
			t.Errorf("%s: want JSON object, got %T", path, val)
			return
		}
		for i := range typ.NumField() {
			f := typ.Field(i)
			tag := f.Tag.Get("json")
			if !f.IsExported() || tag == "-" {
				continue
			}
			name, _, _ := strings.Cut(tag, ",")
			if name == "" {
				name = f.Name
			}
			child, present := obj[name]
			if !present {
				continue // omitted; checkRequired decides whether that is allowed
			}
			if child == nil && isList(f.Type) && !mayBeNull(name, f.Type) {
				t.Errorf("%s.%s: list encoded as null", path, name)
				continue
			}
			checkNoNullList(t, path+"."+name, f.Type, child)
		}
	case reflect.Slice:
		arr, ok := val.([]any)
		if !ok {
			return
		}
		for _, e := range arr {
			checkNoNullList(t, path+"[]", typ.Elem(), e)
		}
	case reflect.Map:
		obj, ok := val.(map[string]any)
		if !ok {
			return
		}
		for k, e := range obj {
			checkNoNullList(t, path+"."+k, typ.Elem(), e)
		}
	}
}

// checkRequired is the stand-in for schema validation (spec 10638): every top-level
// required key of the schema file must be present in the JSON object, and every
// required key whose schema type is "array" must be a JSON array.
func checkRequired(t *testing.T, schemaFile string, obj map[string]any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "schemas", schemaFile))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required   []string `json:"required"`
		Properties map[string]struct {
			Type any `json:"type"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("%s: %v", schemaFile, err)
	}
	for _, key := range schema.Required {
		val, present := obj[key]
		if !present {
			t.Errorf("required key %q is missing", key)
			continue
		}
		if schema.Properties[key].Type == "array" {
			if _, ok := val.([]any); !ok {
				t.Errorf("required array %q is encoded as %v", key, val)
			}
		}
	}
}

var marshalerType = reflect.TypeFor[json.Marshaler]()

func isList(t reflect.Type) bool {
	return t.Kind() == reflect.Slice || t.Kind() == reflect.Map
}

func mayBeNull(name string, t reflect.Type) bool {
	return name == "replacement" || name == "base" ||
		t == reflect.TypeFor[[]byte]() || t == reflect.TypeFor[json.RawMessage]()
}

func TestNormalizeNoNullArrays(t *testing.T) {
	// Control: the raw zero value must contain a null list, or the checks below prove nothing.
	raw, err := json.Marshal(wire.GetStatusOut{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "null") {
		t.Fatalf("control failed: raw zero GetStatusOut has no null: %s", raw)
	}

	for _, c := range responseCases {
		typ := reflect.TypeOf(c.value)
		t.Run(typ.Name(), func(t *testing.T) {
			var decoded any
			if err := json.Unmarshal(marshalNormalized(t, c.value), &decoded); err != nil {
				t.Fatal(err)
			}
			checkNoNullList(t, typ.Name(), typ, decoded)
			checkRequired(t, c.schema, decoded.(map[string]any))
		})
	}
}

func TestNormalizeKeepsReplacementNil(t *testing.T) {
	type sample struct {
		Replacement []string `json:"replacement"`
		Base        []string `json:"base"`
		Tags        []string `json:"tags"`
	}
	got, ok := wire.Normalize(sample{}).(sample)
	if !ok {
		t.Fatal("Normalize changed the dynamic type")
	}
	if got.Replacement != nil || got.Base != nil {
		t.Errorf("replacement or base became non-nil: %#v", got)
	}
	if got.Tags == nil {
		t.Errorf("tags stayed nil")
	}
	if body, want := marshalNormalized(t, sample{}), `{"replacement":null,"base":null,"tags":[]}`; string(body) != want {
		t.Errorf("JSON = %s, want %s", body, want)
	}
}

func TestNormalizeKeepsRawAndBytes(t *testing.T) {
	type sample struct {
		Raw   json.RawMessage `json:"raw"`
		Bytes []byte          `json:"bytes"`
		Tags  []string        `json:"tags"`
	}
	if body, want := marshalNormalized(t, sample{}), `{"raw":null,"bytes":null,"tags":[]}`; string(body) != want {
		t.Errorf("JSON = %s, want %s", body, want)
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(marshalNormalized(t, wire.Event{}), &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["payload"]) != "null" {
		t.Errorf("Event payload = %s, want null", fields["payload"])
	}
}

func TestNormalizeInterfaceValues(t *testing.T) {
	type inner struct {
		Items []string `json:"items"`
	}
	type holder struct {
		Value any            `json:"value"`
		Dict  map[string]any `json:"dict"`
	}
	body := marshalNormalized(t, holder{Value: inner{}, Dict: map[string]any{"k": []string(nil)}})
	if want := `{"value":{"items":[]},"dict":{"k":[]}}`; string(body) != want {
		t.Errorf("JSON = %s, want %s", body, want)
	}
}

func TestNormalizeKeepsNilPointerToExemptSlice(t *testing.T) {
	type exempt struct {
		Replacement *[]string `json:"replacement"`
		Base        *[]string `json:"base"`
	}
	type plain struct {
		Tags *[]string `json:"tags"`
	}
	nilSlice := []string(nil)

	if body := marshalNormalized(t, exempt{}); string(body) != `{"replacement":null,"base":null}` {
		t.Errorf("nil pointers: JSON = %s", body)
	}

	got, ok := wire.Normalize(exempt{Replacement: &nilSlice, Base: &nilSlice}).(exempt)
	if !ok {
		t.Fatal("Normalize changed the dynamic type")
	}
	if got.Replacement == nil || *got.Replacement != nil || got.Base == nil || *got.Base != nil {
		t.Errorf("non-nil pointer to nil slice under replacement/base was not kept nil: %#v", got)
	}
	if body := marshalNormalized(t, exempt{Replacement: &nilSlice, Base: &nilSlice}); string(body) != `{"replacement":null,"base":null}` {
		t.Errorf("pointers to nil slices: JSON = %s", body)
	}

	if body, want := marshalNormalized(t, plain{Tags: &nilSlice}), `{"tags":[]}`; string(body) != want {
		t.Errorf("ordinary pointer to nil slice: JSON = %s, want %s", body, want)
	}
}

func TestNormalizeDoesNotMutate(t *testing.T) {
	type inner struct {
		Items  []string          `json:"items"`
		Labels map[string]string `json:"labels"`
	}
	type outer struct {
		Name        string    `json:"name"`
		Replacement []string  `json:"replacement"`
		List        []inner   `json:"list"`
		Ptr         *inner    `json:"ptr"`
		When        time.Time `json:"when"`
		Any         any       `json:"any"`
	}
	build := func() outer {
		return outer{
			Name: "x",
			List: []inner{{}},
			Ptr:  &inner{},
			When: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	}
	in := build()
	want := build()

	got, ok := wire.Normalize(in).(outer)
	if !ok {
		t.Fatal("Normalize changed the dynamic type")
	}
	if !reflect.DeepEqual(in, want) {
		t.Errorf("Normalize changed its argument:\n got %#v\nwant %#v", in, want)
	}
	if got.List[0].Items == nil || got.List[0].Labels == nil {
		t.Errorf("list element slices or maps stayed nil")
	}
	if got.Ptr == in.Ptr || got.Ptr.Items == nil {
		t.Errorf("pointer was not copied and normalized")
	}
	if !got.When.Equal(want.When) {
		t.Errorf("time.Time changed: %v", got.When)
	}
	if got.Replacement != nil {
		t.Errorf("replacement became non-nil")
	}
}
