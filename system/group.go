package system

import (
	"context"
	"errors"
	"os/user"
	"strconv"
	"sync"

	"github.com/krameff/syver/util"
)

type Group interface {
	Groupname() string
	Exists() (bool, error)
	GID() (int, error)
}

type DefGroup struct {
	ctx       context.Context
	groupname string

	// Looked up once per resource, as DefUser is.
	once sync.Once
	grp  *user.Group
	err  error
}

func NewDefGroup(ctx context.Context, groupname string, system *System, config util.Config) Group {
	return &DefGroup{ctx: ctx, groupname: groupname}
}

func (u *DefGroup) Groupname() string {
	return u.groupname
}

// entry returns the group as os/user reports it or, where os/user does not
// know it, as the host's directory lookup does. See DefUser.entry.
func (u *DefGroup) entry() (*user.Group, error) {
	u.once.Do(func() {
		u.grp, u.err = lookupGroupAccount(u.groupname)
		var unknown user.UnknownGroupError
		if u.err == nil || !errors.As(u.err, &unknown) {
			return
		}
		f, err := directoryGroup(u.ctx, u.groupname)
		switch {
		case err != nil:
			u.err = err
		case f != nil:
			u.grp = &user.Group{Name: f[0], Gid: f[2]}
			u.err = nil
		}
	})
	return u.grp, u.err
}

// Exists distinguishes "the lookup ran and genuinely found no such group"
// (groupLookupFoundNothing -- false, nil, unchanged) from every other
// failure (false, err), for the same reason as DefUser.Exists. See FEAT-010
// SW-9 / Trap 1.
func (u *DefGroup) Exists() (bool, error) {
	_, err := u.entry()
	if err == nil {
		return true, nil
	}
	if groupLookupFoundNothing(err) {
		return false, nil
	}
	return false, err
}

// groupLookupFoundNothing is userLookupFoundNothing's counterpart for
// user.UnknownGroupError. Kept as a pure function for the same testability
// reason.
func groupLookupFoundNothing(err error) bool {
	var unknown user.UnknownGroupError
	if errors.As(err, &unknown) {
		return true
	}
	// Windows does not wrap a non-resolving account name into
	// user.UnknownGroupError -- see user_lookup_windows.go.
	return lookupAbsenceIsPlatformSpecific(err)
}

func (u *DefGroup) GID() (int, error) {
	group, err := u.entry()
	if err != nil {
		return 0, err
	}

	gid, err := strconv.Atoi(group.Gid)
	if err != nil {
		return 0, err
	}

	return gid, nil
}
