package outputs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/matchers"
	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
)

// matchingResult runs a `matching` check through the real spec grammar, so
// the result carries the matchers a spec builds, not a hand-made shape.
func matchingResult(t *testing.T, id string, content, matches any) resource.TestResult {
	t.Helper()
	m := &resource.Matching{Content: content, Matches: matches}
	m.SetID(id)
	rs := m.Validate(t.Context(), nil)
	require.Len(t, rs, 1)
	return rs[0]
}

// nonFiniteExpectations are the three spec forms measured to make json drop
// the result and structured print nothing: a `.inf` wrapped by a matcher,
// on content it does not match, so the result fails and renders the wrapping
// matcher. The pass row wraps the same matcher in `not:`.
func nonFiniteExpectations(t *testing.T) []struct {
	name   string
	result resource.TestResult
	fail   bool
} {
	inf := math.Inf(1)
	return []struct {
		name   string
		result resource.TestResult
		fail   bool
	}{
		{"contain-element", matchingResult(t, "ce", []any{1, 2}, map[string]any{"contain-element": inf}), true},
		{"consist-of", matchingResult(t, "co", []any{1, 2}, map[string]any{"consist-of": []any{inf}}), true},
		{"have-key", matchingResult(t, "hk", map[string]any{"1": "x"}, map[string]any{"have-key": inf}), true},
		{"not contain-element (passes)", matchingResult(t, "nce", []any{1, 2},
			map[string]any{"not": map[string]any{"contain-element": inf}}), false},
		// A passing result that carries a matcher, as a library caller can
		// build: the render was its only failure, so it now exits 0.
		{"passing result carrying a matcher", resource.TestResult{
			ResourceType: "Matching", ResourceId: "lib", Property: "matches", Result: resource.SUCCESS,
			MatcherResult: matchers.MatcherResult{Actual: []any{1}, Message: "matches expectation",
				Expected: matchers.ContainElement(matchers.BeNumerically("eq", inf))},
		}, false},
	}
}

// captureLog sends the standard logger to a buffer until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	log.SetOutput(buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return buf
}

func decodeDoc(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	require.NoError(t, json.Unmarshal(b, &doc), "output is not JSON: %q", string(b))
	return doc
}

func docResults(t *testing.T, doc map[string]any) []map[string]any {
	t.Helper()
	raw, ok := doc["results"].([]any)
	require.True(t, ok, "results missing or not a list: %v", doc["results"])
	out := make([]map[string]any, len(raw))
	for i, r := range raw {
		out[i] = r.(map[string]any)
	}
	return out
}

// TestJSONRendersNonFiniteExpectation: the result renders, with the value as
// "+Inf", is counted, and the exit code is the result's, not the render's.
func TestJSONRendersNonFiniteExpectation(t *testing.T) {
	for _, tc := range nonFiniteExpectations(t) {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLog(t)
			buf := &bytes.Buffer{}
			code := Json{}.Output(buf, makeResults(tc.result), util.OutputConfig{})

			doc := decodeDoc(t, buf.Bytes())
			summary := doc["summary"].(map[string]any)
			assert.EqualValues(t, 1, summary["test-count"], "the result must be counted")
			results := docResults(t, doc)
			require.Len(t, results, 1)
			assert.Equal(t, tc.result.ResourceId, results[0]["resource-id"])
			mr, err := json.Marshal(results[0]["matcher-result"])
			require.NoError(t, err)
			assert.Contains(t, string(mr), `"+Inf"`)
			assert.NotContains(t, buf.String(), "cannot render result")
			assert.NotContains(t, logs.String(), "cannot render result")
			if tc.fail {
				assert.Equal(t, 1, code)
				assert.EqualValues(t, 1, summary["failed-count"])
			} else {
				assert.Equal(t, 0, code)
				assert.EqualValues(t, 0, summary["failed-count"])
			}
		})
	}
}

// unrenderableResult holds a value no JSON encoder can write.
func unrenderableResult() resource.TestResult {
	r := resource.TestResult{
		ResourceType: "Command",
		ResourceId:   "chan-check",
		Property:     "stdout",
		Title:        "a title",
		Result:       resource.SUCCESS,
	}
	r.MatcherResult.Actual = make(chan int)
	r.MatcherResult.Message = "matches expectation"
	return r
}

func okResult() resource.TestResult {
	return resource.TestResult{ResourceType: "File", ResourceId: "/ok", Property: "exists", Result: resource.SUCCESS}
}

