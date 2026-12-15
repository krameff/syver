//go:build !windows

package system

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/krameff/syver/util"
)

// shimOnly makes PATH a directory holding only the given scripts, so the real
// package manager on the test host can never answer instead.
func shimOnly(t *testing.T, scripts map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

// S-4: every way a helper can fail is an error, never an empty inventory.
//
// REVERT-PROOF: making runInventoryCommand return (cmd, nil) for an
// *exec.ExitError lets the exit-1 case parse empty output and fails it with
// the empty-inventory error instead of the stderr text it asserts.
func TestInventoryCommandFailuresAreErrors(t *testing.T) {
	backends := map[string]func(context.Context) PackageInventory{
		"rpm":        func(ctx context.Context) PackageInventory { return &rpmInventory{ctx: ctx} },
		"dpkg-query": func(ctx context.Context) PackageInventory { return &dpkgInventory{ctx: ctx} },
		"pacman":     func(ctx context.Context) PackageInventory { return &pacmanInventory{ctx: ctx} },
	}
	for tool, mk := range backends {
		t.Run(tool+" missing", func(t *testing.T) {
			shimOnly(t, nil)
			got, err := mk(t.Context()).Packages()
			if err == nil || !errors.Is(err, exec.ErrNotFound) {
				t.Fatalf("got %v, %v; want a not-found error", got, err)
			}
		})
		t.Run(tool+" exit 1", func(t *testing.T) {
			shimOnly(t, map[string]string{tool: "echo 'database is locked' >&2; exit 1"})
			got, err := mk(t.Context()).Packages()
			if err == nil || !strings.Contains(err.Error(), "database is locked") || !strings.Contains(err.Error(), "exited 1") {
				t.Fatalf("got %v, %v; want an exit-1 error carrying stderr", got, err)
			}
		})
		t.Run(tool+" zero packages", func(t *testing.T) {
			shimOnly(t, map[string]string{tool: "exit 0"})
			got, err := mk(t.Context()).Packages()
			if !errors.Is(err, ErrPackageInventoryEmpty) {
				t.Fatalf("got %v, %v; want ErrPackageInventoryEmpty", got, err)
			}
		})
		t.Run(tool+" unparsable", func(t *testing.T) {
			shimOnly(t, map[string]string{tool: "echo 'garbage'"})
			got, err := mk(t.Context()).Packages()
			if err == nil || !strings.Contains(err.Error(), "unparsable") {
				t.Fatalf("got %v, %v; want an unparsable-line error", got, err)
			}
		})
		t.Run(tool+" cancelled", func(t *testing.T) {
			shimOnly(t, map[string]string{tool: "printf 'bash\\t1\\n'"})
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			got, err := mk(ctx).Packages()
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("got %v, %v; want context.Canceled", got, err)
			}
		})
	}
}

