package syver

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// Several process entries that name the same program, run on concurrent
// workers against one System.
//
// The process snapshot is taken once per System and every check gets the same
// *process.Process pointers from it. On Linux gopsutil's Status and Username
// re-read /proc/PID/status into the receiver's fields without a lock, so when
// two entries resolving to one executable read status or user at the same
// moment, they wrote the same struct. A reader could catch the uid slice
// half rewritten: this test on the unfixed code, without -race, saw users of
// "" and "root" for a process running as neither.
//
// Every entry here uses comm: to point at this test binary, which is the
// ordinary way a spec reaches the same program twice. Eight aliases, because
// two missed the race in about one run in ten. Three rounds, each on a fresh
// System, so each round takes its own snapshot.
//
// The matchers only require each read to succeed. The binary's name is shared
// with sibling test binaries this test does not own (cmd/syver builds one with
// the same name, and re-executes it), so a sibling caught as a zombie must not
// fail the status check, and contain-element tolerates siblings in the user
// list. A read error still fails the check.
//
// Without -race it asserts the results, which catches the broken code only in
// some runs. Under -race (make test, CI's Linux job, the host gate) the
// detector fails it reliably. It cannot fail on macOS or Windows, where
// gopsutil does not write the receiver.
//
// REVERT-PROOF: restoring either seam body in system/process.go to call the
// method on the shared pointer (`return p.Status()` or `return p.Username()`)
// fails it under -race. Prove it in separate processes (go test -race -c, then
// a loop): within one process the detector may not report a race it has
// already reported, so -count=10 can pass on broken code.
func TestProcessEntriesSharingAProgramDoNotRace(t *testing.T) {
	const aliases = 8
	const rounds = 3

	name, username := ownProcessForRaceTest(t)

	// gopsutil has no process status on Windows, so a status entry would fail
	// there on every run for reasons that have nothing to do with this test.
	withStatus := runtime.GOOS != "windows"

	var b strings.Builder
	b.WriteString("process:\n")
	for i := 0; i < aliases; i++ {
		fmt.Fprintf(&b, "  alias%d:\n    comm: %q\n    running: true\n", i, name)
		fmt.Fprintf(&b, "    user:\n      contain-element: %q\n", username)
		if withStatus {
			b.WriteString("    status:\n      not:\n        contain-element: \"syver-no-such-state\"\n")
		}
	}
	spec := writeSpec(t, b.String())

	cfg, err := util.NewConfig(util.WithSpecFile(spec), util.WithNoColor())
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	syverConfig, err := loadSyverConfigWithDiscover(t.Context(), cfg)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	perEntry := 2 // running, user
	if withStatus {
		perEntry = 3
	}

	for round := 0; round < rounds; round++ {
		out, err := runValidation(t.Context(), system.New(""), *syverConfig,
			cfg.DisabledResourceTypes, cfg.MaxConcurrent)
		if err != nil {
			t.Fatalf("round %d: runValidation: %v", round, err)
		}

		var count, bad int
		for group := range out {
			for _, r := range group {
				count++
				if r.Result != resource.SUCCESS {
					bad++
					var cause string
					if r.Err != nil {
						cause = r.Err.Error()
					}
					t.Errorf("round %d: %s %s result %d, err %q, found %#v",
						round, r.ResourceId, r.Property, r.Result, cause, r.MatcherResult.Actual)
				}
			}
		}
		if want := aliases * perEntry; count != want {
			t.Errorf("round %d: ran %d checks, want %d", round, count, want)
		}
		if bad != 0 {
			t.Errorf("round %d: %d checks did not succeed; every read of this test's own process should", round, bad)
		}
	}
}

// ownProcessForRaceTest returns this test binary's process name and the
// current user, and checks the binary is in the process table. On Linux, the
// one OS with the race, any failure is fatal so the test cannot go blind;
// elsewhere it skips, naming the reason.
func ownProcessForRaceTest(t *testing.T) (name, username string) {
	t.Helper()
	fail := t.Skipf
	if runtime.GOOS == "linux" {
		fail = t.Fatalf
	}

	exe, err := os.Executable()
	if err != nil {
		fail("cannot determine own executable on %s: %v", runtime.GOOS, err)
		return "", ""
	}
	name = filepath.Base(exe)

	me, err := user.Current()
	if err != nil {
		fail("cannot determine current user on %s: %v", runtime.GOOS, err)
		return "", ""
	}

	pmap, err := system.New("").ProcMap()
	if err != nil {
		fail("process snapshot failed on %s: %v", runtime.GOOS, err)
		return "", ""
	}
	if _, ok := pmap[name]; !ok {
		fail("own process %q not in the process table on %s", name, runtime.GOOS)
		return "", ""
	}
	return name, me.Username
}
