package matchers

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/krameff/syver/internal/vercmporacle"
	"github.com/krameff/syver/system"
)

// T-A1: what the constraint language accepts and refuses.
//
// REVERT-PROOF: letting a comparison without an operator parse as "=" makes
// the "bare version" rows parse instead of failing.
func TestParseVersionConstraint(t *testing.T) {
	t.Parallel()
	accept := []struct {
		in   string
		want string // canonical String()
	}{
		{">= 8.5.0", ">= 8.5.0"},
		{">=8.5.0", ">= 8.5.0"},
		{">1 <2", "> 1 < 2"},
		{"<1 || >=2", "< 1 || >= 2"},
		{"<1||>=2", "< 1 || >= 2"},
		{"= 1.0", "= 1.0"},
		{"== 1:1.0-1", "== 1:1.0-1"},
		{"!= 1.0", "!= 1.0"},
		{"\t>= 1.0\t<\t2 ", ">= 1.0 < 2"},
		{">= 1:3.0.7-27.el9 < 1:3.1", ">= 1:3.0.7-27.el9 < 1:3.1"},
		{"<= 1.0~rc1 || = 1.0^git1", "<= 1.0~rc1 || = 1.0^git1"},
		{strings.Repeat(">= 1 ", 16), strings.TrimSpace(strings.Repeat(">= 1 ", 16))},
	}
	for _, tt := range accept {
		c, err := ParseVersionConstraint(tt.in)
		if err != nil {
			t.Errorf("ParseVersionConstraint(%q) = %v", tt.in, err)
			continue
		}
		if c.String() != tt.want {
			t.Errorf("ParseVersionConstraint(%q).String() = %q, want %q", tt.in, c.String(), tt.want)
		}
	}

	reject := []struct {
		in, wantErr string
	}{
		{"8.5.0", `"8.5.0" has no operator; use "=" for an exact version`},
		{">= 1 2", `at column 6: "2" has no operator`},
		{"=> 1", `"=>" is not an operator`},
		{"~> 1", `"~>" is not an operator`},
		{"^1.2", `"^" is not an operator`},
		{"~1.2", `"~" is not an operator`},
		{"1.2.x", `"1.2.x" has no operator`},
		{">= ", `">=" has no version after it`},
		{">=", `">=" has no version after it`},
		{"||", "an alternative is empty"},
		{">=1 ||", "an alternative is empty"},
		{"|| >=1", "an alternative is empty"},
		{">=1 || || <2", "an alternative is empty"},
		{"", "has no comparisons"},
		{"   ", "has no comparisons"},
		{strings.Repeat(">= 1 ", 17), "more than 16 comparisons"},
		{">= 1" + strings.Repeat(" ", 1021), "is 1025 bytes; the limit is 1024"},
		{">= " + strings.Repeat("1", 257), "a version is 257 bytes; the limit is 256"},
		{`>= 1"`, `"1\"" is not a version`},
		{">= 1%{x}", `"1%{x}" is not a version`},
		{">= -1", `"-1" is not a version`},
		{">1<2", `"1<2" is not a version`},
		{">= 1 | < 2", `"|" has no operator`},
		{"!1", `"!" is not an operator`},
	}
	for _, tt := range reject {
		c, err := ParseVersionConstraint(tt.in)
		if err == nil {
			t.Errorf("ParseVersionConstraint(%q) = %q; want an error", tt.in, c)
			continue
		}
		if !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("ParseVersionConstraint(%q) error = %q; want it to contain %q", tt.in, err, tt.wantErr)
		}
	}
	// The limits are inclusive: exactly 1024 bytes and a 256-byte version parse.
	if _, err := ParseVersionConstraint(">= " + strings.Repeat("1", 256) + strings.Repeat(" ", 1024-259)); err != nil {
		t.Errorf("a 1024-byte constraint with a 256-byte version: %v", err)
	}
}

// intOrdering orders versions written as integers. ValidateOperand refuses
// anything else, and Compare fails on the version "bad".
type intOrdering struct{ calls int }

