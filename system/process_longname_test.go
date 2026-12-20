package system

import (
	"errors"
	"testing"
)

// darwinLongName applies Linux's rule: a cut-short kernel name is extended
// only by a candidate that starts with it, and the first readable, non-empty
// candidate decides.
//
// REVERT-PROOF: drop the HasPrefix guard and "candidate without the prefix"
// returns the candidate instead of comm.
func TestDarwinLongName(t *testing.T) {
	fail := func() (string, error) { return "", errors.New("operation not permitted") }
	val := func(s string) func() (string, error) { return func() (string, error) { return s, nil } }
	called := func(t *testing.T) func() (string, error) {
		return func() (string, error) {
			t.Error("exe was read although argv0 answered")
			return "", nil
		}
	}
	cases := []struct {
		name        string
		comm        string
		argv0, exe  func() (string, error)
		want        string
		exeNotAsked bool
	}{
		{"short comm is the name", "launchd", val("something-else"), val("other"), "launchd", false},
		{"argv0 with the prefix", "mDNSResponderHel", val("mDNSResponderHelper"), nil, "mDNSResponderHelper", true},
		{"argv0 unreadable, exe with the prefix", "accessoryupdater", fail, val("accessoryupdaterd"), "accessoryupdaterd", false},
		{"candidate without the prefix gives comm", "diskarbitrationd", val("renamed-by-argv0"), nil, "diskarbitrationd", true},
		{"both unreadable gives comm", "AppleCredential", fail, fail, "AppleCredential", false},
		{"empty candidate skipped", "AppleCredentialM", val(""), val("AppleCredentialManagerDaemon"), "AppleCredentialManagerDaemon", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exe := tc.exe
			if tc.exeNotAsked {
				exe = called(t)
			}
			if got := darwinLongName(tc.comm, tc.argv0, exe); got != tc.want {
				t.Errorf("darwinLongName(%q) = %q, want %q", tc.comm, got, tc.want)
			}
		})
	}
}