// writeShims writes each script into a fresh directory as an executable
// /bin/sh script and returns the directory.
func writeShims(t *testing.T, scripts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// shimTools makes the comparer's tool directory list one directory holding
// only the given scripts, and points PATH at decoys of every comparer tool
// that answer "equal" without error, so a PATH lookup would answer instead of
// failing. Shim bodies may use shell builtins only: PATH holds just the decoys.
//
// t.Setenv panics in a parallel test, so this cannot run alongside a test
// that reads toolDirList; the cleanup restores it before any later test.
func shimTools(t *testing.T, scripts map[string]string) string {
	t.Helper()
	decoys := map[string]string{}
	for _, tool := range []string{"rpm", "dpkg", "apk", "vercmp"} {
		decoys[tool] = `case $0 in */apk) echo '=';; */dpkg) exit 1;; *) echo 0;; esac`
	}
	t.Setenv("PATH", writeShims(t, decoys))
	dir := writeShims(t, scripts)
	old := toolDirList
	toolDirList = dir
	t.Cleanup(func() { toolDirList = old })
	return dir
}

// S-7, the parts that need no real package manager: equality runs nothing,
// a missing tool is an error, a version that is not one never reaches a
// helper, and output the tool should never print is an error.
func TestVersionComparerWithoutTools(t *testing.T) {
	shimTools(t, nil)
	for _, m := range SupportedPackageManagers() {
		c, err := NewPackageVersionComparer(t.Context(), m)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := c.Compare("1.0-1", "1.0-1"); n != 0 || err != nil {
			t.Errorf("%s: equal versions: got %d, %v; want 0 with no tool", m, n, err)
		}
		if _, err := c.Compare("1.0-1", "1.0-2"); err == nil {
			t.Errorf("%s: missing tool compared without error", m)
		}
		for _, bad := range []string{`1.0"); os.exit(1) --`, `1.0\"`, "1.0\n", "-1.0", "1.0 2.0", "", "1%{_bindir}"} {
			if _, err := c.Compare(bad, "1.0"); err == nil || !strings.Contains(err.Error(), "is not a version") {
				t.Errorf("%s: %q: got %v, want a not-a-version error", m, bad, err)
			}
		}
	}
	if _, err := NewPackageVersionComparer(t.Context(), "yum"); err == nil {
		t.Error("an unsupported manager got a comparer")
	}

	for manager, shim := range map[string]map[string]string{
		"rpm":    {"rpm": "echo 'x'"},
		"apk":    {"apk": "echo '?'"},
		"pacman": {"vercmp": "echo ''"},
	} {
		shimTools(t, shim)
		c, _ := NewPackageVersionComparer(t.Context(), manager)
		if _, err := c.Compare("1", "2"); err == nil {
			t.Errorf("%s printing %v compared without error", manager, shim)
		}
	}
	shimTools(t, map[string]string{"dpkg": "echo 'bad syntax' >&2; exit 2"})
	c, _ := NewPackageVersionComparer(t.Context(), "dpkg")
	if _, err := c.Compare("1", "2"); err == nil || !strings.Contains(err.Error(), "bad syntax") {
		t.Errorf("dpkg exit 2: got %v, want an error carrying stderr", err)
	}
}

// The comparer finds its tool only through toolDirList. PATH holds a working
// decoy of every tool; with the list empty, every compare must still fail.
//
// REVERT-PROOF: falling back to exec.LookPath(name) in findTool lets the
// decoys answer, and every manager compares without error.
func TestVersionComparerIgnoresPATH(t *testing.T) {
	shimTools(t, nil)
	for _, m := range SupportedPackageManagers() {
		c, err := NewPackageVersionComparer(t.Context(), m)
		if err != nil {
			t.Fatal(err)
		}
		n, err := c.Compare("1.0", "2.0")
		if err == nil || !errors.Is(err, exec.ErrNotFound) {
			t.Errorf("%s: got %d, %v; want not found, with a working %s on PATH", m, n, err, comparerTool(m))
		}
	}
}

// rpm414Shim is a fake rpm that answers rpm.vercmp the way rpm 4.14 does,
// comparing the WHOLE strings it is given, for the pairs in answers (each
// measured on almalinux:8, rpm 4.14.3, 2026-12-14; see FEAT-037). It prints
// what rpm --eval prints for the Lua it is handed: one print joining several
// calls with " " gives them space-separated, and two prints concatenate, as
// real rpm does ("-11"). It appends "$#|$2" to log for every call. An
// unknown pair or Lua shape exits 3 with a message, never a guess.
func rpm414Shim(log string, answers map[[2]string]string) string {
	var cases strings.Builder
	for p, r := range answers {
		fmt.Fprintf(&cases, "  '%s|%s') r='%s';;\n", p[0], p[1], r)
	}
	return `printf '%s|%s\n' "$#" "$2" >> '` + log + `'
[ "$#" -eq 2 ] && [ "$1" = --eval ] || { echo "fake rpm: argv $*" >&2; exit 3; }
answer() {
  case "$1|$2" in
` + cases.String() + `  *) echo "fake rpm: no 4.14 answer for $1 vs $2" >&2; exit 3;;
  esac
}
case $2 in
  *'print('*'print('*) join= ;;
  *'rpm.vercmp('*'rpm.vercmp('*)
    case $2 in *') .. " " .. rpm.vercmp('*) join=' ' ;; *) echo "fake rpm: unknown Lua $2" >&2; exit 3;; esac ;;
  *) join= ;;
esac
rest=$2; out=; sep=
while :; do
  case $rest in *'rpm.vercmp("'*) ;; *) break;; esac
  rest=${rest#*'rpm.vercmp("'}
  a=${rest%%'"'*}; rest=${rest#*'"'}
  rest=${rest#*'"'}; b=${rest%%'"'*}; rest=${rest#*'"'}
  answer "$a" "$b"
  out=$out$sep$r; sep=$join
done
printf '%s\n' "$out"`
}

// rpm 4.14 whole-string rpm.vercmp answers, measured on almalinux:8 (rpm
// 4.14.3) 2026-12-14 (FEAT-037 "Same strings, different answers" and the
// lead's F1 re-verification). The component pairs are rpmvercmp on plain
// versions and releases, which every rpm from 4.14 to 6.1 answers alike.
var rpm414Answers = map[[2]string]string{
	{"1.0-2", "1.0.1-1"}: "1", {"1.0.1-1", "1.0-2"}: "-1", // whole EVR: wrong
	{"1:1.0", "2.0"}: "-1", {"2.0", "1:1.0"}: "1", // epoch read as a version: wrong
	{"0:1.0", "1.0"}: "-1", {"1.0", "0:1.0"}: "1",
	{"1.0", "1.0.1"}: "-1", {"1.0.1", "1.0"}: "1", // components
	{"2", "1"}: "1", {"1", "2"}: "-1",
	{"1.0", "1.0"}: "0",
}

// T-0.2: rpm compares epochs in Go, then versions and releases separately,
// so rpm 4.14's whole-string rpm.vercmp cannot misorder them, and every
// answer it prints is read strictly.
//
// REVERT-PROOF (1): passing the whole EVR to one rpm.vercmp makes this
// 4.14-like fake answer 1 for 1.0-2 vs 1.0.1-1 and -1 for 1:1.0 vs 2.0.
// REVERT-PROOF (2): two prints instead of one joined print make the fake
// print "-11", and the strict parser rejects it.
func TestRPMComparePerComponent(t *testing.T) {
	log := filepath.Join(t.TempDir(), "argv")
	shimTools(t, map[string]string{"rpm": rpm414Shim(log, rpm414Answers)})
	c, err := NewPackageVersionComparer(t.Context(), "rpm")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		a, b string
		want int
	}{
		{"1.0-2", "1.0.1-1", -1},
		{"1:1.0", "2.0", 1},
		{"0:1.0", "1.0", 0},
		{"1:1.0-2", "1:1.0.1-1", -1},
		{"1.0-1", "1.0", 1}, // one release: rpm 4.16+'s full-string answer
		{"1.0", "1.0.1", -1},
	} {
		for _, d := range [][2]string{{r.a, r.b}, {r.b, r.a}} {
			want := r.want
			if d[0] != r.a {
				want = -want
			}
			if got, err := c.Compare(d[0], d[1]); err != nil || got != want {
				t.Errorf("Compare(%q, %q) = %d, %v; want %d", d[0], d[1], got, err, want)
			}
		}
	}

	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("rpm never ran: %v", err)
	}
	quoted := regexp.MustCompile(`rpm\.vercmp\("([^"]*)", "([^"]*)"\)`)
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		calls := quoted.FindAllStringSubmatch(line, -1)
		if len(calls) == 0 {
			t.Errorf("rpm call with no rpm.vercmp: %q", line)
		}
		for _, m := range calls {
			if strings.ContainsAny(m[1]+m[2], ":-") {
				t.Errorf("rpm was handed an epoch or a release separator: %q", line)
			}
		}
		if strings.Count(line, "print(") != 1 {
			t.Errorf("rpm call without exactly one print: %q", line)
		}
	}

	// Anything but the exact answer shape is an error carrying the output.
	for _, r := range []struct {
		name, out, a, b string
	}{
		{"concatenated", "-11", "1.0-2", "1.0.1-1"},
		{"one of two", "1", "1.0-2", "1.0.1-1"},
		{"three", "-1 1 0", "1.0-2", "1.0.1-1"},
		{"not numbers", "x y", "1.0-2", "1.0.1-1"},
		{"5 KiB", strings.Repeat("1", 5*1024), "1.0-2", "1.0.1-1"},
		{"two of one", "-1 1", "1.0", "1.0.1"},
		{"out of range", "2", "1.0", "1.0.1"},
	} {
		t.Run(r.name, func(t *testing.T) {
			shimTools(t, map[string]string{"rpm": "printf '%s\\n' '" + r.out + "'"})
			c, _ := NewPackageVersionComparer(t.Context(), "rpm")
			n, err := c.Compare(r.a, r.b)
			if err == nil {
				t.Fatalf("rpm printing %.20q: got %d, want an error", r.out, n)
			}
			// Output over the comparer's cap is refused before it is parsed,
			// with an error saying so rather than quoting it.
			if len(r.out) > comparerMaxOutput {
				if !errors.Is(err, util.ErrOutputLimit) {
					t.Errorf("error %q is not the output limit", err)
				}
			} else if !strings.Contains(err.Error(), r.out[:min(len(r.out), 20)]) {
				t.Errorf("error %q does not carry the output", err)
			}
			if len(err.Error()) > 300 {
				t.Errorf("error is %d bytes; the output in it must be bounded", len(err.Error()))
			}
		})
	}
}

