//go:build linux || freebsd || netbsd || openbsd || dragonfly || solaris

package system

// The login shell on Linux and the BSDs comes from the passwd file, then from
// the directory (user_directory_nss.go). macOS does not read /etc/passwd for
// it: see user_shell_darwin.go.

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
//
// It reads the file the way glibc and Go's own os/user reader do, so `shell`
// agrees with `uid` and `home` for the same account: surrounding white space
// is trimmed, and blank lines and '#' comments are skipped. A line is looked at
// only when its first field is name; any other line, including a malformed one
// or a NIS "+user", "-user" or "+@netgroup" line, is skipped unread, so it
// cannot make every other account's shell unknowable. Only name's own line is
// checked: anything but 7 fields there is an error naming the account.
func passwdShell(path, name string) (shell string, found bool, err error) {
	passwd, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer passwd.Close()

	lines := bufio.NewReader(passwd)

	for {
		raw, _, err := lines.ReadLine()
		if err != nil {
			break
		}

		line := strings.TrimSpace(string(raw))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if first, _, _ := strings.Cut(line, ":"); first != name {
			continue
		}

		fs := strings.Split(line, ":")
		if len(fs) != 7 {
			return "", false, fmt.Errorf("%w for %s", errInvalidPasswdEntry, name)
		}
		return fs[6], true, nil
	}

	return "", false, nil
}
