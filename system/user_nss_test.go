//go:build linux || freebsd || netbsd || openbsd || dragonfly || solaris

package system

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/krameff/syver/util"
)

// The account names below are made up so that nothing on a real host, local
// or directory, answers for them. The fake getent and id scripts are the only
// thing that knows them.
const (
	nssUser      = "syvernssuser"
	nssUserEntry = "syvernssuser:x:5001:5002:Directory User:/home/syvernssuser:/bin/zsh"
)

// fakeAnswer is one canned reply from a fake helper: what it prints, and the
// status it exits with.
type fakeAnswer struct {
	out    string
	stderr string
	rc     int
}

// fakeHelper returns a /bin/sh script that appends its arguments to logPath,
// answers the argument strings in answers, and exits `otherRC` for anything
// else. It uses shell builtins only, so it still runs with PATH set to the
// fake directory alone.
func fakeHelper(logPath string, answers map[string]fakeAnswer, otherRC int) string {
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	fmt.Fprintf(&b, "echo \"$*\" >> '%s'\n", logPath)
	b.WriteString("case \"$*\" in\n")
	keys := make([]string, 0, len(answers))
	for k := range answers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		a := answers[k]
		fmt.Fprintf(&b, "%q)\n", k)
		if a.out != "" {
			fmt.Fprintf(&b, "printf '%%s\\n' '%s'\n", a.out)
		}
		if a.stderr != "" {
			fmt.Fprintf(&b, "printf '%%s\\n' '%s' >&2\n", a.stderr)
		}
		fmt.Fprintf(&b, "exit %d;;\n", a.rc)
	}
	fmt.Fprintf(&b, "esac\nexit %d\n", otherRC)
	return b.String()
}

// fakeTools writes the given scripts into a fresh directory and puts it on
// PATH: first when only is false, alone when it is true (so any tool not
// written there is "not on PATH"). It returns the path of the log the scripts
// append to.
func fakeTools(t *testing.T, only bool, scripts func(logPath string) map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "calls.log")
	for name, body := range scripts(logPath) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if only {
		t.Setenv("PATH", dir)
	} else {
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return logPath
}

// calls returns the lines the fake helpers logged, one per run.
func calls(t *testing.T, logPath string) []string {
	t.Helper()
	b, err := os.ReadFile(logPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	s := strings.TrimRight(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// directoryGetent fakes a getent that knows nssUser and nothing else.
func directoryGetent(logPath string) map[string]string {
	return map[string]string{
		"getent": fakeHelper(logPath, map[string]fakeAnswer{
			"passwd " + nssUser: {out: nssUserEntry},
		}, 2),
	}
}

// withPasswd points passwdPath at a file holding content for the test.
func withPasswd(t *testing.T, content string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "passwd")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	restore := passwdPath
	passwdPath = p
	t.Cleanup(func() { passwdPath = restore })
}

func newUser(ctx context.Context, name string) *DefUser {
	return NewDefUser(ctx, name, nil, util.Config{}).(*DefUser)
}

// An account os/user does not know, but the host's getent does, exists and
// takes every attribute from the getent entry. This is the release-binary
// case: CGO_ENABLED=0 os/user reads only /etc/passwd.
func TestUserDirectoryAccountViaGetent(t *testing.T) {
	fakeTools(t, false, directoryGetent)
	u := newUser(context.Background(), nssUser)

	exists, err := u.Exists()
	if err != nil || !exists {
		t.Fatalf("Exists() = %v, %v; want true, nil for an account getent resolves", exists, err)
	}
	uid, err := u.UID()
	if err != nil || uid != 5001 {
		t.Errorf("UID() = %v, %v; want 5001", uid, err)
	}
	gid, err := u.GID()
	if err != nil || gid != 5002 {
		t.Errorf("GID() = %v, %v; want 5002", gid, err)
	}
	home, err := u.Home()
	if err != nil || home != "/home/syvernssuser" {
		t.Errorf("Home() = %q, %v; want /home/syvernssuser", home, err)
	}
}

// A local account takes today's path and runs nothing: no getent, no id.
func TestUserLocalAccountRunsNoSubprocess(t *testing.T) {
	logPath := fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{
			"getent": fakeHelper(logPath, nil, 2),
			"id":     fakeHelper(logPath, nil, 1),
		}
	})
	u := newUser(context.Background(), "root")

	if exists, err := u.Exists(); err != nil || !exists {
		t.Fatalf("Exists() for root = %v, %v", exists, err)
	}
	_, _ = u.UID()
	_, _ = u.GID()
	_, _ = u.Home()
	_, _ = u.Shell()
	_, _ = u.Groups()
	if got := calls(t, logPath); len(got) != 0 {
		t.Errorf("a local account ran %d helper(s): %q; want none", len(got), got)
	}
}