// T-0.3: dpkg still answers, with exit 0 or 1, for a version it calls
// invalid, and says so only on stderr. That answer is not an ordering.
//
// REVERT-PROOF: ignoring stderr on exit 0 and 1 returns -1 and 1 for the two
// warning rows instead of an error.
func TestDpkgStderrIsError(t *testing.T) {
	for _, r := range []struct {
		name, body string
		want       int
		wantErr    string
	}{
		{"exit 0 with a warning", `echo "dpkg: warning: version '$2' has bad syntax: version number does not start with digit" >&2; exit 0`, 0, "bad syntax"},
		{"exit 1 with a warning", `echo "dpkg: warning: version '$2' has bad syntax" >&2; exit 1`, 0, "bad syntax"},
		{"exit 0, quiet", `exit 0`, -1, ""},
		{"exit 1 then 0, quiet", `case $3 in lt) exit 1;; gt) exit 0;; esac; exit 9`, 1, ""},
		{"exit 1 twice, quiet", `exit 1`, 0, ""},
	} {
		t.Run(r.name, func(t *testing.T) {
			shimTools(t, map[string]string{"dpkg": r.body})
			c, _ := NewPackageVersionComparer(t.Context(), "dpkg")
			n, err := c.Compare("zzz", "5.2.37-2+b10")
			if r.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), r.wantErr) || !strings.Contains(err.Error(), "zzz") {
					t.Fatalf("got %d, %v; want an error carrying dpkg's warning", n, err)
				}
				return
			}
			if err != nil || n != r.want {
				t.Fatalf("got %d, %v; want %d", n, err, r.want)
			}
		})
	}
}

