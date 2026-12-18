package main

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/krameff/syver/outputs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// e2eCount reads the test count from a format's output. ok is false for a
// format that writes no count (silent).
func e2eCount(t *testing.T, format, stdout string) (n int, ok bool) {
	t.Helper()
	first := func(re string) int {
		m := regexp.MustCompile(re).FindStringSubmatch(stdout)
		require.NotNil(t, m, "no %s in:\n%s", re, stdout)
		n, err := strconv.Atoi(m[1])
		require.NoError(t, err)
		return n
	}
	switch format {
	case "documentation", "rspecish", "nagios":
		return first(`Count: (\d+), Failed: \d+, Skipped: \d+`), true
	case "json", "structured":
		var doc struct {
			Summary struct {
				TestCount *int `json:"test-count"`
			} `json:"summary"`
		}
		require.NoError(t, json.Unmarshal([]byte(stdout), &doc), stdout)
		require.NotNil(t, doc.Summary.TestCount, stdout)
		return *doc.Summary.TestCount, true
	case "junit":
		return first(`<testsuite [^>]*tests="(\d+)"`), true
	case "tap":
		return first(`(?m)^1\.\.(\d+)$`), true
	case "prometheus":
		for _, line := range strings.Split(stdout, "\n") {
			if strings.HasPrefix(line, "syver_tests_outcomes_total") {
				f := strings.Fields(line)
				v, err := strconv.ParseFloat(f[len(f)-1], 64)
				require.NoError(t, err, line)
				n += int(v)
			}
		}
		return n, true
	case "silent":
		return 0, false
	}
	t.Fatalf("format %q: say how its count is read", format)
	return 0, false
}

// TestValidateEmptyListOnlyResource: `validate` on a spec whose only resource
// sets nothing but an empty list, alone and between two passing checks, in
// every format and, where the format takes it, with -o sort. Each run exits 0
// with the count of the real checks, warns about the empty list exactly once,
// and does not panic.
//
// Released 0.22.0 and 0.23.0 panicked here (exit 2) under -f documentation, and
// under -o sort in every format that accepts it once the empty resource sat
// among other resources.
//
// REVERT-PROOF: with dropEmptyGroups removed from runValidation AND the len
// checks removed from Documentation.Output and getResults, every documentation
// row and every mixed-spec sort row exits 2 with a panic. Removing only one side
// keeps this test green: the other side alone is enough, and each has its own
// unit test.
func TestValidateEmptyListOnlyResource(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	empty := "service:\n  sshd:\n    runlevels: []\n"
	specs := []struct {
		name string
		body string
		want int
	}{
		{"only the empty list", empty, 0},
		{"between passing checks", "file:\n  " + dir + ":\n    exists: true\n" + empty +
			"user:\n  nosuchuser-syver-test:\n    exists: false\n", 2},
	}
	for _, format := range outputs.Outputers() {
		if format == "discovery" {
			continue // a different mode: it reports registers, not checks
		}
		optionSets := [][]string{nil}
		if slices.Contains(outputs.ValidOptionsFor(format), "sort") {
			optionSets = append(optionSets, []string{"-o", "sort"})
		}
		for _, s := range specs {
			spec := specFile(t, s.body)
			for _, opts := range optionSets {
				t.Run(format+"/"+s.name+"/"+strings.Join(opts, ""), func(t *testing.T) {
					t.Parallel() // each row is its own process
					args := append([]string{"-g", spec, "validate", "--no-color", "-f", format}, opts...)
					stdout, stderr, code := runMain(t, args...)
					assert.NotContains(t, stderr, "panic", "stdout:\n%s", stdout)
					assert.Equal(t, 0, code, "stdout:\n%s\nstderr:\n%s", stdout, stderr)
					assert.Equal(t, 1, strings.Count(stderr, "sshd: service.runlevels is an empty list"),
						"the empty-list warning must appear exactly once:\n%s", stderr)
					n, ok := e2eCount(t, format, stdout)
					if !ok {
						assert.Empty(t, stdout)
						return
					}
					assert.Equal(t, s.want, n, stdout)
				})
			}
		}
	}
}