// getent exits 2 for a key it cannot find: that is "absent", not an error,
// and the attributes keep today's "unknown user" error.
func TestUserGetentNotFoundIsAbsent(t *testing.T) {
	logPath := fakeTools(t, false, directoryGetent)
	u := newUser(context.Background(), "syvernss-absent")

	exists, err := u.Exists()
	if err != nil || exists {
		t.Fatalf("Exists() = %v, %v; want false, nil when getent exits 2", exists, err)
	}
	var unknown user.UnknownUserError
	if _, err := u.UID(); !errors.As(err, &unknown) {
		t.Errorf("UID() error = %v; want today's user.UnknownUserError", err)
	}
	if got := calls(t, logPath); len(got) != 1 {
		t.Errorf("getent ran %d times (%q); want exactly 1", len(got), got)
	}
}

// Any other exit, or a context that ended, means the lookup did not answer.
// Reporting "absent" for it would be a false pass on `exists: false`.
func TestUserGetentFailureIsError(t *testing.T) {
	t.Run("exit 1", func(t *testing.T) {
		fakeTools(t, false, func(logPath string) map[string]string {
			return map[string]string{"getent": fakeHelper(logPath, nil, 1)}
		})
		exists, err := newUser(context.Background(), nssUser).Exists()
		if err == nil || exists {
			t.Fatalf("Exists() = %v, %v; want an error for getent exit 1", exists, err)
		}
		if !strings.Contains(err.Error(), "getent passwd "+nssUser) {
			t.Errorf("error %q does not name the lookup", err)
		}
	})
	t.Run("cancelled context", func(t *testing.T) {
		fakeTools(t, false, directoryGetent)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		exists, err := newUser(ctx, nssUser).Exists()
		if !errors.Is(err, context.Canceled) || exists {
			t.Fatalf("Exists() = %v, %v; want false, context.Canceled", exists, err)
		}
	})
}

// getent passwd 0 answers by UID on glibc and musl. `user: "0"` must not
// match root through it.
func TestUserGetentNumericNameRejected(t *testing.T) {
	fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
			"passwd 0": {out: "root:x:0:0:root:/root:/bin/sh"},
		}, 2)}
	})
	exists, err := newUser(context.Background(), "0").Exists()
	if err != nil || exists {
		t.Fatalf("Exists() for \"0\" = %v, %v; want false, nil (getent answered for root, not \"0\")", exists, err)
	}
}

// SSSD with case_sensitive = false answers for a name in any case, and
// returns the stored spelling.
func TestUserGetentCaseInsensitiveName(t *testing.T) {
	fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
			"passwd SyverNSSUser": {out: nssUserEntry},
		}, 2)}
	})
	exists, err := newUser(context.Background(), "SyverNSSUser").Exists()
	if err != nil || !exists {
		t.Fatalf("Exists() = %v, %v; want true, nil", exists, err)
	}
}

