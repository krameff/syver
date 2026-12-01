package outputs

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
)

// TestStructuredRendersNonFiniteExpectation: the same three forms as json.
// Structured used to print an empty document for any one of them.
func TestStructuredRendersNonFiniteExpectation(t *testing.T) {
	for _, tc := range nonFiniteExpectations(t) {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLog(t)
			buf := &bytes.Buffer{}
			code := Structured{}.Output(buf, makeResults(tc.result), util.OutputConfig{})
			require.NotEmpty(t, strings.TrimSpace(buf.String()), "the document is empty")

			doc := decodeDoc(t, buf.Bytes())
			summary := doc["summary"].(map[string]any)
			assert.EqualValues(t, 1, summary["test-count"])
			results := docResults(t, doc)
			require.Len(t, results, 1)
			mr, err := json.Marshal(results[0]["matcher-result"])
			require.NoError(t, err)
			assert.Contains(t, string(mr), `"+Inf"`)
			assert.NotContains(t, buf.String(), "cannot render result")
			assert.NotContains(t, logs.String(), "cannot render result")
			if tc.fail {
				assert.Equal(t, 1, code)
			} else {
				assert.Equal(t, 0, code)
			}
		})
	}
}

// TestStructuredUnrenderableResultEmitsFailedEntry: one unrenderable result
// becomes a failed entry; the rest of the document still renders.
func TestStructuredUnrenderableResultEmitsFailedEntry(t *testing.T) {
	logs := captureLog(t)
	buf := &bytes.Buffer{}
	code := Structured{}.Output(buf, makeResults(okResult(), unrenderableResult(), nonFiniteResult()), util.OutputConfig{FormatOptions: []string{foSort}})
	assert.Equal(t, 1, code)
	require.NotEmpty(t, strings.TrimSpace(buf.String()), "the document is empty")

	doc := decodeDoc(t, buf.Bytes())
	summary := doc["summary"].(map[string]any)
	assert.EqualValues(t, 3, summary["test-count"])
	assert.EqualValues(t, 2, summary["failed-count"], "the failing result and the unrenderable one")
	assert.Contains(t, doc["summary-line"], "Failed: 2")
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
			assert.Equal(t, "/ok", r["resource-id"])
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
	assert.Contains(t, logs.String(), "[ERROR] structured output: cannot render result Command chan-check")
}

// successfulByID renders trs with o and returns each result's "successful".
func successfulByID(t *testing.T, o Outputer, trs ...resource.TestResult) map[string]any {
	t.Helper()
	buf := &bytes.Buffer{}
	o.Output(buf, makeResults(trs...), util.OutputConfig{})
	out := map[string]any{}
	for _, r := range docResults(t, decodeDoc(t, buf.Bytes())) {
		out[r["resource-id"].(string)] = r["successful"]
	}
	return out
}

// TestStructuredSuccessfulField: structured reports `successful` by the json
// rule. Nothing upstream of the outputters sets TestResult.Successful, so it
// was false on every result.
func TestStructuredSuccessfulField(t *testing.T) {
	trs := []resource.TestResult{
		{ResourceType: "File", ResourceId: "pass", Property: "exists", Result: resource.SUCCESS},
		{ResourceType: "File", ResourceId: "fail", Property: "exists", Result: resource.FAIL},
		{ResourceType: "File", ResourceId: "skip", Property: "exists", Result: resource.SKIP, Skipped: true},
	}
	got := successfulByID(t, Structured{}, trs...)
	assert.Equal(t, map[string]any{"pass": true, "fail": false, "skip": true}, got)
	assert.Equal(t, successfulByID(t, Json{}, trs...), got, "structured and json must agree")
}

// TestStructuredCouldNotRunStaysUnsuccessful: the panic and could-not-run
// results (resource/panic.go, serve's validation error) stay unsuccessful.
func TestStructuredCouldNotRunStaysUnsuccessful(t *testing.T) {
	panicErr := resource.ValidateError("panic: boom")
	trs := []resource.TestResult{
		{ResourceType: "Command", ResourceId: "panicked", Property: "panic", Result: resource.FAIL, Err: &panicErr},
		{ResourceType: "Syverfile", ResourceId: "could-not-run", Property: "validation", Result: resource.FAIL,
			Err: resource.NewValidateError(errors.New("dependency cycle"))},
	}
	got := successfulByID(t, Structured{}, trs...)
	assert.Equal(t, map[string]any{"panicked": false, "could-not-run": false}, got)
}

// TestStructuredUnrenderableFailingResultCountedOnce: a result that already
// failed is counted once when it becomes a placeholder, not twice.
func TestStructuredUnrenderableFailingResultCountedOnce(t *testing.T) {
	captureLog(t)
	buf := &bytes.Buffer{}
	code := Structured{}.Output(buf, makeResults(okResult(), unrenderableFailingResult()), util.OutputConfig{})
	assert.Equal(t, 1, code)
	doc := decodeDoc(t, buf.Bytes())
	summary := doc["summary"].(map[string]any)
	assert.EqualValues(t, 2, summary["test-count"])
	assert.EqualValues(t, 1, summary["failed-count"])
	assert.Contains(t, doc["summary-line"], "Failed: 1")
}