func (o *intOrdering) Manager() string { return "ints" }
func (o *intOrdering) ValidateOperand(v string) error {
	if _, err := strconv.Atoi(v); err != nil {
		return fmt.Errorf("%q is not an int", v)
	}
	return nil
}
func (o *intOrdering) Compare(installed, operand string) (int, error) {
	o.calls++
	a, err := strconv.Atoi(installed)
	if err != nil {
		return 0, fmt.Errorf("cannot order %q", installed)
	}
	b, _ := strconv.Atoi(operand)
	switch {
	case a < b:
		return -1, nil
	case a > b:
		return 1, nil
	}
	return 0, nil
}

// oracleOrdering is the real epoch and release rules (system.ConstraintOrdering)
// over the captured answers of one manager's own tool.
func oracleOrdering(t *testing.T, manager, pkg string) VersionOrdering {
	t.Helper()
	s, err := vercmporacle.Load(manager)
	if err != nil {
		t.Fatal(err)
	}
	return system.NewConstraintOrdering(context.Background(), s, pkg)
}

// T-A2: every installed version must satisfy the constraint; spaces are AND,
// "||" is OR; errors are errors; the epoch and release rules apply.
//
// REVERT-PROOF: changing Match from all-of to any-of passes the "one of two
// fails" row; dropping the epoch rule from splitForConstraint makes the
// ">= 3.6.0" epoch row pass (rpm orders 1:3.5.9 above 3.6.0).
func TestVersionConstraintCheck(t *testing.T) {
	t.Parallel()
	type row struct {
		name       string
		constraint string
		ord        func(t *testing.T) VersionOrdering
		actual     any
		want       bool
		wantErr    string
	}
	ints := func(*testing.T) VersionOrdering { return &intOrdering{} }
	rows := []row{
		{"AND holds", ">= 2 < 4", ints, "3", true, ""},
		{"AND fails on one side", ">= 2 < 4", ints, "4", false, ""},
		{"OR, first holds", "< 2 || >= 4", ints, "1", true, ""},
		{"OR, second holds", "< 2 || >= 4", ints, "5", true, ""},
		{"OR, neither", "< 2 || >= 4", ints, "3", false, ""},
		{"!=", "!= 3", ints, "3", false, ""},
		{"== and =", "== 3 = 3", ints, "3", true, ""},
		{"all of a list", ">= 3", ints, []string{"3", "4"}, true, ""},
		{"one of two fails", ">= 3", ints, []string{"2", "4"}, false, ""},
		{"[]any list", ">= 3", ints, []any{"3", "4"}, true, ""},
		{"empty list", ">= 3", ints, []string{}, false, "no installed versions"},
		{"not a version list", ">= 3", ints, []any{3}, false, "expected an installed version"},
		{"a compare error is the result", ">= 3", ints, []string{"4", "bad"}, false, `cannot order "bad"`},
		{"an error in another alternative is still an error", ">= 3 || >= 2", ints, "bad", false, `cannot order "bad"`},
		{"invalid operand", ">= x", ints, "3", false, `"x" is not an int`},
		{"syntax error", "3", ints, "3", false, "has no operator"},

		// Epoch rule (rpm, captured rpm answers).
		{"epoch: operand without one is an error naming both", ">= 3.6.0", rpmOrd("openssl-libs"), []string{"1:3.5.9-1.el9_9"}, false,
			`openssl-libs is installed as 1:3.5.9-1.el9_9 (epoch 1); write the epoch in the constraint, e.g. ">= 1:3.6.0"`},
		{"epoch: operand with one compares", ">= 1:3.6.0", rpmOrd("openssl-libs"), []string{"1:3.5.9-1.el9_9"}, false, ""},
		{"epoch: operand epoch against epoch-0 installed compares", "> 1:1.0", rpmOrd("x"), "2.0", false, ""},
		{"epoch: operand epoch 0 is an epoch", ">= 0:5.1", rpmOrd("bash"), "5.1.8-9.el9", true, ""},

		// Release rule, per manager.
		{"release: apk = 8.5.0 on 8.5.0-r3", "= 8.5.0", apkOrd, "8.5.0-r3", true, ""},
		{"release: dpkg > 5.2.37 on 5.2.37-2", "> 5.2.37", dpkgOrd, "5.2.37-2", false, ""},
		{"release: rpm <= 5.1.8 on 5.1.8-9.el9", "<= 5.1.8", rpmOrd("bash"), "5.1.8-9.el9", true, ""},
		{"release: pacman = 5.3.20 on 5.3.20-1", "= 5.3.20", pacmanOrd, "5.3.20-1", true, ""},
		{"release: written release compares the full version", ">= 8.5.0-2", dpkgOrd, "8.5.0-1", false, ""},
		{"apk #920: 8.5.0-r0 is at least 8.5.0", ">= 8.5.0", apkOrd, []string{"8.5.0-r0"}, true, ""},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			m := BeVersionConstraint(r.constraint, r.ord(t))
			got, err := m.Match(r.actual)
			if r.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), r.wantErr) {
					t.Fatalf("Match(%v) = %v, %v; want an error containing %q", r.actual, got, err, r.wantErr)
				}
				if got {
					t.Error("an error matched")
				}
				return
			}
			if err != nil || got != r.want {
				t.Fatalf("Match(%v) = %v, %v; want %v", r.actual, got, err, r.want)
			}
		})
	}
}

