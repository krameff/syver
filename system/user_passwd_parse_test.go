package system

import (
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
