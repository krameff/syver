//go:build linux || freebsd || netbsd || openbsd || dragonfly || solaris

package system

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// passwdFile writes content to a passwd file of its own and returns its path.
func passwdFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "passwd")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

const rootLine = "root:x:0:0:root:/root:/bin/sh"

// passwdShell reads the file as glibc and Go's own os/user reader do: blank,
// white-space and '#' lines are skipped, and only the requested account's own
// line is checked. Before, the first line that did not split into 7 fields
// failed every account, so a FreeBSD passwd file (which opens with a comment)
// or one with a NIS line read `shell` as an error for everyone.
//
// REVERT-PROOF: restore "error on the first non-7-field line" and every case
// below except the account's own malformed line and the clean files fails.
func TestPasswdShellFormat(t *testing.T) {
	type want struct {
		shell string
		found bool
		err   bool
	}
	cases := []struct {
		name    string
		content string
		user    string
		want    want
	}{
		{"clean file, account listed", "daemon:x:1:1:daemon:/:/bin/false\n" + rootLine + "\n", "root", want{"/bin/sh", true, false}},
		{"clean file, account not listed", rootLine + "\n", "syvernobody", want{"", false, false}},
		{"comment line", "# $FreeBSD$\n#\n" + rootLine + "\n", "root", want{"/bin/sh", true, false}},
		{"blank and white-space lines", "\n   \n\t\n" + rootLine + "\n", "root", want{"/bin/sh", true, false}},
		{"surrounding white space on the account's line", "  " + rootLine + "  \n", "root", want{"/bin/sh", true, false}},
		{"malformed line for another account", "daemon:x:1\n" + rootLine + "\n", "root", want{"/bin/sh", true, false}},
		{"NIS lines", "+@netgroup\n+alice\n-bob::::::\n+\n" + rootLine + "\n", "root", want{"/bin/sh", true, false}},
		{"comment after the account", rootLine + "\n# trailing\n", "root", want{"/bin/sh", true, false}},
		{"the account's own line too short", "root:x:0:0\n", "root", want{"", false, true}},
		{"the account's own line too long", rootLine + ":extra\n", "root", want{"", false, true}},
		{"a NIS line naming the account is not its entry", "+root\n", "root", want{"", false, false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shell, found, err := passwdShell(passwdFile(t, tc.content), tc.user)
			if tc.want.err {
				if !errors.Is(err, errInvalidPasswdEntry) {
					t.Fatalf("passwdShell() error = %v; want errInvalidPasswdEntry", err)
				}
				if !strings.Contains(err.Error(), "for "+tc.user) {
					t.Errorf("error %q does not name the account %q", err, tc.user)
				}
				return
			}
			if err != nil {
				t.Fatalf("passwdShell() error = %v; want none", err)
			}
			if shell != tc.want.shell || found != tc.want.found {
				t.Errorf("passwdShell() = %q, %v; want %q, %v", shell, found, tc.want.shell, tc.want.found)
			}
		})
	}
}

// A commented passwd file used to fail passwdShell inside directoryGroups,
// which read the error as "use /etc/group", so a directory account's groups
// came from /etc/group only. Now they come from id -G and getent group, as on
// a host whose passwd file has no comment.
//
// REVERT-PROOF: as TestPasswdShellFormat; Groups then returns the /etc/group
// answer (no syvernssgrp or alpha).
func TestUserGroupsCommentedPasswdUsesDirectory(t *testing.T) {
	fakeTools(t, false, func(logPath string) map[string]string {
		return map[string]string{
			"getent": fakeHelper(logPath, map[string]fakeAnswer{
				"passwd " + nssUser: {out: nssUserEntry},
				"group 5002 5003":   {out: "syvernssgrp:x:5002:\nalpha:x:5003:" + nssUser},
			}, 2),
			"id": fakeHelper(logPath, map[string]fakeAnswer{
				"-G " + nssUser: {out: "5002 5003"},
			}, 1),
		}
	})
	withPasswd(t, "# a comment, as FreeBSD's file opens with\n\n"+rootLine+"\n")

	groups, err := newUser(context.Background(), nssUser).Groups()
	if err != nil {
		t.Fatalf("Groups() error: %v", err)
	}
	if want := []string{"alpha", "syvernssgrp"}; !reflect.DeepEqual(groups, want) {
		t.Errorf("Groups() = %q, want %q from the directory", groups, want)
	}
}

// Shell on a passwd file with comment and blank lines returns the account's
// shell; it used to fail with "invalid entry in /etc/passwd" for every
// account.
//
// REVERT-PROOF: as TestPasswdShellFormat; Shell returns that error.
func TestUserShellCommentedPasswd(t *testing.T) {
	withPasswd(t, "# comment\n\n"+rootLine+"\n")
	sh, err := newUser(context.Background(), "root").Shell()
	if err != nil || sh != "/bin/sh" {
		t.Fatalf("Shell() = %q, %v; want /bin/sh", sh, err)
	}
}
