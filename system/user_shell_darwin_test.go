//go:build darwin

package system

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/krameff/syver/util"
)

// dsclShell is the oracle: the UserShell Directory Services holds for name on
// the local node, read with dscl, which shares no code with id -P or
// getpwnam.
func dsclShell(t *testing.T, name string) string {
	t.Helper()
	out, err := exec.Command("/usr/bin/dscl", ".", "-read", "/Users/"+name, "UserShell").Output()
	if err != nil {
		t.Fatalf("dscl . -read /Users/%s UserShell: %v", name, err)
	}
	v, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "UserShell:")
	if !ok {
		t.Fatalf("dscl printed no UserShell for %s", name)
	}
	return strings.TrimSpace(v)
}

func darwinUser(ctx context.Context, name string) *DefUser {
	return NewDefUser(ctx, name, nil, util.Config{}).(*DefUser)
}

// Shell agrees with Directory Services for the account running the test (not
// listed in /etc/passwd on a normal Mac), root and _www, and an unknown
// account is today's "unknown user" error.
//
// REVERT-PROOF: read /etc/passwd first (0.24.0's path): root and _www pass,
// and the current user fails, because /etc/passwd does not list it.
func TestDarwinShellMatchesDirectoryServices(t *testing.T) {
	cur, err := user.Current()
	if err != nil {
		t.Fatalf("user.Current: %v", err)
	}
	for _, name := range []string{cur.Username, "root", "_www"} {
		t.Run(name, func(t *testing.T) {
			got, err := darwinUser(context.Background(), name).Shell()
			if err != nil {
				t.Fatalf("Shell() error: %v", err)
			}
			if want := dsclShell(t, name); got != want {
				t.Errorf("Shell() = %q; dscl says %q", got, want)
			}
		})
	}
	_, err = darwinUser(context.Background(), "nosuchuser9").Shell()
	if err == nil || err.Error() != "unknown user nosuchuser9" {
		t.Errorf("Shell() for nosuchuser9 error = %v; want \"unknown user nosuchuser9\"", err)
	}
}

// fakeID points darwinIDPath at a script for the test.
func fakeID(t *testing.T, script string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "id")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	restore := darwinIDPath
	darwinIDPath = p
	t.Cleanup(func() { darwinIDPath = restore })
}

// Each way the id helper can fail is an error that names it, and none of them
// quotes what it printed on stdout (the password field is there).
//
// REVERT-PROOF: drop the name check in parseIDPasswd and the "another name"
// case returns that account's shell.
func TestDarwinShellFakeID(t *testing.T) {
	const secret = "SYVERSECRETPW"
	t.Run("exit 1", func(t *testing.T) {
		fakeID(t, "echo 'id: root: no such user' >&2; exit 1")
		_, err := darwinUser(context.Background(), "root").Shell()
		if err == nil || !strings.Contains(err.Error(), "-P root") || !strings.Contains(err.Error(), "no such user") {
			t.Fatalf("Shell() error = %v; want one naming the id call and its stderr", err)
		}
	})
	t.Run("another name", func(t *testing.T) {
		fakeID(t, "echo 'daemon:"+secret+":1:1::0:0:System Services:/var/root:/usr/bin/false'")
		sh, err := darwinUser(context.Background(), "root").Shell()
		if err == nil || !strings.Contains(err.Error(), `answered for "daemon", not "root"`) {
			t.Fatalf("Shell() = %q, %v; want an error that it answered for another name", sh, err)
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q quotes the password field", err)
		}
	})
	t.Run("malformed", func(t *testing.T) {
		fakeID(t, "echo 'root:"+secret+":0:0:System Administrator:/var/root:/bin/sh'")
		_, err := darwinUser(context.Background(), "root").Shell()
		if err == nil || !strings.Contains(err.Error(), "7 fields, want 10") {
			t.Fatalf("Shell() error = %v; want the field count", err)
		}
		if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "/bin/sh") {
			t.Errorf("error %q quotes stdout", err)
		}
	})
	t.Run("hang is bounded", func(t *testing.T) {
		restore := helperCommandTimeout
		helperCommandTimeout = 300 * time.Millisecond
		t.Cleanup(func() { helperCommandTimeout = restore })
		fakeID(t, "exec sleep 60")
		done := make(chan error, 1)
		go func() {
			_, err := darwinUser(context.Background(), "root").Shell()
			done <- err
		}()
		select {
		case err := <-done:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("Shell() error = %v; want context.DeadlineExceeded", err)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("Shell() did not return: the id call is not bounded")
		}
	})
	t.Run("a dash name never runs", func(t *testing.T) {
		fakeID(t, "echo ran >&2; exit 1")
		u := darwinUser(context.Background(), "-x")
		if _, err := u.Shell(); err == nil || err.Error() != "unknown user -x" {
			t.Fatalf("Shell() error = %v; want unknown user -x", err)
		}
	})
}
