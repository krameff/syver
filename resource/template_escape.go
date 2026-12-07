package resource

import (
	"reflect"
	"strings"
	"unicode/utf8"
)

// AddEncoding is the format `syver add` and `syver autoadd` are about to write
// the spec in. It decides how a string that is not valid UTF-8 is escaped (see
// escapeString).
type AddEncoding int

const (
	// AddYAML: the spec is written as YAML.
	AddYAML AddEncoding = iota
	// AddJSON: the spec is written as JSON.
	AddJSON
)

const (
	templateOpen = "{{"
	// escapedTemplateOpen is a text/template action whose output is "{{": a
	// raw (backtick) string, so neither JSON nor YAML escapes anything inside
	// it, and it has no space, so the YAML encoder cannot fold a line inside
	// it. The `{{ "{{" }}` form is not used: both encoders write its quotes as
	// \", which the template lexer then rejects.
	escapedTemplateOpen = "{{`{{`}}"
)

// escapeTemplateDelims rewrites every "{{" in s so that rendering s as a
// template gives s back. Only "{{" needs it: outside an action "}}" is plain
// text. The replacement is leftmost and non-overlapping, so the result never
// holds a "{" just before an inserted action.
//
// It is not idempotent: run it exactly once on any one string.
func escapeTemplateDelims(s string) string {
	return strings.ReplaceAll(s, templateOpen, escapedTemplateOpen)
}

// unescapeTemplateDelims is the exact inverse of escapeTemplateDelims: it
// gives back what rendering would, for any string escapeTemplateDelims made.
func unescapeTemplateDelims(s string) string {
	return strings.ReplaceAll(s, escapedTemplateOpen, templateOpen)
}

// escapeString escapes s for a spec written in enc. A string that is not valid
// UTF-8 is left alone in YAML: the encoder writes it as !!binary (base64), which
// the template never sees, so it already round-trips exactly and escaping it
// would change what is checked. JSON writes it as text, so it is escaped there.
func escapeString(s string, enc AddEncoding) string {
	if enc == AddJSON || utf8.ValidString(s) {
		return escapeTemplateDelims(s)
	}
	return s
}

// escapeAny returns a deep copy of v with every string in it escaped for enc;
// see escapeValue. It never modifies v.
func escapeAny(v any, enc AddEncoding) any {
	if v == nil {
		return nil
	}
	return escapeValue(reflect.ValueOf(v), enc).Interface()
}

// escapeValue returns a copy of v, of the same type, with every string in it
// escaped for enc: strings (named string types included), the elements of
// slices and arrays, map keys and values, what a non-nil interface or pointer
// holds, and the written fields of a struct (see escapeStructFields). Every
// container is copied, never modified in place, so a value shared with the
// entry being replaced, or with the system that produced it, is not touched.
// Other kinds are returned as they are; a []byte is not text and is not
// copied.
func escapeValue(v reflect.Value, enc AddEncoding) reflect.Value {
	switch v.Kind() {
	case reflect.String:
		out := reflect.New(v.Type()).Elem()
		out.SetString(escapeString(v.String(), enc))
		return out
	case reflect.Slice:
		if v.IsNil() || v.Type().Elem().Kind() == reflect.Uint8 {
			return v
		}
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			out.Index(i).Set(escapeValue(v.Index(i), enc))
		}
		return out
	case reflect.Array:
		out := reflect.New(v.Type()).Elem()
		for i := range v.Len() {
			out.Index(i).Set(escapeValue(v.Index(i), enc))
		}
		return out
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		iter := v.MapRange()
		for iter.Next() {
			out.SetMapIndex(escapeValue(iter.Key(), enc), escapeValue(iter.Value(), enc))
		}
		return out
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(escapeValue(v.Elem(), enc))
		return out
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		out := reflect.New(v.Type().Elem())
		out.Elem().Set(escapeValue(v.Elem(), enc))
		return out
	case reflect.Struct:
		out := reflect.New(v.Type()).Elem()
		out.Set(v)
		escapeStructFields(out, enc)
		return out
	default:
		return v
	}
}

// escapeStructFields replaces, in place, every field of the addressable
// struct sv that the encoders write: exported, settable, and not tagged "-"
// for yaml or json. Embedded structs are walked the same way, as the encoders
// promote their exported fields even when the embedded type is unexported. A
// field tagged "-" is skipped because it is not written, and one of them
// (Syverfile.Path) is the resource's ID, which escapeAddedResource escapes on
// its own. Unexported fields are never touched.
func escapeStructFields(sv reflect.Value, enc AddEncoding) {
	t := sv.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Tag.Get("yaml") == "-" || f.Tag.Get("json") == "-" {
			continue
		}
		fv := sv.Field(i)
		if f.Anonymous && fv.Kind() == reflect.Struct {
			escapeStructFields(fv, enc)
			continue
		}
		if !f.IsExported() || !fv.CanSet() {
			continue
		}
		fv.Set(escapeValue(fv, enc))
	}
}

// escapeAddedResource escapes every "{{" in what `syver add` or `syver
// autoadd` is about to record in res, its name included, so the spec checks
// the literal text the host gave and the next validate does not run it as a
// template. res must be freshly built from the host: it runs exactly once per
// resource, before the resource is merged with an existing entry, because
// what is kept from that entry is the author's own text.
func escapeAddedResource(res Resource, enc AddEncoding) {
	rv := reflect.ValueOf(res)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return
	}
	escapeStructFields(rv.Elem(), enc)
	if rr, ok := res.(ResourceRead); ok {
		res.SetID(escapeString(rr.ID(), enc))
	}
}
