package outputs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestStreamClassificationCoversEveryFormat: every format validate accepts
// says where its errors and its --retry-timeout progress go. The table must
// name exactly the formats Outputers() lists, so a new format cannot be added
// without deciding both.
//
// REVERT-PROOF: add a fake name to the table (or flip a value) and the test
// fails.
func TestStreamClassificationCoversEveryFormat(t *testing.T) {
	want := map[string]struct{ errorsToStdout, progressToStdout bool }{
		"discovery":     {false, false},
		"documentation": {true, true},
		"json":          {false, false},
		"junit":         {false, false},
		"nagios":        {true, false},
		"prometheus":    {false, false},
		"rspecish":      {true, true},
		"silent":        {false, false},
		"structured":    {false, false},
		"tap":           {false, false},
	}
	seen := map[string]bool{}
	for _, f := range Outputers() {
		seen[f] = true
		w, ok := want[f]
		if !assert.True(t, ok, "format %q is not classified in this table", f) {
			continue
		}
		assert.Equal(t, w.errorsToStdout, ErrorsToStdout(f), "ErrorsToStdout(%q)", f)
		assert.Equal(t, w.progressToStdout, ProgressToStdout(f), "ProgressToStdout(%q)", f)
	}
	for f := range want {
		assert.True(t, seen[f], "table names %q, which Outputers() does not list", f)
	}
	assert.False(t, ErrorsToStdout("bogus"), "an unknown name keeps stdout for the result")
	assert.False(t, ProgressToStdout("bogus"))
}
