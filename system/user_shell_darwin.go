//go:build darwin

package system

import (
	"fmt"
)

// darwinIDPath is the id(1) whose -P prints an account as getpwnam(3) returns
// it. The path is absolute so the answer does not depend on whose PATH runs
// Syver: GNU id (Homebrew coreutils with gnubin on PATH) has no -P. A var only
// so a test can point it at a fake.
var darwinIDPath = "/usr/bin/id"

// Shell is the account's login shell as getpwnam(3) returns it.
//
// macOS does not keep accounts in /etc/passwd: getpwnam asks Directory
// Services, and the file is a seed from the OS install that chsh does not
// update, so reading it first could return a stale shell, and most accounts are
// not in it at all. os/user (which on macOS calls libc even without cgo) finds
// the account but has no shell field, so the shell comes from `/usr/bin/id -P
// <name>`, which prints getpwnam's entry in master.passwd form. That output
// carries the password field, so it is never written into an error: see
// parseIDPasswd.
//
// The helper deadline bounds the id call only. The os/user lookup before it
// runs inside libc and waits as long as Directory Services does.
func (u *DefUser) Shell() (string, error) {
	usr, err := u.entry()
	if err != nil {
		if userLookupFoundNothing(err) {
			return "", fmt.Errorf("unknown user %s", u.username)
		}
		return "", err
	}
	// The resolved name, never the spec key, so a key os/user matched in
	// another case is asked for the way os/user found it.
	name := usr.Username
	if optionLike(name) {
		return "", fmt.Errorf("unknown user %s", u.username)
	}
	what := darwinIDPath + " -P " + name
	cmd, ctxErr := runHelperCommand(u.ctx, darwinIDPath, "-P", name)
	if ctxErr != nil {
		return "", fmt.Errorf("%s: %w", what, ctxErr)
	}
	if cmd.Err != nil {
		return "", helperFailed(cmd, what)
	}
	shell, err := parseIDPasswd(cmd.Stdout.String(), name)
	if err != nil {
		return "", unusableOutput(cmd, what, err.Error())
	}
	return shell, nil
}
