package syver

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/outputs"
	"github.com/krameff/syver/util"
)

// TestNextRetrySleep: --retry-timeout is a deadline. Sleep --sleep, or only
// what is left before the deadline, so the last attempt starts at it; stop
// once it has passed.
func TestNextRetrySleep(t *testing.T) {
	for _, tc := range []struct {
		elapsed, sleep, timeout time.Duration
		want                    time.Duration
		retry                   bool
	}{
		{2002 * time.Millisecond, time.Second, 3 * time.Second, 998 * time.Millisecond, true},
		{3 * time.Second, time.Second, 3 * time.Second, 0, false},
		{0, 5 * time.Second, 3 * time.Second, 3 * time.Second, true},
		{0, time.Second, 3 * time.Second, time.Second, true},
		{1500 * time.Millisecond, time.Second, 3 * time.Second, time.Second, true},
		{3001 * time.Millisecond, time.Second, 3 * time.Second, 0, false},
	} {
		got, retry := nextRetrySleep(tc.elapsed, tc.sleep, tc.timeout)
		assert.Equal(t, tc.retry, retry, "nextRetrySleep(%s, %s, %s)", tc.elapsed, tc.sleep, tc.timeout)
		if tc.retry {
			assert.Equal(t, tc.want, got, "nextRetrySleep(%s, %s, %s)", tc.elapsed, tc.sleep, tc.timeout)
		}
	}
}

// TestRetryLoopObeysNextRetrySleepFn: the loop asks nextRetrySleepFn after
// every failed attempt, sleeps exactly what it returns, and stops when it says
// so. The clock and the sleep are seams, so no wall time is measured: the
// test passes a timeout of 1ns and a sleep of an hour, which the old
// "elapsed + sleep > timeout" rule would have stopped at after one attempt.
// Under json only the last attempt's document reaches the output, and every
// earlier attempt is one line on the error writer.
//
// REVERT-PROOF: stop buffering in attemptWriter and the "summary" count is 4.
func TestRetryLoopObeysNextRetrySleepFn(t *testing.T) {
	spec := filepath.Join(t.TempDir(), "syver.yaml")
	writeFile(t, spec, "matching:\n  never:\n    content: a\n    matches: b\n")

	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	reads := 0
	origNow, origSleep, origFn := retryNow, retrySleep, nextRetrySleepFn
	t.Cleanup(func() { retryNow, retrySleep, nextRetrySleepFn = origNow, origSleep, origFn })
	retryNow = func() time.Time {
		now := base.Add(time.Duration(reads) * time.Second)
		reads++
		return now
	}
	var slept []time.Duration
	retrySleep = func(ctx context.Context, d time.Duration) error {
		slept = append(slept, d)
		return nil
	}
	answers := []time.Duration{7 * time.Millisecond, 11 * time.Millisecond, 13 * time.Millisecond}
	var asked []time.Duration
	nextRetrySleepFn = func(elapsed, sleep, timeout time.Duration) (time.Duration, bool) {
		assert.Equal(t, time.Hour, sleep)
		assert.Equal(t, time.Nanosecond, timeout)
		asked = append(asked, elapsed)
		if len(asked) > len(answers) {
			return 0, false
		}
		return answers[len(asked)-1], true
	}

	c, err := util.NewConfig(util.WithSpecFile(spec), util.WithOutputFormat("json"))
	require.NoError(t, err)
	var out, errw bytes.Buffer
	c.OutputWriter = &out
	c.ErrWriter = &errw
	c.RetryTimeout = time.Nanosecond
	c.Sleep = time.Hour

	code, err := Validate(t.Context(), c)
	require.Error(t, err)
	assert.Equal(t, 3, code)
	assert.Equal(t, 1, strings.Count(out.String(), `"summary"`), "only the last attempt's document")
	assert.Equal(t, len(answers), strings.Count(errw.String(), "Attempt #"), "one line per earlier attempt:\n%s", errw.String())
	assert.Equal(t, answers, slept, "it must sleep what nextRetrySleepFn returned")
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second, 3 * time.Second, 4 * time.Second}, asked,
		"elapsed must be measured from the start through the clock seam")
}