// vercmpRow is one comparison the host's own tool answered. wantErr means
// the tool refused it (dpkg warns that a version has bad syntax, apk exits 1
// with no answer); Compare must then error rather than order it.
type vercmpRow struct {
	a, b    string
	want    int
	wantErr bool
}

// vercmpVectors are written for this test, not taken from a package
// manager's own suite. Every expected value is the tool's own answer, never
// Syver's: the rows marked FEAT-037 come from its "Same strings, different
// answers" table, measured 2026-12-14 with the CLI in each image named there
// (rpm 4.16.1.3 ghcr.io/krameff/syver_rockylinux9, 4.19.1.1
// syver_almalinux10, 6.1.0 fedora:latest; dpkg 1.22.22 debian:13; apk 3.0.8
// alpine:3 and 2.14.4 syver_alpine3; pacman 7.1.0 syver_arch), and every
// row re-measured on the same day with each tool's CLI on whole strings in
// those images and in syver_jammy (dpkg 1.21.1), almalinux:8 and
// opensuse/leap:15.6 (rpm 4.14.3). rpm's rows are 4.16 and later's answers;
// rpm 4.14's whole-string rpm.vercmp differs on the four rows marked, and
// since the EVR split the comparer must give 4.16's answer there too.
var vercmpVectors = map[string][]vercmpRow{
	"rpm": {
		{a: "1.0-1", b: "1.0-2", want: -1},
		{a: "1:1.0-1", b: "2.0-1", want: 1},    // epoch wins; 4.14 whole-string gives -1
		{a: "1.0~rc1-1", b: "1.0-1", want: -1}, // tilde sorts before release
		{a: "5.1.8-6.el9_1", b: "5.1.8-6.el9", want: 1},
		{a: "1.10-1", b: "1.9-1", want: 1}, // numeric, not lexical
		// FEAT-037
		{a: "8.5.0-r0", b: "8.5.0", want: 1},
		{a: "1.0a", b: "1.0", want: 1},
		{a: "1.0~rc1", b: "1.0", want: -1},
		{a: "1.0_alpha1", b: "1.0", want: 1},
		{a: "1.0.a", b: "1.0.1", want: -1},
		{a: "1.0", b: "1.00", want: 0},
		{a: "1.01", b: "1.1", want: 0},
		{a: "1:1.0", b: "2.0", want: 1},      // 4.14 whole-string gives -1
		{a: "0:1.0", b: "1.0", want: 0},      // 4.14 whole-string gives -1
		{a: "1.0-2", b: "1.0.1-1", want: -1}, // 4.14 whole-string gives 1
		{a: "3.2.2-6.el9_5", b: "3.2.2-6.el9", want: 1},
		{a: "1.0-rc.1", b: "1.0", want: 1},
	},
	"dpkg": {
		{a: "1.0-1", b: "1.0-2", want: -1},
		{a: "1:1.0", b: "2.0", want: 1},
		{a: "1.0~rc1", b: "1.0", want: -1},
		{a: "5.1-6ubuntu1.1", b: "5.1-6ubuntu1", want: 1},
		{a: "1.10", b: "1.9", want: 1},
		// FEAT-037
		{a: "8.5.0-r0", b: "8.5.0", want: 1},
		{a: "1.0a", b: "1.0", want: 1},
		{a: "1.0.a", b: "1.0.1", want: 1}, // dpkg alone: letters after digits
		{a: "1.0", b: "1.00", want: 0},
		{a: "1.01", b: "1.1", want: 0},
		{a: "0:1.0", b: "1.0", want: 0},
		{a: "1.0-rc.1", b: "1.0", want: 1},
		{a: "1.0_alpha1", b: "1.0", wantErr: true},            // "bad syntax"; shipped code answered
		{a: "3.2.2-6.el9_5", b: "3.2.2-6.el9", wantErr: true}, // "bad syntax"; shipped code answered 1
		{a: "zzz", b: "5.2.37-2+b10", wantErr: true},          // F2, the review's case
	},
	"apk": {
		{a: "1.2.3-r4", b: "1.2.3-r10", want: -1}, // -rN is numeric
		{a: "1.0_rc1-r0", b: "1.0-r0", want: -1},  // _rc sorts before release
		{a: "1.10-r0", b: "1.9-r0", want: 1},
		{a: "2.0-r0", b: "1.0-r5", want: 1},
		// FEAT-037
		{a: "8.5.0-r0", b: "8.5.0", want: 1},
		{a: "1.0a", b: "1.0", want: 1},
		{a: "1.0_alpha1", b: "1.0", want: -1},
		{a: "1.01", b: "1.1", want: -1}, // apk alone: a leading zero counts
		{a: "1.10", b: "1.9", want: 1},
		// Not here: rows apk 2 and 3 answer differently, such as 1.0 vs
		// 1.00 (3.0.8 "<", 2.14.4 ">") and 1.0~rc1 vs 1.0 (3.0.8 refuses,
		// 2.14.4 ">"). TestComparerAgreesWithToolCLI covers them per image.
	},
	"pacman": {
		{a: "1.0-1", b: "1.0-2", want: -1}, // pkgrel
		{a: "1:1.0-1", b: "2.0-1", want: 1},
		{a: "1.10-1", b: "1.9-1", want: 1},
		{a: "5.3.20-1", b: "5.3.3-1", want: 1},
		// FEAT-037
		{a: "8.5.0-r0", b: "8.5.0", want: 0}, // pacman alone: release ignored
		{a: "1.0a", b: "1.0", want: -1},
		{a: "1.0~rc1", b: "1.0", want: 1},
		{a: "1.0_alpha1", b: "1.0", want: 1},
		{a: "1.0.a", b: "1.0.1", want: -1},
		{a: "1.0", b: "1.00", want: 0},
		{a: "1.01", b: "1.1", want: 0},
		{a: "1:1.0", b: "2.0", want: 1},
		{a: "0:1.0", b: "1.0", want: 0},
		{a: "3.2.2-6.el9_5", b: "3.2.2-6.el9", want: 1},
		{a: "1.0-rc.1", b: "1.0", want: 0},
	},
}

