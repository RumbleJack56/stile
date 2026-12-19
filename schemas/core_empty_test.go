package schemas_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"stile/internal/wire"
)

// mayBeEmpty lists fields where the spec says an empty value is legitimate. Schema authoring rule 4 (spec
// 10597) makes an optional reference a Go value where "" means absent, so the schema must not require it and
// core must omit it when empty. TestCoreMatchesSchema fills every field and cannot see this.
var mayBeEmpty = []struct{ def, field, why string }{
	{"ApplyCommit", "sha", "spec 3719: an empty-diff subtask carries SHA \"\""},
	{"Anchor", "hunk", "spec 1710 and 3942: \"\" for subtask and future scope"},
	{"Finding", "subtask", "spec 10379 and 10597: optional, \"\" means absent"},
	{"Item", "thread", "spec 4369 and 4388: only reply items name a thread"},
	{"Item", "subtask", "spec 3940 and 3942: future-scoped items may name no subtask"},
	{"Item", "edit_before", "spec 3938: set only on edit items"},
	{"Item", "edit_after", "spec 3938: set only on edit items"},
}

func TestOptionalFieldsMayBeEmpty(t *testing.T) {
	defs := closedCommonDefs(t)
	for _, c := range mayBeEmpty {
		t.Run(c.def+"."+c.field, func(t *testing.T) {
			zero, ok := mirrors[c.def]
			if !ok {
				t.Fatalf("%s is not in the mirror table", c.def)
			}
			value := reflect.New(reflect.TypeOf(zero)).Elem()
			fill(t, value, "")
			emptied := false
			for i := range value.NumField() {
				name, _, _ := strings.Cut(value.Type().Field(i).Tag.Get("json"), ",")
				if name == c.field {
					value.Field(i).SetZero()
					emptied = true
				}
			}
			if !emptied {
				t.Fatalf("%s has no field with JSON name %q", c.def, c.field)
			}
			raw, err := json.Marshal(wire.Normalize(value.Interface()))
			if err != nil {
				t.Fatal(err)
			}
			if err := validateDef(t, defs, c.def, raw); err != nil {
				t.Errorf("%s with an empty %s is rejected (%s): %v\njson: %s", c.def, c.field, c.why, err, raw)
			}
			var got map[string]any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if _, present := got[c.field]; present {
				t.Errorf("%s encodes an empty %s instead of omitting it (%s): %s", c.def, c.field, c.why, raw)
			}
		})
	}
}