// TestJSONUnrenderableResultEmitsFailedEntry: a result that still cannot be
// rendered appears as a failed entry naming it, is counted, and fails the
// run, instead of vanishing.
func TestJSONUnrenderableResultEmitsFailedEntry(t *testing.T) {
	logs := captureLog(t)
	buf := &bytes.Buffer{}
	code := Json{}.Output(buf, makeResults(okResult(), unrenderableResult(), nonFiniteResult()), util.OutputConfig{FormatOptions: []string{foSort}})
	assert.Equal(t, 1, code)

	doc := decodeDoc(t, buf.Bytes())
	summary := doc["summary"].(map[string]any)
	assert.EqualValues(t, 3, summary["test-count"])
	assert.EqualValues(t, 2, summary["failed-count"], "the failing result and the unrenderable one")
	results := docResults(t, doc)
	require.Len(t, results, 3)

	var bad map[string]any
	for _, r := range results {
		switch r["resource-id"] {
		case "chan-check":
			bad = r
		case "nan-check":
			// A non-finite value alone is rendered, not replaced.
			assert.Equal(t, "NaN", r["matcher-result"].(map[string]any)["actual"])
		default:
			assert.Equal(t, true, r["successful"], "the renderable result is unchanged")
		}
	}
	require.NotNil(t, bad, "the unrenderable result is missing: %s", buf.String())
	assert.Equal(t, "Command", bad["resource-type"])
	assert.Equal(t, "stdout", bad["property"])
	assert.Equal(t, "a title", bad["title"])
	assert.Equal(t, false, bad["successful"])
	assert.EqualValues(t, resource.FAIL, bad["result"])
	assert.True(t, strings.HasPrefix(bad["err"].(string), "cannot render result: "), "err = %v", bad["err"])
	assert.Contains(t, logs.String(), "[ERROR] json output: cannot render result Command chan-check")
}

// unrenderableFailingResult is a FAIL result that cannot be rendered.
func unrenderableFailingResult() resource.TestResult {
	r := unrenderableResult()
	r.ResourceId = "chan-fail"
	r.Result = resource.FAIL
	return r
}

// TestJSONUnrenderableFailingResultCountedOnce: a result that already failed
// is counted once when it becomes a placeholder, not twice.
func TestJSONUnrenderableFailingResultCountedOnce(t *testing.T) {
	captureLog(t)
	buf := &bytes.Buffer{}
	code := Json{}.Output(buf, makeResults(okResult(), unrenderableFailingResult()), util.OutputConfig{})
	assert.Equal(t, 1, code)
	summary := decodeDoc(t, buf.Bytes())["summary"].(map[string]any)
	assert.EqualValues(t, 2, summary["test-count"])
	assert.EqualValues(t, 1, summary["failed-count"])
}

// keyedMapResults are PASSING checks, through the real spec grammar, whose
// values are maps with keys JSON cannot name as they are: an int key holding
// .inf, a bool key, and a NaN key. They must render, as passing.
func keyedMapResults(t *testing.T) []resource.TestResult {
	inf := math.Inf(1)
	return []resource.TestResult{
		matchingResult(t, "intkey", map[any]any{1: inf}, map[string]any{"equal": map[any]any{1: inf}}),
		matchingResult(t, "boolkey", map[any]any{true: "a"}, map[string]any{"have-key": true}),
		matchingResult(t, "nankey", map[any]any{math.NaN(): "a"}, map[string]any{"have-len": 1}),
	}
}

// TestPassingNonStringKeyedMapRenders: in json and structured, each such
// check renders as a passing entry and the run exits 0, as rspecish does.
func TestPassingNonStringKeyedMapRenders(t *testing.T) {
	trs := keyedMapResults(t)
	for _, tr := range trs {
		require.Equal(t, resource.SUCCESS, tr.Result, "%s must pass for this test to mean anything: %+v", tr.ResourceId, tr)
	}
	for _, o := range []Outputer{Json{}, Structured{}} {
		t.Run(fmt.Sprintf("%T", o), func(t *testing.T) {
			logs := captureLog(t)
			buf := &bytes.Buffer{}
			code := o.Output(buf, makeResults(trs...), util.OutputConfig{FormatOptions: []string{foSort}})
			assert.Equal(t, 0, code, buf.String())
			doc := decodeDoc(t, buf.Bytes())
			summary := doc["summary"].(map[string]any)
			assert.EqualValues(t, 3, summary["test-count"])
			assert.EqualValues(t, 0, summary["failed-count"])
			for _, r := range docResults(t, doc) {
				assert.Equal(t, true, r["successful"], "%v", r["resource-id"])
				assert.NotContains(t, r["summary-line"], "unsupported", "%v", r["resource-id"])
			}
			assert.NotContains(t, buf.String(), "cannot render result")
			assert.NotContains(t, logs.String(), "cannot render result")
			assert.Contains(t, buf.String(), `"1":"+Inf"`)
			assert.Contains(t, buf.String(), `"true":"a"`)
			assert.Contains(t, buf.String(), `"NaN":"a"`)
		})
	}
}

// TestSummaryLineWritesNonFinite: the human failure text (summary-line here;
// the same function writes rspecish, documentation, junit, nagios and tap
// failure messages) shows the values, not the encoder's error.
func TestSummaryLineWritesNonFinite(t *testing.T) {
	for _, compact := range []bool{false, true} {
		got := humanizeResult(nonFiniteResult(), compact, true)
		assert.Contains(t, got, "NaN")
		assert.Contains(t, got, "+Inf")
		assert.NotContains(t, got, "unsupported value", "compact=%v: %s", compact, got)
	}
}
