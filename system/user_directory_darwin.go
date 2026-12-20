//go:build darwin

package system

// macOS reads the login shell from `id -P` (user_shell_darwin.go), never from
// /etc/passwd, which lists only some accounts there. Groups still reads
// /etc/group.

func (u *DefUser) directoryGroups() ([]string, bool, error) { return nil, false, nil }
