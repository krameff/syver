//go:build !windows

package repotest

import (
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// lockedBuffer collects a command's output while the test reads it: exec
// copies stdout and stderr from goroutines of its own.
type lockedBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// childSignals are the signals the test sends install.sh.
var childSignals = []os.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM}

// startWithDefaultSignals starts cmd with the default action for
// childSignals, whatever this process started with. A signal ignored when a
// process starts stays ignored in every child it execs, and a POSIX shell
// cannot trap a signal that was ignored when it started: run under nohup
// (SIGHUP), or as a binary started from a non-interactive shell's background
// job (SIGINT), install.sh and its downloads would ignore the signal the test
// sends and the row would time out. A caught signal is reset to its default
// action on exec, so the signals are caught only while cmd starts, and this
// process goes back to what it had as soon as cmd is running.
//
// REVERT-PROOF: starting cmd with plain cmd.Start() fails the hangup rows
// under `nohup go test -run TestInstallScriptSignalCleansUp
// ./internal/repotest`, and the interrupt rows when the compiled test binary
// runs from a shell that ignores SIGINT (an empty trap on INT), with
// "install.sh did not exit on ...".
func startWithDefaultSignals(cmd *exec.Cmd) error {
	c := make(chan os.Signal, 1)
	signal.Notify(c, childSignals...)
	defer signal.Stop(c)
	return cmd.Start()
}

// logIgnoredSignals records which of childSignals this process started with
// ignored, so a failure says whether startWithDefaultSignals had work to do.
func logIgnoredSignals(t *testing.T) {
	t.Helper()
	for _, s := range childSignals {
		t.Logf("%v ignored when the test started: %v", s, signal.Ignored(s))
	}
}

// TestInstallScriptSignalCleansUp interrupts install.sh while it downloads a
// wrapper, after the signature check has started a gpg-agent, and checks that
// the HUP, INT and TERM trap still cleans up: no private directory left in
// SYVER_DST, no gpg home left in TMPDIR, and no agent running. Nothing is
// installed either, because nothing is moved into SYVER_DST until the
// wrappers have been checked. The signal goes to the whole process group, as
// a Ctrl-C at a terminal does.
//
// It runs under every POSIX shell it finds (sh, dash, busybox sh). bash
// cleans up on these signals even without the trap, so on a host whose sh is
// bash only dash or busybox can tell; ubuntu-latest's sh is dash.
//
// REVERT-PROOF (dash, busybox ash): deleting the
// `trap 'cleanup; exit 1' HUP INT TERM` line fails every row with the
// leftovers. Moving the binary's mv above the wrapper downloads fails every
// row with the installed syver.
func TestInstallScriptSignalCleansUp(t *testing.T) {
	requireGPG(t)
	pgrep := requireTool(t, "pgrep")
	logIgnoredSignals(t)

	shells := map[string][]string{}
	seen := map[string]bool{}
	for _, name := range []string{"sh", "dash", "busybox"} {
		p, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil || seen[real] {
			continue
		}
		seen[real] = true
		if name == "busybox" {
			shells[name] = []string{p, "sh"}
		} else {
			shells[name] = []string{p}
		}
	}
	if len(shells) == 0 {
		t.Skip("no POSIX shell found")
	}

	home, fprs := newKeyring(t, 1)
	script := pinnedScript(t, exportKeys(t, home, fprs[0]), fprs[0])
	sums := sumsLine(fakeBinary, sigTestAsset)
	sig := signFile(t, home, fprs[0], sums)

	for name, shell := range shells {
		for _, signal := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
			t.Run(name+"/"+signal.String(), func(t *testing.T) {
				gpgTmp, err := os.MkdirTemp("", "sg")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.RemoveAll(gpgTmp) })
				bin, work, dst, user := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
				for fname, body := range map[string]string{
					"curl":  fakeCurl,
					"uname": "#!/bin/sh\ncase \"$1\" in -s) echo Linux ;; *) echo x86_64 ;; esac\n",
				} {
					if err := os.WriteFile(filepath.Join(bin, fname), []byte(body), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				sumsFile := filepath.Join(work, "sums")
				if err := os.WriteFile(sumsFile, []byte(sums), 0o644); err != nil {
					t.Fatal(err)
				}
				blocked := filepath.Join(work, "blocked")

				cmd := exec.Command(shell[0], append(shell[1:], script)...)
				cmd.Env = append(os.Environ(),
					"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
					"HOME="+user, "GNUPGHOME="+filepath.Join(user, "gnupg"), "TMPDIR="+gpgTmp,
					"FAKE_CURL_LOG="+filepath.Join(work, "curl.log"),
					"FAKE_SUMS="+sumsFile, "FAKE_SUMS_LATER=", "FAKE_CURL_404=", "FAKE_LATEST=",
					"FAKE_RSA_SIG="+sig, "FAKE_DSYVER=", "FAKE_DGOSS=",
					"FAKE_CURL_BLOCK=/releases/download/v9.9.9/dsyver", "FAKE_CURL_BLOCKED="+blocked,
					"FAKE_BINARY_VERSION=9.9.9",
					"SYVER_SKIP_CHECKSUM=", "SYVER_VER=v9.9.9", "GOSS_VER=",
					"SYVER_DST="+dst, "GOSS_DST=")
				var out lockedBuffer
				cmd.Stdout, cmd.Stderr = &out, &out
				cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
				if err := startWithDefaultSignals(cmd); err != nil {
					t.Fatal(err)
				}
				done := make(chan error, 1)
				go func() { done <- cmd.Wait() }()

				deadline := time.Now().Add(30 * time.Second)
				for {
					if _, err := os.Stat(blocked); err == nil {
						break
					}
					if time.Now().After(deadline) {
						_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
						<-done
						t.Fatalf("install.sh never reached the wrapper download:\n%s", out.String())
					}
					time.Sleep(20 * time.Millisecond)
				}
				if !strings.Contains(out.String(), "Verified syver_9.9.9_SHA256SUMS signature") {
					t.Fatalf("the signature was not checked before the wrapper download:\n%s", out.String())
				}
				_ = syscall.Kill(-cmd.Process.Pid, signal)
				select {
				case err = <-done:
				case <-time.After(30 * time.Second):
					_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
					<-done
					t.Fatalf("install.sh did not exit on %v:\n%s", signal, out.String())
				}
				if err == nil {
					t.Errorf("install.sh exited 0 after %v", signal)
				}

				if procs, _ := exec.Command(pgrep, "-af", gpgTmp).Output(); strings.TrimSpace(string(procs)) != "" {
					_ = exec.Command("pkill", "-f", gpgTmp).Run()
					t.Errorf("processes left running after %v:\n%s", signal, procs)
				}
				if got := dstEntries(t, gpgTmp); len(got) != 0 {
					t.Errorf("gpg home left in TMPDIR after %v: %q", signal, got)
				}
				for _, e := range dstEntries(t, dst) {
					if strings.HasPrefix(e, ".syver-install.") {
						t.Errorf("private directory %s left in SYVER_DST after %v", e, signal)
					}
					if e == "syver" || e == "dsyver" || e == "dgoss" {
						t.Errorf("%s was installed before the wrappers were checked (%v)", e, signal)
					}
				}
				checkUntouched(t, user)
			})
		}
	}
}