// requireTool returns the tool's path, skipping the test when it is not in
// toolDirList unless SYVER_REQUIRE_VERCMP names this manager, so the
// per-image runs cannot pass by skipping.
func requireTool(t *testing.T, manager string) string {
	t.Helper()
	p, err := resolveTool(toolDirs(), comparerTool(manager))
	if err != nil {
		if os.Getenv("SYVER_REQUIRE_VERCMP") == manager {
			t.Fatalf("SYVER_REQUIRE_VERCMP=%s but %v", manager, err)
		}
		t.Skipf("%v", err)
	}
	return p
}

// oracleVectors reads the manager's ordering table, testdata/vercmp/<m>.tsv:
// pairs each package manager's own CLI answered alike in every image named in
// its header (capture.sh). The docs' ordering tables and examples are checked
// against these rows, so running them here against the real tool checks the
// docs too. A row whose result is "error" is one the tool refuses.
func oracleVectors(t *testing.T, manager string) []vercmpRow {
	t.Helper()
	var rows []vercmpRow
	for _, line := range strings.Split(readVercmpTestdata(t, manager+".tsv"), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cells := strings.Split(line, "\t")
		if len(cells) != 3 {
			t.Fatalf("%s.tsv: bad row %q", manager, line)
		}
		r := vercmpRow{a: cells[0], b: cells[1]}
		switch cells[2] {
		case "error":
			r.wantErr = true
		case "-1", "0", "1":
			r.want, _ = strconv.Atoi(cells[2])
		default:
			t.Fatalf("%s.tsv: bad result in %q", manager, line)
		}
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		t.Fatalf("%s.tsv has no rows", manager)
	}
	return rows
}

