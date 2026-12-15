package resource

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dispatchNonFiniteRows has, for every matcher name matcherToGomegaMatcher
// dispatches, the spec value that puts a bare `.inf`/`.nan` where that name
// accepts one. A YAML `.inf` decodes to a float64 infinity, which
// encoding/json refuses: before 0.23.0 a result whose expectation held one
// was dropped from json output and blanked structured output.
var dispatchNonFiniteRows = map[string]func(v float64) any{
	"equal":            func(v float64) any { return map[string]any{"equal": v} },
	"have-len":         func(v float64) any { return map[string]any{"have-len": v} },
	"have-patterns":    func(v float64) any { return map[string]any{"have-patterns": []any{v}} },
	"have-key":         func(v float64) any { return map[string]any{"have-key": v} },
	"contain-element":  func(v float64) any { return map[string]any{"contain-element": v} },
	"contain-elements": func(v float64) any { return map[string]any{"contain-elements": []any{v}} },
	"not":              func(v float64) any { return map[string]any{"not": v} },
	"consist-of":       func(v float64) any { return map[string]any{"consist-of": []any{v}} },
	"and":              func(v float64) any { return map[string]any{"and": []any{v}} },
	"or":               func(v float64) any { return map[string]any{"or": []any{v}} },
	"gt":               func(v float64) any { return map[string]any{"gt": v} },
	"ge":               func(v float64) any { return map[string]any{"ge": v} },
	"lt":               func(v float64) any { return map[string]any{"lt": v} },
	"le":               func(v float64) any { return map[string]any{"le": v} },
	"gjson":            func(v float64) any { return map[string]any{"gjson": map[string]any{"a.b": v}} },
}

// The default cases: a bare number, and a bare list (contain-elements).
var dispatchNonFiniteBareRows = map[string]func(v float64) any{
	"bare value":          func(v float64) any { return v },
	"bare list":           func(v float64) any { return []any{"x", v} },
	"equal list":          func(v float64) any { return map[string]any{"equal": []any{v, map[string]any{"k": v}}} },
	"equal int-keyed map": func(v float64) any { return map[string]any{"equal": map[any]any{1: v}} },
}

// dispatchNonFiniteExempt names the matchers that take only a string: a
// number there is a syntax error before any matcher exists. The test checks
// that it still is.
var dispatchNonFiniteExempt = map[string]string{
	"have-prefix":       "takes a string",
	"have-suffix":       "takes a string",
	"match-regexp":      "takes a string",
	"contain-substring": "takes a string",
	"semver-constraint": "takes a string",
	// Outside package: versions it is a syntax error for any value; inside,
	// the bound matcher marshals the constraint string.
	"version-constraint": "takes a string",
}

// TestEveryDispatchedMatcherRendersNonFinite: every matcher the spec grammar
// can build around a non-finite number marshals, with the number written as
// "+Inf", "-Inf" or "NaN".
func TestEveryDispatchedMatcherRendersNonFinite(t *testing.T) {
	rows := map[string]func(float64) any{}
	for k, v := range dispatchNonFiniteRows {
		rows[k] = v
	}
	for k, v := range dispatchNonFiniteBareRows {
		rows[k] = v
	}
	for name, build := range rows {
		t.Run(name, func(t *testing.T) {
			for _, v := range []float64{math.Inf(1), math.Inf(-1), math.NaN()} {
				m, err := matcherToGomegaMatcher(build(v))
				require.NoError(t, err, "value %v", v)
				b, err := json.Marshal(m)
				require.NoError(t, err, "value %v", v)
				if name != "have-len" { // have-len converts its value to an int
					assert.Contains(t, string(b), strconv.Quote(strconv.FormatFloat(v, 'g', -1, 64)))
				}
			}
		})
	}
	for name, why := range dispatchNonFiniteExempt {
		_, err := matcherToGomegaMatcher(map[string]any{name: math.Inf(1)})
		assert.Error(t, err, "%s is exempt because it %s, but it accepted a number", name, why)
	}
}

// dispatchedMatcherNames parses gomega.go and returns the string case labels
// of the switch on the matcher name, so a new matcher cannot be missed.
func dispatchedMatcherNames(t *testing.T) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "gomega.go", nil, 0)
	require.NoError(t, err)
	var names []string
	ast.Inspect(f, func(n ast.Node) bool {
		sw, ok := n.(*ast.SwitchStmt)
		if !ok {
			return true
		}
		tag, ok := sw.Tag.(*ast.Ident)
		if !ok || tag.Name != "matchType" {
			return true
		}
		for _, stmt := range sw.Body.List {
			for _, e := range stmt.(*ast.CaseClause).List {
				lit, ok := e.(*ast.BasicLit)
				require.True(t, ok && lit.Kind == token.STRING, "non-literal case label in the matchType switch")
				s, err := strconv.Unquote(lit.Value)
				require.NoError(t, err)
				names = append(names, s)
			}
		}
		return false
	})
	return names
}

// TestEveryDispatchedMatcherHasARow: each matcher name in the dispatch switch
// has a non-finite row or a reasoned exemption, and neither list names a
// matcher that is not dispatched.
func TestEveryDispatchedMatcherHasARow(t *testing.T) {
	names := dispatchedMatcherNames(t)
	require.NotEmpty(t, names, "found no case labels: has the switch on matchType been renamed?")
	for _, name := range names {
		_, isRow := dispatchNonFiniteRows[name]
		_, isExempt := dispatchNonFiniteExempt[name]
		if isRow == isExempt {
			t.Errorf("matcher %q: give it exactly one of a dispatchNonFiniteRows row or a dispatchNonFiniteExempt reason", name)
		}
	}
	for name := range dispatchNonFiniteRows {
		assert.Contains(t, names, name, "dispatchNonFiniteRows names a matcher gomega.go does not dispatch")
	}
	for name := range dispatchNonFiniteExempt {
		assert.Contains(t, names, name, "dispatchNonFiniteExempt names a matcher gomega.go does not dispatch")
	}
}
