//go:build !windows

package system

import (
	"fmt"
	"strings"

	"github.com/krameff/syver/util"
)

// Helpers shared by the account lookups that run a subprocess: getent and id
// on Linux and the BSDs (user_directory_nss.go), and /usr/bin/id -P on macOS
// (user_shell_darwin.go).

// optionLike reports whether name would reach a helper as an option rather
// than an operand, or is empty. Such a name is never passed to getent or id.
func optionLike(name string) bool {
	return name == "" || strings.HasPrefix(name, "-")
}

// unusableOutput is the error for a helper that exited 0 with output syver
// cannot use. It says why, and adds what the helper printed on stderr.
func unusableOutput(cmd *util.Command, what, why string) error {
	if msg := strings.TrimSpace(cmd.Stderr.String()); msg != "" {
		return fmt.Errorf("%s: %s: %s", what, why, msg)
	}
	return fmt.Errorf("%s: %s", what, why)
}

// helperFailed names the helper that failed and adds what it printed on stderr.
func helperFailed(cmd *util.Command, what string) error {
	if msg := strings.TrimSpace(cmd.Stderr.String()); msg != "" {
		return fmt.Errorf("%s: %w: %s", what, cmd.Err, msg)
	}
	return fmt.Errorf("%s: %w", what, cmd.Err)
}