// S-7 and T-0.4, against the real tools in toolDirList. Each row, from
// vercmpVectors and from the manager's oracle table, is checked in both
// directions.
func TestVersionComparerVectors(t *testing.T) {
	for manager, rows := range vercmpVectors {
		rows = append(rows[:len(rows):len(rows)], oracleVectors(t, manager)...)
		t.Run(manager, func(t *testing.T) {
			requireTool(t, manager)
			c, err := NewPackageVersionComparer(t.Context(), manager)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				for _, d := range []vercmpRow{r, {a: r.b, b: r.a, want: -r.want, wantErr: r.wantErr}} {
					got, err := c.Compare(d.a, d.b)
					switch {
					case d.wantErr && err == nil:
						t.Errorf("Compare(%q, %q) = %d; want an error, the tool refuses it", d.a, d.b, got)
					case !d.wantErr && (err != nil || got != d.want):
						t.Errorf("Compare(%q, %q) = %d, %v; want %d", d.a, d.b, got, err, d.want)
					}
				}
			}
		})
	}
}

// toolCLIAnswer asks the tool's own CLI, directly (argv, no shell), to order
// a and b, the whole strings as given. invalid is the tool refusing.
func toolCLIAnswer(t *testing.T, manager, tool, a, b string) (n int, invalid bool) {
	t.Helper()
	run := func(args ...string) (string, string, int) {
		cmd := exec.CommandContext(t.Context(), tool, args...)
		var out, errb strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &errb
		err := cmd.Run()
		code := 0
		if ee := (*exec.ExitError)(nil); errors.As(err, &ee) {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatalf("%s %v: %v", tool, args, err)
		}
		return out.String(), errb.String(), code
	}
	sign := func(s string) int {
		var v int
		if _, err := fmt.Sscan(s, &v); err != nil {
			t.Fatalf("%s: %q is not a number", tool, s)
		}
		return max(-1, min(1, v))
	}
	switch manager {
	case "rpm":
		out, _, _ := run("--eval", `%{lua: print(rpm.vercmp("`+a+`", "`+b+`"))}`)
		return sign(out), false
	case "dpkg":
		for _, rel := range []struct {
			op string
			n  int
		}{{"lt", -1}, {"gt", 1}} {
			_, stderr, code := run("--compare-versions", a, rel.op, b)
			if stderr != "" || code > 1 {
				return 0, true
			}
			if code == 0 {
				return rel.n, false
			}
		}
		return 0, false
	case "apk":
		out, _, code := run("version", "-t", a, b)
		switch strings.TrimSpace(out) {
		case "<":
			return -1, code != 0
		case "=":
			return 0, code != 0
		case ">":
			return 1, code != 0
		}
		return 0, true
	default:
		out, _, _ := run(a, b)
		return sign(out), false
	}
}

