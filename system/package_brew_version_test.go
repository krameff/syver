package system

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// T-B6: Homebrew versions of digits and dots with an optional _revision are
// ordered part by part as numbers, a missing part counting as zero, then by
// revision; every other shape is an error naming the version. The expected
// answers follow Homebrew's own rules for this shape, read in its source
// (Homebrew 4.6.9, Library/Homebrew at commit 1c959c22, 2025-09-03):
// Version#<=> compares numeric tokens as integers and treats a missing token
// as zero, and PkgVersion#<=> compares the _<revision> (an integer, absent
// is 0) after the version. They were not produced by running brew.
//
// REVERT-PROOF: comparing parts as text makes 1.10 older than 1.9; dropping
// the zero padding makes 1.0 older than 1.0.0; ignoring the revision makes
// 3.0.7_1 the same as 3.0.7.
func TestBrewNumericOrdering(t *testing.T) {
	t.Parallel()
	forty := strings.Repeat("9", 40)
	tests := []struct {
		a, b string
		want int
	}{
		{"1.0", "1.0.0", 0},
		{"1.0.0", "1.0", 0},
		{"1", "1.0.0.0", 0},
		{"1.10", "1.9", 1},
		{"1.9", "1.10", -1},
		{"3.0.7_1", "3.0.7", 1},
		{"3.0.7", "3.0.7_0", 0},
		{"3.0.7_10", "3.0.7_9", 1},
		{"3.0.8", "3.0.7_9", 1},
		{"1.0.1", "1.0", 1},
		{"01.2", "1.2", 0},
		{"8.5.0", "8.10.0", -1},
		{forty, forty + "0", -1},
		{"1." + forty, "1." + forty, 0},
		{"1." + forty + "1", "1." + forty, 1},
		{"2024.11.01", "2024.9.30", 1},
	}
	for _, tt := range tests {
		got, err := compareBrewVersions(tt.a, tt.b)
		if err != nil || got != tt.want {
			t.Errorf("compareBrewVersions(%q, %q) = %d, %v; want %d", tt.a, tt.b, got, err, tt.want)
		}
		if back, _ := compareBrewVersions(tt.b, tt.a); back != -tt.want {
			t.Errorf("compareBrewVersions(%q, %q) = %d, not the reverse of %d", tt.b, tt.a, back, tt.want)
		}
	}
	for _, v := range []string{"10.2p1", "HEAD-abc123", "latest", "1.2.3,456", "v1.2", "1.2-rc1", "1..2", ".1", "1.", "1_2_3", "_1", "1.2a", "", "1.0_", "1.0 "} {
		_, err := compareBrewVersions(v, "1.0")
		var ue *UnorderableVersionError
		if !errors.As(err, &ue) || ue.Version != v {
			t.Errorf("compareBrewVersions(%q, 1.0) = %v, want an UnorderableVersionError naming it", v, err)
		}
		if _, err := compareBrewVersions("1.0", v); !errors.As(err, &ue) || ue.Version != v {
			t.Errorf("compareBrewVersions(1.0, %q) = %v, want an UnorderableVersionError naming it", v, err)
		}
	}
	if _, err := (brewScheme{}).Compare(context.Background(), "latest", "latest"); err == nil {
		t.Error("latest against latest ordered; there is no version to order")
	}
}

// Keg names are shown oldest to newest, with versions Syver cannot order
// after the rest.
func TestSortBrewVersions(t *testing.T) {
	t.Parallel()
	got := []string{"HEAD-1a2b", "3.10.0", "10.2p1", "3.9.1_1", "3.9.1", "3.9.1.0"}
	sortBrewVersions(got)
	want := []string{"3.9.1", "3.9.1.0", "3.9.1_1", "3.10.0", "10.2p1", "HEAD-1a2b"}
	if !slices.Equal(got, want) {
		t.Errorf("sortBrewVersions = %q, want %q", got, want)
	}
}

