//go:build darwin

package system

import (
	"context"
	"os/exec"
	"os/user"
	"sort"
	"strings"
	"testing"
)

// dsOut runs a Directory Services tool and returns its output.
func dsOut(t *testing.T, name string, arg ...string) string {
	t.Helper()
	out, err := exec.Command(name, arg...).Output()
	if err != nil {
		t.Fatalf("%s %s: %v", name, strings.Join(arg, " "), err)
	}
	return string(out)
}

// directMembership is the set Directory Services itself records for name on
// the local node: the group whose PrimaryGroupID is the account's, plus every
// group whose GroupMembership lists the account. It is read with dscl and
// shares no code with getgrouplist.
func directMembership(t *testing.T, name string) []string {
	t.Helper()
	pgid := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(dsOut(t, "/usr/bin/dscl", ".", "-read", "/Users/"+name, "PrimaryGroupID")), "PrimaryGroupID:"))
	set := map[string]bool{}
	for _, line := range strings.Split(dsOut(t, "/usr/bin/dscl", ".", "-list", "/Groups", "PrimaryGroupID"), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == pgid {
			set[f[0]] = true
		}
	}
	for _, line := range strings.Split(dsOut(t, "/usr/bin/dscl", ".", "-list", "/Groups", "GroupMembership"), "\n") {
		f := strings.Fields(line)
		for _, m := range f[min(1, len(f)):] {
			if m == name {
				set[f[0]] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for g := range set {
		out = append(out, g)
	}
	sort.Strings(out)
	return out
}

// isMember asks dsmemberutil, the membership API macOS uses for access
// decisions, whether name is in group.
func isMember(t *testing.T, name, group string) bool {
	t.Helper()
	out := strings.TrimSpace(dsOut(t, "/usr/bin/dsmemberutil", "checkmembership", "-U", name, "-G", group))
	switch out {
	case "user is a member of the group":
		return true
	case "user is not a member of the group":
		return false
	}
	t.Fatalf("dsmemberutil checkmembership -U %s -G %s printed %q", name, group, out)
	return false
}

// Groups on macOS is every group the account is in. Three oracles that do not
// go through getgrouplist: the direct Directory Services set is a subset of
// it; dsmemberutil confirms every group in it; and for the current user it
// confirms a group left out (wheel for a normal user) really is one the
// account is not in. Then the agreement check: it equals `id -Gn`'s set
// (id uses the same getgrouplist, so that alone proves little).
//
// REVERT-PROOF: restore the darwin stub (directoryGroups answers ok == false,
// so /etc/group is read): the direct set is not a subset for the current user
// (on the Intel Mac admin, _lpadmin and the _appserver groups are held only in
// Directory Services), and the id -Gn agreement fails on any Mac (everyone is
// missing).
func TestDarwinGroupsAgainstDirectoryServices(t *testing.T) {
	cur, err := user.Current()
	if err != nil {
		t.Fatalf("user.Current: %v", err)
	}
	for _, name := range []string{cur.Username, "root", "_www"} {
		t.Run(name, func(t *testing.T) {
			got, err := darwinUser(context.Background(), name).Groups()
			if err != nil {
				t.Fatalf("Groups() error: %v", err)
			}
			in := map[string]bool{}
			for _, g := range got {
				in[g] = true
			}
			for _, g := range directMembership(t, name) {
				if !in[g] {
					t.Errorf("Groups() = %q lacks %q, which Directory Services lists for %s", got, g, name)
				}
			}
			for _, g := range got {
				if !isMember(t, name, g) {
					t.Errorf("Groups() lists %q, but dsmemberutil says %s is not a member", g, name)
				}
			}
			if name == cur.Username {
				outside := "wheel"
				if in[outside] {
					outside = ""
					for _, line := range strings.Split(dsOut(t, "/usr/bin/dscl", ".", "-list", "/Groups"), "\n") {
						if g := strings.TrimSpace(line); g != "" && !in[g] {
							outside = g
							break
						}
					}
				}
				if outside != "" && isMember(t, name, outside) {
					t.Errorf("Groups() leaves out %q, but dsmemberutil says %s is a member", outside, name)
				}
			}
			idSet := strings.Fields(dsOut(t, "/usr/bin/id", "-Gn", name))
			sort.Strings(idSet)
			idSet = compactStrings(idSet)
			if strings.Join(got, " ") != strings.Join(idSet, " ") {
				t.Errorf("Groups() = %q; id -Gn %s = %q", got, name, idSet)
			}
		})
	}
}

func compactStrings(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// Groups on macOS never reads /etc/group, so it answers when that file
// cannot be opened.
//
// REVERT-PROOF: open the group file before the directoryGroups check, as
// 0.24.0 did, and Groups fails with the open error.
func TestDarwinGroupsDoNotReadEtcGroup(t *testing.T) {
	restore := groupPath
	groupPath = "/nonexistent/syver-test/group"
	t.Cleanup(func() { groupPath = restore })

	cur, err := user.Current()
	if err != nil {
		t.Fatalf("user.Current: %v", err)
	}
	got, err := darwinUser(context.Background(), cur.Username).Groups()
	if err != nil {
		t.Fatalf("Groups() error with no group file: %v", err)
	}
	if len(got) == 0 {
		t.Errorf("Groups() = %q; want the account's groups", got)
	}
}