// The comparer agrees with the tool's own CLI on every vector pair of every
// manager, where the CLI's whole-string answer is authoritative: dpkg, apk,
// pacman, and rpm 4.16 and later. rpm 4.14's whole-string rpm.vercmp is the
// bug the EVR split fixes, so it is not an oracle; its vectors above are.
func TestComparerAgreesWithToolCLI(t *testing.T) {
	var pairs [][2]string
	seen := map[[2]string]bool{}
	for _, rows := range vercmpVectors {
		for _, r := range rows {
			for _, p := range [][2]string{{r.a, r.b}, {r.b, r.a}} {
				if !seen[p] {
					seen[p] = true
					pairs = append(pairs, p)
				}
			}
		}
	}
	for _, manager := range SupportedPackageManagers() {
		t.Run(manager, func(t *testing.T) {
			tool := requireTool(t, manager)
			if manager == "rpm" {
				out, err := exec.CommandContext(t.Context(), tool, "--version").Output()
				var major, minor int
				if _, serr := fmt.Sscanf(string(out), "RPM version %d.%d", &major, &minor); err != nil || serr != nil {
					t.Fatalf("rpm --version: %q, %v, %v", out, err, serr)
				}
				t.Logf("%s", strings.TrimSpace(string(out)))
				if major < 4 || (major == 4 && minor < 16) {
					t.Skipf("rpm %d.%d: whole-string rpm.vercmp is not authoritative before 4.16", major, minor)
				}
			}
			c, err := NewPackageVersionComparer(t.Context(), manager)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range pairs {
				want, invalid := toolCLIAnswer(t, manager, tool, p[0], p[1])
				got, err := c.Compare(p[0], p[1])
				switch {
				case invalid && err == nil:
					t.Errorf("Compare(%q, %q) = %d; the %s CLI refuses it", p[0], p[1], got, manager)
				case !invalid && (err != nil || got != want):
					t.Errorf("Compare(%q, %q) = %d, %v; the %s CLI says %d", p[0], p[1], got, err, manager, want)
				}
			}
		})
	}
}