// TestSleepOrDoneReturnsOnCancel: the retry sleep ends as soon as the
// context does (Ctrl-C during `validate -r`), with the context's error. The
// sleep asked for is an hour; the 20-second guard only stops a broken
// sleepOrDone from hanging the run, it measures nothing.
func TestSleepOrDoneReturnsOnCancel(t *testing.T) {
	wait := func(t *testing.T, ctx context.Context) error {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- sleepOrDone(ctx, time.Hour) }()
		select {
		case err := <-done:
			return err
		case <-time.After(20 * time.Second):
			t.Fatal("sleepOrDone did not return when its context ended")
			return nil
		}
	}

	t.Run("already cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		assert.ErrorIs(t, wait(t, ctx), context.Canceled)
	})
	t.Run("cancelled while sleeping", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		go cancel()
		assert.ErrorIs(t, wait(t, ctx), context.Canceled)
	})
	t.Run("sleeps when not cancelled", func(t *testing.T) {
		assert.NoError(t, sleepOrDone(t.Context(), time.Millisecond))
	})
}

// TestRetryLineRoundsSleep: a sleep shortened to the time left is shown to
// the millisecond, not as 989.68206ms.
func TestRetryLineRoundsSleep(t *testing.T) {
	assert.Equal(t, "Retrying in 990ms (elapsed/timeout time: 2.010s/3s)",
		retryLine(989682060*time.Nanosecond, 2010*time.Millisecond, 3*time.Second))
	assert.Equal(t, "Retrying in 1s (elapsed/timeout time: 1.002s/3s)",
		retryLine(time.Second, 1002*time.Millisecond, 3*time.Second))
}

// --- FEAT-030: one document per run for the machine formats ------------------

// retrySeams swaps the retry loop's sleep and decision for one test; nil keeps
// the real one. The clock stays real: nothing here measures it.
func retrySeams(t *testing.T, sleep func(context.Context, time.Duration) error, decide func(elapsed, sleep, timeout time.Duration) (time.Duration, bool)) {
	t.Helper()
	origSleep, origFn := retrySleep, nextRetrySleepFn
	t.Cleanup(func() { retrySleep, nextRetrySleepFn = origSleep, origFn })
	if sleep != nil {
		retrySleep = sleep
	}
	if decide != nil {
		nextRetrySleepFn = decide
	}
}

// retriesThenStop is a nextRetrySleepFn that allows n retries, then stops.
func retriesThenStop(n int) func(elapsed, sleep, timeout time.Duration) (time.Duration, bool) {
	asked := 0
	return func(elapsed, sleep, timeout time.Duration) (time.Duration, bool) {
		asked++
		return time.Millisecond, asked <= n
	}
}

func noSleep(context.Context, time.Duration) error { return nil }

// neverMatches fails on every attempt, on every platform, and runs nothing.
const neverMatches = "matching:\n  never:\n    content: a\n    matches: b\n"

// retryRun runs Validate with --retry-timeout set and returns the output and
// error writers' contents.
func retryRun(t *testing.T, ctx context.Context, specBody, format string) (out, errw string, code int, err error) {
	t.Helper()
	spec := filepath.Join(t.TempDir(), "syver.yaml")
	writeFile(t, spec, specBody)
	c, cerr := util.NewConfig(util.WithSpecFile(spec), util.WithOutputFormat(format))
	require.NoError(t, cerr)
	var o, e bytes.Buffer
	c.OutputWriter = &o
	c.ErrWriter = &e
	c.RetryTimeout = time.Hour
	c.Sleep = time.Hour
	code, err = Validate(ctx, c)
	return o.String(), e.String(), code, err
}

// TestAttemptWriter: without --retry-timeout, and for the formats that print
// every attempt, an attempt writes straight to the output; under
// --retry-timeout every other format writes to a buffer that only its flush
// publishes.
//
// REVERT-PROOF: make attemptWriter always return the buffer, and the
// retry=false and rspecish/documentation rows fail.
func TestAttemptWriter(t *testing.T) {
	for _, format := range outputs.Outputers() {
		var out bytes.Buffer
		w, flush := attemptWriter(format, false, &out)
		assert.Same(t, &out, w, "%s without -r must write to the output itself", format)
		flush()

		w, flush = attemptWriter(format, true, &out)
		if outputs.ProgressToStdout(format) {
			assert.Same(t, &out, w, "%s with -r must still write to the output itself", format)
			continue
		}
		require.NotSame(t, &out, w, "%s with -r must write to a buffer", format)
		_, _ = io.WriteString(w, "held")
		assert.Empty(t, out.String(), "%s: nothing reaches the output before the flush", format)
		flush()
		assert.Equal(t, "held", out.String(), "%s: the flush publishes the attempt", format)
	}
}

