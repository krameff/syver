package system

import (
	"context"
	"errors"
	"os/user"
	"strconv"
	"sync"

	"github.com/krameff/syver/util"
)

type User interface {
	Username() string
	Exists() (bool, error)
	UID() (int, error)
	GID() (int, error)
	Groups() ([]string, error)
	Home() (string, error)
	Shell() (string, error)
}

type DefUser struct {
	ctx      context.Context
	username string

	// The account is looked up once per resource, on first use, rather than
	// once per attribute (FEAT-028 item 7). A lookup that reaches getent is a
	// subprocess, and against a slow directory a slow one.
	once  sync.Once
	usr   *user.User
	err   error
	viaDB bool   // usr came from the directory (getent), not os/user
	shell string // the directory entry's shell, when viaDB
}

func NewDefUser(ctx context.Context, username string, system *System, config util.Config) User {
	return &DefUser{ctx: ctx, username: username}
}

func (u *DefUser) Username() string {
	return u.username
}

// entry returns the account as os/user reports it, or, where os/user does
// not know it, as the host's directory lookup does (see directoryPasswd). The
// error is what the lookup returned, so an absent account still gives
// os/user's UnknownUserError, as does, on Windows, a name that belongs to a
// group (see lookupUserAccount).
func (u *DefUser) entry() (*user.User, error) {
	u.once.Do(func() {
		u.usr, u.err = lookupUserAccount(u.username)
		var unknown user.UnknownUserError
		if u.err == nil || !errors.As(u.err, &unknown) {
			return
		}
		// os/user does not know the account. On Linux and the BSDs a
		// release binary's os/user reads only /etc/passwd, so ask the host's
		// own lookup, which also sees LDAP, SSSD, extrausers and nss-systemd.
		// Local accounts never get here, so they cost no subprocess and
		// their results are unchanged.
		f, err := directoryPasswd(u.ctx, u.username)
		switch {
		case err != nil:
			u.err = err
		case f != nil:
			u.usr = &user.User{Username: f[0], Uid: f[2], Gid: f[3], Name: f[4], HomeDir: f[5]}
			u.err = nil
			u.viaDB = true
			u.shell = f[6]
		}
	})
	return u.usr, u.err
}

// Exists distinguishes "the lookup ran and genuinely found no such user"
// (userLookupFoundNothing -- false, nil, unchanged) from every other failure
// (false, err). The distinction matters most on a domain-joined host with
// an unreachable domain controller: previously EVERY error, including a
// transport failure that learned nothing, was folded into "does not exist".
// See FEAT-010 SW-9 / Trap 1. A directory lookup that could not answer is
// such an error.
func (u *DefUser) Exists() (bool, error) {
	_, err := u.entry()
	if err == nil {
		return true, nil
	}
	if userLookupFoundNothing(err) {
		return false, nil
	}
	return false, err
}

// userLookupFoundNothing reports whether err is user.UnknownUserError --
// the one error os/user's own doc comment guarantees means "the user was
// looked up and does not exist", as opposed to a lookup that could not
// complete at all. Split out as a pure function so it is unit-testable
// against a synthetic error, without needing an actual unreachable domain
// controller to provoke the "could not run" case from user.Lookup itself.
func userLookupFoundNothing(err error) bool {
	var unknown user.UnknownUserError
	if errors.As(err, &unknown) {
		return true
	}
	// Windows does not wrap a non-resolving account name into
	// user.UnknownUserError -- see user_lookup_windows.go.
	return lookupAbsenceIsPlatformSpecific(err)
}

func (u *DefUser) UID() (int, error) {
	user, err := u.entry()
	if err != nil {
		return 0, err
	}

	uid, err := strconv.Atoi(user.Uid)
	if err != nil {
		return 0, err
	}

	return uid, nil
}

func (u *DefUser) GID() (int, error) {
	user, err := u.entry()
	if err != nil {
		return 0, err
	}

	gid, err := strconv.Atoi(user.Gid)
	if err != nil {
		return 0, err
	}

	return gid, nil
}

func (u *DefUser) Home() (string, error) {
	user, err := u.entry()
	if err != nil {
		return "", err
	}

	return user.HomeDir, nil
}
