package resource

import (
	"errors"
	"fmt"
	"testing"

	"github.com/krameff/syver/system"
)

// FEAT-013 Task 1 / FEAT-011 W2-8. AppendSysResourceIfExists discarded its
// Exists() error entirely, so an unreadable resource was indistinguishable
// from one that genuinely did not exist. It now skips and warns -- but only
// for errors that mean the lookup FAILED, not for the ones that mean it ran
// and found nothing.
//
// Getting that boundary wrong is the whole risk: warn on too much and autoadd
// emits noise for outcomes that are answers rather than failures; warn on too
// little and the original silent skip comes straight back.
//
// CORRECTION, 2026-09-08, after Vision checked the basis rather than the
// pattern. An earlier version of this comment justified the mount case as
// "every `syver autoadd` over an ordinary directory emits noise about paths
// that are not mounts". That scenario cannot occur. `mount:` has no
// `AutoAddSpec` -- only file, group, package, port, process, service and user
// do -- so `ErrMountpointNotFound` never reaches this function today, and
// `file:`'s Exists() is an os.Lstat that touches no mount lookup at all.
//
// SECOND CORRECTION, same day, same mistake one level down. The line above
// originally went on to claim `ErrServiceNotFound` IS reachable, because
// `service:` has an AutoAddSpec and returns that sentinel. It checked that the
// type is autoadd-capable and that the sentinel exists, without checking WHICH
// METHOD returns it, and concluded the opposite: that
// `AppendSysResourceIfExists` calls only `Exists()`, so `ErrServiceNotFound`
// (from `Enabled()` and `Running()`) could not reach it.
//
// THIRD CORRECTION (FEAT-039). That conclusion was wrong too, and the
// difference was a released bug. `AppendSysResourceIfExists` calls the type's
// `fromSystem` FIRST, and `fromSystem` runs the type's constructor:
// `resource.NewService` calls `Enabled()` before anything else. So on Windows
// `ServiceWindows.Enabled()`'s `ErrServiceNotFound` did reach it, through the
// constructor-error branch, which aborted the run: `syver autoadd` stopped with
// "service not found" for every name that was not also a service. What each
// sentinel comes from, and which branch classifies it, now:
//
//   - `ErrServiceNotFound`: Windows `Enabled()`, through `fromSystem`. The
//     constructor-error branch checks `isExpectedAbsence` and skips quietly.
//   - `ErrUnknownPortNetwork`: `DefPort.Exists()` (`NewPort` discards the
//     `Listening()` error, so `fromSystem` does not fail). The `Exists()`
//     branch skips quietly.
//   - `ErrMountpointNotFound`: still unreachable; `mount:` has no AutoAddSpec.
//     Listed as insurance: an unlisted sentinel costs one noisy warning, a
//     wrongly-listed one silently hides a broken lookup.
//   - `ErrPortUnsupported` (macOS): `DefPort.Exists()`, through the `Exists()`
//     branch. Not absence: it warns. `isPlatformUnsupported` lists it for the
//     constructor-error branch too, which warns the same way.
//   - `ErrServiceUnsupported` (macOS): `ServiceLaunchd.Enabled()`, through
//     `fromSystem` (NewService asks Enabled() first). The constructor-error
//     branch checks `isPlatformUnsupported` and warns. Without that, every
//     macOS autoadd would stop at the service type.

func TestIsExpectedAbsenceAcceptsFoundNothing(t *testing.T) {
	for _, err := range []error{
		system.ErrMountpointNotFound,
		system.ErrServiceNotFound,
		fmt.Errorf("wrapped: %w", system.ErrMountpointNotFound),
		fmt.Errorf("wrapped: %w", system.ErrServiceNotFound),
		// Unlike the two above, this one IS reachable: port has an
		// AutoAddSpec and DefPort.Exists() returns it for `autoadd foo:bar`.
		system.ErrUnknownPortNetwork,
		fmt.Errorf("wrapped: %w", system.ErrUnknownPortNetwork),
	} {
		if !isExpectedAbsence(err) {
			t.Errorf("isExpectedAbsence(%v) = false; this is a lookup that ran and found nothing, and must not warn", err)
		}
	}
}

func TestIsExpectedAbsenceRejectsRealFailures(t *testing.T) {
	for _, err := range []error{
		system.ErrRegistryUnsupported,
		system.ErrMountUnsupported,
		system.ErrKernelParamUnsupported,
		system.ErrFileOwnershipUnsupported,
		system.ErrPortUnsupported,
		system.ErrServiceUnsupported,
		errors.New("permission denied"),
		errors.New("getMount operation timed out"),
	} {
		if isExpectedAbsence(err) {
			t.Errorf("isExpectedAbsence(%v) = true; this is a lookup that could not run, and must be reported", err)
		}
	}
}

// The unsupported sentinels are the case that motivated this. On a platform
// where a resource type is not implemented, every Exists() returns one of
// them, and the old code turned all of them into a silent "does not exist".
func TestUnsupportedSentinelsAreNotTreatedAsAbsence(t *testing.T) {
	if isExpectedAbsence(system.ErrMountUnsupported) {
		t.Fatal("ErrMountUnsupported was classified as absence; a platform with no mount lookup would autoadd silently")
	}
	if isExpectedAbsence(system.ErrRegistryUnsupported) {
		t.Fatal("ErrRegistryUnsupported was classified as absence; a non-Windows autoadd would hide the reason")
	}
}

// A type the platform cannot read for any name is skipped with a warning by
// autoadd, not taken as absence (which would hide it) and not a reason to stop
// the run (which, for service on macOS, would stop every autoadd).
func TestIsPlatformUnsupported(t *testing.T) {
	for _, err := range []error{
		system.ErrPortUnsupported,
		fmt.Errorf("wrapped: %w", system.ErrPortUnsupported),
		system.ErrServiceUnsupported,
		fmt.Errorf("wrapped: %w", system.ErrServiceUnsupported),
	} {
		if !isPlatformUnsupported(err) {
			t.Errorf("isPlatformUnsupported(%v) = false", err)
		}
		if isExpectedAbsence(err) {
			t.Errorf("isExpectedAbsence(%v) = true; a type the platform cannot read must be reported", err)
		}
	}
	for _, err := range []error{
		system.ErrServiceNotFound,
		system.ErrUnknownPortNetwork,
		system.ErrKernelParamUnsupported,
		system.ErrMountUnsupported,
		errors.New("not implemented yet"),
		errors.New("permission denied"),
	} {
		if isPlatformUnsupported(err) {
			t.Errorf("isPlatformUnsupported(%v) = true", err)
		}
	}
}
