package system

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// PackageVersionScheme validates and orders versions the way one package
// manager does.
type PackageVersionScheme interface {
	Manager() string
	// ValidateOperand reports whether v is a version a user may write for
	// this manager. Pure; runs on every OS. Not applied to installed versions.
	ValidateOperand(v string) error
	// Compare returns -1, 0 or 1 under the manager's own ordering.
	Compare(ctx context.Context, a, b string) (int, error)
}

// ErrNoPackageManager is returned by System.PackageVersionScheme when no
// package manager was detected or given with --package.
var ErrNoPackageManager = errors.New("no package manager detected on this host to order versions; pass --package")

// errPackageVersionSchemeNotConfigured is returned by a System built without
// a NewPackageVersionScheme function, such as a struct literal in a test.
var errPackageVersionSchemeNotConfigured = errors.New("package version ordering is not configured on this system")

// schemeMemoLimit caps how many comparisons one toolScheme remembers. A
// System lives for one validate attempt, one serve sweep or one add, so the
// memo is never evicted; past the cap, answers are simply not stored.
const schemeMemoLimit = 4096

// toolScheme is the PackageVersionScheme of rpm, dpkg, apk and pacman: the
// operand grammar below, and the host's own tool for ordering. One System
// holds one, so the tool is looked up once and a pair is compared once per
// System however many checks ask. It is safe for concurrent use.
type toolScheme struct {
	manager string
	tool    func() (string, error)

	mu   sync.Mutex
	memo map[[2]string]int
}

func newToolScheme(manager string) *toolScheme {
	return &toolScheme{
		manager: manager,
		tool: sync.OnceValues(func() (string, error) {
			return resolveTool(toolDirs(), comparerTool(manager))
		}),
		memo: make(map[[2]string]int),
	}
}

func (s *toolScheme) Manager() string { return s.manager }

func (s *toolScheme) ValidateOperand(v string) error { return ValidateVersionOperand(s.manager, v) }

// Compare orders a and b with the manager's tool. Byte-equal versions are
// equal under every package manager and run nothing. Every other version must
// match versionArgShape before any tool runs, installed or not: it is the
// only check installed versions get, and it is what keeps a version from
// being read as a flag or leaving rpm's Lua string.
func (s *toolScheme) Compare(ctx context.Context, a, b string) (int, error) {
	if a == b {
		return 0, nil
	}
	for _, v := range []string{a, b} {
		if !versionArgShape.MatchString(v) {
			return 0, fmt.Errorf("%s: %q is not a version", s.manager, v)
		}
	}
	if n, ok := s.recall(a, b); ok {
		return n, nil
	}
	tool, err := s.tool()
	if err != nil {
		return 0, fmt.Errorf("%s: %w", s.manager, err)
	}
	n, err := s.compareWithTool(ctx, tool, a, b)
	if err != nil {
		return 0, err
	}
	s.remember(a, b, n)
	return n, nil
}

// recall returns a remembered answer for a against b, in either order. The
// lock is never held while a tool runs: two checks asking for the same new
// pair at once may both run it, which costs a few milliseconds and gives the
// same answer.
func (s *toolScheme) recall(a, b string) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n, ok := s.memo[[2]string{a, b}]; ok {
		return n, true
	}
	if n, ok := s.memo[[2]string{b, a}]; ok {
		return -n, true
	}
	return 0, false
}

func (s *toolScheme) remember(a, b string, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.memo) < schemeMemoLimit {
		s.memo[[2]string{a, b}] = n
	}
}

