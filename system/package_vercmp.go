package system

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// PackageVersionComparer orders two versions the way the host's package
// manager does.
type PackageVersionComparer interface {
	// Compare returns -1, 0 or 1 as a is older than, equal to or newer than b.
	Compare(a, b string) (int, error)
}

// versionArgShape is every character a version from rpm, dpkg, apk or pacman
// can contain. Anything else is refused before a helper runs, so a version
// can never be read as a flag or break out of the rpm Lua string below.
var versionArgShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+~^:_-]*$`)

// NewPackageVersionComparer returns the comparer for a package manager. Each
// one asks the host's own tool, found only in toolDirList, so ordering
// matches the package manager exactly: dpkg --compare-versions, apk version
// -t, pacman's vercmp, and for rpm, rpm.vercmp through rpm's embedded Lua on
// the epoch-free parts of each version (see rpm below).
func NewPackageVersionComparer(ctx context.Context, manager string) (PackageVersionComparer, error) {
	if !IsSupportedPackageManager(manager) {
		return nil, fmt.Errorf("no version comparison for package manager %q", manager)
	}
	return &toolComparer{ctx: ctx, manager: manager}, nil
}

type toolComparer struct {
	ctx     context.Context
	manager string
}

func (c *toolComparer) Compare(a, b string) (int, error) {
	// Byte-equal versions are equal under every package manager, so the
	// common case of an unchanged package runs no subprocess.
	if a == b {
		return 0, nil
	}
	for _, v := range []string{a, b} {
		if !versionArgShape.MatchString(v) {
			return 0, fmt.Errorf("%s: %q is not a version", c.manager, v)
		}
	}
	tool, err := findTool(comparerTool(c.manager))
	if err != nil {
		return 0, fmt.Errorf("%s: %w", c.manager, err)
	}
	switch c.manager {
	case "rpm":
		return c.rpm(tool, a, b)
	case "dpkg":
		return c.dpkg(tool, a, b)
	case "apk":
		return c.apk(tool, a, b)
	default:
		return c.pacman(tool, a, b)
	}
}

// comparerTool is the program each package manager's comparer runs.
func comparerTool(manager string) string {
	if manager == "pacman" {
		return "vercmp"
	}
	return manager
}

// rpm orders [epoch:]version[-release] the way rpm 4.16 and later order a
// whole EVR, on every rpm. rpm.vercmp in rpm 4.14 (RHEL 8, SUSE 15) compares
// the whole string as one version, so "1:1.0" sorted below "2.0" and
// "1.0-2" above "1.0.1-1". Here the epochs are compared in Go, and rpm is
// asked only to compare a version with a version and a release with a
// release, which every rpm from 4.14 to 6.1 answers alike.
//
// One rpm call with ONE print: two prints in one %{lua:} concatenate their
// output with nothing between, so -1 and 1 would read as "-11".
func (c *toolComparer) rpm(tool, a, b string) (int, error) {
	ea, eb := splitRPMEVR(a), splitRPMEVR(b)
	if n := compareDigitStrings(ea.epoch, eb.epoch); n != 0 {
		return n, nil
	}
	if ea.version == eb.version && ea.release == eb.release {
		return 0, nil
	}
	// security: a and b matched versionArgShape, whose one ASCII character
	// class has no '"', '\', newline or macro character, and the split only
	// cuts them into substrings, so nothing here can leave the Lua string
	// literal (TestVersionArgShapeKeepsLuaStringClosed).
	if ea.release != "" && eb.release != "" {
		res, err := c.rpmEval(tool, 2, fmt.Sprintf(`%%{lua: print(rpm.vercmp("%s", "%s") .. " " .. rpm.vercmp("%s", "%s"))}`,
			ea.version, eb.version, ea.release, eb.release))
		if err != nil {
			return 0, err
		}
		if res[0] != 0 {
			return res[0], nil
		}
		return res[1], nil
	}
	res, err := c.rpmEval(tool, 1, fmt.Sprintf(`%%{lua: print(rpm.vercmp("%s", "%s"))}`, ea.version, eb.version))
	if err != nil {
		return 0, err
	}
	switch {
	case res[0] != 0:
		return res[0], nil
	case ea.release == eb.release: // both empty
		return 0, nil
	case ea.release != "":
		// rpm 4.16 and later: a version with a release is newer than the
		// same version without one ("1.0-1" vs "1.0" is 1).
		return 1, nil
	}
	return -1, nil
}

func (c *toolComparer) rpmEval(tool string, n int, lua string) ([]int, error) {
	cmd, err := runInventoryCommand(c.ctx, tool, "--eval", lua)
	if err != nil {
		return nil, err
	}
	return parseRPMVercmp(cmd.Stdout.String(), n)
}

// rpmEVR is an rpm version split the way rpm itself splits one: the epoch is
// the leading digits when a ':' follows them, the release is what follows the
// last '-', and the version is the rest. No grammar is applied: rpm's own
// output always splits, and a recorded version is compared as rpm would.
type rpmEVR struct {
	epoch, version, release string
	hasEpoch, hasRelease    bool
}

func splitRPMEVR(s string) rpmEVR {
	var e rpmEVR
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	rest := s
	if i < len(s) && s[i] == ':' {
		e.epoch, e.hasEpoch, rest = s[:i], true, s[i+1:]
	}
	if j := strings.LastIndexByte(rest, '-'); j >= 0 {
		e.version, e.release, e.hasRelease = rest[:j], rest[j+1:], true
	} else {
		e.version = rest
	}
	return e
}

// compareDigitStrings orders two strings of ASCII digits by numeric value,
// "" being 0, without converting them: leading zeros are trimmed, then the
// longer is larger, then they compare as strings. No length can overflow.
func compareDigitStrings(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// parseRPMVercmp reads rpm --eval's answer to n rpm.vercmp calls: exactly n
// of -1, 0 and 1 (the only values rpm 4.14 to 6.1 print), one space apart,
// then the one newline rpm --eval adds. Anything else is an error carrying a
// bounded prefix of the output.
func parseRPMVercmp(out string, n int) ([]int, error) {
	bad := func() ([]int, error) {
		return nil, fmt.Errorf("rpm: unexpected comparison output %s", boundedQuote(out))
	}
	body, ok := strings.CutSuffix(out, "\n")
	if !ok {
		return bad()
	}
	fields := strings.Split(body, " ")
	if len(fields) != n {
		return bad()
	}
	res := make([]int, n)
	for i, f := range fields {
		switch f {
		case "-1":
			res[i] = -1
		case "0":
			res[i] = 0
		case "1":
			res[i] = 1
		default:
			return bad()
		}
	}
	return res, nil
}

// boundedQuote quotes at most the first 64 bytes of s, so a tool printing
// something unexpected cannot make the error message arbitrarily long.
func boundedQuote(s string) string {
	const limit = 64
	if len(s) <= limit {
		return fmt.Sprintf("%q", s)
	}
	return fmt.Sprintf("%q... (%d bytes)", s[:limit], len(s))
}

// dpkg answers a relation with its exit status: 0 true, 1 false, anything
// else an error. Equal is what is left when neither lt nor gt holds.
//
// dpkg also answers, with 0 or 1, for a version it calls invalid, and says so
// only with a warning on stderr; for a valid pair it prints nothing. So
// anything on stderr is an error carrying it, not an ordering.
func (c *toolComparer) dpkg(tool, a, b string) (int, error) {
	for _, rel := range []struct {
		op     string
		result int
	}{{"lt", -1}, {"gt", 1}} {
		cmd, err := runHelperCommand(c.ctx, tool, "--compare-versions", a, rel.op, b)
		if err != nil {
			return 0, fmt.Errorf("dpkg: %w", err)
		}
		if cmd.Err != nil {
			var exitErr *exec.ExitError
			if !errors.As(cmd.Err, &exitErr) {
				return 0, fmt.Errorf("dpkg: %w", cmd.Err)
			}
			if cmd.Status != 1 {
				return 0, fmt.Errorf("dpkg --compare-versions exited %d: %s", cmd.Status, strings.TrimSpace(cmd.Stderr.String()))
			}
		}
		if cmd.Stderr.Len() > 0 {
			return 0, fmt.Errorf("dpkg --compare-versions %s %s %s: %s", a, rel.op, b, strings.TrimSpace(cmd.Stderr.String()))
		}
		if cmd.Err == nil {
			return rel.result, nil
		}
	}
	return 0, nil
}

func (c *toolComparer) apk(tool, a, b string) (int, error) {
	cmd, err := runInventoryCommand(c.ctx, tool, "version", "-t", a, b)
	if err != nil {
		return 0, err
	}
	switch strings.TrimSpace(cmd.Stdout.String()) {
	case "<":
		return -1, nil
	case "=":
		return 0, nil
	case ">":
		return 1, nil
	}
	return 0, fmt.Errorf("apk version -t %s %s: unexpected output %q", a, b, strings.TrimSpace(cmd.Stdout.String()))
}

func (c *toolComparer) pacman(tool, a, b string) (int, error) {
	cmd, err := runInventoryCommand(c.ctx, tool, a, b)
	if err != nil {
		return 0, err
	}
	return parseSignedResult("vercmp", cmd.Stdout.String())
}

// parseSignedResult reads an integer and reduces it to its sign. vercmp is
// documented to print a negative, zero or positive number, not only -1/0/1.
func parseSignedResult(tool, out string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, fmt.Errorf("%s: unexpected comparison output %q", tool, strings.TrimSpace(out))
	}
	switch {
	case n < 0:
		return -1, nil
	case n > 0:
		return 1, nil
	}
	return 0, nil
}
