package outputs

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	yaml "go.yaml.in/yaml/v3"

	"github.com/krameff/syver/internal/doctest"
	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
)

// hostIdentityPage is the user guide the full output examples live in.
const hostIdentityPage = "docs/host-identity.md"

// docHost and docRun are the illustrative host and run values the page's
// full examples are written with: `--host-id web-01 --label env=prod`, a
// spec at /etc/syver/syver.yaml, and a fingerprint that is plainly not a
// real one.
func docHost() *util.HostInfo {
	return &util.HostInfo{
		ID:                 "web-01",
		IDSource:           "override",
		Fingerprint:        strings.Repeat("0123456789abcdef", 4),
		FingerprintSignals: []string{"machine-id", "mac", "hostname"},
		Hostname:           "web-01.example.com",
		OS:                 "linux",
		Arch:               "amd64",
		Container:          false,
		Labels:             map[string]string{"env": "prod"},
	}
}

func docRun() *util.RunInfo {
	return &util.RunInfo{SyverVersion: "0.24.0", Spec: "/etc/syver/syver.yaml"}
}

// docCheckStart and docCheckDuration are the page's result times.
var (
	docCheckStart    = time.Date(2026, 12, 14, 10, 0, 0, 123456789, time.UTC)
	docCheckDuration = 4321 * time.Nanosecond
)

// docSpecResults validates the page's spec-one-check spec, a matching check
// that needs no system state, and gives each result the page's fixed times.
func docSpecResults(t *testing.T) []resource.TestResult {
	t.Helper()
	var spec struct {
		Matching resource.MatchingMap `yaml:"matching"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(doctest.Block(t, hostIdentityPage, "spec-one-check")), &spec))
	require.NotEmpty(t, spec.Matching, "spec-one-check has no matching checks")
	ids := make([]string, 0, len(spec.Matching))
	for id := range spec.Matching {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var results []resource.TestResult
	for _, id := range ids {
		for _, r := range spec.Matching[id].Validate(t.Context(), nil) {
			r.StartTime = docCheckStart
			r.EndTime = docCheckStart.Add(docCheckDuration)
			r.Duration = docCheckDuration
			results = append(results, r)
		}
	}
	return results
}

// junitTimestamp is the testsuite timestamp attribute: when the output was
// written, the one wall-clock value in it.
var junitTimestamp = regexp.MustCompile(`timestamp="[^"]*"`)

// TestDocHostIdentityExamples (T-DOC1): the complete json, structured and
// junit examples on the host identity page are exactly what the formatters
// write for the page's spec, host, run and times. The junit suite timestamp
// is when the output is written, so it is taken from the page.
//
// REVERT-PROOF: renaming "fingerprint-signals" in the page's json-full block,
// or moving junit's <properties> after the testcases in junit.go, fails the
// matching subtest.
func TestDocHostIdentityExamples(t *testing.T) {
	results := docSpecResults(t)
	for _, tc := range []struct {
		name string
		out  Outputer
		opts []string
	}{
		{"json-full", Json{}, []string{foPretty}},
		{"structured-full", Structured{}, []string{foPretty}},
		{"junit-full", JUnit{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := doctest.Block(t, hostIdentityPage, tc.name)
			var buf bytes.Buffer
			tc.out.Output(&buf, makeResults(results...), util.OutputConfig{FormatOptions: tc.opts, Host: docHost(), Run: docRun()})
			got := strings.TrimRight(buf.String(), "\n")
			if tc.name == "junit-full" {
				ts := junitTimestamp.FindString(want)
				require.NotEmpty(t, ts, "the junit example has no timestamp attribute")
				got = junitTimestamp.ReplaceAllLiteralString(got, ts)
			}
			assert.Equal(t, want, got)
		})
	}
}