// Operand grammars. Each is applied after versionArgShape, which already
// limits a version to ASCII letters, digits and ._+~^:- and makes it start
// with a letter or digit.
var (
	// rpm: [E:]V[-R], E digits, V and R non-empty without '-' or ':'.
	rpmOperand = regexp.MustCompile(`^([0-9]+:)?[^:-]+(-[^:-]+)?$`)
	// pacman: [E:]pkgver[-pkgrel], pkgver without '-' or ':', pkgrel digits
	// with an optional .digits.
	pacmanOperand = regexp.MustCompile(`^([0-9]+:)?[^:-]+(-[0-9]+(\.[0-9]+)?)?$`)
	// apk: digits and dots, an optional lowercase letter, any number of
	// suffixes each with optional digits, an optional ~<lowercase hex> commit
	// (apk-tools 3), an optional -r<digits>. No epochs.
	apkOperand = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*[a-z]?(_(alpha|beta|pre|rc|cvs|svn|git|hg|p)[0-9]*)*(~[0-9a-f]+)?(-r[0-9]+)?$`)
	// apkRelease is the release apk versions end with.
	apkRelease = regexp.MustCompile(`-r[0-9]+$`)
	// dpkg's character classes; the structure is checked in dpkgOperand.
	debUpstreamChars = regexp.MustCompile(`^[0-9][A-Za-z0-9.+~:-]*$`)
	debRevisionChars = regexp.MustCompile(`^[A-Za-z0-9+.~]+$`)
)

// debMaxEpoch is the largest epoch dpkg accepts (INT_MAX).
const debMaxEpoch = "2147483647"

// ValidateVersionOperand reports whether v is a version a user may write in a
// constraint for manager. It never runs a tool. Installed versions are not
// checked with it: they came from the package manager, and a grammar stricter
// than the host's own tool would turn every check on that host into an error.
func ValidateVersionOperand(manager, v string) error {
	// Homebrew's shape is narrower than versionArgShape, and nothing runs a
	// tool for it, so its own reason is the one worth reporting.
	if manager == "brew" {
		if !brewVersion.MatchString(v) {
			return fmt.Errorf("%q is not a valid brew version: Syver orders Homebrew versions made of digits and dots with an optional _<revision>, such as 3.0.7 or 3.0.7_1", v)
		}
		return nil
	}
	if !versionArgShape.MatchString(v) {
		return fmt.Errorf("%q is not a version", v)
	}
	var reason string
	switch manager {
	case "rpm":
		if !rpmOperand.MatchString(v) {
			reason = "an rpm version is [epoch:]version[-release], the epoch digits, and neither version nor release may contain '-' or ':'"
		}
	case "pacman":
		if !pacmanOperand.MatchString(v) {
			reason = "a pacman version is [epoch:]pkgver[-pkgrel], the epoch digits, pkgver without '-' or ':', and pkgrel digits with an optional .digits"
		}
	case "apk":
		if !apkOperand.MatchString(v) {
			reason = "an apk version is digits and dots, an optional letter, optional suffixes such as _rc1 or _p2, an optional ~<commit>, then an optional -r<digits>"
		}
	case "dpkg":
		reason = dpkgOperand(v)
	default:
		return fmt.Errorf("no version grammar for package manager %q", manager)
	}
	if reason != "" {
		return fmt.Errorf("%q is not a valid %s version: %s", v, manager, reason)
	}
	return nil
}

// dpkgOperand checks v against deb-version(7) and returns why it is not one,
// or "" if it is. The epoch is everything before the first ':', the revision
// everything after the last '-'.
func dpkgOperand(v string) string {
	rest := v
	if i := strings.IndexByte(v, ':'); i >= 0 {
		epoch := v[:i]
		if epoch == "" || strings.Trim(epoch, "0123456789") != "" {
			return "the epoch, before the first ':', must be digits"
		}
		if compareDigitStrings(epoch, debMaxEpoch) > 0 {
			return "the epoch is larger than dpkg allows"
		}
		rest = v[i+1:]
	}
	upstream := rest
	if j := strings.LastIndexByte(rest, '-'); j >= 0 {
		upstream = rest[:j]
		if !debRevisionChars.MatchString(rest[j+1:]) {
			return "the revision, after the last '-', must be letters, digits, '+', '.' or '~'"
		}
	}
	if !debUpstreamChars.MatchString(upstream) {
		return "the upstream version must start with a digit and hold only letters, digits and . + ~ (and '-' only when a revision follows)"
	}
	return ""
}

// EpochError is a constraint version written without an epoch, compared with
// an installed version that has a non-zero one. Every package manager orders
// any epoch above every version without one, so a check such as ">= 3.6.0"
// would pass on 1:3.5.9; the constraint must name the epoch instead.
type EpochError struct {
	Package   string
	Installed string
	Epoch     string
	Operand   string
	// Operator, when set, is the comparison the operand came with, so the
	// message can show the constraint to write.
	Operator string
}

func (e *EpochError) Error() string {
	example := e.Epoch + ":" + e.Operand
	if e.Operator != "" {
		example = e.Operator + " " + example
	}
	return fmt.Sprintf("%s is installed as %s (epoch %s); write the epoch in the constraint, e.g. %q",
		e.Package, e.Installed, e.Epoch, example)
}

// WithOperator returns a copy of e naming op as the comparison.
func (e *EpochError) WithOperator(op string) error {
	c := *e
	c.Operator = op
	return &c
}

// splitForConstraint prepares an installed version and a constraint operand
// for one comparison under manager's rules:
//
//   - Epochs (rpm, dpkg, pacman): an operand without an epoch against an
//     installed version with a non-zero epoch is an *EpochError. Nothing is
//     reordered.
//   - Releases (every manager): an operand without a release is compared
//     with the installed version's upstream part only, so "8.5.0" means any
//     build of 8.5.0. rpm and pacman drop what follows the last '-', dpkg
//     the revision after the last '-' (a native version has none), apk a
//     trailing -r<digits>, brew a trailing _<revision>.
//
// It is pure and splits leniently: an installed version is never refused
// here, whatever its shape.
func splitForConstraint(manager, installed, operand string) (string, string, error) {
	switch manager {
	case "rpm", "dpkg", "pacman":
		iEpoch, iRest := splitEpoch(installed)
		oEpoch, oRest := splitEpoch(operand)
		if oEpoch == "" && compareDigitStrings(iEpoch, "") != 0 {
			return "", "", &EpochError{Installed: installed, Epoch: iEpoch, Operand: operand}
		}
		if !strings.Contains(oRest, "-") {
			if j := strings.LastIndexByte(iRest, '-'); j >= 0 {
				installed = installed[:len(installed)-len(iRest)+j]
			}
		}
	case "apk":
		if !apkRelease.MatchString(operand) {
			installed = apkRelease.ReplaceAllString(installed, "")
		}
	case "brew":
		if !brewRevision.MatchString(operand) {
			installed = brewRevision.ReplaceAllString(installed, "")
		}
	}
	return installed, operand, nil
}

// splitEpoch returns the epoch of v (its leading digits when a ':' follows
// them, "" when it has none) and the rest of v after the ':'.
func splitEpoch(v string) (epoch, rest string) {
	i := 0
	for i < len(v) && v[i] >= '0' && v[i] <= '9' {
		i++
	}
	if i > 0 && i < len(v) && v[i] == ':' {
		return v[:i], v[i+1:]
	}
	return "", v
}

// ConstraintOrdering orders installed versions of one package against the
// operands of a version-constraint, applying splitForConstraint's epoch and
// release rules first. Its Compare runs under the context it was built with,
// the context of the Validate call that bound the constraint.
type ConstraintOrdering struct {
	ctx     context.Context
	scheme  PackageVersionScheme
	pkgName string
}

// NewConstraintOrdering binds scheme to ctx for the package named pkgName,
// which error messages name.
func NewConstraintOrdering(ctx context.Context, scheme PackageVersionScheme, pkgName string) *ConstraintOrdering {
	return &ConstraintOrdering{ctx: ctx, scheme: scheme, pkgName: pkgName}
}

// Manager names the package manager whose ordering this is.
func (o *ConstraintOrdering) Manager() string { return o.scheme.Manager() }

// ValidateOperand checks a constraint operand against the manager's grammar.
func (o *ConstraintOrdering) ValidateOperand(v string) error { return o.scheme.ValidateOperand(v) }

// Compare orders an installed version against a constraint operand: -1, 0 or
// 1 as installed is older than, the same as or newer than operand.
func (o *ConstraintOrdering) Compare(installed, operand string) (int, error) {
	inst, op, err := splitForConstraint(o.scheme.Manager(), installed, operand)
	if err != nil {
		var ee *EpochError
		if errors.As(err, &ee) {
			named := *ee
			named.Package = o.pkgName
			return 0, &named
		}
		return 0, err
	}
	n, err := o.scheme.Compare(o.ctx, inst, op)
	var ue *UnorderableVersionError
	if err != nil && errors.As(err, &ue) && ue.Version == inst {
		// The operand passed the grammar, so this is the installed version:
		// name it as installed, before any release was taken off it.
		return 0, &UnorderableVersionError{Package: o.pkgName, Version: installed}
	}
	return n, err
}
