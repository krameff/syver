package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/krameff/syver/outputs"
)

// TestTwoDocumentSpecRefusedOnce is T-G7: the real binary refuses a spec
// holding a second YAML document, says so exactly once although validate
// and render read the spec twice (peek, then the real load), and prints no
// result. validate exits 78 (nagios 3), render 1. The message goes to the
// stream validate uses for errors in that format (outputs.ErrorsToStdout),
// and the other stream stays empty.
//
// REVERT-PROOF: removing the checkSingleDocument call from readJSONData
// makes validate exit 0 (the first document's check passes) and print a
// result.
func TestTwoDocumentSpecRefusedOnce(t *testing.T) {
	const msg = "a second YAML document starts here"
	p := passingSpec(t)
	spec := specFile(t, "file:\n  "+filepath.ToSlash(p)+":\n    exists: true\n---\nfile:\n  /no/such/path:\n    exists: true\n")

	for _, tc := range []struct {
		format string
		code   int
	}{
		{"rspecish", 78},
		{"documentation", 78},
		{"nagios", 3},
		{"json", 78},
		{"structured", 78},
	} {
		t.Run("validate "+tc.format, func(t *testing.T) {
			stdout, stderr, code := runMain(t, "-g", spec, "validate", "-f", tc.format)
			assert.Equal(t, tc.code, code, "stdout %q stderr %q", stdout, stderr)
			errStream, other := stderr, stdout
			if outputs.ErrorsToStdout(tc.format) {
				errStream, other = stdout, stderr
			}
			assert.Equal(t, 1, strings.Count(errStream, msg), errStream)
			assert.Contains(t, errStream, spec+":5: "+msg)
			assert.Empty(t, other)
		})
	}

	t.Run("render", func(t *testing.T) {
		stdout, stderr, code := runMain(t, "-g", spec, "render")
		assert.Equal(t, 1, code, "stderr %q", stderr)
		assert.Equal(t, 1, strings.Count(stderr, msg), stderr)
		assert.Contains(t, stderr, spec+":5: "+msg)
		assert.Empty(t, stdout)
	})
}
