package syver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-sprout/sprout/sprigin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/internal/hostinfo"
	"github.com/krameff/syver/util"
)

// stubDiscovery replaces discoverHost for the test with a stub that counts
// its calls and never reads the real host. It honours the override as
// hostinfo.resolve does, so the CLI value can be followed to the output.
func stubDiscovery(t *testing.T) *int {
	t.Helper()
	calls := new(int)
	prev := discoverHost
	discoverHost = func(_ context.Context, override string, labels map[string]string) util.HostInfo {
		*calls++
		h := util.HostInfo{ID: "stub-id", IDSource: "machine-id", Fingerprint: strings.Repeat("0", 64),
			FingerprintSignals: []string{"machine-id"}, Hostname: "stub-host", OS: "linux", Arch: "amd64", Labels: labels}
		if override != "" {
			h.ID, h.IDSource = override, "override"
		}
		return h
	}
	t.Cleanup(func() { discoverHost = prev })
	return calls
}

// serveJSON builds a health handler for the passing spec with the given
// format options and returns a func that makes one Accept: application/json
// request and decodes the body.
func serveJSON(t *testing.T, cfg func(*util.Config), opts ...string) func() map[string]any {
	t.Helper()
	c, err := util.NewConfig(
		util.WithSpecFile(filepath.Join("testdata", "passing.goss.yaml")),
		util.WithOutputFormat("rspecish"),
		util.WithFormatOptions(opts...),
		util.WithCache(time.Hour),
	)
	require.NoError(t, err)
	if cfg != nil {
		cfg(c)
	}
	h, err := newHealthHandler(t.Context(), c)
	require.NoError(t, err)
	return func() map[string]any {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, makeRequest(t, c, map[string][]string{"Accept": {"application/json"}}))
		require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
		var doc map[string]any
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &doc), rr.Body.String())
		return doc
	}
}

// TestServeHostBlockIsOptIn (T-S1): serve writes the host and run blocks only
// with -o include_host, and discovers the host only then, once.
//
// REVERT-PROOF: for (a), setting host and run on every handler (dropping the
// include_host condition in newHealthHandler) fails "default"; for (b),
// discovering in output() per request fails the call count.
func TestServeHostBlockIsOptIn(t *testing.T) {
	quietLogs(t)
	t.Run("default", func(t *testing.T) {
		calls := stubDiscovery(t)
		get := serveJSON(t, nil)
		doc := get()
		assert.NotContains(t, doc, "host")
		assert.NotContains(t, doc, "run")
		assert.Equal(t, 0, *calls, "no discovery without include_host")
	})
	t.Run("include_host", func(t *testing.T) {
		calls := stubDiscovery(t)
		get := serveJSON(t, func(c *util.Config) { c.Labels = []string{"env=prod"} }, "include_host")
		for range 3 {
			doc := get()
			require.Contains(t, doc, "host")
			require.Contains(t, doc, "run")
			assert.Equal(t, map[string]any{"env": "prod"}, doc["host"].(map[string]any)["labels"])
		}
		assert.Equal(t, 1, *calls, "discovered once at startup")
	})
	t.Run("include_host with --host-id", func(t *testing.T) {
		stubDiscovery(t)
		get := serveJSON(t, func(c *util.Config) { c.HostID = "web-01" }, "include_host")
		host := get()["host"].(map[string]any)
		assert.Equal(t, "web-01", host["id"])
		assert.Equal(t, "override", host["id-source"])
	})
	t.Run("include_host and exclude_host", func(t *testing.T) {
		calls := stubDiscovery(t)
		doc := serveJSON(t, nil, "include_host", "exclude_host")()
		assert.NotContains(t, doc, "host")
		assert.Contains(t, doc, "run")
		assert.Equal(t, 0, *calls, "nothing to discover for")
	})
	t.Run("cached response keeps its run times", func(t *testing.T) {
		stubDiscovery(t)
		get := serveJSON(t, nil, "include_host")
		first := get()
		time.Sleep(20 * time.Millisecond)
		second := get()
		run1, run2 := first["run"].(map[string]any), second["run"].(map[string]any)
		assert.Equal(t, run1["start-time"], run2["start-time"], "the cached checks' time, not the request's")
		earliest := ""
		for _, r := range second["results"].([]any) {
			st := r.(map[string]any)["start-time"].(string)
			if earliest == "" || st < earliest {
				earliest = st
			}
		}
		assert.Equal(t, earliest, run2["start-time"])
		spec, err := filepath.Abs(filepath.Join("testdata", "passing.goss.yaml"))
		require.NoError(t, err)
		assert.Equal(t, spec, run2["spec"])
	})
	t.Run("bad override from a library caller", func(t *testing.T) {
		stubDiscovery(t)
		c, err := util.NewConfig(util.WithSpecFile(filepath.Join("testdata", "passing.goss.yaml")), util.WithFormatOptions("include_host"))
		require.NoError(t, err)
		c.HostID = "a b"
		_, err = newHealthHandler(t.Context(), c)
		assert.ErrorContains(t, err, "--host-id")
	})
}

