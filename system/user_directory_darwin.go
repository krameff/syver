//go:build darwin

package system

import (
	"fmt"
	"os/user"
)

// macOS reads every account attribute through libc: os/user calls getpwnam
// and getgrouplist even without cgo, and those ask Directory Services. So
// /etc/passwd and /etc/group, which list only some accounts and memberships
// there, are never read: Shell comes from `id -P` (user_shell_darwin.go), and
// Groups from directoryGroups below.

// directoryGroups is every group the account is in, as getgrouplist(3) reports
// it and as `id -Gn` prints it: Directory Services memberships such as admin,
// and the groups macOS adds itself, such as everyone and localaccounts. It
// always answers for an account that exists, so Groups never reads /etc/group
// on macOS. A failed lookup fails the attribute; it never falls back to a
// shorter list.
//
// Like the os/user lookup behind every other user attribute, getgrouplist runs
// inside libc and waits as long as Directory Services does.
func (u *DefUser) directoryGroups() ([]string, bool, error) {
	usr, err := u.entry()
	if err != nil {
		if userLookupFoundNothing(err) {
			return nil, false, fmt.Errorf("unknown user %s", u.username)
		}
		return nil, false, err
	}
	ids, err := usr.GroupIds()
	if err != nil {
		return nil, false, fmt.Errorf("groups for %s: %w", u.username, err)
	}
	groups, err := nameGroupIDs(ids, func(gid string) (string, error) {
		g, err := user.LookupGroupId(gid)
		if err != nil {
			return "", err
		}
		return g.Name, nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("groups for %s: %w", u.username, err)
	}
	return groups, true, nil
}
