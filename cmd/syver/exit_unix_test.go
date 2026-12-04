//go:build !windows

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// notifyParent makes this process handle SIGINT while a child it starts runs,
// and stops when the test ends. A process started with SIGINT ignored (a
// background job of a non-interactive shell) passes that on to its children,
// and an ignored SIGINT cannot be caught or restored; a parent that handles
// SIGINT starts its children with the default instead. So call it before
// cmd.Start, whatever started `go test`.
func notifyParent(t *testing.T) {
	t.Helper()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	t.Cleanup(func() { signal.Stop(ch) })
}

// waitExit waits up to limit for the child to exit and returns its status.
func waitExit(t *testing.T, done <-chan error, limit time.Duration, kill func()) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(limit):
		kill()
		<-done
		t.Fatalf("child did not exit within %s", limit)
	}
}

// TestMainSIGINTDuringCheck: a signal while a check runs stops it, keeps the
// result, and exits 130 (SIGINT) or 143 (SIGTERM) with "Error: interrupted" on
// stderr (json keeps its errors off stdout).
//
// REVERT-PROOF: drop the interruptCode check in validateAction (the result's
// code, 1, comes back).
func TestMainSIGINTDuringCheck(t *testing.T) {
	for _, tc := range []struct {
		sig  syscall.Signal
		want int
		text string
	}{
		{syscall.SIGINT, 130, "interrupt signal received"},
		{syscall.SIGTERM, 143, "terminated signal received"},
	} {
		t.Run(tc.sig.String(), func(t *testing.T) {
			notifyParent(t)
			dir := t.TempDir()
			marker := filepath.Join(dir, "started")
			spec := specFile(t, "command:\n  slow:\n    exec: 'touch "+marker+"; sleep 30'\n    exit-status: 0\n")
			cmd := helperCommand(t, "main", "-g", spec, "validate", "-f", "json")
			var o, e bytes.Buffer
			cmd.Stdout, cmd.Stderr = &o, &e
			require.NoError(t, cmd.Start())
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()

			deadline := time.Now().Add(20 * time.Second)
			for {
				if _, err := os.Stat(marker); err == nil {
					break
				}
				if time.Now().After(deadline) {
					_ = cmd.Process.Kill()
					<-done
					t.Fatalf("the check never started; stderr:\n%s", e.String())
				}
				time.Sleep(20 * time.Millisecond)
			}
			require.NoError(t, cmd.Process.Signal(tc.sig))
			waitExit(t, done, 10*time.Second, func() { _ = cmd.Process.Kill() })

			assert.Equal(t, tc.want, cmd.ProcessState.ExitCode(), "stderr:\n%s", e.String())
			assert.Contains(t, e.String(), "Error: interrupted ("+tc.text+")")
			var doc map[string]any
			assert.NoError(t, json.Unmarshal(o.Bytes(), &doc), "stdout is the result document:\n%s", o.String())
		})
	}
}

// TestMainSIGINTDuringRetrySleep: SIGINT while validate -r sleeps between
// attempts exits 130 at once, leaving the last attempt's document on stdout.
//
// REVERT-PROOF: drop the interruptCode check in validateAction and the code
// is 3 (retry timeout).
func TestMainSIGINTDuringRetrySleep(t *testing.T) {
	notifyParent(t)
	cmd := helperCommand(t, "main", "-g", failingSpec(t), "validate", "-f", "json", "-r", "60s", "-s", "30s")
	var o bytes.Buffer
	cmd.Stdout = &o
	stderr, err := cmd.StderrPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())

	attempt := make(chan struct{})
	var errText strings.Builder
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		sc := bufio.NewScanner(stderr)
		seen := false
		for sc.Scan() {
			errText.WriteString(sc.Text() + "\n")
			if !seen && strings.HasPrefix(sc.Text(), "Attempt #1: ") {
				seen = true
				close(attempt)
			}
		}
	}()
	select {
	case <-attempt:
	case <-time.After(20 * time.Second):
		_ = cmd.Process.Kill()
		<-readDone
		_ = cmd.Wait()
		t.Fatalf("no Attempt #1 line; stderr:\n%s", errText.String())
	}
	require.NoError(t, cmd.Process.Signal(syscall.SIGINT))
	select {
	case <-readDone:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		<-readDone
		_ = cmd.Wait()
		t.Fatal("no exit within 10s of SIGINT")
	}
	_ = cmd.Wait()

	assert.Equal(t, 130, cmd.ProcessState.ExitCode(), "stderr:\n%s", errText.String())
	assert.Equal(t, 1, strings.Count(o.String(), `"summary"`), "one document:\n%s", o.String())
	var doc map[string]any
	assert.NoError(t, json.Unmarshal(o.Bytes(), &doc))
	assert.Contains(t, errText.String(), "Error: interrupted (interrupt signal received)")
}