// validateWithHost runs Validate on the passing spec and returns stdout, stderr
// and the exit code.
func validateWithHost(t *testing.T, format string, cfg func(*util.Config), opts ...string) (string, string, int) {
	t.Helper()
	var out bytes.Buffer
	c, err := util.NewConfig(
		util.WithSpecFile(filepath.Join("testdata", "passing.goss.yaml")),
		util.WithOutputFormat(format),
		util.WithFormatOptions(opts...),
		util.WithResultWriter(&out),
	)
	require.NoError(t, err)
	c.LogLevel = "WARN"
	if cfg != nil {
		cfg(c)
	}
	var code int
	_, stderr := captureStdoutStderr(t, func() { code, err = Validate(t.Context(), c) })
	require.NoError(t, err)
	return out.String(), stderr, code
}

var volatileJSON = regexp.MustCompile(`"(start-time|end-time)":"[^"]*"|"(duration|total-duration)":[0-9]+|Duration: [0-9.]+s`)

// TestValidateHostBlock: validate writes host and run for json, structured
// and junit, discovering once; never discovers for the other formats or with
// exclude_host; and passes the override and labels through.
//
// REVERT-PROOF: discovering inside the retry loop is not caught here (one
// attempt); making hostAndRun discover before the WritesHostBlock check fails
// the rspecish row's call count.
func TestValidateHostBlock(t *testing.T) {
	for _, format := range []string{"json", "structured", "junit"} {
		calls := stubDiscovery(t)
		out, _, code := validateWithHost(t, format, func(c *util.Config) {
			c.HostID = "web-01"
			c.Labels = []string{"env=prod"}
			c.AppVersion = "9.9.9"
		})
		assert.Equal(t, 0, code)
		assert.Equal(t, 1, *calls, format)
		assert.Contains(t, out, "web-01", format)
		assert.Contains(t, out, "9.9.9", format)
		assert.Contains(t, out, "prod", format)
	}
	for _, format := range []string{"rspecish", "tap", "nagios", "documentation"} {
		calls := stubDiscovery(t)
		validateWithHost(t, format, nil)
		assert.Equal(t, 0, *calls, format)
	}
	calls := stubDiscovery(t)
	out, _, _ := validateWithHost(t, "json", nil, "exclude_host")
	assert.Equal(t, 0, *calls, "exclude_host: nothing to discover for")
	assert.NotContains(t, out, `"host"`)
	assert.Contains(t, out, `"run":{"syver-version":`)
}

// TestValidateDiscoversOnceAcrossRetries: with --retry-timeout, validate
// discovers the host once, before the first attempt, so a WARN discovery logs
// (an OS identifier that could not be read) appears once however many
// attempts run, although the spec is decoded twice. The retry clock and sleep
// are seams: four attempts, no wall time.
//
// REVERT-PROOF: calling hostAndRun inside ValidateConfig's retry loop, once
// per attempt, fails both counts (4).
func TestValidateDiscoversOnceAcrossRetries(t *testing.T) {
	const warn = "[WARN] host identity: platform-uuid could not be read: ioreg timed out; id-source falls back to hostname, and fingerprint-signals has no machine-id"
	calls := stubDiscovery(t)
	stub := discoverHost
	discoverHost = func(ctx context.Context, override string, labels map[string]string) util.HostInfo {
		log.Print(warn)
		return stub(ctx, override, labels)
	}
	t.Cleanup(func() { discoverHost = stub })

	origSleep, origFn := retrySleep, nextRetrySleepFn
	t.Cleanup(func() { retrySleep, nextRetrySleepFn = origSleep, origFn })
	retrySleep = func(context.Context, time.Duration) error { return nil }
	retries := 0
	nextRetrySleepFn = func(time.Duration, time.Duration, time.Duration) (time.Duration, bool) {
		retries++
		return 0, retries < 4
	}

	spec := filepath.Join(t.TempDir(), "syver.yaml")
	writeFile(t, spec, "matching:\n  never:\n    content: a\n    matches: b\n")
	var out, progress bytes.Buffer
	c, err := util.NewConfig(
		util.WithSpecFile(spec),
		util.WithOutputFormat("json"),
		util.WithResultWriter(&out),
	)
	require.NoError(t, err)
	c.LogLevel = "WARN"
	c.ErrWriter = &progress
	c.RetryTimeout = time.Hour
	c.Sleep = time.Millisecond
	var code int
	_, stderr := captureStdoutStderr(t, func() { code, err = Validate(t.Context(), c) })
	require.Error(t, err)
	assert.Equal(t, 3, code)
	require.Equal(t, 3, strings.Count(progress.String(), "Attempt #"), "four attempts:\n%s", progress.String())
	assert.Equal(t, 1, *calls, "one discovery per run")
	assert.Equal(t, 1, strings.Count(stderr, warn), "the WARN once per run:\n%s", stderr)
}

