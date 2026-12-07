//go:build !windows

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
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

// waitExit waits up to limit for cmd, whose Wait result arrives on done, to
// exit. On a timeout it takes a process snapshot, kills cmd, and fails with the
// snapshot and cmd's stderr (stderr may be nil). The buffer is read only after
// Wait has returned, when nothing writes to it any more.
func waitExit(t *testing.T, cmd *exec.Cmd, done <-chan error, limit time.Duration, stderr *bytes.Buffer) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(limit):
		ps := procSnapshot(cmd.Process.Pid)
		_ = cmd.Process.Kill()
		<-done
		errText := "(not captured)"
		if stderr != nil {
			errText = stderr.String()
		}
		t.Fatalf("child did not exit within %s\nstderr:\n%s\nprocesses:\n%s", limit, errText, ps)
	}
}

// procSnapshot returns the rows of `ps -A -o pid,ppid,pgid,stat,etime,command`
// (header first) that can explain a child that does not exit: the child and
// its descendants, and every process whose group leader is gone. A check's
// child that the group kill missed is in the second set, with PPID 1 (or the
// user's subreaper) and PGID the pid of the shell that ran the check.
func procSnapshot(root int) string {
	out, err := exec.Command("ps", "-A", "-o", "pid,ppid,pgid,stat,etime,command").Output()
	if err != nil {
		return fmt.Sprintf("(ps failed: %v)", err)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	type row struct {
		pid, ppid, pgid int
		line            string
	}
	var rows []row
	exists := map[int]bool{}
	for _, l := range lines[1:] {
		f := strings.Fields(l)
		if len(f) < 3 {
			continue
		}
		pid, e1 := strconv.Atoi(f[0])
		ppid, e2 := strconv.Atoi(f[1])
		pgid, e3 := strconv.Atoi(f[2])
		if e1 != nil || e2 != nil || e3 != nil {
			continue
		}
		rows = append(rows, row{pid, ppid, pgid, l})
		exists[pid] = true
	}
	tree := map[int]bool{root: true}
	for grew := true; grew; {
		grew = false
		for _, r := range rows {
			if !tree[r.pid] && tree[r.ppid] {
				tree[r.pid], grew = true, true
			}
		}
	}
	keep := []string{lines[0]}
	for _, r := range rows {
		// pgid 0 and 1 are the kernel's and init's, never a dead shell's.
		if tree[r.pid] || (r.pgid > 1 && !exists[r.pgid]) {
			keep = append(keep, r.line)
		}
	}
	return strings.Join(keep, "\n")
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
			// timeout: 60000 makes exec's WaitDelay 60s, well past the 10s
			// limit, so a child the kill missed shows as a hang rather than an
			// exit timed by the default 10s WaitDelay.
			spec := specFile(t, "command:\n  slow:\n    exec: 'touch "+marker+"; sleep 30'\n    exit-status: 0\n    timeout: 60000\n")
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
			waitExit(t, cmd, done, 10*time.Second, &e)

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
	waitExit(t, cmd, done, 10*time.Second, nil)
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
			// timeout: 60000: see TestMainSIGINTDuringCheck.
			spec := specFile(t, "discovery:\n  command:\n    slow:\n      exec: 'touch "+marker+"; sleep 30'\n"+
				"      exit-status: 0\n      timeout: 60000\n      register: slow_ok\n"+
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
			waitExit(t, cmd, done, 10*time.Second, &e)

			assert.Equal(t, 130, cmd.ProcessState.ExitCode(), "stderr:\n%s", e.String())
			assert.Empty(t, o.String(), "no result on stdout")
			assert.Contains(t, e.String(), "Error: interrupted (interrupt signal received)")
		})
	}
}