// oneDocument fails the test unless out is exactly one result document in
// format. A format with no parser here fails, so a new format has to be
// classified before this test passes.
func oneDocument(t *testing.T, format, out string) {
	t.Helper()
	switch format {
	case "json", "structured":
		var v any
		assert.NoError(t, json.Unmarshal([]byte(out), &v), "%s stdout must be one JSON document:\n%s", format, out)
	case "junit":
		dec := xml.NewDecoder(strings.NewReader(out))
		depth, roots, prologs := 0, 0, 0
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if !assert.NoError(t, err, "junit stdout must be well-formed XML:\n%s", out) {
				return
			}
			switch tk := tok.(type) {
			case xml.ProcInst:
				if tk.Target == "xml" {
					prologs++
				}
			case xml.StartElement:
				if depth == 0 {
					roots++
				}
				depth++
			case xml.EndElement:
				depth--
			}
		}
		assert.Equal(t, 1, roots, "junit stdout must have one root element:\n%s", out)
		assert.Equal(t, 1, prologs, "junit stdout must have one XML declaration:\n%s", out)
	case "tap":
		plans := regexp.MustCompile(`(?m)^1\.\.\d+$`).FindAllString(out, -1)
		assert.Len(t, plans, 1, "tap stdout must have one plan line:\n%s", out)
	case "nagios":
		status := regexp.MustCompile(`(?m)^GOSS (OK|CRITICAL|WARNING|UNKNOWN) `).FindAllString(out, -1)
		assert.Len(t, status, 1, "nagios stdout must have one status line:\n%s", out)
	case "silent":
		assert.Empty(t, out, "silent stdout must be empty")
	default:
		t.Errorf("no single-document check for format %q: add one", format)
	}
}

// TestRetryMachineFormatsWriteOneDocument: a --retry-timeout that runs out
// leaves one valid document on stdout under every format that is not for a
// person watching (rspecish, documentation), and one line per earlier attempt
// on stderr. prometheus never retries (TestRetryPrometheusRunsOnce) and
// discovery ignores --retry-timeout. The nagios exit code is remapped by the
// CLI, not here.
//
// REVERT-PROOF: stop buffering (attemptWriter returns out), and every format
// but silent fails its single-document check.
func TestRetryMachineFormatsWriteOneDocument(t *testing.T) {
	for _, format := range outputs.Outputers() {
		if format == "discovery" || format == "prometheus" || outputs.ProgressToStdout(format) {
			continue
		}
		t.Run(format, func(t *testing.T) {
			retrySeams(t, noSleep, retriesThenStop(2))
			out, errw, code, err := retryRun(t, t.Context(), neverMatches, format)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "timeout of")
			assert.Equal(t, 3, code)
			oneDocument(t, format, out)
			assert.Equal(t, 2, strings.Count(errw, "Attempt #"), "one line per earlier attempt:\n%s", errw)
			assert.Contains(t, errw, "Attempt #1: Count: 1, Failed: 1, Skipped: 0. Retrying in 1ms")
			assert.NotContains(t, out, "Retrying in")
		})
	}
}

// TestRetryPrometheusRunsOnce: prometheus exits 0 for a failing run, so
// --retry-timeout never retries it: one attempt, one document, exit 0.
//
// REVERT-PROOF: return 1 from Prometheus.Output on failure and the loop
// retries (Attempt lines appear, the sleep runs).
func TestRetryPrometheusRunsOnce(t *testing.T) {
	sleeps := 0
	retrySeams(t, func(context.Context, time.Duration) error { sleeps++; return nil }, retriesThenStop(2))
	out, errw, code, err := retryRun(t, t.Context(), neverMatches, "prometheus")
	require.NoError(t, err)
	assert.Equal(t, 0, code)
	assert.Equal(t, 0, sleeps)
	assert.Equal(t, 1, strings.Count(out, "# TYPE goss_tests_outcomes_total"), "one metrics document:\n%s", out)
	assert.NotContains(t, errw, "Attempt #")
}

