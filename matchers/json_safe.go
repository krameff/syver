package matchers

import (
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
)

var (
	jsonMarshalerType = reflect.TypeFor[json.Marshaler]()
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
)

// JSONSafe returns a copy of v with every NaN and infinite float, anywhere
// inside pointers, slices, arrays and maps, replaced by its string form:
// "NaN", "+Inf" or "-Inf". encoding/json refuses those floats, and a YAML
// `.nan` or `.inf` in a spec produces them. Every map comes back keyed by
// strings (see jsonSafeKey). A value that marshals
// itself (json.Marshaler or encoding.TextMarshaler), such as a nested
// matcher, is kept as it is, so its own MarshalJSON still runs.
func JSONSafe(v any) any {
	if v == nil {
		return nil
	}
	return jsonSafeValue(reflect.ValueOf(v))
}

func jsonSafeValue(rv reflect.Value) any {
	if rv.Kind() != reflect.Interface && (rv.Type().Implements(jsonMarshalerType) || rv.Type().Implements(textMarshalerType)) {
		return rv.Interface()
	}
	switch rv.Kind() {
	case reflect.Float32, reflect.Float64:
		if f := rv.Float(); math.IsNaN(f) || math.IsInf(f, 0) {
			return strconv.FormatFloat(f, 'g', -1, 64)
		}
	case reflect.Interface, reflect.Pointer:
		if rv.IsNil() {
			return nil
		}
		return jsonSafeValue(rv.Elem())
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.IsNil() {
			return nil
		}
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			break
		}
		out := make([]any, rv.Len())
		for i := range out {
			out[i] = jsonSafeValue(rv.Index(i))
		}
		return out
	case reflect.Map:
		if rv.IsNil() {
			return nil
		}
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			out[jsonSafeKey(iter.Key())] = jsonSafeValue(iter.Value())
		}
		return out
	}
	return rv.Interface()
}

// jsonSafeKey names a map key for JSON. A YAML mapping with a key that is
// not a string, such as `{1: .inf}` or `{true: a}`, decodes to a
// map[any]any, and encoding/json refuses a bool, float or nil key. Such a
// key is written with %v, the rule junit's meta flattening uses, so 1 is
// "1", true is "true" and a NaN key is "NaN".
func jsonSafeKey(k reflect.Value) string {
	if k.Kind() == reflect.String {
		return k.String()
	}
	return fmt.Sprint(k.Interface())
}

// marshalFinite marshals v. Only if that fails on a value JSON cannot
// represent does it marshal JSONSafe(v) instead, so a matcher holding only
// finite values renders byte for byte as it always has.
func marshalFinite(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	var unsupported *json.UnsupportedValueError
	if err == nil || !errors.As(err, &unsupported) {
		return b, err
	}
	return json.Marshal(JSONSafe(v))
}
