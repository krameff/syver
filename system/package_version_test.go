package system

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// T-A2, the system half: the epoch and release rules, pure, per manager.
//
// REVERT-PROOF: dropping the epoch branch of splitForConstraint fails every
// "epoch rule" row (the installed version comes back unchanged); dropping the
// release stripping fails every "no release" row.
func TestSplitForConstraint(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, manager, installed, operand string
		wantInstalled                     string
		wantEpoch                         string // non-empty: an *EpochError naming this epoch
	}{
		// Release rule: an operand without a release compares upstream only.
		{"rpm: no release in operand", "rpm", "5.1.8-9.el9", "5.1.8", "5.1.8", ""},
		{"rpm: release in operand", "rpm", "5.1.8-9.el9", "5.1.8-10.el9", "5.1.8-9.el9", ""},
		{"rpm: epoch kept, release dropped", "rpm", "1:3.5.9-1.el9_9", "1:3.6.0", "1:3.5.9", ""},
		{"rpm: installed without a release", "rpm", "1.0", "1.0", "1.0", ""},
		{"dpkg: revision dropped", "dpkg", "5.2.37-2+b10", "5.2.37", "5.2.37", ""},
		{"dpkg: revision after the last '-'", "dpkg", "1.0-rc1-2", "1.0", "1.0-rc1", ""},
		{"dpkg: native version unchanged", "dpkg", "2.39.5", "2.39", "2.39.5", ""},
		{"dpkg: revision in operand", "dpkg", "5.2.37-2", "5.2.37-1", "5.2.37-2", ""},
		{"dpkg: colon in upstream after the epoch", "dpkg", "1:2:3-1", "1:2", "1:2:3", ""},
		{"pacman: pkgrel dropped", "pacman", "5.3.20-1", "5.3.20", "5.3.20", ""},
		{"apk: -r dropped", "apk", "8.5.0-r3", "8.5.0", "8.5.0", ""},
		{"apk: -r in operand", "apk", "8.5.0-r3", "8.5.0-r2", "8.5.0-r3", ""},
		{"apk: virtual package version has no -r", "apk", "20241201.120000", "1", "20241201.120000", ""},
		{"apk: a '-' that is not a release stays", "apk", "1.0-x", "1.0", "1.0-x", ""},
		// Epoch rule.
		{"rpm: epoch rule", "rpm", "1:3.5.9-1.el9_9", "3.6.0", "", "1"},
		{"dpkg: epoch rule", "dpkg", "1:2.39.5-0+deb12u1", "2.39.5", "", "1"},
		{"pacman: epoch rule", "pacman", "2:1.0-1", "1.0", "", "2"},
		{"rpm: epoch 0 installed is no epoch", "rpm", "0:1.0-1", "1.0", "0:1.0", ""},
		{"rpm: epoch 00 installed is no epoch", "rpm", "00:1.0", "1.0", "00:1.0", ""},
		{"rpm: operand epoch against epoch-0 package compares", "rpm", "5.1.8-9.el9", "1:5.0", "5.1.8", ""},
		{"rpm: operand epoch 0 against an epoch package compares", "rpm", "2:1.34-13.el9_8", "0:0.1", "2:1.34", ""},
		{"apk has no epochs", "apk", "1:1.0-r0", "1.0", "1:1.0", ""},
		{"brew: revision dropped", "brew", "3.0.7_1", "3.0.7", "3.0.7", ""},
		{"brew: revision in operand", "brew", "3.0.7_1", "3.0.7_2", "3.0.7_1", ""},
		{"brew has no epochs", "brew", "1:1.0", "1.0", "1:1.0", ""},
		{"unknown manager: no rules", "yum", "1.0_1", "1.0", "1.0_1", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			inst, op, err := splitForConstraint(tt.manager, tt.installed, tt.operand)
			if tt.wantEpoch != "" {
				var ee *EpochError
				if !errors.As(err, &ee) || ee.Epoch != tt.wantEpoch || ee.Installed != tt.installed || ee.Operand != tt.operand {
					t.Fatalf("splitForConstraint(%q, %q, %q) = %q, %q, %v; want an EpochError for epoch %s",
						tt.manager, tt.installed, tt.operand, inst, op, err, tt.wantEpoch)
				}
				return
			}
			if err != nil || inst != tt.wantInstalled || op != tt.operand {
				t.Fatalf("splitForConstraint(%q, %q, %q) = %q, %q, %v; want %q, %q",
					tt.manager, tt.installed, tt.operand, inst, op, err, tt.wantInstalled, tt.operand)
			}
		})
	}
}

// The epoch error names the package, the installed version and its epoch,
// and the constraint to write instead.
func TestEpochErrorText(t *testing.T) {
	t.Parallel()
	e := &EpochError{Package: "openssl-libs", Installed: "1:3.5.9-1.el9_9", Epoch: "1", Operand: "3.6.0"}
	want := `openssl-libs is installed as 1:3.5.9-1.el9_9 (epoch 1); write the epoch in the constraint, e.g. "1:3.6.0"`
	if e.Error() != want {
		t.Errorf("Error() = %s\nwant      %s", e.Error(), want)
	}
	withOp := e.WithOperator(">=")
	want = `openssl-libs is installed as 1:3.5.9-1.el9_9 (epoch 1); write the epoch in the constraint, e.g. ">= 1:3.6.0"`
	if withOp.Error() != want {
		t.Errorf("WithOperator(\">=\").Error() = %s\nwant      %s", withOp.Error(), want)
	}
	if e.Operator != "" {
		t.Error("WithOperator changed the original")
	}
}