func rpmOrd(pkg string) func(*testing.T) VersionOrdering {
	return func(t *testing.T) VersionOrdering { return oracleOrdering(t, "rpm", pkg) }
}
func apkOrd(t *testing.T) VersionOrdering    { return oracleOrdering(t, "apk", "curl") }
func dpkgOrd(t *testing.T) VersionOrdering   { return oracleOrdering(t, "dpkg", "bash") }
func pacmanOrd(t *testing.T) VersionOrdering { return oracleOrdering(t, "pacman", "bash") }

// An invalid constraint never reaches the ordering: operands are validated,
// and the syntax checked, when the matcher is built.
func TestVersionConstraintValidatesBeforeComparing(t *testing.T) {
	t.Parallel()
	for _, c := range []string{">= x", "8.5.0", ">= 1 || ~1"} {
		o := &intOrdering{}
		m := BeVersionConstraint(c, o)
		if _, err := m.Match("1"); err == nil {
			t.Errorf("%q matched without an error", c)
		}
		if o.calls != 0 {
			t.Errorf("%q: the ordering ran %d times", c, o.calls)
		}
	}
}

// The results a check reports: the failing message names the manager, the
// expected value is the constraint as written, a trace prints the matcher as
// "version-constraint: <constraint>", and JSON shows it as written.
func TestVersionConstraintResults(t *testing.T) {
	t.Parallel()
	m := BeVersionConstraint(">= 8.5.0", &intOrdering{})
	fr := m.FailureResult([]string{"8.4.0"})
	if fr.Message != "to satisfy version constraint (ordered by ints)" || fr.Expected != ">= 8.5.0" {
		t.Errorf("FailureResult = %+v", fr)
	}
	nr := m.NegatedFailureResult([]string{"8.6.0"})
	if nr.Message != "not to satisfy version constraint (ordered by ints)" || nr.Expected != ">= 8.5.0" {
		t.Errorf("NegatedFailureResult = %+v", nr)
	}
	if got := fmt.Sprintf("%+v", m); got != "version-constraint: >= 8.5.0" {
		t.Errorf("%%+v = %q", got)
	}
	// json.Marshal re-escapes '>' whatever MarshalJSON wrote, so compare
	// the decoded value.
	b, err := json.Marshal(m)
	var back map[string]string
	if err != nil || json.Unmarshal(b, &back) != nil || back["version-constraint"] != ">= 8.5.0" || len(back) != 1 {
		t.Errorf("MarshalJSON = %s, %v", b, err)
	}
}

// system.EpochError is what lets the matcher put the operator into the
// epoch message.
var _ operatorError = (*system.EpochError)(nil)
