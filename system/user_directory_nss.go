//go:build linux || freebsd || netbsd || openbsd || dragonfly || solaris

package system

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/krameff/syver/util"
)

// Directory accounts (LDAP, SSSD, extrausers, nss-systemd) on Linux and the
// BSDs.
//
// Release binaries are built with CGO_ENABLED=0, and there Go's os/user reads
// only /etc/passwd and /etc/group: an account that exists only in a directory
// reads as unknown. getent asks the host's own name service switch, which is
// what every other tool on the host sees.
//
// getent is asked only after os/user has said "unknown" (see DefUser.entry),
// the same order getUserForUid uses, so a local account takes exactly the path
// it always did and costs no subprocess. darwin is not here: its os/user calls
// libc even without cgo, so it already sees Directory Services accounts.
//
// getent's exit status: 0 found, 2 not found. glibc and musl both also exit 2
// when the directory cannot be reached, so "absent" and "directory down" read
// the same; that is no worse than before, when every directory account read
// as absent. Any other status, or a lookup that hit helperCommandTimeout or was
// cancelled, is an error rather than an answer.

// getentMissingOnce makes "getent is not installed" a single DEBUG line per
// run rather than one per check. A pointer so tests can reset it.
var getentMissingOnce = new(sync.Once)

func logGetentMissing() {
	getentMissingOnce.Do(func() {
		log.Printf("[DEBUG] getent is not on PATH: user and group checks see only the accounts in /etc/passwd and /etc/group")
	})
}

// directoryPasswd returns the 7 fields of name's passwd entry from getent, or
// nil when getent has no such account or is not installed.
func directoryPasswd(ctx context.Context, name string) ([]string, error) {
	return getentEntry(ctx, "passwd", name, 7)
}

// directoryGroup returns the 4 fields of name's group entry from getent, or
// nil when getent has no such group or is not installed.
func directoryGroup(ctx context.Context, name string) ([]string, error) {
	return getentEntry(ctx, "group", name, 4)
}

// getentEntry runs `getent <db> <name>` and returns the entry whose first
// field is name.
//
// The name must match, not just the exit status: `getent passwd 0` answers
// with root's entry on glibc and musl, because a numeric key is also tried as
// a uid, and `user: "0"` is not root. The match ignores case, because SSSD
// with case_sensitive = false answers for a name in any case and returns the
// stored spelling.
//
// Exit 0 is not enough on its own either. glibc's getent exits with the
// lookup's status even when it could not PRINT the entry it found (putpwent
// and putgrent refuse a ':' or newline in a name, home, shell or member): it
// writes "Error writing ... entry" to stderr and nothing to stdout. So exit 0
// reads as "absent" only for a key getent also reads as a number (numericKey),
// answered with well-formed entries for other names and nothing on stderr.
// Every other exit 0 without a usable entry is an error: no output, a line
// that is not an entry, or, for a key that is not a number, an entry under
// another name (a directory that qualifies names, alice@example.com for
// alice). The error says what came back.
//
// A name starting with '-' would be read as an option, and musl's getent does
// not accept "--" to end them. No account name starts with '-', so it is
// absent and nothing runs. Likewise the empty name.
func getentEntry(ctx context.Context, db, name string, fields int) ([]string, error) {
	if optionLike(name) {
		return nil, nil
	}
	what := "getent " + db + " " + name
	cmd, ctxErr := runHelperCommand(ctx, "getent", db, name)
	if ctxErr != nil {
		return nil, fmt.Errorf("%s: %w", what, ctxErr)
	}
	if errors.Is(cmd.Err, exec.ErrNotFound) {
		logGetentMissing()
		return nil, nil
	}
	if cmd.Err != nil {
		if exitCode(cmd.Err) == 2 {
			return nil, nil
		}
		return nil, helperFailed(cmd, what)
	}
	numeric := numericKey(name)
	otherEntry := false
	for _, line := range strings.Split(cmd.Stdout.String(), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		f := strings.Split(line, ":")
		if strings.EqualFold(f[0], name) {
			if len(f) != fields {
				return nil, unusableOutput(cmd, what, fmt.Sprintf("its entry has %d fields, want %d", len(f), fields))
			}
			return f, nil
		}
		if len(f) != fields {
			return nil, unusableOutput(cmd, what, "it printed a line that is not an entry")
		}
		if !numeric {
			// Another spelling of the name, such as SSSD's
			// default_domain_suffix answering alice@example.com for alice.
			return nil, unusableOutput(cmd, what, fmt.Sprintf("it answered for %q, not %q", f[0], name))
		}
		otherEntry = true
	}
	if otherEntry && strings.TrimSpace(cmd.Stderr.String()) == "" {
		// Answered for a different key: the numeric-key case.
		return nil, nil
	}
	return nil, unusableOutput(cmd, what, "it exited 0 without an entry for "+strconv.Quote(name))
}