// A name starting with '-' would be read as an option, and musl getent does
// not accept "--". It is absent, and nothing runs.
func TestUserDashNameNeverExecs(t *testing.T) {
	logPath := fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{
			"getent": fakeHelper(logPath, nil, 2),
			"id":     fakeHelper(logPath, nil, 1),
		}
	})
	u := newUser(context.Background(), "-"+nssUser)
	exists, err := u.Exists()
	if err != nil || exists {
		t.Fatalf("Exists() = %v, %v; want false, nil", exists, err)
	}
	_, _ = u.Shell()
	_, _ = u.Groups()
	if got := calls(t, logPath); len(got) != 0 {
		t.Errorf("a '-' name ran %q; want nothing", got)
	}
}

// Without getent the answer is today's, and the run says why, once.
func TestUserNoGetentKeepsTodaysAnswer(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	getentMissingOnce = new(sync.Once)
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	for _, name := range []string{nssUser, nssUser + "2"} {
		exists, err := newUser(context.Background(), name).Exists()
		if err != nil || exists {
			t.Fatalf("Exists(%s) = %v, %v; want false, nil without getent", name, exists, err)
		}
	}
	if n := strings.Count(buf.String(), "getent"); n != 1 {
		t.Errorf("log mentions getent %d times, want exactly once:\n%s", n, buf.String())
	}
	if !strings.Contains(buf.String(), "[DEBUG]") {
		t.Errorf("the missing-getent line is not DEBUG:\n%s", buf.String())
	}
}

// Shell reads /etc/passwd as today; an account it does not list takes its
// shell from getent. Two cases: os/user found the account through getent
// (the release build), and os/user found it but /etc/passwd does not list it
// (a cgo build against a directory).
func TestUserShellFallsBackToGetent(t *testing.T) {
	t.Run("directory account", func(t *testing.T) {
		fakeTools(t, false, directoryGetent)
		withPasswd(t, "root:x:0:0:root:/root:/bin/sh\n")
		sh, err := newUser(context.Background(), nssUser).Shell()
		if err != nil || sh != "/bin/zsh" {
			t.Fatalf("Shell() = %q, %v; want /bin/zsh from getent", sh, err)
		}
	})
	t.Run("os/user knows it, passwd file does not", func(t *testing.T) {
		fakeTools(t, false, func(logPath string) map[string]string {
			return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
				"passwd root": {out: "root:x:0:0:root:/root:/bin/syverfakesh"},
			}, 2)}
		})
		withPasswd(t, "daemon:x:1:1:daemon:/:/bin/false\n")
		sh, err := newUser(context.Background(), "root").Shell()
		if err != nil || sh != "/bin/syverfakesh" {
			t.Fatalf("Shell() = %q, %v; want /bin/syverfakesh from getent", sh, err)
		}
	})
}

// An account found only through the directory takes its groups from `id -G`
// and one `getent group` for the names. A gid with no name is left out; the
// list is sorted with duplicates removed.
func TestUserDirectoryGroups(t *testing.T) {
	logPath := fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{
			"getent": fakeHelper(logPath, map[string]fakeAnswer{
				"passwd " + nssUser:    {out: nssUserEntry},
				"group 5002 5003 5004": {out: "syvernssgrp:x:5002:\nalpha:x:5003:" + nssUser, rc: 2},
			}, 2),
			"id": fakeHelper(logPath, map[string]fakeAnswer{
				"-G " + nssUser: {out: "5002 5003 5004 5002"},
			}, 1),
		}
	})
	withPasswd(t, "root:x:0:0:root:/root:/bin/sh\n")

	groups, err := newUser(context.Background(), nssUser).Groups()
	if err != nil {
		t.Fatalf("Groups() error: %v", err)
	}
	want := []string{"alpha", "syvernssgrp"}
	if !reflect.DeepEqual(groups, want) {
		t.Errorf("Groups() = %q, want %q", groups, want)
	}
	var groupCalls []string
	for _, c := range calls(t, logPath) {
		if strings.HasPrefix(c, "group ") {
			groupCalls = append(groupCalls, c)
		}
	}
	if !reflect.DeepEqual(groupCalls, []string{"group 5002 5003 5004"}) {
		t.Errorf("getent group calls = %q, want one call naming each gid once", groupCalls)
	}
}

