package system

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/krameff/syver/util"
)

// processStatus and processUser read through a *process.Process built from
// the snapshot's PID alone. This test is the guard that the PID really is all
// they need, on every OS: through the real seams and real gopsutil, the user
// of this test's own process must contain the current user. On Windows both
// strings come from the same account lookup and read domain\user.
//
// Containment rather than equality: other processes may share this binary's
// name (sibling test binaries run as the same user).
//
// REVERT-PROOF: making privateProcess return &process.Process{} (PID 0) fails
// it on Linux (/proc/0/status does not exist), macOS (PID 0 reads as root) and
// Windows (OpenProcess(0) fails). TestProcessNeverReportsNothingSuccessfully
// stays green under that mutation: on Linux it only logs an error, and on
// macOS root is a non-empty answer.
func TestPrivateProcessReadsOwnUser(t *testing.T) {
	name, username := ownProcessIdentity(t)

	cfg, err := util.NewConfig()
	if err != nil {
		t.Fatalf("util.NewConfig(): %v", err)
	}
	p := NewDefProcess(context.Background(), name, New(""), *cfg)

	running, err := p.Running()
	if err != nil || !running {
		skipOrFatal(t, "own process %q not found on %s: running=%v err=%v", name, runtime.GOOS, running, err)
		return
	}

	got, err := p.User()
	if err != nil {
		t.Fatalf("User() for own process %q on %s: %v", name, runtime.GOOS, err)
	}
	if !slices.Contains(got, username) {
		t.Fatalf("User() for own process %q on %s = %q, want it to contain the current user %q",
			name, runtime.GOOS, got, username)
	}
}

// A process can exit between the snapshot and the status or user read. The
// private read must keep what that does today: the snapshot still says
// running, a read of a gone process is skipped, and only when every matching
// process is gone do the reads fail, naming the attribute.
//
// Linux only. The read after exit is gopsutil's own code on every OS and the
// private copy cannot change it elsewhere; on Windows an exited process can
// still be opened while another process holds a handle to it, which nothing
// here has measured.
//
// The children are copies of this test binary under a unique name, so no
// other process can match it, running only TestProcessExitHelper.
//
// REVERT-PROOF: making collectPerProcess skip every failure (never return the
// all-failed error) fails "the only match exited"; making privateProcess
// return &process.Process{} (PID 0) fails "one of two matches exited", where
// both reads then error.
func TestProcessReadsAfterExitKeepTheirSemantics(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("exit semantics are measured on Linux only; GOOS=%s", runtime.GOOS)
	}
	_, username := ownProcessIdentity(t)

	cfg, err := util.NewConfig()
	if err != nil {
		t.Fatalf("util.NewConfig(): %v", err)
	}

	t.Run("the only match exited", func(t *testing.T) {
		name, children := startExitHelpers(t, 1)
		sys := snapshotWith(t, name, len(children))
		p := NewDefProcess(context.Background(), name, sys, *cfg)

		reap(t, children[0])

		running, err := p.Running()
		if err != nil || !running {
			t.Fatalf("Running() = %v, %v; want true, nil from the snapshot", running, err)
		}
		for _, c := range []struct {
			attr string
			read func() ([]string, error)
		}{
			{"user", p.User},
			{"status", p.Status},
		} {
			got, err := c.read()
			if err == nil {
				t.Fatalf("%s() = %q with a nil error after the only match exited; want the all-failed error", c.attr, got)
			}
			if msg := err.Error(); !strings.Contains(msg, "for all 1 matching processes") || !strings.Contains(msg, c.attr) {
				t.Fatalf("%s() error = %q; want it to name %q and say \"for all 1 matching processes\"", c.attr, msg, c.attr)
			}
		}
	})

	t.Run("one of two matches exited", func(t *testing.T) {
		name, children := startExitHelpers(t, 2)
		sys := snapshotWith(t, name, len(children))
		p := NewDefProcess(context.Background(), name, sys, *cfg)

		reap(t, children[0])

		pids, err := p.Pids()
		if err != nil {
			t.Fatalf("Pids(): %v", err)
		}
		want := []int{children[0].Process.Pid, children[1].Process.Pid}
		slices.Sort(pids)
		slices.Sort(want)
		if !slices.Equal(pids, want) {
			t.Fatalf("Pids() = %v, want both snapshot PIDs %v", pids, want)
		}

		users, err := p.User()
		if err != nil {
			t.Fatalf("User() with one survivor: %v", err)
		}
		if !slices.Equal(users, []string{username}) {
			t.Fatalf("User() = %q, want exactly [%q] from the survivor", users, username)
		}

		// Not the value: a sleeping Go test binary reads as running or blocked.
		states, err := p.Status()
		if err != nil {
			t.Fatalf("Status() with one survivor: %v", err)
		}
		if len(states) == 0 {
			t.Fatalf("Status() returned nothing and a nil error with one survivor")
		}
	})
}

