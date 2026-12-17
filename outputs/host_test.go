package outputs

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
)

// fixedHost is a host block with invented values; no test here reads the
// real host.
func fixedHost() *util.HostInfo {
	return &util.HostInfo{
		ID:                 "web-01",
		IDSource:           "override",
		Fingerprint:        strings.Repeat("ab", 32),
		FingerprintSignals: []string{"machine-id", "mac", "hostname"},
		Hostname:           "web-01",
		OS:                 "linux",
		Arch:               "amd64",
		Container:          false,
		Labels:             map[string]string{"env": "prod", "group": "web"},
	}
}

func fixedRun() *util.RunInfo {
	return &util.RunInfo{SyverVersion: "0.24.0", Spec: "/etc/syver/syver.yaml"}
}

var (
	hostT0 = time.Date(2026, 12, 14, 10, 0, 0, 123456789, time.UTC)
	hostT1 = time.Date(2026, 12, 14, 10, 2, 0, 456789012, time.UTC)
)

// timedResult is a passing result that ran from start to end.
func timedResult(id string, start, end time.Time) resource.TestResult {
	return resource.TestResult{ResourceType: "File", ResourceId: id, Property: "exists", Result: resource.SUCCESS,
		StartTime: start, EndTime: end, Duration: end.Sub(start)}
}

func withBlocks(opts ...string) util.OutputConfig {
	return util.OutputConfig{FormatOptions: opts, Host: fixedHost(), Run: fixedRun()}
}

// topLevelKeys returns a JSON object's keys in document order.
func topLevelKeys(t *testing.T, b []byte) []string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(b))
	tok, err := dec.Token()
	require.NoError(t, err)
	require.Equal(t, json.Delim('{'), tok)
	var keys []string
	for dec.More() {
		k, err := dec.Token()
		require.NoError(t, err)
		keys = append(keys, k.(string))
		var skip json.RawMessage
		require.NoError(t, dec.Decode(&skip))
	}
	return keys
}

// TestJSONHostAndRunBlocks (T-O1): keys sort host, results, run, summary, and
// ansible-lockdown's screen output, `grep -A 4 '"summary":'` over
// `-o pretty`, is the same five lines with the blocks as without.
//
// REVERT-PROOF: renaming the "summary" key to "asummary" in Json.Output makes
// it sort before run, which fails the key order and the grep comparison.
func TestJSONHostAndRunBlocks(t *testing.T) {
	results := func() <-chan []resource.TestResult {
		return makeResults(timedResult("/a", hostT0, hostT0.Add(time.Second)), timedResult("/b", hostT0.Add(time.Second), hostT1))
	}
	var with, without bytes.Buffer
	require.Equal(t, 0, Json{}.Output(&with, results(), withBlocks(foPretty)))
	require.Equal(t, 0, Json{}.Output(&without, results(), util.OutputConfig{FormatOptions: []string{foPretty}}))

	assert.Equal(t, []string{"host", "results", "run", "summary"}, topLevelKeys(t, with.Bytes()))
	assert.Equal(t, []string{"results", "summary"}, topLevelKeys(t, without.Bytes()))

	doc := decodeDoc(t, with.Bytes())
	host := doc["host"].(map[string]any)
	assert.Equal(t, "web-01", host["id"])
	assert.Equal(t, map[string]any{"env": "prod", "group": "web"}, host["labels"])
	run := doc["run"].(map[string]any)
	assert.Equal(t, "0.24.0", run["syver-version"])
	assert.Equal(t, "/etc/syver/syver.yaml", run["spec"])
	assert.Equal(t, "2026-12-14T10:00:00.123456789Z", run["start-time"])
	assert.Equal(t, "2026-12-14T10:02:00.456789012Z", run["end-time"])

	// The host object's keys are in the struct's order.
	assert.Contains(t, with.String(), `"id": "web-01",`+"\n"+`        "id-source": "override",`)

	got, want := grepAfter(with.String(), `"summary":`, 4), grepAfter(without.String(), `"summary":`, 4)
	assert.Equal(t, want, got)
	assert.Equal(t, 5, strings.Count(got, "\n"))
	assert.Contains(t, got, `"summary": {`)
}

// grepAfter is `grep -A after PATTERN` for one match: the first line holding
// pattern and the after lines that follow it, each ending in "\n". Done here
// rather than by running grep, whose argument quoting differs on Windows.
func grepAfter(text, pattern string, after int) string {
	lines := strings.SplitAfter(text, "\n")
	for i, l := range lines {
		if strings.Contains(l, pattern) {
			end := min(i+1+after, len(lines))
			return strings.Join(lines[i:end], "")
		}
	}
	return ""
}

