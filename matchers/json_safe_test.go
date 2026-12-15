package matchers

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// nonFinite is every float encoding/json refuses, with the string a matcher
// must render it as (the same strings outputs writes for such a value).
var nonFinite = []struct {
	v    float64
	want string
}{
	{math.Inf(1), `"+Inf"`},
	{math.Inf(-1), `"-Inf"`},
	{math.NaN(), `"NaN"`},
}

// finiteSafeRows builds, for each matcher type that marshals a value a caller
// supplies, a matcher holding v. The library takes these values as `any`, so
// a caller (or the spec grammar, through equal/gt/have-patterns and the
// rest) can put NaN or an infinity anywhere in them.
var finiteSafeRows = map[string]func(v float64) SyverMatcher{
	"BeNumericallyMatcher":      func(v float64) SyverMatcher { return BeNumerically("eq", v) },
	"EqualMatcher":              func(v float64) SyverMatcher { return Equal([]any{1, map[string]any{"k": v}}) },
	"ContainElementMatcher":     func(v float64) SyverMatcher { return ContainElement(v) },
	"ContainElementsMatcher":    func(v float64) SyverMatcher { return ContainElements(1, v) },
	"ConsistOfMatcher":          func(v float64) SyverMatcher { return ConsistOf(v, 1) },
	"HaveKeyMatcher":            func(v float64) SyverMatcher { return HaveKey(v) },
	"HavePatternsMatcher":       func(v float64) SyverMatcher { return HavePatterns([]any{"x", v}) },
	"BeSemverConstraintMatcher": func(v float64) SyverMatcher { return BeSemverConstraint(v) },
	// These hold only SyverMatchers, each of which renders itself; the rows
	// prove the composition renders, not a conversion of their own.
	"AndMatcher":               func(v float64) SyverMatcher { return And(Equal(v), BeNumerically("gt", v)) },
	"OrMatcher":                func(v float64) SyverMatcher { return Or(Equal(v)) },
	"NotMatcher":               func(v float64) SyverMatcher { return Not(ContainElement(v)) },
	"WithSafeTransformMatcher": func(v float64) SyverMatcher { return WithSafeTransform(ToNumeric{}, BeNumerically("ge", v)) },
}

// finiteSafeExempt are the types whose MarshalJSON can only ever write a
// string, an int or a fixed value, so no float reaches encoding/json.
var finiteSafeExempt = map[string]string{
	"BeVersionConstraintMatcher": "marshals Constraint, a string",
	"ContainSubstringMatcher":    "marshals Substr, a string",
	"HavePrefixMatcher":          "marshals Prefix, a string",
	"HaveSuffixMatcher":          "marshals Suffix, a string",
	"MatchRegexpMatcher":         "marshals Regexp, a string",
	"HaveLenMatcher":             "marshals Count, an int",
	"ToNumeric":                  "marshals a fixed empty map",
	"ToString":                   "marshals a fixed empty map",
	"ToArray":                    "marshals a fixed empty map",
	"Gjson":                      "marshals Path, a string",
}