// With getent but no id, the groups come from /etc/group as today.
func TestUserGroupsNoIDFallsBack(t *testing.T) {
	fakeTools(t, true, func(logPath string) map[string]string {
		return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
			"passwd " + nssUser: {out: "syvernssuser:x:5001:0::/home/syvernssuser:/bin/sh"},
		}, 2)}
	})
	withPasswd(t, "root:x:0:0:root:/root:/bin/sh\n")

	grp, err := os.Open("/etc/group")
	if err != nil {
		t.Skipf("no /etc/group: %v", err)
	}
	want, err := groupsForUser(nssUser, 0, grp)
	grp.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(want) == 0 {
		t.Skip("/etc/group has no group with gid 0, so the fallback is not distinguishable")
	}

	groups, err := newUser(context.Background(), nssUser).Groups()
	if err != nil {
		t.Fatalf("Groups() error: %v; want today's /etc/group answer", err)
	}
	if !reflect.DeepEqual(groups, want) {
		t.Errorf("Groups() = %q, want %q (groupsForUser on /etc/group)", groups, want)
	}
}

// Item 7: one lookup per resource, not one per attribute.
func TestUserLookupMemoised(t *testing.T) {
	logPath := fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{
			"getent": fakeHelper(logPath, map[string]fakeAnswer{
				"passwd " + nssUser: {out: nssUserEntry},
				"group 5002":        {out: "syvernssgrp:x:5002:"},
			}, 2),
			"id": fakeHelper(logPath, map[string]fakeAnswer{
				"-G " + nssUser: {out: "5002"},
			}, 1),
		}
	})
	withPasswd(t, "root:x:0:0:root:/root:/bin/sh\n")

	u := newUser(context.Background(), nssUser)
	_, _ = u.Exists()
	_, _ = u.UID()
	_, _ = u.GID()
	_, _ = u.Home()
	_, _ = u.Shell()
	_, _ = u.Groups()

	n := 0
	for _, c := range calls(t, logPath) {
		if strings.HasPrefix(c, "passwd ") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("getent passwd ran %d times for six attributes, want 1: %q", n, calls(t, logPath))
	}
}

// A getent that never answers is an error once the helper bound expires, not
// "absent". The bound is shortened; the 20s patience is coarse on purpose.
func TestUserHungGetentIsBoundedError(t *testing.T) {
	restore := helperCommandTimeout
	helperCommandTimeout = 300 * time.Millisecond
	t.Cleanup(func() { helperCommandTimeout = restore })
	fakeTools(t, false, func(string) map[string]string {
		return map[string]string{"getent": "#!/bin/sh\nexec sleep 60\n"}
	})

	type result struct {
		exists bool
		err    error
	}
	done := make(chan result, 1)
	go func() {
		e, err := newUser(context.Background(), nssUser).Exists()
		done <- result{e, err}
	}()
	select {
	case r := <-done:
		if r.exists || !errors.Is(r.err, context.DeadlineExceeded) {
			t.Fatalf("Exists() = %v, %v; want false, context.DeadlineExceeded", r.exists, r.err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Exists() did not return: the getent lookup is not bounded")
	}
}

// glibc's getent exits 0 when it found an entry but could not print it (a ':'
// or newline in a name, home, shell or group member makes putpwent and
// putgrent refuse it): stdout is empty and stderr says why. That is not
// "absent"; reporting it so would pass `exists: false` for an account that
// exists.
func TestUserGetentFoundButUnprintableIsError(t *testing.T) {
	t.Run("empty stdout", func(t *testing.T) {
		fakeTools(t, false, func(logPath string) map[string]string {
			return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
				"passwd " + nssUser: {stderr: "Error writing passwd entry: Invalid argument"},
			}, 2)}
		})
		exists, err := newUser(context.Background(), nssUser).Exists()
		if err == nil || exists {
			t.Fatalf("Exists() = %v, %v; want an error for exit 0 with no entry", exists, err)
		}
		if !strings.Contains(err.Error(), "Error writing passwd entry") {
			t.Errorf("error %q does not carry getent's stderr", err)
		}
	})
	t.Run("another entry, with stderr", func(t *testing.T) {
		fakeTools(t, false, func(logPath string) map[string]string {
			return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
				"passwd 0": {out: "root:x:0:0:root:/root:/bin/sh", stderr: "Error writing passwd entry: Invalid argument"},
			}, 2)}
		})
		exists, err := newUser(context.Background(), "0").Exists()
		if err == nil || exists {
			t.Fatalf("Exists() = %v, %v; want an error when getent also wrote to stderr", exists, err)
		}
	})
}