// TestJSONExcludeHost (T-O2): -o exclude_host drops host and keeps run.
//
// REVERT-PROOF: ignoring the option in hostBlock fails the host assertion.
func TestJSONExcludeHost(t *testing.T) {
	var buf bytes.Buffer
	Json{}.Output(&buf, makeResults(timedResult("/a", hostT0, hostT1)), withBlocks(foExcludeHost))
	assert.Equal(t, []string{"results", "run", "summary"}, topLevelKeys(t, buf.Bytes()))

	buf.Reset()
	Json{}.Output(&buf, makeResults(timedResult("/a", hostT0, hostT1)), withBlocks("EXCLUDE_HOST"))
	assert.NotContains(t, buf.String(), `"host"`, "options match without regard to case")
}

// TestStructuredHostAndRunBlocks (T-O3): host and run follow summary-line,
// exclude_host drops host, and a zero OutputConfig writes today's document.
//
// REVERT-PROOF: dropping omitempty from the Host tag writes "host":null in the
// zero-config row.
func TestStructuredHostAndRunBlocks(t *testing.T) {
	res := func() <-chan []resource.TestResult { return makeResults(timedResult("/a", hostT0, hostT1)) }
	var buf bytes.Buffer
	Structured{}.Output(&buf, res(), withBlocks())
	assert.Equal(t, []string{"results", "summary", "summary-line", "host", "run"}, topLevelKeys(t, buf.Bytes()))

	buf.Reset()
	Structured{}.Output(&buf, res(), withBlocks(foExcludeHost))
	assert.Equal(t, []string{"results", "summary", "summary-line", "run"}, topLevelKeys(t, buf.Bytes()))

	buf.Reset()
	Structured{}.Output(&buf, res(), util.OutputConfig{})
	assert.Equal(t, []string{"results", "summary", "summary-line"}, topLevelKeys(t, buf.Bytes()))
	assert.NotContains(t, buf.String(), `"host"`)
	assert.NotContains(t, buf.String(), `"run"`)
}

// junitDoc is the part of a junit document these tests read.
type junitDoc struct {
	XMLName    xml.Name `xml:"testsuite"`
	Hostname   string   `xml:"hostname,attr"`
	Properties []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	} `xml:"properties>property"`
	Testcases []struct {
		Name string `xml:"name,attr"`
	} `xml:"testcase"`
}

// TestJUnitHostAndRunProperties (T-O4): suite properties before the first
// testcase, in the listed order, values escaped, the hostname attribute when
// valid and not excluded; the document parses.
//
// REVERT-PROOF: writing the suite properties after the testcases (moving the
// block below the testcase loop) fails the "before the first testcase"
// assertion.
func TestJUnitHostAndRunProperties(t *testing.T) {
	h := fixedHost()
	h.Labels = map[string]string{"zone": `<a&b"c>`, "env": "prod"}
	cfg := util.OutputConfig{Host: h, Run: fixedRun()}
	var buf bytes.Buffer
	JUnit{}.Output(&buf, makeResults(timedResult("/a", hostT0, hostT1)), cfg)
	out := buf.String()

	var doc junitDoc
	require.NoError(t, xml.Unmarshal(buf.Bytes(), &doc), out)
	assert.Equal(t, "web-01", doc.Hostname)
	var names []string
	got := map[string]string{}
	for _, p := range doc.Properties {
		names = append(names, p.Name)
		got[p.Name] = p.Value
	}
	assert.Equal(t, []string{
		"syver.host.id", "syver.host.id-source", "syver.host.fingerprint", "syver.host.fingerprint-signals",
		"syver.host.hostname", "syver.host.os", "syver.host.arch", "syver.host.container",
		"syver.host.label.env", "syver.host.label.zone",
		"syver.run.syver-version", "syver.run.spec", "syver.run.start-time", "syver.run.end-time",
	}, names)
	assert.Equal(t, `<a&b"c>`, got["syver.host.label.zone"])
	assert.Contains(t, out, `value="&lt;a&amp;b&#34;c&gt;"`)
	assert.Equal(t, "machine-id,mac,hostname", got["syver.host.fingerprint-signals"])
	assert.Equal(t, "false", got["syver.host.container"])
	assert.Equal(t, "2026-12-14T10:00:00.123456789Z", got["syver.run.start-time"])
	assert.Less(t, strings.Index(out, "<properties>"), strings.Index(out, "<testcase"), "before the first testcase")
	assert.Contains(t, out, `<testsuite name="goss" `)

	t.Run("empty hostname has no attribute", func(t *testing.T) {
		h := fixedHost()
		h.Hostname = ""
		var buf bytes.Buffer
		JUnit{}.Output(&buf, makeResults(timedResult("/a", hostT0, hostT1)), util.OutputConfig{Host: h, Run: fixedRun()})
		assert.NotContains(t, buf.String(), "hostname=")
	})
	t.Run("excluded", func(t *testing.T) {
		var buf bytes.Buffer
		JUnit{}.Output(&buf, makeResults(timedResult("/a", hostT0, hostT1)), withBlocks(foExcludeHost))
		assert.NotContains(t, buf.String(), "hostname=")
		assert.NotContains(t, buf.String(), "syver.host.")
		assert.Contains(t, buf.String(), `<property name="syver.run.syver-version" value="0.24.0"/>`)
	})
	t.Run("zero config is unchanged", func(t *testing.T) {
		var buf bytes.Buffer
		JUnit{}.Output(&buf, makeResults(timedResult("/a", hostT0, hostT1)), util.OutputConfig{})
		assert.NotContains(t, buf.String(), "<properties>")
		assert.NotContains(t, buf.String(), "hostname=")
	})
}