// recordingScheme answers every comparison with 1 and records what it was
// asked, so the rules ConstraintOrdering applies before ordering are visible.
type recordingScheme struct {
	manager string
	calls   [][2]string
	ctx     context.Context
}

func (s *recordingScheme) Manager() string { return s.manager }
func (s *recordingScheme) ValidateOperand(v string) error {
	return ValidateVersionOperand(s.manager, v)
}
func (s *recordingScheme) Compare(ctx context.Context, a, b string) (int, error) {
	s.calls = append(s.calls, [2]string{a, b})
	s.ctx = ctx
	return 1, nil
}

type ctxKey struct{}

// ConstraintOrdering applies splitForConstraint before ordering, names the
// package in an epoch error, and orders under the context it was bound with.
func TestConstraintOrdering(t *testing.T) {
	t.Parallel()
	scheme := &recordingScheme{manager: "rpm"}
	ctx := context.WithValue(t.Context(), ctxKey{}, "bound")
	o := NewConstraintOrdering(ctx, scheme, "openssl-libs")
	if o.Manager() != "rpm" {
		t.Errorf("Manager() = %q", o.Manager())
	}
	if n, err := o.Compare("1:3.5.9-1.el9_9", "1:3.6.0"); n != 1 || err != nil {
		t.Fatalf("Compare = %d, %v", n, err)
	}
	if scheme.calls[0] != [2]string{"1:3.5.9", "1:3.6.0"} {
		t.Errorf("scheme asked %q; want the release dropped", scheme.calls[0])
	}
	if scheme.ctx.Value(ctxKey{}) != "bound" {
		t.Error("scheme did not get the bound context")
	}
	_, err := o.Compare("1:3.5.9-1.el9_9", "3.6.0")
	var ee *EpochError
	if !errors.As(err, &ee) || ee.Package != "openssl-libs" {
		t.Fatalf("Compare = %v; want an EpochError naming the package", err)
	}
	if len(scheme.calls) != 1 {
		t.Errorf("the scheme ran for an epoch error: %q", scheme.calls)
	}
	if err := o.ValidateOperand("1.0-1-2"); err == nil {
		t.Error("ValidateOperand accepted an rpm version with two '-'")
	}
}

// T-A3's rpm and pacman rows. rpm and pacman accept any string as a
// version, so these are the grammar's own rows: the structure the spec gives
// for each, with versionArgShape applied first.
func TestValidateVersionOperandShapes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		manager, v string
		ok         bool
	}{
		{"rpm", "8.5.0", true},
		{"rpm", "1:3.6.0", true},
		{"rpm", "1:3.0.7-27.el9", true},
		{"rpm", "5.14.0-503.el9", true},
		{"rpm", "1.0~rc1", true},
		{"rpm", "1.0^git1", true},
		{"rpm", "3.2.2-6.el9_5", true},
		{"rpm", "1.0-1-2", false},
		{"rpm", "1:2:3", false},
		{"rpm", "a:1.0", false},
		{"rpm", "1:", false},
		{"rpm", "1.0-", false},
		{"rpm", ":1.0", false},
		{"pacman", "5.3.20-1", true},
		{"pacman", "1:1.0-1", true},
		{"pacman", "1.0-1.1", true},
		{"pacman", "1.0a", true},
		{"pacman", "1.0~rc1", true},
		{"pacman", "8.5.0", true},
		{"pacman", "8.5.0-r0", false},
		{"pacman", "1.0-1.x", false},
		{"pacman", "1.0-1-2", false},
		{"pacman", "x:1.0", false},
		// versionArgShape, every manager.
		{"rpm", `1.0"`, false},
		{"rpm", "1%{x}", false},
		{"dpkg", "-1", false},
		{"apk", "1.0 2", false},
		{"pacman", "", false},
	}
	for _, tt := range tests {
		err := ValidateVersionOperand(tt.manager, tt.v)
		if (err == nil) != tt.ok {
			t.Errorf("ValidateVersionOperand(%q, %q) = %v; want ok=%v", tt.manager, tt.v, err, tt.ok)
		}
		if err != nil && !strings.Contains(err.Error(), fmt.Sprintf("%q", tt.v)) {
			t.Errorf("ValidateVersionOperand(%q, %q): error %q does not name the version", tt.manager, tt.v, err)
		}
	}
	if err := ValidateVersionOperand("yum", "1.0"); err == nil {
		t.Error("an unknown manager validated an operand")
	}
}

// The memo keeps at most schemeMemoLimit answers, and recalls a pair in
// either order.
func TestSchemeMemoBound(t *testing.T) {
	t.Parallel()
	s := newToolScheme("rpm")
	for i := range schemeMemoLimit + 10 {
		s.remember(fmt.Sprint(i), "x", 1)
	}
	if len(s.memo) != schemeMemoLimit {
		t.Errorf("memo holds %d answers, want the limit %d", len(s.memo), schemeMemoLimit)
	}
	if n, ok := s.recall("x", "0"); !ok || n != -1 {
		t.Errorf("recall reversed = %d, %v; want -1, true", n, ok)
	}
	if _, ok := s.recall(fmt.Sprint(schemeMemoLimit+5), "x"); ok {
		t.Error("an answer past the limit was stored")
	}
}
