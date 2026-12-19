package wire

import (
	"encoding/json"
	"reflect"
	"strings"
)

var (
	bytesType = reflect.TypeFor[[]byte]()
	rawType   = reflect.TypeFor[json.RawMessage]()
)

// Normalize returns a deep copy of v in which nil slices and nil maps are empty,
// so they encode as [] and {} rather than null. []byte, json.RawMessage and the
// fields named "replacement" or "base" keep nil. v itself is never changed.
// The argument must be acyclic: a cycle makes Normalize recurse forever.
func Normalize(v any) any {
	if v == nil {
		return nil
	}
	return normalize(reflect.ValueOf(v), false).Interface()
}

// normalize copies v. keepNil is true for values in a field that is allowed to be null.
func normalize(v reflect.Value, keepNil bool) reflect.Value {
	t := v.Type()
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		out := reflect.New(t.Elem())
		out.Elem().Set(normalize(v.Elem(), keepNil))
		return out
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		out := reflect.New(t).Elem()
		out.Set(normalize(v.Elem(), keepNil))
		return out
	case reflect.Struct:
		out := reflect.New(t).Elem()
		out.Set(v)
		for i := range t.NumField() {
			field := t.Field(i)
			if !field.IsExported() {
				continue
			}
			out.Field(i).Set(normalize(v.Field(i), nullableField(field)))
		}
		return out
	case reflect.Slice:
		isRaw := t == bytesType || t == rawType
		if v.IsNil() && (keepNil || isRaw) {
			return v
		}
		out := reflect.MakeSlice(t, v.Len(), v.Len())
		if isRaw {
			reflect.Copy(out, v)
			return out
		}
		for i := range v.Len() {
			out.Index(i).Set(normalize(v.Index(i), false))
		}
		return out
	case reflect.Map:
		if v.IsNil() && keepNil {
			return v
		}
		out := reflect.MakeMapWithSize(t, v.Len())
		iter := v.MapRange()
		for iter.Next() {
			out.SetMapIndex(iter.Key(), normalize(iter.Value(), false))
		}
		return out
	default:
		return v
	}
}

func nullableField(f reflect.StructField) bool {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if name == "" {
		name = f.Name
	}
	return name == "replacement" || name == "base"
}
