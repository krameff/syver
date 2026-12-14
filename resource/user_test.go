//go:build linux || freebsd || netbsd || openbsd || dragonfly || solaris

package resource

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/krameff/syver/system"
)

// The account looked up is the resolved `username:`, not the map key, as in
// AMAZON2's `root_gid: {username: root}`. The fake getent answers only for
// the attribute, so looking up the key reads as absent and fails the check.
func TestUserMatchesUsernameAttribute(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\n" +
		"case \"$*\" in\n" +
		"\"passwd syvernssattr\") printf '%s\\n' 'syvernssattr:x:5101:5102::/home/syvernssattr:/bin/sh'; exit 0;;\n" +
		"esac\nexit 2\n"
	if err := os.WriteFile(filepath.Join(dir, "getent"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	u := &User{Username: "syvernssattr", Exists: true, UID: 5101}
	u.SetID("syvernss_key")
	sys := &system.System{NewUser: system.NewDefUser}

	results := u.Validate(context.Background(), sys)
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2 (exists, uid)", len(results))
	}
	for _, r := range results {
		if r.Result != SUCCESS {
			t.Errorf("%s: result %s, want success (err %v): the lookup did not use username:", r.Property, r.ToOutcome(), r.Err)
		}
	}
}
