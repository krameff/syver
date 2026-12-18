package matchers

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// F-A1: ParseVersionConstraint never panics, keeps its limits, and what it
// accepts writes out (String) to a constraint that parses to the same thing.
func FuzzParseVersionConstraint(f *testing.F) {
	for _, s := range []string{
		">= 8.5.0", ">=8.5.0", ">1 <2", "<1 || >=2", "<1||>=2", "= 1.0", "== 1:1.0-1", "!= 1.0",
		"8.5.0", "=> 1", "~> 1", "^1.2", "~1.2", "1.2.x", ">= ", "||", ">=1 ||", `>= 1"`, ">= 1%{x}", ">= 1 2",
		"\t>= 1\t", ">= 1 | < 2", strings.Repeat(">= 1 ", 17),
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		c, err := ParseVersionConstraint(s)
		if err != nil {
			return
		}
		if len(s) > maxConstraintBytes {
			t.Fatalf("accepted %d bytes", len(s))
		}
		n := 0
		for _, alt := range c.Alternatives {
			if len(alt) == 0 {
				t.Fatalf("%q: an empty alternative", s)
			}
			for _, cmp := range alt {
				n++
				if len(cmp.Version) > maxConstraintVersion || !constraintVersionShape.MatchString(cmp.Version) {
					t.Fatalf("%q: accepted version %q", s, cmp.Version)
				}
				if !slices.Contains(versionOperators, cmp.Op) {
					t.Fatalf("%q: operator %q", s, cmp.Op)
				}
			}
		}
		if n == 0 || n > maxConstraintComparisons {
			t.Fatalf("%q: %d comparisons", s, n)
		}
		if len(c.String()) > maxConstraintBytes {
			// The canonical form adds spaces, so a compact constraint near
			// the limit can write out longer than the limit allows.
			return
		}
		again, err := ParseVersionConstraint(c.String())
		if err != nil {
			t.Fatalf("%q -> %q does not parse: %v", s, c.String(), err)
		}
		if !reflect.DeepEqual(c, again) {
			t.Fatalf("%q -> %q parses as %+v, not %+v", s, c.String(), again, c)
		}
	})
}