// TestValidateIncludeHostWarns (T-C6): -o include_host under validate draws
// one WARN naming serve, and changes nothing in the output.
//
// REVERT-PROOF: removing the include_host WARN in checkFormatOptions fails the
// count.
func TestValidateIncludeHostWarns(t *testing.T) {
	stubDiscovery(t)
	plain, _, _ := validateWithHost(t, "json", nil)
	with, stderr, code := validateWithHost(t, "json", nil, "include_host", "INCLUDE_HOST")
	assert.Equal(t, 0, code)
	assert.Equal(t, 1, strings.Count(stderr, `[WARN] format option "include_host" only applies to serve; validate writes the host block by default`), stderr)
	assert.Equal(t, volatileJSON.ReplaceAllString(plain, ""), volatileJSON.ReplaceAllString(with, ""))

	_, stderr, _ = validateWithHost(t, "rspecish", nil, "include_host")
	assert.Equal(t, 1, strings.Count(stderr, "[WARN]"), "only the serve WARN, not a second 'no effect' one:\n%s", stderr)
}

// useHostname gives the hostname template function a source for the test.
func useHostname(t *testing.T, src func() (string, error)) {
	t.Helper()
	prev := templateHostnameSource
	templateHostnameSource = hostinfo.NewHostnameFunc(src)
	t.Cleanup(func() { templateHostnameSource = prev })
}

// TestTemplateHostname (T-T1): {{ hostname }} renders the memo's value; a
// source error or an invalid name fails the render, naming the function.
//
// REVERT-PROOF: making templateHostname return "" and no error when the source
// fails makes the two error rows render.
func TestTemplateHostname(t *testing.T) {
	useHostname(t, func() (string, error) { return "Web-01", nil })
	assert.Equal(t, `host: "Web-01"`, render(t, "", `host: "{{ hostname }}"`))

	useHostname(t, func() (string, error) { return "", errors.New("uname failed") })
	filter, err := NewTemplateFilter(nil, "", nil)
	require.NoError(t, err)
	_, err = filter([]byte(`host: "{{ hostname }}"`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "error calling hostname: hostname: cannot read the system host name: uname failed")

	useHostname(t, func() (string, error) { return "a:b", nil })
	_, err = filter([]byte(`host: "{{ hostname }}"`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `error calling hostname: hostname: the system host name "a:b" is not a valid host name (1 to 253 characters from A-Z a-z 0-9 . _ -)`)
}

// TestSproutHasNoHostname (T-T2): sprout defines no hostname function today,
// so ours is not shadowing one (funcMap is applied after sprout's map, so
// ours would win anyway).
func TestSproutHasNoHostname(t *testing.T) {
	_, ok := sprigin.TxtFuncMap()["hostname"]
	assert.False(t, ok)
	_, ok = funcMap["hostname"]
	assert.True(t, ok)
}

// TestHostnameCannotInjectChecks (T-T3): a host name holding a newline and a
// YAML mapping fails the render; it never reaches the spec.
//
// REVERT-PROOF: making NewHostnameFunc skip validHostname lets the crafted
// name render: the unquoted spec then loads with two checks instead of an
// error.
func TestHostnameCannotInjectChecks(t *testing.T) {
	quietLogs(t)
	crafted := "web\n  injected:\n    content: a\n    matches: a"
	for _, name := range []string{"evil\ninjected: x", crafted} {
		for _, quote := range []string{"", `"`} {
			useHostname(t, func() (string, error) { return name, nil })
			spec := filepath.Join(t.TempDir(), "syver.yaml")
			body := "matching:\n  host:\n    content: " + quote + "{{ hostname }}" + quote + "\n    matches: web\n"
			require.NoError(t, os.WriteFile(spec, []byte(body), 0o600))
			cfg, err := getSyverConfig(nil, "", spec, nil)
			require.Error(t, err, "name %q quote %q rendered: %v", name, quote, cfg)
			assert.Contains(t, err.Error(), "hostname")
		}
	}
}
