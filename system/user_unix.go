//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris
// +build darwin dragonfly freebsd linux netbsd openbsd solaris

package system

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

var errInvalidPasswdEntry = errors.New("invalid entry in /etc/passwd")

// passwdPath is the passwd file Shell reads, and the one Groups checks an
// account against. A var so tests can point it at a fixture.
var passwdPath = "/etc/passwd"

func (u *DefUser) Shell() (string, error) {
	shell, found, err := passwdShell(passwdPath, u.username)
	if err != nil {
		return "", err
	}
	if found {
		return shell, nil
	}
	// Not in the passwd file. On Linux and the BSDs the account may still be
	// a directory one; see directoryShell.
	if shell, ok, err := u.directoryShell(); err != nil {
		return "", err
	} else if ok {
		return shell, nil
	}
	return "", fmt.Errorf("unknown user %s", u.username)
}

// passwdShell returns name's shell from the passwd file at path, and whether
// the file lists name at all.
func passwdShell(path, name string) (shell string, found bool, err error) {
	passwd, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer passwd.Close()

	lines := bufio.NewReader(passwd)

	for {
		line, _, err := lines.ReadLine()
		if err != nil {
			break
		}

		fs := strings.Split(string(line), ":")
		if len(fs) != 7 {
			return "", false, errInvalidPasswdEntry
		}

		if fs[0] == name {
			return fs[6], true, nil
		}
	}

	return "", false, nil
}