// TestRetryFinalAttemptWins: attempts that fail, fail, then pass leave only
// the passing document on stdout, exit 0, and one line per failed attempt
// with its counts.
//
// REVERT-PROOF: flush every attempt (flush before the retry line) and stdout
// holds three documents.
func TestRetryFinalAttemptWins(t *testing.T) {
	dir := t.TempDir()
	appears := filepath.Join(dir, "appears")
	sleeps := 0
	retrySeams(t, func(context.Context, time.Duration) error {
		sleeps++
		if sleeps == 2 {
			writeFile(t, appears, "")
		}
		return nil
	}, nil)
	out, errw, code, err := retryRun(t, t.Context(), "file:\n  "+filepath.ToSlash(appears)+":\n    exists: true\n", "json")
	require.NoError(t, err)
	assert.Equal(t, 0, code)
	var doc struct {
		Summary struct {
			Failed int `json:"failed-count"`
		} `json:"summary"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &doc), "stdout must be one JSON document:\n%s", out)
	assert.Equal(t, 0, doc.Summary.Failed, "the passing attempt's document")
	assert.Equal(t, 2, strings.Count(errw, "Attempt #"), errw)
	assert.Contains(t, errw, "Attempt #1: Count: 1, Failed: 1, Skipped: 0. ")
	assert.Contains(t, errw, "Attempt #2: Count: 1, Failed: 1, Skipped: 0. ")
}

// TestRetryHumanFormatsUnchanged: rspecish keeps every attempt, the
// "Retrying in" lines and the "Attempt #N:" headers on the output writer, and
// writes nothing to the error writer.
//
// REVERT-PROOF: send the human formats' progress to the error writer.
func TestRetryHumanFormatsUnchanged(t *testing.T) {
	retrySeams(t, noSleep, retriesThenStop(2))
	out, errw, code, err := retryRun(t, t.Context(), neverMatches, "rspecish")
	require.Error(t, err)
	assert.Equal(t, 3, code)
	assert.Equal(t, 3, strings.Count(out, "Count: 1, Failed: 1"), "three reports:\n%s", out)
	assert.Equal(t, 2, strings.Count(out, "Retrying in 1ms (elapsed/timeout time: "), out)
	assert.Contains(t, out, "\n\n\nAttempt #2:\n")
	assert.Contains(t, out, "\n\n\nAttempt #3:\n")
	assert.Empty(t, errw)
}

// TestRetryInterruptFlushes: an interrupt keeps the last attempt that has a
// result. Row 1: interrupted in the sleep after attempt 1, so attempt 1's
// document is printed. Row 2: interrupted before attempt 2 finished, so
// attempt 2's document is printed and no retry line follows it. The spec has
// two files, one of which appears before attempt 2, so the documents differ
// by their failed count (2, then 1).
//
// REVERT-PROOF: move the ctx.Err() check after the retry line, and row 2
// gets an "Attempt #2" line.
func TestRetryInterruptFlushes(t *testing.T) {
	failedCount := func(t *testing.T, out string) int {
		t.Helper()
		var doc struct {
			Summary struct {
				Failed int `json:"failed-count"`
			} `json:"summary"`
		}
		require.NoError(t, json.Unmarshal([]byte(out), &doc), "stdout must be one JSON document:\n%s", out)
		return doc.Summary.Failed
	}
	spec := func(dir string) (string, string) {
		appears := filepath.Join(dir, "appears")
		never := filepath.Join(dir, "never")
		return appears, "file:\n  " + filepath.ToSlash(appears) + ":\n    exists: true\n  " +
			filepath.ToSlash(never) + ":\n    exists: true\n"
	}

	t.Run("in the sleep", func(t *testing.T) {
		_, body := spec(t.TempDir())
		retrySeams(t, func(context.Context, time.Duration) error { return context.Canceled }, nil)
		out, errw, code, err := retryRun(t, t.Context(), body, "json")
		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, 3, code)
		assert.Equal(t, 2, failedCount(t, out), "attempt 1's document")
		assert.Equal(t, 1, strings.Count(errw, "Attempt #"), errw)
	})
	t.Run("during an attempt", func(t *testing.T) {
		appears, body := spec(t.TempDir())
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		retrySeams(t, func(context.Context, time.Duration) error {
			require.NoError(t, os.WriteFile(appears, nil, 0o644))
			cancel()
			return nil
		}, nil)
		out, errw, code, err := retryRun(t, ctx, body, "json")
		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, 3, code)
		assert.Equal(t, 1, failedCount(t, out), "attempt 2's document")
		assert.Contains(t, errw, "Attempt #1: ")
		assert.NotContains(t, errw, "Attempt #2", "no retry line after the interrupted attempt")
		assert.Equal(t, 1, strings.Count(errw, "Retrying in"), errw)
	})
}

// TestRetryHumanFormatsInterruptedAttempt: rspecish keeps every attempt on the
// output writer, but an attempt that ran after the interrupt is the last: no
// "Retrying in" line follows it, so nothing promises an attempt that will not
// happen. The first sleep cancels the context and returns, so attempt 2 runs
// interrupted; any later sleep returns the context's error at once, as
// sleepOrDone does.
//
// REVERT-PROOF: limit the ctx.Err() check to the non-human formats
// (`&& !humanProgress`) and a second "Retrying in" line follows attempt 2.
func TestRetryHumanFormatsInterruptedAttempt(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sleeps := 0
	retrySeams(t, func(sctx context.Context, _ time.Duration) error {
		sleeps++
		if sleeps == 1 {
			cancel()
			return nil
		}
		return sctx.Err()
	}, nil)
	out, errw, code, err := retryRun(t, ctx, neverMatches, "rspecish")
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 3, code)
	assert.Equal(t, 2, strings.Count(out, "Count: 1, Failed: 1"), "both attempts' reports:\n%s", out)
	assert.Equal(t, 1, strings.Count(out, "Retrying in"), "only attempt 1 is followed by a retry line:\n%s", out)
	assert.Contains(t, out, "\n\n\nAttempt #2:\n")
	assert.True(t, strings.HasSuffix(strings.TrimRight(out, "\n"), "Count: 1, Failed: 1, Skipped: 0"),
		"the interrupted attempt's report ends the output:\n%s", out)
	assert.Empty(t, errw)
}

// failingWriter fails every write, like stdout on a full disk.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

// TestRetryFlushWriteFailureIsNotSuccess: under --retry-timeout the result is
// held back and written at the end; if that write fails the run fails, with
// -1 for prometheus (what its own failed write returns, 255 on Unix) and 1 for
// any other format, never 0.
//
// REVERT-PROOF: ignore the flush's error in the retry loop and the prometheus
// and json rows exit 0 with no error.
func TestRetryFlushWriteFailureIsNotSuccess(t *testing.T) {
	dir := t.TempDir()
	present := filepath.Join(dir, "present")
	writeFile(t, present, "")
	passing := "file:\n  " + filepath.ToSlash(present) + ":\n    exists: true\n"
	for _, tc := range []struct {
		name, format, spec string
		want               int
	}{
		{"prometheus passing", "prometheus", passing, -1},
		{"prometheus failing", "prometheus", neverMatches, -1},
		{"json passing", "json", passing, 1},
		{"json timeout", "json", neverMatches, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			retrySeams(t, noSleep, retriesThenStop(1))
			spec := filepath.Join(t.TempDir(), "syver.yaml")
			writeFile(t, spec, tc.spec)
			c, err := util.NewConfig(util.WithSpecFile(spec), util.WithOutputFormat(tc.format))
			require.NoError(t, err)
			var errw bytes.Buffer
			c.OutputWriter = failingWriter{}
			c.ErrWriter = &errw
			c.RetryTimeout = time.Hour
			c.Sleep = time.Hour
			code, err := Validate(t.Context(), c)
			assert.Equal(t, tc.want, code)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "writing output: no space left on device")
		})
	}
}

// TestRetryAttemptLineCountsSkipped: the line for an earlier attempt counts
// skipped checks as well as failed ones.
//
// REVERT-PROOF: drop the SKIP case from countResults and the line reads
// "Skipped: 0".
func TestRetryAttemptLineCountsSkipped(t *testing.T) {
	retrySeams(t, noSleep, retriesThenStop(1))
	spec := neverMatches + "file:\n  " + filepath.ToSlash(filepath.Join(t.TempDir(), "absent")) + ":\n    exists: true\n    skip: true\n"
	_, errw, code, err := retryRun(t, t.Context(), spec, "json")
	require.Error(t, err)
	assert.Equal(t, 3, code)
	assert.Contains(t, errw, "Attempt #1: Count: 2, Failed: 1, Skipped: 1. Retrying in ", errw)
}