// TestSecondSignalKills: the first SIGINT ends the context and the process
// keeps running; the second kills it, because notifyContext stops listening
// after the first.
//
// REVERT-PROOF: remove the signal.Stop in notifyContext and the second SIGINT
// is swallowed: the child outlives the 10s limit.
func TestSecondSignalKills(t *testing.T) {
	notifyParent(t)
	cmd := helperCommand(t, "signal-helper")
	// An *os.File, not StdoutPipe, so Wait does not wait for the reader: the
	// child is checked against a deadline, however it ends.
	r, w, err := os.Pipe()
	require.NoError(t, err)
	cmd.Stdout = w
	require.NoError(t, cmd.Start())
	require.NoError(t, w.Close())
	t.Cleanup(func() { _ = r.Close() })
	lines := make(chan string, 4)
	go func() {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-lines:
			require.Equal(t, want, got)
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("no %q from the child", want)
		}
	}
	expect("ready")
	require.NoError(t, cmd.Process.Signal(syscall.SIGINT))
	expect("cancelled")
	require.NoError(t, cmd.Process.Signal(syscall.SIGINT))

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	waitExit(t, done, 10*time.Second, func() { _ = cmd.Process.Kill() })
	ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
	require.True(t, ok)
	assert.True(t, ws.Signaled(), "the second SIGINT must kill the child, got %v", cmd.ProcessState)
	assert.Equal(t, syscall.SIGINT, ws.Signal())
}

// TestMainSIGINTDuringDiscovery: a real SIGINT while a discovery: check runs
// stops it and prints no result, under -f discovery and ahead of an ordinary
// validate: stdout empty, the interrupt line on stderr, exit 130.
//
// REVERT-PROOF: drop the ctx checks in validateDiscoveryConfig and
// loadSyverConfigWithDiscover, and stdout holds {"Discovered":...} or a
// Count: 0 document.
func TestMainSIGINTDuringDiscovery(t *testing.T) {
	for _, format := range []string{"discovery", "json"} {
		t.Run(format, func(t *testing.T) {
			notifyParent(t)
			marker := filepath.Join(t.TempDir(), "started")
			spec := specFile(t, "discovery:\n  command:\n    slow:\n      exec: 'touch "+marker+"; sleep 30'\n"+
				"      exit-status: 0\n      register: slow_ok\n"+
				"command:\n  gated:\n    exec: 'true'\n    exit-status: 0\n")
			cmd := helperCommand(t, "main", "-g", spec, "validate", "-f", format)
			var o, e bytes.Buffer
			cmd.Stdout, cmd.Stderr = &o, &e
			require.NoError(t, cmd.Start())
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			deadline := time.Now().Add(20 * time.Second)
			for {
				if _, err := os.Stat(marker); err == nil {
					break
				}
				if time.Now().After(deadline) {
					_ = cmd.Process.Kill()
					<-done
					t.Fatalf("discovery never started; stderr:\n%s", e.String())
				}
				time.Sleep(20 * time.Millisecond)
			}
			require.NoError(t, cmd.Process.Signal(syscall.SIGINT))
			waitExit(t, done, 10*time.Second, func() { _ = cmd.Process.Kill() })

			assert.Equal(t, 130, cmd.ProcessState.ExitCode(), "stderr:\n%s", e.String())
			assert.Empty(t, o.String(), "no result on stdout")
			assert.Contains(t, e.String(), "Error: interrupted (interrupt signal received)")
		})
	}
}
