//go:build !windows

package system

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/krameff/syver/util"
)

// T-A5, the mode-bit rows. POSIX only: on Windows os.Chmod only toggles
// read-only, and Go reports every writable file there as 0666.
//
// REVERT-PROOF: dropping the 0o022 check in checkToolMode accepts the
// group- and world-writable rows; dropping the 0o111 check accepts 0644.
func TestResolveToolModeBits(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		mode os.FileMode
		ok   bool
	}{
		{0o755, true},
		{0o700, true},
		{0o555, true},
		{0o775, false}, // group writable
		{0o757, false}, // world writable
		{0o777, false},
		{0o644, false}, // not executable
	} {
		t.Run(tt.mode.String(), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			p := writeTool(t, dir, "rpm")
			if err := os.Chmod(p, tt.mode); err != nil {
				t.Fatal(err)
			}
			got, err := resolveTool([]string{dir}, "rpm")
			if tt.ok != (err == nil) {
				t.Fatalf("mode %s: resolveTool = %q, %v; want ok=%v", tt.mode, got, err, tt.ok)
			}
			if err != nil && (!errors.Is(err, errToolRefused) || !strings.Contains(err.Error(), p)) {
				t.Errorf("mode %s: error %q should be a refusal naming %s", tt.mode, err, p)
			}
		})
	}
	t.Run("a symlink is judged by its target", func(t *testing.T) {
		t.Parallel()
		target := writeTool(t, t.TempDir(), "real-rpm")
		if err := os.Chmod(target, 0o777); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if err := os.Symlink(target, filepath.Join(dir, "rpm")); err != nil {
			t.Fatal(err)
		}
		if got, err := resolveTool([]string{dir}, "rpm"); !errors.Is(err, errToolRefused) {
			t.Fatalf("resolveTool = %q, %v; want the world-writable target refused", got, err)
		}
	})
}

// shellAdded is what /bin/sh may add to its own environment before a shim
// prints it; it does not come from Syver.
var shellAdded = []string{"PWD", "OLDPWD", "SHLVL", "_"}

// T-A6: a comparer tool runs with exactly LC_ALL=C and the fixed PATH, no
// HOME and nothing else of Syver's environment, and output over the cap is an
// error on stdout and on stderr alike.
//
// REVERT-PROOF: leaving cmd.Env unset in runComparerTool lets HOME and the
// probe variable through; dropping MaxOutput turns the 5 KiB rows into an
// unparsable-output error that does not wrap util.ErrOutputLimit.
func TestCompareToolEnvAndCap(t *testing.T) {
	t.Setenv("HOME", "/root")
	t.Setenv("SYVER_TOOL_ENV_PROBE", "leaked")
	envFile := filepath.Join(t.TempDir(), "env")
	shimTools(t, map[string]string{"apk": `/usr/bin/env > '` + envFile + `'; echo '<'`})
	c, _ := NewPackageVersionComparer(t.Context(), "apk")
	if n, err := c.Compare("1.0", "2.0"); n != -1 || err != nil {
		t.Fatalf("Compare = %d, %v", n, err)
	}
	b, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, kv := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if k, _, _ := strings.Cut(kv, "="); !slices.Contains(shellAdded, k) {
			got = append(got, kv)
		}
	}
	slices.Sort(got)
	want := []string{"LC_ALL=C", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	if !slices.Equal(got, want) {
		t.Errorf("tool environment = %q, want exactly %q", got, want)
	}

	big := strings.Repeat("x", 5*1024)
	for _, r := range []struct {
		manager, tool, body string
	}{
		{"apk", "apk", "printf '%s' '" + big + "'"},
		{"rpm", "rpm", "printf '%s' '" + big + "'"},
		{"pacman", "vercmp", "printf '%s' '" + big + "' >&2; echo 1"},
		{"dpkg", "dpkg", "printf '%s' '" + big + "' >&2; exit 0"},
	} {
		t.Run(r.manager, func(t *testing.T) {
			shimTools(t, map[string]string{r.tool: r.body})
			c, _ := NewPackageVersionComparer(t.Context(), r.manager)
			n, err := c.Compare("1.0", "2.0")
			if !errors.Is(err, util.ErrOutputLimit) {
				t.Fatalf("%s printing 5 KiB: got %d, %v; want util.ErrOutputLimit", r.manager, n, err)
			}
			if len(err.Error()) > 300 {
				t.Errorf("error is %d bytes; it must not carry the output", len(err.Error()))
			}
		})
	}
}

// T-A7: one scheme remembers each pair, in either order, so a pair is asked
// of the tool once however many checks compare it, including from many
// goroutines at once (run under -race).
//
// REVERT-PROOF: making recall always miss makes the second round run the
// tool again and fails the "no new calls" check.
func TestSchemeMemo(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls")
	shimTools(t, map[string]string{"vercmp": `echo "$1 $2" >> '` + log + `'; echo -1`})
	s := newToolScheme("pacman")
	pairs := [][2]string{{"1.0", "2.0"}, {"1.1", "2.0"}, {"1.2", "2.0"}}
	round := func() {
		var wg sync.WaitGroup
		for range 8 {
			for _, p := range pairs {
				wg.Go(func() {
					if n, err := s.Compare(t.Context(), p[0], p[1]); n != -1 || err != nil {
						t.Errorf("Compare(%q, %q) = %d, %v", p[0], p[1], n, err)
					}
					if n, err := s.Compare(t.Context(), p[1], p[0]); n != 1 || err != nil {
						t.Errorf("Compare(%q, %q) = %d, %v", p[1], p[0], n, err)
					}
				})
			}
		}
		wg.Wait()
	}
	calls := func() int {
		b, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(b), "\n")
	}
	round()
	first := calls()
	if first < len(pairs) || first > 2*8*len(pairs) {
		t.Fatalf("first round ran the tool %d times", first)
	}
	round()
	if n := calls(); n != first {
		t.Errorf("second round ran the tool %d more times; every pair was remembered", n-first)
	}
}

// T-A4: an installed version goes to the tool whatever the operand grammar
// thinks of it; only versionArgShape stands between it and the tool.
//
// REVERT-PROOF: calling ValidateVersionOperand on the installed version in
// ConstraintOrdering.Compare (or toolScheme.Compare) refuses 1.0_foo1-r0.
func TestInstalledVersionsNotGrammarChecked(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls")
	shimTools(t, map[string]string{"apk": `echo "$3 $4" >> '` + log + `'; echo '<'`})
	sys := &System{}
	sys.setPackageManager("apk")
	scheme, err := sys.PackageVersionScheme()
	if err != nil {
		t.Fatal(err)
	}
	installed := "1.0_foo1-r0"
	if ValidateVersionOperand("apk", installed) == nil {
		t.Fatalf("%q must be one the apk grammar refuses for this test to mean anything", installed)
	}
	o := NewConstraintOrdering(t.Context(), scheme, "busybox")
	if n, err := o.Compare(installed, "1.1"); n != -1 || err != nil {
		t.Fatalf("Compare(%q, 1.1) = %d, %v; want the tool's answer", installed, n, err)
	}
	b, _ := os.ReadFile(log)
	if got := strings.TrimSpace(string(b)); got != "1.0_foo1 1.1" {
		t.Errorf("apk was asked %q; want the release-free installed version and the operand", got)
	}
	if _, err := o.Compare(`1.0"x`, "1.1"); err == nil || !strings.Contains(err.Error(), "is not a version") {
		t.Errorf("an installed version outside versionArgShape: %v; want refused", err)
	}
}
