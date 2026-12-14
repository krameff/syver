package main

import (
	"strings"
	"testing"
)

// TestMainValidatesSpecFromStdin runs `syver -g - validate` as a real process
// with the spec on a pipe. No shipped wrapper reads a spec from stdin, so this
// is the only check that the CLI wiring of `-g -` still works end to end. The
// spec needs no system state, so it runs on every platform.
//
// REVERT-PROOF: make readStdinOnce() in internal/syver/store.go read os.Stdin
// on every call (drop its sync.Once). The second read then gets nothing, and
// this fails with "found 0 tests, source: STDIN".
func TestMainValidatesSpecFromStdin(t *testing.T) {
	spec := "matching:\n  stdin-ok:\n    content: a\n    matches: a\n"
	stdout, stderr, code := runMainStdin(t, strings.NewReader(spec), "-g", "-", "validate", "--no-color")
	if code != 0 || !strings.Contains(stdout, "Count: 1, Failed: 0, Skipped: 0") {
		t.Fatalf("`-g - validate` with the spec on stdin: exit %d, want 0 and one passing check; "+
			"if stderr says \"found 0 tests, source: STDIN\", stdin was read more than once, "+
			"see readStdinOnce() in internal/syver/store.go\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}