// TestProcessExitHelper is the child process for
// TestProcessReadsAfterExitKeepTheirSemantics. It does nothing unless that
// test starts it; then it sleeps until it is killed.
func TestProcessExitHelper(t *testing.T) {
	if os.Getenv("SYVER_TEST_EXIT_HELPER") != "1" {
		t.Skip("child process for TestProcessReadsAfterExitKeepTheirSemantics")
	}
	time.Sleep(60 * time.Second)
}

// ownProcessIdentity returns this test binary's process name and the current
// user. On Linux a failure is fatal so the tests cannot go blind on the one OS
// with the race; elsewhere it skips, naming the reason.
func ownProcessIdentity(t *testing.T) (name, username string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		skipOrFatal(t, "cannot determine own executable on %s: %v", runtime.GOOS, err)
		return "", ""
	}
	me, err := user.Current()
	if err != nil {
		skipOrFatal(t, "cannot determine current user on %s: %v", runtime.GOOS, err)
		return "", ""
	}
	return filepath.Base(exe), me.Username
}

func skipOrFatal(t *testing.T, format string, args ...any) {
	t.Helper()
	if runtime.GOOS == "linux" {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
}

// startExitHelpers copies this test binary to a unique name and starts n
// copies of it running TestProcessExitHelper. Every child is killed and
// reaped when the test ends.
func startExitHelpers(t *testing.T, n int) (string, []*exec.Cmd) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatalf("rand: %v", err)
	}
	// 12 characters, under the 15-character limit on a Linux process name.
	name := "sxit" + hex.EncodeToString(suffix)
	path := filepath.Join(t.TempDir(), name)
	copyExecutable(t, exe, path)

	children := make([]*exec.Cmd, 0, n)
	for i := 0; i < n; i++ {
		cmd := startExitHelper(t, path)
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
		children = append(children, cmd)
	}
	return name, children
}

func copyExecutable(t *testing.T, src, dst string) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatalf("open %s: %v", src, err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatalf("create %s: %v", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		t.Fatalf("copy to %s: %v", dst, err)
	}
	if err := out.Close(); err != nil {
		t.Fatalf("close %s: %v", dst, err)
	}
}

// startExitHelper starts one child from the copy at path, retrying while exec
// reports ETXTBSY: a process forked elsewhere in this test binary while the
// copy was open for writing holds that descriptor until it execs, which
// briefly makes the fresh copy unexecutable. A Cmd cannot be reused after
// Start, so each attempt builds a new one.
//
// EACCES skips rather than fails: it is what exec gives when the temporary
// directory is mounted noexec, which says nothing about the code under test.
func startExitHelper(t *testing.T, path string) *exec.Cmd {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		cmd := exec.Command(path, "-test.run=^TestProcessExitHelper$")
		cmd.Env = append(os.Environ(), "SYVER_TEST_EXIT_HELPER=1")
		err := cmd.Start()
		if err == nil {
			return cmd
		}
		if errors.Is(err, syscall.EACCES) {
			t.Skipf("cannot execute a copy of the test binary in %s (temporary directory mounted noexec?); "+
				"set TMPDIR to a directory that allows execution to run this test: %v", filepath.Dir(path), err)
		}
		if !errors.Is(err, syscall.ETXTBSY) || time.Now().After(deadline) {
			t.Fatalf("start %s: %v", path, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// snapshotWith polls until a fresh System's process snapshot holds exactly
// want processes named name, and returns that System. It is a deadline for
// the children to appear, not a timing assertion.
func snapshotWith(t *testing.T, name string, want int) *System {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		sys := New("")
		pmap, err := sys.ProcMap()
		if err != nil {
			t.Fatalf("ProcMap: %v", err)
		}
		got := len(pmap[name])
		if got == want {
			return sys
		}
		if time.Now().After(deadline) {
			t.Fatalf("process snapshot holds %d processes named %q after 10s, want %d", got, name, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// reap kills one child and waits for it, so its /proc entry is gone.
func reap(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Process.Kill(); err != nil {
		t.Fatalf("kill %d: %v", cmd.Process.Pid, err)
	}
	// A killed child's Wait reports the signal; that is the expected outcome.
	_ = cmd.Wait()
}
