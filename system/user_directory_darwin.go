//go:build darwin

package system

// macOS keeps reading shell and groups from /etc/passwd and /etc/group, as it
// always has. Directory Services accounts there are a separate, open item.

func (u *DefUser) directoryShell() (string, bool, error) { return "", false, nil }

func (u *DefUser) directoryGroups() ([]string, bool, error) { return nil, false, nil }
