package resource

import (
	"bytes"
	"context"
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/util"
)

// renderStdlib runs s through text/template with no functions and the
// default delimiters, as the spec's template filter would before decoding.
func renderStdlib(t *testing.T, s string) string {
	t.Helper()
	tmpl, err := template.New("t").Parse(s)
	require.NoError(t, err, "parsing %q", s)
	var b bytes.Buffer
	require.NoError(t, tmpl.Execute(&b, nil), "executing %q", s)
	return b.String()
}

// The payloads from the audit and the spec: a symlink target that prints,
// and the line that split a spec into two YAML documents.
const (
	payloadF1 = `{{ printf "%s" "TEMPLATE-RAN" }}`
	payloadF2 = `{{ printf "x%c%c--- |%c  " 39 10 10 }}`
)

// escapeRows are the strings T-R1 escapes; every one is valid UTF-8.
var escapeRows = []string{
	"no braces",
	"{{",
	"}}",
	"{{{",
	"{{{{",
	escapedTemplateOpen,
	"`{{`",
	"{{-x -}}",
	"{{/* c */}}",
	"\t{{\"'",
	"a\r\n{{b\n",
	"a {{",
	`\{{`,
	payloadF1,
	payloadF2,
}

const invalidUTF8Row = "\xff{{x"

var encodings = map[string]AddEncoding{"yaml": AddYAML, "json": AddJSON}

