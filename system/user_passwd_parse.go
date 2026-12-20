package system

import (
	"fmt"
	"strings"
)

// Pure parsing for the macOS account lookups (user_shell_darwin.go,
// user_directory_darwin.go). Untagged, so every platform runs their tests.

// idPasswdFields is the number of fields in a master.passwd line, the form
// `id -P` prints: name:password:uid:gid:class:change:expire:gecos:home:shell.
const idPasswdFields = 10

// parseIDPasswd returns the shell from `id -P name` output: exactly one line
// of exactly ten ':'-separated fields, whose first field is name (ignoring
// case, as the directory does).
//
// The line holds the password field ("********" or "*"), so no error here
// quotes the output or any field but the first.
func parseIDPasswd(out, name string) (string, error) {
	out = strings.TrimSuffix(out, "\n")
	out = strings.TrimSuffix(out, "\r")
	if out == "" {
		return "", fmt.Errorf("unexpected output: no entry")
	}
	if n := strings.Count(out, "\n") + 1; n != 1 {
		return "", fmt.Errorf("unexpected output: %d lines, want 1", n)
	}
	f := strings.Split(out, ":")
	if len(f) != idPasswdFields {
		return "", fmt.Errorf("unexpected output: %d fields, want %d", len(f), idPasswdFields)
	}
	if !strings.EqualFold(f[0], name) {
		return "", fmt.Errorf("answered for %q, not %q", f[0], name)
	}
	return f[idPasswdFields-1], nil
}
