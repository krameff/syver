package system

import (
	"errors"
	"fmt"
	"os/user"
	"sort"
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

// nameGroupIDs names each gid with lookup and returns the names sorted, each
// once. A gid lookup says has no group (user.UnknownGroupIdError) is left out,
// as Linux leaves out a gid `getent group` cannot name. Any other lookup error
// fails the whole list: a shortened list would let an exact `groups:` check
// pass or fail for the wrong reason.
func nameGroupIDs(ids []string, lookup func(gid string) (string, error)) ([]string, error) {
	seenID := map[string]bool{}
	names := map[string]bool{}
	for _, id := range ids {
		if seenID[id] {
			continue
		}
		seenID[id] = true
		name, err := lookup(id)
		var unknown user.UnknownGroupIdError
		if errors.As(err, &unknown) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("naming gid %s: %w", id, err)
		}
		names[name] = true
	}
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out, nil
}
