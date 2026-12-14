//go:build !windows

package system

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/krameff/syver/util"
)

// useInitDir points initDir at a fresh directory for the rest of the test.
func useInitDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	orig := initDir
	initDir = dir
	t.Cleanup(func() { initDir = orig })
	return dir
}

func writeScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// With no `service` command on PATH (macOS, a container without openrc), the
// init script answers directly, and a service with no script is not running.
// Before, every such check failed with `exec: "service": executable file not
// found in $PATH`.
func TestServiceInitNoServiceBinary(t *testing.T) {
	constructors := map[string]func(context.Context, string, *System, util.Config) Service{
		"init":   NewServiceInit,
		"alpine": NewAlpineServiceInit,
	}
	cases := []struct {
		name        string
		script      string // "" means no init script at all
		wantExists  bool
		wantRunning bool
	}{
		{"no script", "", false, false},
		{"script exits 0", "#!/bin/sh\nexit 0\n", true, true},
		{"script exits 3", "#!/bin/sh\nexit 3\n", true, false},
	}
	for kind, newService := range constructors {
		for _, tc := range cases {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				dir := useInitDir(t)
				t.Setenv("PATH", t.TempDir()) // empty: no `service`
				if tc.script != "" {
					writeScript(t, filepath.Join(dir, "probe"), tc.script)
				}
				s := newService(context.Background(), "probe", nil, util.Config{})

				exists, err := s.Exists()
				if exists != tc.wantExists || err != nil {
					t.Fatalf("Exists() = %v, %v; want %v, nil", exists, err, tc.wantExists)
				}
				running, err := s.Running()
				if running != tc.wantRunning || err != nil {
					t.Fatalf("Running() = %v, %v; want %v, nil", running, err, tc.wantRunning)
				}
			})
		}
	}
}

// A `service` command that cannot be started never ran, so it cannot have said
// the service is running. Its unstarted command has status 0, which used to be
// read as "running".
func TestServiceInitNeverRunningWhenNotStarted(t *testing.T) {
	useInitDir(t)
	bin := t.TempDir()
	// Executable, so it is found on PATH, but its interpreter does not exist,
	// so it cannot start.
	writeScript(t, filepath.Join(bin, "service"), "#!/nonexistent/syver-test-sh\nexit 0\n")
	t.Setenv("PATH", bin)

	s := NewServiceInit(context.Background(), "probe", nil, util.Config{})
	running, err := s.Running()
	if running {
		t.Fatalf("Running() = true, %v; want false for a command that never ran", err)
	}
	if err == nil {
		t.Fatal("err = nil, want the start failure")
	}
}

// An init script that exists but cannot be executed never ran, so it is an
// error, never running.
func TestServiceInitNonExecutableScriptIsAnError(t *testing.T) {
	dir := useInitDir(t)
	t.Setenv("PATH", t.TempDir()) // no `service`
	if err := os.WriteFile(filepath.Join(dir, "probe"), []byte("#!/bin/sh\nexit 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewServiceInit(context.Background(), "probe", nil, util.Config{})
	running, err := s.Running()
	if running {
		t.Fatalf("Running() = true, %v; want false for a script that cannot run", err)
	}
	if err == nil {
		t.Fatal("err = nil, want the exec failure")
	}
}

// The init-script fallback runs under the check's context, so cancelling the
// run stops it rather than waiting for the script.
func TestServiceInitFallbackUsesTheCheckContext(t *testing.T) {
	dir := useInitDir(t)
	t.Setenv("PATH", t.TempDir()) // no `service`
	marker := filepath.Join(t.TempDir(), "started")
	writeScript(t, filepath.Join(dir, "probe"), "#!/bin/sh\n: > '"+marker+"'\nexec /bin/sleep 30\n")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := NewServiceInit(ctx, "probe", nil, util.Config{})

	type result struct {
		running bool
		err     error
	}
	done := make(chan result, 1)
	go func() {
		running, err := s.Running()
		done <- result{running, err}
	}()
	// Cancel once the script is running.
	deadline := time.After(10 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		select {
		case <-deadline:
			t.Fatal("the init script never started")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case r := <-done:
		if r.running || !errors.Is(r.err, context.Canceled) {
			t.Fatalf("Running() = %v, %v; want false, context.Canceled", r.running, r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Running() did not return after the check's context was cancelled")
	}
}
