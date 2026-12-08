//go:build !windows

package util

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// setKillGroup replaces killGroup for the test. Cancel reads killGroup once and
// hands it to rekillGroup, so restoring it here does not race a re-kill
// goroutine that outlives the command.
func setKillGroup(t *testing.T, f func(int, syscall.Signal) error) {
	t.Helper()
	orig := killGroup
	killGroup = f
	t.Cleanup(func() { killGroup = orig })
}

// cancelResult is what cancelDuring saw after cancelling the command.
type cancelResult struct {
	pgid     int    // the shell's pid, which is the group id
	returned bool   // Run returned within the limit
	ps       string // at the limit: the group's rows from ps
	live     int    // at the limit: how many of those rows are not zombies
}

// cancelDuring runs `sh -c script sh <marker>` through NewCommandContext and
// cancels the context once the script has written its pid ($$) to the marker
// file ($1). It reports whether Run returned within limit of the cancel.
//
// WaitDelay is 30s, far beyond limit, so a member of the group that survives
// the kill (and so holds the command's stdout and stderr) makes Run hang past
// the limit instead of being cut short by exec. On a hang it takes a ps
// snapshot of the group, then kills the group itself and waits for Run, so
// nothing outlives the test.
func cancelDuring(t *testing.T, script string, limit time.Duration) cancelResult {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := NewCommandContext(ctx, "sh", "-c", script, "sh", marker)
	c.Cmd.WaitDelay = 30 * time.Second
	done := make(chan error, 1)
	go func() { done <- c.Run() }()

	// The pid comes from the script, not from c.Cmd.Process: Run's goroutine
	// writes Process, and reading it here would be a data race.
	var r cancelResult
	deadline := time.Now().Add(20 * time.Second)
	for {
		if b, err := os.ReadFile(marker); err == nil {
			// The write may not have landed yet: wait for echo's newline. The
			// pid is later used to kill a group, so anything at or below 1
			// (kill(-1) signals every process the user can) is never accepted.
			if s, whole := strings.CutSuffix(string(b), "\n"); whole {
				if n, err := strconv.Atoi(s); err == nil && n > 1 {
					r.pgid = n
					break
				}
			}
		}
		select {
		case err := <-done:
			t.Fatalf("the command ended before writing its pid: %v; stderr:\n%s", err, c.Stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			cancel()
			<-done
			t.Fatalf("the command never wrote its pid; stderr:\n%s", c.Stderr.String())
		}
		time.Sleep(5 * time.Millisecond)
	}

	cancel()
	select {
	case <-done:
		r.returned = true
	case <-time.After(limit):
		r.ps, r.live = psGroup(r.pgid)
		if r.pgid > 1 {
			_ = syscall.Kill(-r.pgid, syscall.SIGKILL)
		}
		<-done
	}
	return r
}

// psGroup returns the rows of `ps -A -o pid,ppid,pgid,stat,etime,command`
// (header first) whose PGID is pgid, and how many of them are not zombies. A
// member the group kill missed shows as a live row whose PPID is 1 (or the
// user's subreaper) and whose PGID is the pid of the dead shell.
func psGroup(pgid int) (string, int) {
	out, err := exec.Command("ps", "-A", "-o", "pid,ppid,pgid,stat,etime,command").Output()
	if err != nil {
		return fmt.Sprintf("(ps failed: %v)", err), -1
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	rows, live, want := []string{lines[0]}, 0, strconv.Itoa(pgid)
	for _, l := range lines[1:] {
		f := strings.Fields(l)
		if len(f) < 4 || f[2] != want {
			continue
		}
		rows = append(rows, l)
		if !strings.HasPrefix(f[3], "Z") {
			live++
		}
	}
	return strings.Join(rows, "\n"), live
}

// TestCancelReachesAMemberTheFirstGroupKillMissed: when the first group kill
// misses a member, as darwin's can for a child still inside fork(), Cancel
// kills it on a later attempt and Run returns at once instead of waiting out
// WaitDelay. The miss is simulated, so this runs on every POSIX platform.
//
// REVERT-PROOF: drop `go rekillGroup(kill, pgid)` from Cancel and Run hangs
// for the 30s WaitDelay, so this fails "Run did not return within 5s".
func TestCancelReachesAMemberTheFirstGroupKillMissed(t *testing.T) {
	var kills atomic.Int32
	setKillGroup(t, func(pid int, sig syscall.Signal) error {
		if kills.Add(1) == 1 {
			return nil // reports success, signals nothing: the miss
		}
		return syscall.Kill(pid, sig)
	})

	const limit = 5 * time.Second
	r := cancelDuring(t, `sleep 30 & echo $$ > "$1"; wait`, limit)
	if !r.returned {
		t.Fatalf("Run did not return within %s of cancel; %d live member(s) of group %d:\n%s",
			limit, r.live, r.pgid, r.ps)
	}
	if n := kills.Load(); n < 2 {
		t.Errorf("group kills = %d, want at least 2", n)
	}
}

// TestCancelDuringForkKillsEveryChild cancels a shell that is busy forking, so
// the group kill is likely to land while a child is being created. On darwin
// such a child can survive one group kill; it then holds the command's pipes
// and Run hangs. Linux handles this in the kernel, so here it passes with or
// without the re-kill; it means something only on macOS. Every iteration runs,
// and the failure lists each one that hung with a ps snapshot of its group,
// which is the evidence the macOS CI job has to give.
//
// REVERT-PROOF (macOS only): drop `go rekillGroup(kill, pgid)` from Cancel.
func TestCancelDuringForkKillsEveryChild(t *testing.T) {
	const (
		iterations = 20
		limit      = 5 * time.Second
	)
	script := `echo $$ > "$1"; i=0; while [ $i -lt 200 ]; do sleep 30 & i=$((i+1)); done; wait`
	var hung []string
	for i := 1; i <= iterations; i++ {
		r := cancelDuring(t, script, limit)
		if !r.returned {
			hung = append(hung, fmt.Sprintf("iteration %d: Run did not return within %s of cancel; %d live member(s) of group %d:\n%s",
				i, limit, r.live, r.pgid, r.ps))
		}
	}
	if len(hung) > 0 {
		t.Fatalf("%d of %d iterations left a member of the group running:\n%s",
			len(hung), iterations, strings.Join(hung, "\n"))
	}
}