// marshalJSONTypes reads this package's source and returns the receiver type
// of every MarshalJSON method, so a new matcher cannot be missed.
func marshalJSONTypes(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	fset := token.NewFileSet()
	seen := map[string]bool{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		require.NoError(t, err)
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Name != "MarshalJSON" {
				continue
			}
			typ := fn.Recv.List[0].Type
			if star, ok := typ.(*ast.StarExpr); ok {
				typ = star.X
			}
			ident, ok := typ.(*ast.Ident)
			require.True(t, ok, "%s: unexpected MarshalJSON receiver", name)
			seen[ident.Name] = true
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// TestEveryMatcherMarshalJSONIsFiniteSafe: every matcher type with a
// MarshalJSON either renders NaN and the infinities it holds, or is exempt
// for a stated reason. Driven off the source, not a hand list.
func TestEveryMatcherMarshalJSONIsFiniteSafe(t *testing.T) {
	types := marshalJSONTypes(t)
	require.NotEmpty(t, types)
	for _, typ := range types {
		build, isRow := finiteSafeRows[typ]
		_, isExempt := finiteSafeExempt[typ]
		if isRow == isExempt {
			t.Errorf("%s has a MarshalJSON: give it exactly one of a finiteSafeRows row or a finiteSafeExempt reason", typ)
			continue
		}
		if isExempt {
			continue
		}
		t.Run(typ, func(t *testing.T) {
			for _, nf := range nonFinite {
				b, err := json.Marshal(build(nf.v))
				require.NoError(t, err, "value %v", nf.v)
				assert.Contains(t, string(b), nf.want)
			}
		})
	}
	for name := range finiteSafeRows {
		assert.Contains(t, types, name, "finiteSafeRows names a type with no MarshalJSON")
	}
	for name := range finiteSafeExempt {
		assert.Contains(t, types, name, "finiteSafeExempt names a type with no MarshalJSON")
	}
}

// TestFiniteMatcherJSONUnchanged: with only finite values the safe path is
// never taken, so a matcher renders byte for byte as before.
func TestFiniteMatcherJSONUnchanged(t *testing.T) {
	for _, tc := range []struct {
		m    SyverMatcher
		want string
	}{
		{Equal([]any{1, 2.5, map[string]any{"b": "x", "a": true}}), `[1,2.5,{"a":true,"b":"x"}]`},
		{ConsistOf(Equal("a"), BeNumerically("le", 3)), `{"consist-of":["a",{"le":3}]}`},
		{ContainElement(WithSafeTransform(ToNumeric{}, BeNumerically("eq", 1))), `{"contain-element":{"eq":1}}`},
		{HaveKey(Equal("k")), `{"have-key":"k"}`},
		{HavePatterns([]any{"a", "/b/"}), `{"have-patterns":["a","/b/"]}`},
		// json.Marshal re-escapes what MarshalJSON returns, so the encoder's
		// SetEscapeHTML(false) does not reach the output.
		{BeSemverConstraint(">=1.0 <2"), `{"semver-constraint":"\u003e=1.0 \u003c2"}`},
	} {
		b, err := json.Marshal(tc.m)
		require.NoError(t, err)
		assert.Equal(t, tc.want, string(b))
	}
}

// selfMarshal renders itself; JSONSafe must hand it to encoding/json as is,
// not copy it into a plain value that loses the method.
type selfMarshal struct{ f float64 }

func (s *selfMarshal) MarshalJSON() ([]byte, error) { return []byte(`"self"`), nil }

func TestJSONSafe(t *testing.T) {
	type named map[string]float64
	sm := &selfMarshal{f: math.NaN()}
	in := map[string]any{
		"nan":    math.NaN(),
		"f32":    float32(math.Inf(1)),
		"finite": 2.5,
		"nested": named{"x": math.Inf(-1)},
		"list":   []any{1, math.Inf(1)},
		"ptr":    func() *float64 { f := math.NaN(); return &f }(),
		"bytes":  []byte("hi"),
		"str":    "s",
		"self":   sm,
	}
	got := JSONSafe(in).(map[string]any)
	assert.Equal(t, "NaN", got["nan"])
	assert.Equal(t, "+Inf", got["f32"])
	assert.Equal(t, 2.5, got["finite"])
	assert.Equal(t, map[string]any{"x": "-Inf"}, got["nested"])
	assert.Equal(t, []any{1, "+Inf"}, got["list"])
	assert.Equal(t, "NaN", got["ptr"])
	assert.Equal(t, []byte("hi"), got["bytes"])
	assert.Equal(t, "s", got["str"])
	assert.Same(t, sm, got["self"])
	assert.Nil(t, JSONSafe(nil))

	b, err := json.Marshal(JSONSafe(in))
	require.NoError(t, err)
	assert.Contains(t, string(b), `"self":"self"`)
}

// TestJSONSafeNonStringKeys: a YAML mapping with a key that is not a string
// decodes to map[any]any, which encoding/json refuses when a key is a bool,
// a float or nil, or a value under any key is non-finite. JSONSafe keys
// every map by the key's %v text.
func TestJSONSafeNonStringKeys(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   any
		want string
	}{
		{"int key", map[any]any{1: math.Inf(1)}, `{"1":"+Inf"}`},
		{"bool key", map[any]any{true: "a"}, `{"true":"a"}`},
		{"NaN key", map[any]any{math.NaN(): "a"}, `{"NaN":"a"}`},
		{"float key", map[any]any{1.5: "x", 2: "y"}, `{"1.5":"x","2":"y"}`},
		{"nil key", map[any]any{nil: "a"}, `{"\u003cnil\u003e":"a"}`}, // encoding/json escapes < and >
		{"nested", map[string]any{"a": []any{map[any]any{1: math.NaN()}}}, `{"a":[{"1":"NaN"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := json.Marshal(JSONSafe(tc.in))
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(b))
		})
	}

	// Through a matcher: the int-keyed map renders on the retry, and a
	// finite one, which encoding/json already accepts, is not retried.
	b, err := json.Marshal(Equal(map[any]any{1: math.Inf(1)}))
	require.NoError(t, err)
	assert.Equal(t, `{"1":"+Inf"}`, string(b))
	b, err = json.Marshal(Equal(map[any]any{1: 2}))
	require.NoError(t, err)
	assert.Equal(t, `{"1":2}`, string(b))
}