// A line for the name asked about, with the wrong number of fields, is not an
// entry syver can read. It is an error, not "absent", and never an index past
// the end of the line.
func TestUserGetentMalformedMatchIsError(t *testing.T) {
	for _, line := range []string{
		nssUserEntry + ":extra",    // 8 fields
		"syvernssuser:x:5001:5002", // 4 fields
	} {
		t.Run(line, func(t *testing.T) {
			fakeTools(t, false, func(logPath string) map[string]string {
				return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
					"passwd " + nssUser: {out: line},
				}, 2)}
			})
			exists, err := newUser(context.Background(), nssUser).Exists()
			if err == nil || exists {
				t.Fatalf("Exists() = %v, %v; want an error for a malformed entry", exists, err)
			}
		})
	}
}

// directoryGroupsTools fakes a directory account with gids 5002 and 5003, and
// lets each test choose the id and getent group answers.
func directoryGroupsTools(t *testing.T, id, group fakeAnswer, idScript string) string {
	t.Helper()
	logPath := fakeTools(t, false, func(logPath string) map[string]string {
		m := map[string]string{
			"getent": fakeHelper(logPath, map[string]fakeAnswer{
				"passwd " + nssUser: {out: nssUserEntry},
				"group 5002 5003":   group,
			}, 2),
			"id": fakeHelper(logPath, map[string]fakeAnswer{"-G " + nssUser: id}, 1),
		}
		if idScript != "" {
			m["id"] = idScript
		}
		return m
	})
	withPasswd(t, "root:x:0:0:root:/root:/bin/sh\n")
	return logPath
}

// getent group exit 0 names every gid it was given. A gid left unnamed then,
// or anything on stderr, means an entry it could not print: an error, not a
// shorter list that could pass `groups: {not: {contain-element: ...}}`.
// Exit 2 (a gid with no group) still leaves it out, as TestUserDirectoryGroups
// shows.
func TestUserDirectoryGroupsUnnamedOnZeroIsError(t *testing.T) {
	t.Run("gid left unnamed", func(t *testing.T) {
		directoryGroupsTools(t, fakeAnswer{out: "5002 5003"},
			fakeAnswer{out: "syvernssgrp:x:5002:"}, "")
		if g, err := newUser(context.Background(), nssUser).Groups(); err == nil {
			t.Fatalf("Groups() = %q, nil; want an error for an unnamed gid on exit 0", g)
		}
	})
	t.Run("stderr", func(t *testing.T) {
		directoryGroupsTools(t, fakeAnswer{out: "5002 5003"},
			fakeAnswer{out: "syvernssgrp:x:5002:\nalpha:x:5003:", stderr: "Error writing group entry: Invalid argument"}, "")
		if g, err := newUser(context.Background(), nssUser).Groups(); err == nil {
			t.Fatalf("Groups() = %q, nil; want an error when getent group wrote to stderr", g)
		}
	})
}