// The brew operand grammar is the ordering's shape; the release rule takes
// a revision off the installed version when the operand has none; and an
// installed version that cannot be ordered is named with its package.
//
// REVERT-PROOF: dropping the "brew" case of splitForConstraint makes
// "= 3.0.7" fail on 3.0.7_1.
func TestBrewConstraintRules(t *testing.T) {
	t.Parallel()
	for v, ok := range map[string]bool{
		"3.0.7": true, "3.0.7_1": true, "1": true, "2024.11.01": true,
		"10.2p1": false, "HEAD-abc": false, "latest": false, "1.2.3,456": false, "v1.2": false, "1:1.0": false, "1.0-1": false,
	} {
		err := ValidateVersionOperand("brew", v)
		if (err == nil) != ok {
			t.Errorf("ValidateVersionOperand(brew, %q) = %v, want ok=%v", v, err, ok)
		}
		if err != nil && !strings.Contains(err.Error(), "digits and dots with an optional _<revision>") {
			t.Errorf("ValidateVersionOperand(brew, %q) = %v, want the shape named", v, err)
		}
	}

	for _, tt := range []struct{ installed, operand, want string }{
		{"3.0.7_1", "3.0.7", "3.0.7"},
		{"3.0.7_1", "3.0.7_2", "3.0.7_1"},
		{"3.0.7", "3.0.7", "3.0.7"},
		{"10.2p1_1", "10.2", "10.2p1"},
	} {
		inst, op, err := splitForConstraint("brew", tt.installed, tt.operand)
		if err != nil || inst != tt.want || op != tt.operand {
			t.Errorf("splitForConstraint(brew, %q, %q) = %q, %q, %v; want %q", tt.installed, tt.operand, inst, op, err, tt.want)
		}
	}

	ord := NewConstraintOrdering(context.Background(), brewScheme{}, "libfoo")
	cases := []struct {
		installed, operand string
		want               int
	}{
		{"3.0.7_1", "3.0.7", 0},
		{"3.0.7_1", "3.0.7_1", 0},
		{"3.0.7_1", "3.0.7_2", -1},
		{"3.0.10", "3.0.9", 1},
	}
	for _, c := range cases {
		if got, err := ord.Compare(c.installed, c.operand); err != nil || got != c.want {
			t.Errorf("Compare(%q, %q) = %d, %v; want %d", c.installed, c.operand, got, err, c.want)
		}
	}
	_, err := NewConstraintOrdering(context.Background(), brewScheme{}, "openssh").Compare("10.2p1_1", "10.0")
	if want := "openssh is installed as 10.2p1_1, which Syver cannot order; use an exact version"; err == nil || err.Error() != want {
		t.Errorf("unorderable installed version: %v, want %q", err, want)
	}
	if ord.Manager() != "brew" {
		t.Errorf("Manager() = %q", ord.Manager())
	}
}

// F-B1: never panics; reflexive and antisymmetric on every version it orders.
func FuzzCompareBrewNumeric(f *testing.F) {
	for _, s := range [][2]string{
		{"1.0", "1.0.0"}, {"1.10", "1.9"}, {"3.0.7_1", "3.0.7"}, {"10.2p1", "10.2"},
		{"latest", "1"}, {strings.Repeat("9", 40), "1"}, {"0.0.0_0", "0"}, {"", "_"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		ab, errA := compareBrewVersions(a, b)
		ba, errB := compareBrewVersions(b, a)
		if (errA == nil) != (errB == nil) {
			t.Fatalf("(%q, %q) errors one way only: %v / %v", a, b, errA, errB)
		}
		if errA != nil {
			return
		}
		if ab != -ba || ab < -1 || ab > 1 {
			t.Fatalf("compare(%q, %q) = %d but compare(%q, %q) = %d", a, b, ab, b, a, ba)
		}
		if n, err := compareBrewVersions(a, a); err != nil || n != 0 {
			t.Fatalf("compare(%q, %q) = %d, %v", a, a, n, err)
		}
	})
}
