package system

import (
	"errors"
	"fmt"
	"syscall"
	"testing"
)

// Which SIDs os/user accepts as a user. The well-known-group case is the
// subtle one: three service accounts are typed as well-known groups and are
// still users; every other well-known group (Everyone, Authenticated Users)
// is not.
func TestIsUserSIDType(t *testing.T) {
	cases := []struct {
		sid     string
		sidType uint32
		want    bool
	}{
		{"S-1-5-21-1-2-3-500", sidTypeUser, true},
		{sidLocalSystem, sidTypeWellKnownGroup, true},
		{sidLocalService, sidTypeWellKnownGroup, true},
		{sidNetworkService, sidTypeWellKnownGroup, true},
		{"S-1-1-0", sidTypeWellKnownGroup, false},       // Everyone
		{"S-1-5-11", sidTypeWellKnownGroup, false},      // Authenticated Users
		{"S-1-5-18-1", sidTypeWellKnownGroup, false},    // not LocalSystem: two sub-authorities
		{"S-1-5-32-544", sidTypeAlias, false},           // BUILTIN\Administrators
		{"S-1-5-21-1-2-3-513", sidTypeGroup, false},     // a domain group
		{"S-1-5-21-1-2-3", sidTypeDomain, false},        // the computer's own name
		{"S-1-5-21-1-2-3-1104", sidTypeComputer, false}, // a domain computer account
		{"S-1-5-21-1-2-3-1105", sidTypeDeletedAccount, false},
		{"S-1-16-12288", sidTypeLabel, false}, // High Mandatory Level
		{sidLocalSystem, sidTypeUser, true},
	}
	for _, c := range cases {
		if got := isUserSIDType(c.sid, c.sidType); got != c.want {
			t.Errorf("isUserSIDType(%q, %d) = %v, want %v", c.sid, c.sidType, got, c.want)
		}
	}
}

func TestAcceptsGroup(t *testing.T) {
	want := map[uint32]bool{
		sidTypeUser:           false,
		sidTypeGroup:          true,
		sidTypeDomain:         false,
		sidTypeAlias:          true,
		sidTypeWellKnownGroup: true,
		sidTypeDeletedAccount: false,
		sidTypeInvalid:        false,
		sidTypeUnknown:        false,
		sidTypeComputer:       false,
		sidTypeLabel:          false,
		sidTypeLogonSession:   false,
	}
	for sidType, w := range want {
		if got := acceptsGroup("S-1-5-21-1-2-3-1000", sidType); got != w {
			t.Errorf("acceptsGroup(type %d) = %v, want %v", sidType, got, w)
		}
	}
}

// fakeAccounts is an accountLookup over a fixed table that counts its calls.
type fakeAccounts struct {
	table map[string]sidEntry
	calls int
}

func (f *fakeAccounts) lookup(name string) (string, uint32, error) {
	f.calls++
	e, ok := f.table[name]
	if !ok {
		// ERROR_NONE_MAPPED, as LookupAccountName returns for a name that
		// does not resolve.
		return "", 0, syscall.Errno(1332)
	}
	return e.sid, e.typ, nil
}

type sidEntry struct {
	sid string
	typ uint32
}

func TestIsOtherKindOfAccount(t *testing.T) {
	table := map[string]sidEntry{
		"Administrator":  {"S-1-5-21-1-2-3-500", sidTypeUser},
		"Administrators": {"S-1-5-32-544", sidTypeAlias},
		"Tout le monde":  {"S-1-1-0", sidTypeWellKnownGroup},
		"SYSTEM":         {sidLocalSystem, sidTypeWellKnownGroup},
		"HOST":           {"S-1-5-21-1-2-3", sidTypeDomain},
	}
	// os/user's refusal wraps nothing; the text is irrelevant to the decision,
	// so the test uses text that says nothing about the type.
	refused := errors.New("refused")
	osErr := fmt.Errorf("lookup: %w", syscall.Errno(1789)) // ERROR_TRUSTED_RELATIONSHIP_FAILURE

	cases := []struct {
		name      string
		err       error
		accepts   func(string, uint32) bool
		want      bool
		wantCalls int
	}{
		// The bug: a name of the other kind.
		{"Administrators", refused, isUserSIDType, true, 1},
		{"Tout le monde", refused, isUserSIDType, true, 1},
		{"HOST", refused, isUserSIDType, true, 1},
		{"Administrator", refused, acceptsGroup, true, 1},
		{"HOST", refused, acceptsGroup, true, 1},

		// A name of the kind asked for, whose lookup still failed (os/user
		// failed at a later step): stays an error.
		{"Administrator", refused, isUserSIDType, false, 1},
		{"SYSTEM", refused, isUserSIDType, false, 1},
		{"Administrators", refused, acceptsGroup, false, 1},
		{"Tout le monde", refused, acceptsGroup, false, 1},

		// The second lookup fails: stays an error.
		{"nosuch", refused, isUserSIDType, false, 1},

		// No error, or an error from the operating system: never looked up
		// again.
		{"Administrators", nil, isUserSIDType, false, 0},
		{"Administrators", syscall.Errno(1332), isUserSIDType, false, 0},
		{"Administrators", osErr, isUserSIDType, false, 0},
	}
	for _, c := range cases {
		f := &fakeAccounts{table: table}
		if got := isOtherKindOfAccount(c.name, c.err, f.lookup, c.accepts); got != c.want {
			t.Errorf("isOtherKindOfAccount(%q, %v) = %v, want %v", c.name, c.err, got, c.want)
		}
		if f.calls != c.wantCalls {
			t.Errorf("isOtherKindOfAccount(%q, %v) looked the name up %d times, want %d", c.name, c.err, f.calls, c.wantCalls)
		}
	}
}
