package outputs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
)

// renderedCount reads the test count a format writes, or reports that the
// format writes none. Every registered outputer must have an entry: a new one
// fails TestEveryOutputerToleratesEmptyResultGroups until it says how its count
// is read.
var renderedCount = map[string]func(out string) (int, error){
	"documentation": summaryLineCount,
	"rspecish":      summaryLineCount,
	"nagios":        summaryLineCount,
	"json":          jsonSummaryCount,
	"structured":    jsonSummaryCount,
	"junit":         firstIntMatch(regexp.MustCompile(`<testsuite [^>]*tests="(\d+)"`)),
	"tap":           firstIntMatch(regexp.MustCompile(`(?m)^1\.\.(\d+)$`)),
	"prometheus":    prometheusTestCount,
	// silent writes nothing, so it has no count to read; its output is
	// checked to be empty instead.
	"silent": nil,
}

var countLine = regexp.MustCompile(`Count: (\d+), Failed: \d+, Skipped: \d+`)

func summaryLineCount(out string) (int, error) { return firstIntMatch(countLine)(out) }

func firstIntMatch(re *regexp.Regexp) func(string) (int, error) {
	return func(out string) (int, error) {
		m := re.FindStringSubmatch(out)
		if m == nil {
			return 0, fmt.Errorf("no match for %s", re)
		}
		return strconv.Atoi(m[1])
	}
}

func jsonSummaryCount(out string) (int, error) {
	var doc struct {
		Summary struct {
			TestCount *int `json:"test-count"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		return 0, err
	}
	if doc.Summary.TestCount == nil {
		return 0, fmt.Errorf("no summary.test-count")
	}
	return *doc.Summary.TestCount, nil
}

// prometheusTestCount sums syver_tests_outcomes_total: one increment per
// result, so the sum is the count.
func prometheusTestCount(out string) (int, error) {
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "syver_tests_outcomes_total") {
			continue
		}
		f := strings.Fields(line)
		v, err := strconv.ParseFloat(f[len(f)-1], 64)
		if err != nil {
			return 0, fmt.Errorf("%q: %w", line, err)
		}
		n += int(v)
	}
	return n, nil
}

func oneResultGroup(id string, outcome int) []resource.TestResult {
	now := time.Now()
	return []resource.TestResult{{
		Successful:   outcome != resource.FAIL,
		Skipped:      outcome == resource.SKIP,
		Result:       outcome,
		ResourceType: "File",
		ResourceId:   id,
		Property:     "exists",
		StartTime:    now,
		EndTime:      now,
	}}
}

// TestEveryOutputerToleratesEmptyResultGroups: a resource that checks nothing
// (no attributes, or only empty lists) is an empty result group. Every format,
// with and without the sort option, must render it as nothing: no panic, the
// count of the real results only, and exit 0.
//
// It panicked in two places: the documentation format took each group's first
// result for its header, and the sort option's comparator read every group's
// first result, which crashed every format that accepts sort once an empty group
// sat among two or more groups.
//
// The format list comes from the registry, so a new outputer is covered without
// editing this test.
//
// REVERT-PROOF: remove the len check in Documentation.Output and both unsorted
// documentation rows panic (sorted, getResults has already dropped the empty
// groups); remove the one in getResults and the mixed-groups sort row panics in
// documentation, json, junit, rspecish, structured and tap. Remove both and the
// sorted only-empty documentation row panics too.
func TestEveryOutputerToleratesEmptyResultGroups(t *testing.T) {
	groupSets := []struct {
		name   string
		groups [][]resource.TestResult
		want   int
	}{
		{"only an empty group", [][]resource.TestResult{{}}, 0},
		{"empty groups first, between and last", [][]resource.TestResult{
			{},
			oneResultGroup("/b", resource.SUCCESS),
			{},
			oneResultGroup("/c", resource.SKIP),
			{},
			oneResultGroup("/a", resource.SKIP),
			{},
		}, 3},
	}

	for _, name := range Outputers() {
		if name == "discovery" {
			continue // not an Outputer: it takes a map, not result groups
		}
		readCount, known := renderedCount[name]
		if !known {
			t.Errorf("%s: no entry in renderedCount; say how its test count is read", name)
			continue
		}
		optionSets := [][]string{nil}
		if slices.Contains(ValidOptionsFor(name), foSort) {
			optionSets = append(optionSets, []string{foSort})
		}
		for _, gs := range groupSets {
			for _, opts := range optionSets {
				t.Run(fmt.Sprintf("%s/%s/%v", name, gs.name, opts), func(t *testing.T) {
					defer resetMetrics()
					o, err := GetOutputer(name)
					if err != nil {
						t.Fatalf("GetOutputer(%q): %v", name, err)
					}
					ch := make(chan []resource.TestResult, len(gs.groups))
					for _, g := range gs.groups {
						ch <- g
					}
					close(ch)

					var buf bytes.Buffer
					code, panicked := func() (code int, panicked any) {
						defer func() { panicked = recover() }()
						return o.Output(&buf, ch, util.OutputConfig{FormatOptions: opts}), nil
					}()
					if panicked != nil {
						t.Fatalf("panicked: %v", panicked)
					}
					if code != 0 {
						t.Errorf("exit code %d, want 0: nothing failed\n%s", code, buf.String())
					}
					if readCount == nil {
						if buf.Len() != 0 {
							t.Errorf("wrote %q, want nothing", buf.String())
						}
						return
					}
					got, err := readCount(buf.String())
					if err != nil {
						t.Fatalf("reading the count: %v\n%s", err, buf.String())
					}
					if got != gs.want {
						t.Errorf("count %d, want %d\n%s", got, gs.want, buf.String())
					}
				})
			}
		}
	}
}