// numericKey reports whether getent would also read key as a uid or gid:
// glibc's getent passes a key to strtoul (base 10) and uses the number when
// the key is not empty, strtoul does not fail with EINVAL, and the whole key
// was consumed. strtoul skips leading ASCII white space and takes one '+' or
// '-' before the digits.
func numericKey(key string) bool {
	k := strings.TrimLeft(key, " \t\n\v\f\r")
	if k != "" && (k[0] == '+' || k[0] == '-') {
		k = k[1:]
	}
	if k == "" {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	return true
}

// optionLike reports whether name would reach a helper as an option rather
// than an operand, or is empty. Such a name is never passed to getent or id.
func optionLike(name string) bool {
	return name == "" || strings.HasPrefix(name, "-")
}

// directoryShell is Shell's answer for an account /etc/passwd does not list:
// the directory entry's shell. ok is false when there is none, which Shell
// reports as today's "unknown user".
//
// Two cases reach here with an account that exists. In a release build
// os/user found it through getent, and the entry is already in hand. In a cgo
// build os/user found it through libc, and this asks getent once.
func (u *DefUser) directoryShell() (shell string, ok bool, err error) {
	if _, err := u.entry(); err != nil {
		if userLookupFoundNothing(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if u.viaDB {
		return u.shell, true, nil
	}
	f, err := directoryPasswd(u.ctx, u.username)
	if err != nil || f == nil {
		return "", false, err
	}
	return f[6], true, nil
}

// directoryGroups is Groups' answer for an account /etc/passwd does not list:
// its gids from `id -G`, named by one `getent group <gid>...`. ok is false
// when the account is in /etc/passwd, its name would read as an option (see
// optionLike), or id or getent is not installed, and Groups then reads
// /etc/group as it always has. Any other failure of id or getent is an error,
// never a quiet fallback.
//
// A local account keeps today's /etc/group answer, so its directory group
// memberships are still not seen; that is the price of leaving local results
// unchanged. A gid getent group has no group for (exit 2) is left out, as
// /etc/group's reading does.
func (u *DefUser) directoryGroups() (groups []string, ok bool, err error) {
	if optionLike(u.username) {
		return nil, false, nil
	}
	if _, found, err := passwdShell(passwdPath, u.username); err != nil || found {
		return nil, false, nil
	}

	what := "id -G " + u.username
	cmd, ctxErr := runHelperCommand(u.ctx, "id", "-G", u.username)
	if ctxErr != nil {
		return nil, false, fmt.Errorf("%s: %w", what, ctxErr)
	}
	if errors.Is(cmd.Err, exec.ErrNotFound) {
		return nil, false, nil
	}
	if cmd.Err != nil {
		return nil, false, helperFailed(cmd, what)
	}
	var gids []string
	seen := map[string]bool{}
	for _, g := range strings.Fields(cmd.Stdout.String()) {
		if _, err := strconv.ParseUint(g, 10, 32); err != nil {
			return nil, false, fmt.Errorf("%s: unexpected output %q", what, cmd.Stdout.String())
		}
		if !seen[g] {
			seen[g] = true
			gids = append(gids, g)
		}
	}
	if len(gids) == 0 {
		return []string{}, true, nil
	}

	what = "getent group " + strings.Join(gids, " ")
	cmd, ctxErr = runHelperCommand(u.ctx, "getent", append([]string{"group"}, gids...)...)
	if ctxErr != nil {
		return nil, false, fmt.Errorf("%s: %w", what, ctxErr)
	}
	if errors.Is(cmd.Err, exec.ErrNotFound) {
		logGetentMissing()
		return nil, false, nil
	}
	// Exit 2 means at least one gid has no group, which is not an error.
	if cmd.Err != nil && exitCode(cmd.Err) != 2 {
		return nil, false, helperFailed(cmd, what)
	}
	names := map[string]bool{}
	named := map[string]bool{}
	for _, line := range strings.Split(cmd.Stdout.String(), "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), ":")
		if len(f) == 4 && seen[f[2]] && f[0] != "" {
			names[f[0]] = true
			named[f[2]] = true
		}
	}
	// Anything on stderr, whatever the exit status, is a group getent found
	// and could not print (see getentEntry): exit 2 only says that SOME gid
	// has no group, so it cannot vouch for the others. And exit 0 says every
	// gid has a group, so one left unnamed is the same failure. Leaving either
	// out would shorten the list.
	if strings.TrimSpace(cmd.Stderr.String()) != "" || (cmd.Err == nil && len(named) != len(gids)) {
		return nil, false, unusableOutput(cmd, what, fmt.Sprintf("it named %d of %d gids", len(named), len(gids)))
	}
	groups = make([]string, 0, len(names))
	for n := range names {
		groups = append(groups, n)
	}
	sort.Strings(groups)
	return groups, true, nil
}

// exitCode is the helper's exit status, or -1 when it did not exit normally.
func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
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