// A directory account's groups come from the directory or not at all: when
// id or getent group fails, Groups is an error, never a silent fallback to
// /etc/group.
func TestUserDirectoryGroupsFailuresAreErrors(t *testing.T) {
	t.Run("id exits non-zero", func(t *testing.T) {
		directoryGroupsTools(t, fakeAnswer{stderr: "id: oops", rc: 1}, fakeAnswer{}, "")
		if g, err := newUser(context.Background(), nssUser).Groups(); err == nil {
			t.Fatalf("Groups() = %q, nil; want an error when id -G fails", g)
		}
	})
	t.Run("id does not answer", func(t *testing.T) {
		restore := helperCommandTimeout
		helperCommandTimeout = 300 * time.Millisecond
		t.Cleanup(func() { helperCommandTimeout = restore })
		directoryGroupsTools(t, fakeAnswer{}, fakeAnswer{}, "#!/bin/sh\nexec sleep 60\n")
		_, err := newUser(context.Background(), nssUser).Groups()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Groups() error = %v; want context.DeadlineExceeded", err)
		}
	})
	t.Run("getent group does not answer", func(t *testing.T) {
		restore := helperCommandTimeout
		helperCommandTimeout = 300 * time.Millisecond
		t.Cleanup(func() { helperCommandTimeout = restore })
		fakeTools(t, false, func(logPath string) map[string]string {
			return map[string]string{
				"getent": "#!/bin/sh\ncase \"$1\" in\npasswd) printf '%s\\n' '" + nssUserEntry + "'; exit 0;;\nesac\nexec sleep 60\n",
				"id":     fakeHelper(logPath, map[string]fakeAnswer{"-G " + nssUser: {out: "5002 5003"}}, 1),
			}
		})
		withPasswd(t, "root:x:0:0:root:/root:/bin/sh\n")
		_, err := newUser(context.Background(), nssUser).Groups()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Groups() error = %v; want context.DeadlineExceeded", err)
		}
	})
	t.Run("getent group exits 1", func(t *testing.T) {
		directoryGroupsTools(t, fakeAnswer{out: "5002 5003"}, fakeAnswer{rc: 1}, "")
		if g, err := newUser(context.Background(), nssUser).Groups(); err == nil {
			t.Fatalf("Groups() = %q, nil; want an error when getent group fails", g)
		}
	})
}

// id -G prints numbers. Anything else is an error, and nothing that is not a
// number reaches getent's argv.
func TestUserDirectoryGroupsNonNumericIDIsError(t *testing.T) {
	logPath := directoryGroupsTools(t, fakeAnswer{out: "5002 notagid"}, fakeAnswer{}, "")
	if g, err := newUser(context.Background(), nssUser).Groups(); err == nil {
		t.Fatalf("Groups() = %q, nil; want an error for non-numeric id -G output", g)
	}
	for _, c := range calls(t, logPath) {
		if strings.HasPrefix(c, "group ") {
			t.Errorf("getent ran %q after id printed a non-number", c)
		}
	}
}

// Only gids id -G printed are named, even if getent group answers with more.
func TestUserDirectoryGroupsOnlyAskedGids(t *testing.T) {
	directoryGroupsTools(t, fakeAnswer{out: "5002 5003"},
		fakeAnswer{out: "syvernssgrp:x:5002:\nalpha:x:5003:\nintruder:x:9999:"}, "")
	groups, err := newUser(context.Background(), nssUser).Groups()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"alpha", "syvernssgrp"}; !reflect.DeepEqual(groups, want) {
		t.Errorf("Groups() = %q, want %q", groups, want)
	}
}

// The '-' rule also holds for id: a name that would read as an option is
// never passed to it, and Groups keeps today's /etc/group answer.
func TestUserDashNameNeverReachesID(t *testing.T) {
	logPath := fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{
			"getent": fakeHelper(logPath, nil, 2),
			"id":     fakeHelper(logPath, nil, 1),
		}
	})
	withPasswd(t, "root:x:0:0:root:/root:/bin/sh\n")
	for _, name := range []string{"-" + nssUser, ""} {
		u := &DefUser{ctx: context.Background(), username: name}
		if _, ok, err := u.directoryGroups(); ok || err != nil {
			t.Errorf("directoryGroups(%q) = ok %v, err %v; want today's path", name, ok, err)
		}
	}
	if got := calls(t, logPath); len(got) != 0 {
		t.Errorf("ran %q; want nothing", got)
	}
}