// TestUnrenderableWithHostBlock (T-O5): the FEAT-028 unrenderable paths still
// give one failed entry and the right counts with the host block set.
func TestUnrenderableWithHostBlock(t *testing.T) {
	captureLog(t)
	for _, o := range []Outputer{Json{}, Structured{}} {
		var buf bytes.Buffer
		code := o.Output(&buf, makeResults(okResult(), unrenderableResult()), withBlocks(foSort))
		assert.Equal(t, 1, code)
		doc := decodeDoc(t, buf.Bytes())
		assert.Contains(t, doc, "host")
		assert.Contains(t, doc, "run")
		results := docResults(t, doc)
		require.Len(t, results, 2)
		failed := 0
		for _, r := range results {
			if r["successful"] == false {
				failed++
			}
		}
		assert.Equal(t, 1, failed)
		assert.EqualValues(t, 1, doc["summary"].(map[string]any)["failed-count"])
	}
}

// TestRunTimes (T-O6): the run block's times are the earliest non-zero start
// and the latest non-zero end; with no time at all both are omitted.
//
// REVERT-PROOF: letting runSpan.add take a zero StartTime makes the start
// "0001-01-01T00:00:00Z".
func TestRunTimes(t *testing.T) {
	var buf bytes.Buffer
	// The zero-time result comes last, so it is the one a careless rule
	// would keep.
	Json{}.Output(&buf, makeResults(
		timedResult("/late", hostT0.Add(time.Second), hostT1),
		timedResult("/early", hostT0, hostT0.Add(time.Second)),
		resource.TestResult{ResourceType: "File", ResourceId: "/zero", Property: "exists", Result: resource.SUCCESS},
	), withBlocks())
	run := decodeDoc(t, buf.Bytes())["run"].(map[string]any)
	assert.Equal(t, "2026-12-14T10:00:00.123456789Z", run["start-time"])
	assert.Equal(t, "2026-12-14T10:02:00.456789012Z", run["end-time"])

	buf.Reset()
	Json{}.Output(&buf, makeResults(resource.TestResult{ResourceType: "Syverfile", ResourceId: "x", Property: "validation", Result: resource.FAIL}), withBlocks())
	run = decodeDoc(t, buf.Bytes())["run"].(map[string]any)
	assert.NotContains(t, run, "start-time")
	assert.NotContains(t, run, "end-time")
	assert.Equal(t, "0.24.0", run["syver-version"])
}

// TestHostBlockFormats: only json, structured and junit write the blocks; the
// other formats ignore a set Host.
//
// REVERT-PROOF: adding exclude_host to tap's ValidOptions makes
// WritesHostBlock("tap") true.
func TestHostBlockFormats(t *testing.T) {
	for _, f := range Outputers() {
		want := f == "json" || f == "structured" || f == "junit"
		assert.Equal(t, want, WritesHostBlock(f), f)
	}
	for _, name := range []string{"rspecish", "documentation", "tap", "nagios"} {
		o, err := GetOutputer(name)
		require.NoError(t, err)
		var a bytes.Buffer
		o.Output(&a, makeResults(timedResult("/a", hostT0, hostT1)), withBlocks())
		assert.NotContains(t, a.String(), "web-01", name)
		assert.NotContains(t, a.String(), "0.24.0", name)
	}
}
