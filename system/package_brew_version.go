package system

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// brewVersion is the one shape of Homebrew version Syver orders: digits and
// dots, then an optional _<revision>. Homebrew's own ordering has more rules
// for letters, "p" patch levels and pre-releases, and they change between
// Homebrew releases; for these versions it reduces to comparing each part as
// a number, which they do not touch.
var brewVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*(_[0-9]+)?$`)

// brewRevision is the _<revision> a Homebrew keg name ends with when the
// formula was rebuilt without a new upstream version.
var brewRevision = regexp.MustCompile(`_[0-9]+$`)

// UnorderableVersionError is a version a constraint needs ordered that is
// not in a shape Syver can order, such as Homebrew's 10.2p1 or latest. The
// version still works as an exact version under versions:.
type UnorderableVersionError struct {
	// Package, when set, is the package the version is installed for.
	Package string
	Version string
}

func (e *UnorderableVersionError) Error() string {
	if e.Package == "" {
		return fmt.Sprintf("%q is a version Syver cannot order; use an exact version", e.Version)
	}
	return fmt.Sprintf("%s is installed as %s, which Syver cannot order; use an exact version", e.Package, e.Version)
}

// compareBrewVersions orders two Homebrew versions of the brewVersion shape:
// each dot-separated part as a number of any length, a missing trailing part
// counting as zero (1.0 is the same as 1.0.0, as Homebrew has it), then the
// revision, a missing one counting as zero. Any other shape is an
// *UnorderableVersionError naming it.
func compareBrewVersions(a, b string) (int, error) {
	pa, ra, err := splitBrewVersion(a)
	if err != nil {
		return 0, err
	}
	pb, rb, err := splitBrewVersion(b)
	if err != nil {
		return 0, err
	}
	for i := range max(len(pa), len(pb)) {
		var x, y string
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		// compareDigitStrings drops leading zeros, so "" is 0 and there is no
		// integer to overflow however long the part.
		if c := compareDigitStrings(x, y); c != 0 {
			return c, nil
		}
	}
	return compareDigitStrings(ra, rb), nil
}

// splitBrewVersion returns v's dot-separated parts and its revision ("" for
// none), or an *UnorderableVersionError when v is not of the brewVersion
// shape.
func splitBrewVersion(v string) ([]string, string, error) {
	if !brewVersion.MatchString(v) {
		return nil, "", &UnorderableVersionError{Version: v}
	}
	version, revision, _ := strings.Cut(v, "_")
	return strings.Split(version, "."), revision, nil
}

// sortBrewVersions sorts keg names for display: the versions Syver can order
// first, oldest to newest, then the rest by text, so the order is the same
// on every run.
func sortBrewVersions(versions []string) {
	slices.SortFunc(versions, func(a, b string) int {
		okA, okB := brewVersion.MatchString(a), brewVersion.MatchString(b)
		switch {
		case okA && okB:
			if c, _ := compareBrewVersions(a, b); c != 0 {
				return c
			}
		case okA:
			return -1
		case okB:
			return 1
		}
		// Two versions that order the same, such as 1.0 and 1.0.0, or two
		// Syver cannot order: by text.
		return strings.Compare(a, b)
	})
}

// brewScheme is the PackageVersionScheme of Homebrew. It runs nothing: the
// ordering is compareBrewVersions, so it needs no tool, no memo and no
// context.
type brewScheme struct{}

func (brewScheme) Manager() string { return "brew" }

func (brewScheme) ValidateOperand(v string) error { return ValidateVersionOperand("brew", v) }

// Compare orders a and b with compareBrewVersions. Even byte-equal versions
// must be of the shape it orders: "latest" against "latest" is an error, not
// equal, because a cask that reports latest has no version to check.
func (brewScheme) Compare(_ context.Context, a, b string) (int, error) {
	return compareBrewVersions(a, b)
}
