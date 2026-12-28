//go:build windows

package system

import (
	"context"
	"errors"
	"os"
	"os/user"
	"testing"
)

// wellKnownName is the local name of a well-known SID. Windows localises these
// names (Everyone is "Tout le monde" on a French host), so tests never write
// them out.
func wellKnownName(t *testing.T, sid string) string {
	t.Helper()
	name, _, err := lookupSIDAccount(sid)
	if err != nil {
		t.Fatalf("lookup %s: %v", sid, err)
	}
	return name
}

// A name that exists as the other kind of account reads as absent, not as an
// error: `user: Administrators: {exists: false}` passes, as does `group:
// Administrator: {exists: false}`. os/user refuses those names with an error
// that wraps nothing, which used to fail the check.
func TestOtherKindOfAccountIsAbsent(t *testing.T) {
	cur, err := user.Current()
	if err != nil {
		t.Fatalf("user.Current: %v", err)
	}
	_, bare := splitAccountName(cur.Username)
	host, err := os.Hostname()
	if err != nil {
		t.Fatalf("os.Hostname: %v", err)
	}

	asUser := map[string]string{
		"BUILTIN\\Administrators (alias)":  wellKnownName(t, "S-1-5-32-544"),
		"Everyone (well-known group)":      wellKnownName(t, "S-1-1-0"),
		"Authenticated Users (well-known)": wellKnownName(t, "S-1-5-11"),
		"the computer's name (domain)":     host,
	}
	for what, name := range asUser {
		u := &DefUser{ctx: context.Background(), username: name}
		exists, err := u.Exists()
		if exists || err != nil {
			t.Errorf("user %q, %s: Exists() = %v, %v; want false, nil", name, what, exists, err)
		}
		// Every other attribute reports the same thing as for a name that
		// does not resolve at all.
		if _, err := u.UID(); !userLookupFoundNothing(err) {
			t.Errorf("user %q, %s: UID() error = %v; want UnknownUserError", name, what, err)
		}
	}

	asGroup := map[string]string{
		"the running account, qualified": cur.Username,
		"the running account, bare":      bare,
		"the computer's name (domain)":   host,
	}
	for what, name := range asGroup {
		g := &DefGroup{ctx: context.Background(), groupname: name}
		exists, err := g.Exists()
		if exists || err != nil {
			t.Errorf("group %q, %s: Exists() = %v, %v; want false, nil", name, what, exists, err)
		}
		var unknown user.UnknownGroupError
		if _, err := g.GID(); !errors.As(err, &unknown) {
			t.Errorf("group %q, %s: GID() error = %v; want UnknownGroupError", name, what, err)
		}
	}
}

// The same names under their own kind still exist, including the two
// overlaps os/user allows: LocalSystem is a well-known group that is a user,
// and every well-known group is a group.
func TestRightKindOfAccountStillExists(t *testing.T) {
	cur, err := user.Current()
	if err != nil {
		t.Fatalf("user.Current: %v", err)
	}
	_, bare := splitAccountName(cur.Username)

	for _, name := range []string{cur.Username, bare, wellKnownName(t, sidLocalSystem)} {
		u := &DefUser{ctx: context.Background(), username: name}
		if exists, err := u.Exists(); !exists || err != nil {
			t.Errorf("user %q: Exists() = %v, %v; want true, nil", name, exists, err)
		}
	}
	for _, sid := range []string{"S-1-5-32-544", "S-1-1-0", "S-1-5-11", sidLocalSystem} {
		name := wellKnownName(t, sid)
		g := &DefGroup{ctx: context.Background(), groupname: name}
		if exists, err := g.Exists(); !exists || err != nil {
			t.Errorf("group %q (%s): Exists() = %v, %v; want true, nil", name, sid, exists, err)
		}
	}
}

// lookupAccountSID must agree with os/user on what a name resolves to, or
// isOtherKindOfAccount would judge a different account from the one os/user
// refused.
func TestLookupAccountSIDMatchesOSUser(t *testing.T) {
	cur, err := user.Current()
	if err != nil {
		t.Fatalf("user.Current: %v", err)
	}
	sid, sidType, err := lookupAccountSID(cur.Username)
	if err != nil {
		t.Fatalf("lookupAccountSID(%q): %v", cur.Username, err)
	}
	if sid != cur.Uid || !isUserSIDType(sid, sidType) {
		t.Errorf("lookupAccountSID(%q) = %s, type %d; want %s, a user type", cur.Username, sid, sidType, cur.Uid)
	}

	admins := wellKnownName(t, "S-1-5-32-544")
	g, err := user.LookupGroup(admins)
	if err != nil {
		t.Fatalf("user.LookupGroup(%q): %v", admins, err)
	}
	sid, sidType, err = lookupAccountSID(admins)
	if err != nil {
		t.Fatalf("lookupAccountSID(%q): %v", admins, err)
	}
	if sid != g.Gid || sidType != sidTypeAlias {
		t.Errorf("lookupAccountSID(%q) = %s, type %d; want %s, type %d", admins, sid, sidType, g.Gid, sidTypeAlias)
	}
}