// TestEscapeTemplateDelims is T-R1: every row, escaped for either encoding,
// renders back to itself through text/template, and unescapeTemplateDelims
// inverts the escape. A string that is not valid UTF-8 is escaped for JSON
// only.
//
// REVERT-PROOF: replacing escapedTemplateOpen with `{{ "{{" }}` fails the
// JSON subtest below; returning s unchanged from escapeString fails every
// "{{" row on the render.
func TestEscapeTemplateDelims(t *testing.T) {
	for name, enc := range encodings {
		t.Run(name, func(t *testing.T) {
			for _, row := range escapeRows {
				got := escapeString(row, enc)
				assert.Equal(t, escapeTemplateDelims(row), got, "%q", row)
				assert.Equal(t, row, renderStdlib(t, got), "%q", row)
				assert.Equal(t, row, unescapeTemplateDelims(got), "%q", row)
				assert.Equal(t, strings.Count(row, "{{") == 0, got == row, "%q: escaped although it has no {{, or not escaped although it has", row)
			}
		})
	}

	t.Run("invalid UTF-8", func(t *testing.T) {
		assert.Equal(t, invalidUTF8Row, escapeString(invalidUTF8Row, AddYAML))
		got := escapeString(invalidUTF8Row, AddJSON)
		assert.Equal(t, "\xff"+escapedTemplateOpen+"x", got)
		assert.Equal(t, invalidUTF8Row, unescapeTemplateDelims(got))
	})

	// The inverse and the render hold for any string, not just the rows:
	// random strings over an alphabet made of the characters that matter.
	t.Run("property", func(t *testing.T) {
		alphabet := []string{"{", "}", "`", "a", " ", "-", "/", "*", `"`, `\`, "\n", "{{", "}}", escapedTemplateOpen}
		rng := rand.New(rand.NewPCG(1, 2))
		for range 20000 {
			var b strings.Builder
			for range rng.IntN(12) {
				b.WriteString(alphabet[rng.IntN(len(alphabet))])
			}
			s := b.String()
			e := escapeTemplateDelims(s)
			require.Equal(t, s, unescapeTemplateDelims(e), "%q", s)
			require.Equal(t, s, renderStdlib(t, e), "%q", s)
		}
	})

	// Decision 1: the `{{ "{{" }}` form breaks a JSON spec, because
	// encoding/json writes its quotes as \", and the lexer rejects that. The
	// backtick form survives.
	t.Run("JSON encoding", func(t *testing.T) {
		old, err := json.Marshal(`{{ "{{" }}`)
		require.NoError(t, err)
		_, err = template.New("t").Parse(string(old))
		require.ErrorContains(t, err, `unexpected "\\" in command`)

		enc, err := json.Marshal(escapeTemplateDelims("{{"))
		require.NoError(t, err)
		var back string
		require.NoError(t, json.Unmarshal([]byte(renderStdlib(t, string(enc))), &back))
		assert.Equal(t, "{{", back)
	})
}

type escNamed string

type escInner struct {
	S string
	N int
}

type escEmbedded struct {
	E string
}

type escProbe struct {
	escEmbedded
	S        string
	Named    escNamed
	List     []string
	AnyList  []any
	AnyMap   map[string]any
	MapList  map[string][]string
	Ptr      *string
	IfStr    any
	IfList   any
	IfMap    any
	Nested   escInner
	NamedArr [2]string
	Bytes    []byte
	Int      int
	Bool     bool
	hidden   string
	Dash     string `yaml:"-" json:"-"`
	Bad      string
}

// TestEscapeValueKinds is T-R2: every written string in every kind the
// resources use is escaped exactly once, map keys included; []byte, numbers,
// bools, unexported fields and fields tagged "-" are not; nothing shared is
// modified; an invalid-UTF-8 string is escaped for JSON only.
//
// REVERT-PROOF: dropping the "-" tag check in escapeStructFields fails the
// Dash assertion; mutating the pointer target in place (out := v) fails the
// shared-pointer assertion.
func TestEscapeValueKinds(t *testing.T) {
	const s = "a{{b"
	esc := escapeTemplateDelims(s)
	for name, enc := range encodings {
		t.Run(name, func(t *testing.T) {
			shared := s
			list := []string{s}
			p := escProbe{
				escEmbedded: escEmbedded{E: s},
				S:           s,
				Named:       escNamed(s),
				List:        list,
				AnyList:     []any{s, 1, []string{s}},
				AnyMap:      map[string]any{s: s, "n": map[string]any{s: []any{s}}},
				MapList:     map[string][]string{s: {s}},
				Ptr:         &shared,
				IfStr:       s,
				IfList:      []string{s},
				IfMap:       map[string]any{s: s},
				Nested:      escInner{S: s, N: 7},
				NamedArr:    [2]string{s, "x"},
				Bytes:       []byte(s),
				Int:         3,
				Bool:        true,
				hidden:      s,
				Dash:        s,
				Bad:         invalidUTF8Row,
			}
			escapeStructFields(reflect.ValueOf(&p).Elem(), enc)

			assert.Equal(t, esc, p.E)
			assert.Equal(t, esc, p.S)
			assert.Equal(t, escNamed(esc), p.Named)
			assert.Equal(t, []string{esc}, p.List)
			assert.Equal(t, []any{esc, 1, []string{esc}}, p.AnyList)
			assert.Equal(t, map[string]any{esc: esc, "n": map[string]any{esc: []any{esc}}}, p.AnyMap)
			assert.Equal(t, map[string][]string{esc: {esc}}, p.MapList)
			assert.Equal(t, esc, *p.Ptr)
			assert.Equal(t, esc, p.IfStr)
			assert.Equal(t, []string{esc}, p.IfList)
			assert.Equal(t, map[string]any{esc: esc}, p.IfMap)
			assert.Equal(t, escInner{S: esc, N: 7}, p.Nested)
			assert.Equal(t, [2]string{esc, "x"}, p.NamedArr)
			assert.Equal(t, []byte(s), p.Bytes)
			assert.Equal(t, 3, p.Int)
			assert.True(t, p.Bool)
			assert.Equal(t, s, p.hidden)
			assert.Equal(t, s, p.Dash)
			if enc == AddJSON {
				assert.Equal(t, escapeTemplateDelims(invalidUTF8Row), p.Bad)
			} else {
				assert.Equal(t, invalidUTF8Row, p.Bad)
			}

			// Nothing shared was touched.
			assert.Equal(t, s, shared, "the pointer target was modified")
			assert.NotSame(t, &shared, p.Ptr)
			assert.Equal(t, []string{s}, list, "the original slice was modified")
		})
	}

	t.Run("invalid UTF-8 map key", func(t *testing.T) {
		m := map[string][]string{invalidUTF8Row: {"v"}}
		assert.Equal(t, m, escapeAny(m, AddYAML))
		assert.Equal(t, map[string][]string{escapeTemplateDelims(invalidUTF8Row): {"v"}}, escapeAny(m, AddJSON))
	})
}

// taintPayload is T-R3's host value: an action that would read the
// environment, a stray "}}" and a trailing "{{" that does not parse.
const taintPayload = "p{{ .Env.HOME }}q}}{{"

// authorTemplate is text the spec's author wrote on an entry; a re-add must
// keep it exactly as written.
const authorTemplate = "{{ .Vars.x }}"

// addKey is the key T-R3 adds each type with: pkg-baseline (AddWithoutArgs)
// takes the host's manager from an empty key.
func addKey(d Descriptor) string {
	if d.AddWithoutArgs {
		return ""
	}
	return "key"
}

// writtenForm is what an encoder writes for v, as generic JSON values.
func writtenForm(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	var out any
	require.NoError(t, json.Unmarshal(b, &out))
	return out
}

// mapStrings applies f to every string in a generic JSON value, map keys
// included.
func mapStrings(v any, f func(string) string) any {
	switch x := v.(type) {
	case string:
		return f(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = mapStrings(e, f)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[f(k)] = mapStrings(e, f)
		}
		return out
	default:
		return v
	}
}

// newPlainMap returns a pointer to an empty map[string]<type of res>, which
// is what UpsertLive needs.
func newPlainMap(res Resource) any {
	mt := reflect.MapOf(reflect.TypeOf(""), reflect.TypeOf(res))
	p := reflect.New(mt)
	p.Elem().Set(reflect.MakeMap(mt))
	return p.Interface()
}

// mapEntries returns the entries of the map m points to.
func mapEntries(m any) map[string]Resource {
	out := map[string]Resource{}
	iter := reflect.ValueOf(m).Elem().MapRange()
	for iter.Next() {
		out[iter.Key().String()] = iter.Value().Interface().(Resource)
	}
	return out
}

// typedMaps makes an empty map of each type's own ResourceMap alias, for
// calling AppendSysResourceIfExists. TestAddEscapesEveryAddableType fails if
// an auto-addable type is missing.
var typedMaps = map[string]func() any{
	"addr": func() any { return &AddrMap{} }, "command": func() any { return &CommandMap{} },
	"dns": func() any { return &DNSMap{} }, "file": func() any { return &FileMap{} },
	"gossfile": func() any { return &SyverfileMap{} }, "group": func() any { return &GroupMap{} },
	"package": func() any { return &PackageMap{} }, "port": func() any { return &PortMap{} },
	"process": func() any { return &ProcessMap{} }, "service": func() any { return &ServiceMap{} },
	"user": func() any { return &UserMap{} }, "kernel-param": func() any { return &KernelParamMap{} },
	"mount": func() any { return &MountMap{} }, "interface": func() any { return &InterfaceMap{} },
	"http": func() any { return &HTTPMap{} }, "registry": func() any { return &RegistryMap{} },
	"pkg-baseline": func() any { return &PkgBaselineMap{} },
}

// payloadNotInKey lists types whose ID does not come from the system, with
// the reason. Expected empty: every type's ID is its identity method's value.
var payloadNotInKey = map[string]string{}

// checkStored asserts that stored, kept under storedKey, is raw escaped
// exactly once: its key and every written field, and that rendering them
// gives raw back.
func checkStored(t *testing.T, typeKey, storedKey string, stored, raw Resource) {
	t.Helper()
	rawID := raw.(ResourceRead).ID()
	if _, skip := payloadNotInKey[typeKey]; !skip {
		require.Contains(t, rawID, taintPayload, "the payload is not in %s's key", typeKey)
	}
	assert.Equal(t, escapeTemplateDelims(rawID), storedKey, "key not escaped exactly once")
	assert.Equal(t, storedKey, stored.(ResourceRead).ID())
	assert.Equal(t, rawID, renderStdlib(t, storedKey))

	rawW := writtenForm(t, raw)
	storedW := writtenForm(t, stored)
	assert.Equal(t, mapStrings(rawW, escapeTemplateDelims), storedW, "fields not escaped exactly once")
	assert.Equal(t, rawW, mapStrings(storedW, func(s string) string { return renderStdlib(t, s) }))
}

// setAuthorText gives res a title and meta holding a template, as an
// author would write them.
func setAuthorText(res Resource) {
	v := reflect.ValueOf(res).Elem()
	v.FieldByName("Title").SetString(authorTemplate)
	v.FieldByName("Meta").Set(reflect.ValueOf(meta{"k": authorTemplate}))
}

// withAuthorText is the written form w with setAuthorText's title and meta.
func withAuthorText(w any) any {
	m := w.(map[string]any)
	m["title"] = authorTemplate
	m["meta"] = map[string]any{"k": authorTemplate}
	return m
}

// TestAddEscapesEveryAddableType is T-R3, driven by the registry: every type
// `syver add` can build, from a host whose every text result is the payload,
// is stored with its key and every written field escaped exactly once,
// through UpsertLive, through AppendSysResource (no production caller, but
// part of the same contract), and, for auto-addable types, through
// AppendSysResourceIfExists.
// A re-add over the entry escapes the fresh values once again and keeps the
// author's title and meta exactly as written.
//
// REVERT-PROOF: removing the escapeAddedResource call from UpsertLive fails
// every upsert subtest; moving it after the key lookup fails every re-add
// subtest (the entry is stored twice); removing the "-" tag check fails
// gossfile (key escaped twice); removing the call from AppendSysResource fails
// every appendsys subtest.
func TestAddEscapesEveryAddableType(t *testing.T) {
	sys := newTaintedSystem(taintPayload)
	// Not vacuous: the fake really does return the payload from an identity
	// method.
	require.Equal(t, taintPayload, sys.NewCommand(context.Background(), "x", sys, util.Config{}).Command())

	build := func(t *testing.T, d Descriptor) Resource {
		t.Helper()
		r, err := d.AppendSys(sys, addKey(d), util.Config{})
		require.NoError(t, err)
		return r
	}

	addable := 0
	for key, d := range Descriptors() {
		if d.AppendSys == nil {
			continue
		}
		addable++
		for encName, enc := range encodings {
			t.Run(key+"/upsert/"+encName, func(t *testing.T) {
				raw := build(t, d)
				fresh := build(t, d)
				m := newPlainMap(fresh)
				require.NoError(t, UpsertLive(m, fresh, enc))
				entries := mapEntries(m)
				require.Len(t, entries, 1)
				for k, stored := range entries {
					checkStored(t, key, k, stored, raw)
				}

				for _, stored := range entries {
					setAuthorText(stored)
				}
				again := build(t, d)
				require.NoError(t, UpsertLive(m, again, enc))
				entries = mapEntries(m)
				require.Len(t, entries, 1, "the re-add did not find the entry it wrote")
				for k, stored := range entries {
					assert.Same(t, again, stored)
					assert.Equal(t, escapeTemplateDelims(raw.(ResourceRead).ID()), k)
					assert.Equal(t, withAuthorText(mapStrings(writtenForm(t, raw), escapeTemplateDelims)), writtenForm(t, stored))
				}
			})
		}
	}
	require.Positive(t, addable, "the registry has no addable type")
	assert.Empty(t, payloadNotInKey)

	for key, d := range Descriptors() {
		if d.AppendSys == nil {
			continue
		}
		require.Contains(t, typedMaps, key, "typedMaps has no map for addable %s", key)
		for encName, enc := range encodings {
			t.Run(key+"/appendsys/"+encName, func(t *testing.T) {
				raw := build(t, d)
				m := typedMaps[key]()
				appendSys := func() Resource {
					out := reflect.ValueOf(m).Elem().MethodByName("AppendSysResource").Call([]reflect.Value{
						reflect.ValueOf(addKey(d)), reflect.ValueOf(sys), reflect.ValueOf(util.Config{}), reflect.ValueOf(enc)})
					require.Nil(t, out[1].Interface())
					return out[0].Interface().(Resource)
				}
				appendSys()
				entries := mapEntries(m)
				require.Len(t, entries, 1)
				for k, stored := range entries {
					checkStored(t, key, k, stored, raw)
					setAuthorText(stored)
				}
				again := appendSys()
				entries = mapEntries(m)
				require.Len(t, entries, 1, "the re-add did not find the entry it wrote")
				for _, stored := range entries {
					assert.Same(t, again, stored)
					assert.Equal(t, withAuthorText(mapStrings(writtenForm(t, raw), escapeTemplateDelims)), writtenForm(t, stored))
				}
			})
		}
	}

	autoAdd := AutoAddDescriptors()
	require.NotEmpty(t, autoAdd)
	for _, d := range autoAdd {
		require.Contains(t, typedMaps, d.Key, "typedMaps has no map for auto-addable %s", d.Key)
		for encName, enc := range encodings {
			t.Run(d.Key+"/autoadd/"+encName, func(t *testing.T) {
				raw, err := d.AppendSys(sys, "key", util.Config{})
				require.NoError(t, err)
				m := typedMaps[d.Key]()
				appendIfExists := func() Resource {
					out := reflect.ValueOf(m).Elem().MethodByName("AppendSysResourceIfExists").Call(
						[]reflect.Value{reflect.ValueOf("key"), reflect.ValueOf(sys), reflect.ValueOf(enc)})
					require.Nil(t, out[3].Interface())
					require.True(t, out[2].Bool())
					return out[0].Interface().(Resource)
				}
				appendIfExists()
				entries := mapEntries(m)
				require.Len(t, entries, 1)
				for k, stored := range entries {
					checkStored(t, d.Key, k, stored, raw)
					setAuthorText(stored)
				}
				again := appendIfExists()
				entries = mapEntries(m)
				require.Len(t, entries, 1, "the re-add did not find the entry it wrote")
				for _, stored := range entries {
					assert.Same(t, again, stored)
					assert.Equal(t, withAuthorText(mapStrings(writtenForm(t, raw), escapeTemplateDelims)), writtenForm(t, stored))
				}
			})
		}
	}
}

// TestPkgBaselineReaddEscapes is T-R4: names and versions with "{{" in them
// are escaped exactly once on an add and on a re-add over it, and an ignore
// glob with "{{" in it keeps matching the raw name, whether it came from the
// command line or from the entry an earlier add wrote.
//
// REVERT-PROOF: dropping the esc calls from PkgBaseline.readd fails "re-add
// escapes once" (installed written raw); matching b.Ignore without
// unescapeTemplateDelims in readd fails "kept glob still ignores".
func TestPkgBaselineReaddEscapes(t *testing.T) {
	const braced = `x{{ printf "y" }}`
	const other = "z{{w"
	inv := fakeInventory{manager: "rpm", pkgs: map[string][]string{
		braced: {"1{{a"}, other: {"2{{b"}, "bash": {"5"},
	}}
	sys := fakeInventorySystem(inv, nil)
	e := escapeTemplateDelims
	add := func(t *testing.T, m PkgBaselineMap, cfg util.Config) *PkgBaseline {
		t.Helper()
		built := &PkgBaseline{}
		_, err := built.fromSystem(sys, "", cfg)
		require.NoError(t, err)
		require.NoError(t, UpsertLive(&m, built, AddYAML))
		require.Len(t, m, 1)
		return m["rpm"]
	}

	t.Run("re-add escapes once", func(t *testing.T) {
		m := PkgBaselineMap{}
		cfg := util.Config{PkgBaselineVersions: "exact"}
		want := map[string]any{"consist-of": []any{"bash", e(braced), e(other)}}
		wantVersions := map[string][]string{"bash": {"5"}, e(braced): {e("1{{a")}, e(other): {e("2{{b")}}
		first := add(t, m, cfg)
		assert.Equal(t, want, first.Installed)
		assert.Equal(t, wantVersions, first.Versions)
		again := add(t, m, util.Config{})
		assert.Equal(t, want, again.Installed)
		assert.Equal(t, wantVersions, again.Versions)
	})

	glob := []string{"x{{*"}
	wantIgnored := map[string]any{"consist-of": []any{"bash", e(other)}}
	m := PkgBaselineMap{}
	t.Run("command-line glob ignores", func(t *testing.T) {
		got := add(t, m, util.Config{PkgBaselineIgnore: glob})
		assert.Equal(t, wantIgnored, got.Installed)
		assert.Equal(t, []string{e("x{{*")}, got.Ignore)
	})
	t.Run("command-line glob on a re-add ignores", func(t *testing.T) {
		got := add(t, m, util.Config{PkgBaselineIgnore: glob})
		assert.Equal(t, wantIgnored, got.Installed)
		assert.Equal(t, []string{e("x{{*")}, got.Ignore)
	})
	t.Run("kept glob still ignores", func(t *testing.T) {
		got := add(t, m, util.Config{})
		assert.Equal(t, wantIgnored, got.Installed)
		assert.Equal(t, []string{e("x{{*")}, got.Ignore, "the kept glob was rewritten")
	})
}