// getent group exits 2 whenever ANY gid has no group, so exit 2 does not mean
// every unnamed gid is one with no group: a group getent found and could not
// print also leaves "error writing group entry" on stderr. Stderr is an error
// whatever the exit status.
func TestUserDirectoryGroupsUnprintableOnExit2IsError(t *testing.T) {
	directoryGroupsTools(t, fakeAnswer{out: "5002 5003"},
		fakeAnswer{out: "syvernssgrp:x:5002:", stderr: "error writing group entry: Invalid argument", rc: 2}, "")
	if g, err := newUser(context.Background(), nssUser).Groups(); err == nil {
		t.Fatalf("Groups() = %q, nil; want an error when getent group wrote to stderr on exit 2", g)
	}
}

// A directory may answer for a name with another spelling of it, such as
// SSSD's default_domain_suffix returning alice@example.com for alice. For a
// key getent does not read as a number, a different name is not "absent":
// it is an error that says what came back.
func TestUserGetentOtherNameIsError(t *testing.T) {
	fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
			"passwd " + nssUser: {out: nssUser + "@example.com:x:5001:5002::/home/" + nssUser + ":/bin/sh"},
		}, 2)}
	})
	exists, err := newUser(context.Background(), nssUser).Exists()
	if err == nil || exists {
		t.Fatalf("Exists() = %v, %v; want an error for an answer under another name", exists, err)
	}
	if !strings.Contains(err.Error(), nssUser+"@example.com") {
		t.Errorf("error %q does not name what getent returned", err)
	}
}

// getent reads a key as a uid the way strtoul does: leading space and a '+'
// are allowed. Each such form, answered with root's entry, is still not an
// account named that key.
func TestUserGetentNumericKeyForms(t *testing.T) {
	for _, key := range []string{"0", " 0", "+0", "  +00"} {
		t.Run(strconv.Quote(key), func(t *testing.T) {
			fakeTools(t, false, func(logPath string) map[string]string {
				return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
					"passwd " + key: {out: "root:x:0:0:root:/root:/bin/sh"},
				}, 2)}
			})
			exists, err := newUser(context.Background(), key).Exists()
			if err != nil || exists {
				t.Fatalf("Exists(%q) = %v, %v; want false, nil", key, exists, err)
			}
		})
	}
}

// A line on exit 0 that is not an entry at all is an error, even next to a
// well-formed answer for a numeric key.
func TestUserGetentGarbageLineIsError(t *testing.T) {
	for name, out := range map[string]string{
		"garbage only":        "not an entry",
		"after a uid answer":  "root:x:0:0:root:/root:/bin/sh\nnot an entry",
		"before a uid answer": "not an entry\nroot:x:0:0:root:/root:/bin/sh",
	} {
		t.Run(name, func(t *testing.T) {
			fakeTools(t, false, func(logPath string) map[string]string {
				return map[string]string{"getent": fakeHelper(logPath, map[string]fakeAnswer{
					"passwd 0": {out: out},
				}, 2)}
			})
			exists, err := newUser(context.Background(), "0").Exists()
			if err == nil || exists {
				t.Fatalf("Exists() = %v, %v; want an error for a line that is not an entry", exists, err)
			}
		})
	}
}

func TestNumericKey(t *testing.T) {
	for key, want := range map[string]bool{
		"0": true, "5001": true, " 0": true, "\t\n0": true, "+0": true, " +12": true, "-1": true, " -1": true,
		"": false, " ": false, "+": false, "0 ": false, "0a": false, "alice": false, "++0": false, "1.5": false,
		"\u00a00": false, // strtoul's isspace is ASCII only
	} {
		if got := numericKey(key); got != want {
			t.Errorf("numericKey(%q) = %v, want %v", key, got, want)
		}
	}
}
