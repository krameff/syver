package system

import (
	"errors"
	"os/user"
	"reflect"
	"strings"
	"testing"
)

// parseIDPasswd accepts exactly one ten-field line for the asked name and
// returns its last field. Every other shape is an error, and no error quotes
// the password field (the second field of `id -P` output).
//
// REVERT-PROOF: replace the body with `return strings.Split(out, ":")[9], nil`
// (no checks) and every error case below returns a value instead.
func TestParseIDPasswd(t *testing.T) {
	const secret = "SYVERSECRETPW"
	line := func(name string, fields int) string {
		f := []string{name, secret, "0", "0", "", "0", "0", "System Administrator", "/var/root", "/bin/sh"}
		for len(f) < fields {
			f = append(f, "x")
		}
		return strings.Join(f[:fields], ":")
	}
	ok := []struct {
		name, out, user, want string
	}{
		{"ten fields, trailing newline", line("root", 10) + "\n", "root", "/bin/sh"},
		{"ten fields, no newline", line("root", 10), "root", "/bin/sh"},
		{"CRLF", line("root", 10) + "\r\n", "root", "/bin/sh"},
		{"name in another case", line("Root", 10) + "\n", "root", "/bin/sh"},
		{"empty shell field", strings.TrimSuffix(line("root", 10), "/bin/sh") + "\n", "root", ""},
	}
	for _, tc := range ok {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseIDPasswd(tc.out, tc.user)
			if err != nil || got != tc.want {
				t.Fatalf("parseIDPasswd() = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
	bad := []struct {
		name, out, user, wantErr string
	}{
		{"empty output", "", "root", "no entry"},
		{"only a newline", "\n", "root", "no entry"},
		{"seven fields", line("root", 7) + "\n", "root", "7 fields, want 10"},
		{"eleven fields", line("root", 11) + "\n", "root", "11 fields, want 10"},
		{"two lines", line("root", 10) + "\n" + line("root", 10) + "\n", "root", "2 lines, want 1"},
		{"another name", line("daemon", 10) + "\n", "root", `answered for "daemon", not "root"`},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseIDPasswd(tc.out, tc.user)
			if err == nil {
				t.Fatalf("parseIDPasswd() = %q, nil; want an error containing %q", got, tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error %q; want it to contain %q", err, tc.wantErr)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("error %q quotes the password field", err)
			}
		})
	}
}

// nameGroupIDs drops duplicate gids, leaves out a gid with no group, fails
// the whole list on any other lookup error, and sorts.
//
// REVERT-PROOF: make "any other error" skip the gid like UnknownGroupIdError
// and the failing-lookup case returns a shortened list instead of an error.
func TestNameGroupIDs(t *testing.T) {
	names := map[string]string{"0": "wheel", "20": "staff", "12": "everyone", "80": "admin"}
	calls := 0
	lookup := func(gid string) (string, error) {
		calls++
		switch gid {
		case "999":
			return "", user.UnknownGroupIdError(gid)
		case "500":
			return "", errors.New("directory unreachable")
		}
		return names[gid], nil
	}

	got, err := nameGroupIDs([]string{"20", "80", "12", "20", "0", "999", "80"}, lookup)
	if err != nil {
		t.Fatalf("nameGroupIDs() error: %v", err)
	}
	if want := []string{"admin", "everyone", "staff", "wheel"}; !reflect.DeepEqual(got, want) {
		t.Errorf("nameGroupIDs() = %q, want %q (sorted, duplicates and the unnamed gid dropped)", got, want)
	}
	if calls != 5 {
		t.Errorf("lookup ran %d times, want 5 (each distinct gid once)", calls)
	}

	got, err = nameGroupIDs([]string{"20", "500", "0"}, lookup)
	if err == nil {
		t.Fatalf("nameGroupIDs() = %q, nil; want an error, not a shortened list", got)
	}
	if !strings.Contains(err.Error(), "gid 500") || !strings.Contains(err.Error(), "directory unreachable") {
		t.Errorf("error %q does not name the gid and the cause", err)
	}

	got, err = nameGroupIDs(nil, lookup)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("nameGroupIDs(nil) = %#v, %v; want an empty, non-nil list", got, err)
	}
}
