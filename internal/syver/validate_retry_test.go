package syver

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	var out bytes.Buffer
	c.OutputWriter = &out
	c.RetryTimeout = time.Nanosecond
	c.Sleep = time.Hour

	code, err := Validate(t.Context(), c)
	require.Error(t, err)
	assert.Equal(t, 3, code)
	assert.Equal(t, len(answers)+1, strings.Count(out.String(), `"summary"`), "attempts")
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
