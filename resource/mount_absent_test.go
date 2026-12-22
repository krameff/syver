package resource

import (
	"context"
	"testing"

	"github.com/krameff/syver/system"
)

// A path that is not a mount point is an answer, as a missing path is for
// file:, not an error. These run Mount.Validate over the real platform lookup
// (system.NewDefMount), so they cover what a spec sees on each platform.
// absentMountpoint and realMountpoint are per platform:
// mount_absent_other_test.go and mount_absent_windows_test.go.
//
// REVERT-PROOF: drop the ErrMountpointNotFound case from
// system.DefMount.Exists and exists errors "mountpoint not found": the
// exists:false test fails, and the exists:true test sees an error instead of
// a failed match.

func validateMount(t *testing.T, m *Mount) []TestResult {
	t.Helper()
	sys := &system.System{NewMount: system.NewDefMount}
	return annotateSkipReasons(m, m.Validate(context.Background(), sys))
}

func TestMountAbsentExistsFalsePasses(t *testing.T) {
	path := absentMountpoint(t)
	m := &Mount{id: path, Exists: false}

	results := validateMount(t, m)
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	r := results[0]
	if r.Err != nil || r.Result != SUCCESS {
		t.Fatalf("exists: false on %s: result %d, err %v; want a pass", path, r.Result, r.Err)
	}
}

// exists: true on a path that is not a mount point is a normal failed check,
// reading "expected false to equal true" as it does for an absent file, not an
// error.
func TestMountAbsentExistsTrueFailsAsAMatch(t *testing.T) {
	path := absentMountpoint(t)
	m := &Mount{id: path, Exists: true}

	r := validateMount(t, m)[0]
	if r.Err != nil {
		t.Fatalf("exists: true on %s errored %q; want a failed match", path, r.Err.Error())
	}
	if r.Result != FAIL {
		t.Fatalf("exists: true on %s: result %d, want FAIL", path, r.Result)
	}
	if r.MatcherResult.Actual != false || r.MatcherResult.Expected != true {
		t.Errorf("matcher result = actual %v, expected %v; want actual false, expected true",
			r.MatcherResult.Actual, r.MatcherResult.Expected)
	}
}

// The other attributes are skipped once exists reads false, with the reason
// file: gives for an absent file ("exists is false"), or "exists did not pass"
// when exists: true failed.
func TestMountAbsentSkipsOtherAttributes(t *testing.T) {
	path := absentMountpoint(t)
	for _, tc := range []struct {
		exists     bool
		firstWant  int
		wantReason string
	}{
		{false, SUCCESS, "exists is false"},
		{true, FAIL, "exists did not pass"},
	} {
		m := &Mount{id: path, Exists: tc.exists, Filesystem: "xfs", Usage: map[string]any{"lt": 100}}
		results := validateMount(t, m)
		if len(results) != 3 {
			t.Fatalf("exists: %v: got %d results, want 3", tc.exists, len(results))
		}
		if results[0].Result != tc.firstWant || results[0].Err != nil {
			t.Errorf("exists: %v: first result %d, err %v; want %d with no error",
				tc.exists, results[0].Result, results[0].Err, tc.firstWant)
		}
		for _, r := range results[1:] {
			if r.Result != SKIP || r.SkipReason != tc.wantReason {
				t.Errorf("exists: %v: %s = result %d, reason %q; want skipped, %q",
					tc.exists, r.Property, r.Result, r.SkipReason, tc.wantReason)
			}
		}
	}
}

// A real mount is unchanged: exists passes and its attributes are read.
func TestMountRealMountStillReads(t *testing.T) {
	path := realMountpoint(t)
	m := &Mount{id: path, Exists: true, Usage: map[string]any{"le": 100}}

	results := validateMount(t, m)
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	for _, r := range results {
		if r.Err != nil || r.Result != SUCCESS {
			t.Errorf("%s on %s: result %d, err %v; want a pass", r.Property, path, r.Result, r.Err)
		}
	}
}
