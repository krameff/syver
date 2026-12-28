//go:build linux || freebsd || netbsd || openbsd || dragonfly || solaris

package system

import (
	"context"
	"reflect"
	"testing"
)

// A directory account's groups come from id -G and getent group, so they no
// longer need the group file: Groups opens it only for an account the passwd
// file lists. Before, a group file that could not be opened failed Groups for
// every account. A local account still needs it and still fails without it.
//
// REVERT-PROOF: open groupPath before the directoryGroups check, as before,
// and the directory account fails with the open error.
func TestUserDirectoryGroupsWithoutGroupFile(t *testing.T) {
	fakeTools(t, false, func(logPath string) map[string]string {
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
	withPasswd(t, rootLine+"\n")
	restore := groupPath
	groupPath = "/nonexistent/syver-test/group"
	t.Cleanup(func() { groupPath = restore })

	groups, err := newUser(context.Background(), nssUser).Groups()
	if err != nil {
		t.Fatalf("Groups() for a directory account with no group file: %v", err)
	}
	if want := []string{"syvernssgrp"}; !reflect.DeepEqual(groups, want) {
		t.Errorf("Groups() = %q, want %q", groups, want)
	}

	if _, err := newUser(context.Background(), "root").Groups(); err == nil {
		t.Error("Groups() for a local account with no group file returned no error")
	}
}
