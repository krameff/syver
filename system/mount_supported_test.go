package system

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/krameff/syver/util"
)

// These tests date from FEAT-013 Task 4, which made Windows report that mount:
// was not implemented instead of blaming the operator's mountpoint. FEAT-018
// then moved the POSIX lookup into mount_posix.go and gave Windows its own
// (mount_windows.go, tested in mount_windows_test.go). What these still pin is
// the half that carries risk for the platforms mount: has always served: Linux
// and macOS behaviour is unchanged.

// newTestConfig builds the minimal util.Config these tests need. NewConfig
// returns an error, and a test that ignored it could mask a config change with
// a nil-pointer panic further down.
func newTestConfig(t *testing.T) util.Config {
	t.Helper()
	c, err := util.NewConfig()
	if err != nil {
		t.Fatalf("util.NewConfig(): %v", err)
	}
	// The zero-value Timeout means getMount times out immediately, which would
	// mask the very distinction these tests exist to check.
	c.Timeout = 5 * time.Second
	return *c
}

// TestMountLookupStillRunsOnSupportedPlatforms is the regression guard for the
// half of this change that carries risk.
//
// The POSIX lookup must still run: a bogus mountpoint is the everyday "ran and
// found nothing" answer, which Exists reports as (false, nil) and the other
// attributes as ErrMountpointNotFound. It must NOT come back as
// ErrMountUnsupported. Confusing those two is the defect FEAT-013 fixed on
// Windows, in reverse.
//
// REVERT-PROOF: drop the ErrMountpointNotFound case from DefMount.Exists and
// Exists returns "mountpoint not found", the error that made `exists: false`
// impossible to pass on a path that is not a mount point.
func TestMountLookupStillRunsOnSupportedPlatforms(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX mount table; windows is covered by mount_windows_test.go")
	}

	m := NewDefMount(context.Background(), "/syver-no-such-mountpoint-ffffffff", nil, newTestConfig(t))
	exists, err := m.Exists()
	if err != nil || exists {
		t.Fatalf("Exists() on a bogus mountpoint = (%v, %v), want (false, nil)", exists, err)
	}
	_, err = m.Filesystem()
	if errors.Is(err, ErrMountUnsupported) {
		t.Fatalf("Filesystem() = %v; the capability check short-circuited a platform that DOES support mount", err)
	}
	if !errors.Is(err, ErrMountpointNotFound) {
		t.Fatalf("Filesystem() = %v, want ErrMountpointNotFound", err)
	}
}

// TestMountExistsAnswersOnlyNotFound pins which lookup outcomes Exists turns
// into an answer. Only "ran and found nothing" reads as false; everything else,
// a timeout, a permission error reading a mount's usage, a Windows folder path,
// stays an error, so it cannot pass an `exists: false` check. The setup state
// is set directly so every case runs on every platform.
//
// REVERT-PROOF: the first two cases fail without the ErrMountpointNotFound
// case in Exists; the error cases fail if Exists returns (false, nil) for every
// setup error.
func TestMountExistsAnswersOnlyNotFound(t *testing.T) {
	timeout := errors.New("getMount operation timed out after 1s")
	tests := []struct {
		name       string
		setupErr   error
		found      bool
		wantExists bool
		wantErr    error
	}{
		{"not found", ErrMountpointNotFound, false, false, nil},
		{"not found, wrapped", fmt.Errorf("lookup: %w", ErrMountpointNotFound), false, false, nil},
		{"timeout", timeout, false, false, timeout},
		{"usage unreadable", os.ErrPermission, true, false, os.ErrPermission},
		{"windows folder path", &mountpointFormError{mountpoint: `C:\mnt`}, false, false, ErrMountUnsupported},
		{"found", nil, true, true, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := &DefMount{mountPoint: "/x", loaded: true, exists: tc.found, err: tc.setupErr}
			exists, err := m.Exists()
			if exists != tc.wantExists {
				t.Errorf("Exists() = %v, want %v", exists, tc.wantExists)
			}
			if tc.wantErr == nil && err != nil {
				t.Errorf("Exists() error = %v, want nil", err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Errorf("Exists() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

// TestMountResolvesARealMountpoint proves the lookup does more than fail
// consistently: a real mountpoint resolves, with a filesystem and a usage.
func TestMountResolvesARealMountpoint(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX mount table; windows is covered by mount_windows_test.go")
	}

	m := NewDefMount(context.Background(), "/", nil, newTestConfig(t))
	exists, err := m.Exists()
	if err != nil {
		t.Fatalf("Exists() on \"/\" returned %v, want it to resolve", err)
	}
	if !exists {
		t.Fatal("Exists() on \"/\" = false, want true")
	}
	if _, err := m.Filesystem(); err != nil {
		t.Errorf("Filesystem() on \"/\" returned %v, want a filesystem type", err)
	}
	if _, err := m.Usage(); err != nil {
		t.Errorf("Usage() on \"/\" returned %v, want a usage percentage", err)
	}
}
