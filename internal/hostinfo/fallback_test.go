package hostinfo

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests pin which reads are failures (one WARN per discovery, when the
// id or the fingerprint had to do without the source) and which are absence
// (DEBUG only), for each collector's rules. The rules are untagged, so every
// OS runs every row; only the syscalls are left to the live tests.

// discoverLog runs one discovery with c and returns the host block, the log
// and the WARN lines in it.
func discoverLog(t *testing.T, c collector, override string) (h hostInfoView, log string, warns []string) {
	t.Helper()
	var buf bytes.Buffer
	captureLog(t, &buf)
	got := discover(context.Background(), c, override, nil, "linux", "amd64")
	log = buf.String()
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "[WARN]") {
			warns = append(warns, line)
		}
	}
	return hostInfoView{IDSource: got.IDSource, Signals: got.FingerprintSignals}, log, warns
}

// hostInfoView is the part of the host block these tests look at.
type hostInfoView struct {
	IDSource string
	Signals  []string
}

// collectFunc adapts a func to a collector.
type collectFunc func(context.Context) Signals

func (f collectFunc) collect(ctx context.Context) Signals { return f(ctx) }

// unreadable makes root/rel a directory, which opens but cannot be read as a
// file on every OS: a read failure that is not "does not exist".
func unreadable(t *testing.T, root, rel string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755))
}

// failureReason matches the reason a directory read gives: "unreadable" on
// Linux and macOS; Windows may report it as access denied.
const failureReason = `(unreadable|permission denied)`

// linuxRow is one case of TestLinuxReadFailureWarns.
type linuxRow struct {
	name     string
	setup    func(t *testing.T, root string)
	env      map[string]string
	override string
	source   string
	warn     string // regexp of the whole WARN line; "" for none
	debug    string // a DEBUG line that must be present
}

// TestLinuxReadFailureWarns: on the Linux rules, a machine-id file that exists
// but cannot be read is a failure: one WARN naming it and saying the id fell
// back. A missing, empty or placeholder machine-id is absence: DEBUG only, as
// in a container. The dbus copy standing in for a failed /etc/machine-id, or
// the override setting the id while the failed source never enters the
// fingerprint, leaves nothing to warn about.
//
// REVERT-PROOF: making readValidMachineID return failed=false for every read
// error fails every "machine-id ... unreadable" and "permission denied" row
// that WARNs; treating permission denied on product_uuid as a failure
// (failed := reason != "" && reason != reasonAbsent) fails "dmi-uuid
// permission denied: not root" on a non-root Unix run; dropping
// `&& s.MachineID == ""` in fallbackWarning fails "dbus machine-id stands
// in"; dropping the override condition fails both "with override" rows.
func TestLinuxReadFailureWarns(t *testing.T) {
	tests := []linuxRow{
		{
			name:   "machine-id unreadable",
			setup:  func(t *testing.T, root string) { unreadable(t, root, "etc/machine-id") },
			source: SourceHostname,
			warn:   `^\[WARN\] host identity: machine-id could not be read: ` + failureReason + `; id-source falls back to hostname, and fingerprint-signals has no machine-id$`,
			debug:  `[DEBUG] host identity: machine-id not used: `,
		},
		{
			name: "machine-id unreadable in a container",
			setup: func(t *testing.T, root string) {
				unreadable(t, root, "etc/machine-id")
				writeFile(t, root, ".dockerenv", "")
			},
			source: SourceHostname,
			warn:   `^\[WARN\] host identity: machine-id could not be read: ` + failureReason + `; id-source falls back to hostname, and fingerprint-signals has no machine-id$`,
		},
		{
			name: "machine-id and dbus machine-id unreadable",
			setup: func(t *testing.T, root string) {
				unreadable(t, root, "etc/machine-id")
				unreadable(t, root, "var/lib/dbus/machine-id")
			},
			source: SourceHostname,
			warn:   `^\[WARN\] host identity: machine-id could not be read: ` + failureReason + `; dbus-machine-id could not be read: ` + failureReason + `; id-source falls back to hostname, and fingerprint-signals has no machine-id$`,
		},
		{
			name: "machine-id unreadable, falls back to the DMI UUID",
			setup: func(t *testing.T, root string) {
				unreadable(t, root, "etc/machine-id")
				writeFile(t, root, "sys/class/dmi/id/product_uuid", testDMIUUID+"\n")
			},
			source: SourceDMIUUID,
			warn:   `^\[WARN\] host identity: machine-id could not be read: ` + failureReason + `; id-source falls back to dmi-uuid, and fingerprint-signals has no machine-id$`,
		},
		{
			name:     "machine-id unreadable with override",
			setup:    func(t *testing.T, root string) { unreadable(t, root, "etc/machine-id") },
			override: "web-01",
			source:   SourceOverride,
			warn:     `^\[WARN\] host identity: machine-id could not be read: ` + failureReason + `; fingerprint-signals has no machine-id$`,
		},
		{
			name: "machine-id unreadable, dbus machine-id stands in",
			setup: func(t *testing.T, root string) {
				unreadable(t, root, "etc/machine-id")
				writeFile(t, root, "var/lib/dbus/machine-id", testMachineID+"\n")
			},
			source: SourceMachineID,
			debug:  `[DEBUG] host identity: machine-id not used: `,
		},
		{
			name:   "no machine-id: a container",
			setup:  func(t *testing.T, root string) { writeFile(t, root, ".dockerenv", "") },
			source: SourceHostname,
			debug:  `[DEBUG] host identity: machine-id not used: absent`,
		},
		{
			name:   "no machine-id: not in a container, no DMI",
			setup:  func(*testing.T, string) {},
			source: SourceHostname,
			debug:  `[DEBUG] host identity: dmi-uuid not used: absent`,
		},
		{
			name:   "empty machine-id",
			setup:  func(t *testing.T, root string) { writeFile(t, root, "etc/machine-id", "") },
			source: SourceHostname,
			debug:  `[DEBUG] host identity: machine-id not used: empty`,
		},
		{
			name:   "placeholder machine-id",
			setup:  func(t *testing.T, root string) { writeFile(t, root, "etc/machine-id", "uninitialized\n") },
			source: SourceHostname,
			debug:  `[DEBUG] host identity: machine-id not used: placeholder value`,
		},
		{
			name:   "machine-id not hex",
			setup:  func(t *testing.T, root string) { writeFile(t, root, "etc/machine-id", "not-a-machine-id\n") },
			source: SourceHostname,
			debug:  `[DEBUG] host identity: machine-id not used: not 32 hexadecimal digits`,
		},
	}
	if runtime.GOOS != "windows" {
		// A directory read on Windows may report access denied, which on
		// product_uuid is absence by design; the rows below need the
		// unreadable reason.
		tests = append(tests, []linuxRow{
			{
				name:   "dmi-uuid unreadable, no machine-id",
				setup:  func(t *testing.T, root string) { unreadable(t, root, "sys/class/dmi/id/product_uuid") },
				source: SourceHostname,
				warn:   `^\[WARN\] host identity: dmi-uuid could not be read: unreadable; id-source falls back to hostname$`,
			},
			{
				name:     "dmi-uuid unreadable with override",
				setup:    func(t *testing.T, root string) { unreadable(t, root, "sys/class/dmi/id/product_uuid") },
				override: "web-01",
				source:   SourceOverride,
				debug:    `[DEBUG] host identity: dmi-uuid not used: unreadable`,
			},
		}...)
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		tests = append(tests, []linuxRow{
			{
				name: "machine-id permission denied",
				setup: func(t *testing.T, root string) {
					writeFile(t, root, "etc/machine-id", testMachineID+"\n")
					chmod0(t, filepath.Join(root, "etc", "machine-id"))
				},
				source: SourceHostname,
				warn:   `^\[WARN\] host identity: machine-id could not be read: permission denied; id-source falls back to hostname, and fingerprint-signals has no machine-id$`,
			},
			{
				name: "dmi-uuid permission denied: not root",
				setup: func(t *testing.T, root string) {
					writeFile(t, root, "sys/class/dmi/id/product_uuid", testDMIUUID+"\n")
					chmod0(t, filepath.Join(root, "sys", "class", "dmi", "id", "product_uuid"))
				},
				source: SourceHostname,
				debug:  `[DEBUG] host identity: dmi-uuid not used: permission denied`,
			},
		}...)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			tt.setup(t, root)
			c := collectFunc(func(context.Context) Signals { return collectLinuxFS(root, fakePortable(tt.env, "web-01")) })
			h, log, warns := discoverLog(t, c, tt.override)
			assert.Equal(t, tt.source, h.IDSource)
			if tt.warn == "" {
				assert.Empty(t, warns, "absence or no fallback: no WARN")
			} else if assert.Len(t, warns, 1, "exactly one WARN:\n%s", log) {
				assert.Regexp(t, tt.warn, warns[0])
			}
			if tt.debug != "" {
				assert.Contains(t, log, tt.debug)
			}
			assert.NotContains(t, log, testMachineID, "no identifier value in the log")
			assert.NotContains(t, log, testDMIUUID, "no identifier value in the log")
		})
	}
}

// chmod0 makes path unreadable to a non-root user for the test.
func chmod0(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.Chmod(path, 0))
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
}

// fakeIoreg is an ioreg runner that plays one step per call and records each
// call's deadline.
type fakeIoreg struct {
	steps    []func(ctx context.Context) (string, error)
	calls    int
	deadline []time.Duration
}

func (f *fakeIoreg) run(ctx context.Context) (string, error) {
	f.calls++
	if d, ok := ctx.Deadline(); ok {
		f.deadline = append(f.deadline, time.Until(d))
	} else {
		f.deadline = append(f.deadline, -1)
	}
	return f.steps[f.calls-1](ctx)
}

// The fake ioreg steps. timesOut waits for the attempt's own deadline, as a
// hung ioreg killed at its deadline does; the test passes a short timeout, so
// nothing waits on a real clock for long and nothing asserts a duration.
var (
	ioregOK       = func(context.Context) (string, error) { return ioregSample, nil }
	ioregTimesOut = func(ctx context.Context) (string, error) {
		<-ctx.Done()
		return "", errors.New("signal: killed")
	}
	ioregNoStart = func(context.Context) (string, error) {
		return "", errors.New("fork/exec /usr/sbin/ioreg: resource temporarily unavailable")
	}
	ioregGarbage     = func(context.Context) (string, error) { return "no platform uuid here\n", nil }
	ioregPlaceholder = func(context.Context) (string, error) {
		return strings.ReplaceAll(ioregSample, "8F3E2A10-5B7C-4D9E-A1F2-03C4D5E6F708", "00000000-0000-0000-0000-000000000000"), nil
	}
)

// exitError is a real *exec.ExitError with status 2: the test binary run with
// a flag it does not know.
func exitError(t *testing.T) error {
	t.Helper()
	err := exec.Command(os.Args[0], "-test.run=^$", "-syver-hostinfo-no-such-flag").Run()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 2, exit.ExitCode())
	return err
}

// TestDarwinIoregRetry: ioreg is run once more after a timeout, a non-zero
// exit or a failure to start; output that ran fine but holds no usable UUID
// is not retried. Two failed attempts give the host name fallback with
// exactly one WARN naming platform-uuid and the reason; a retry that succeeds
// gives platform-uuid with no WARN. Each attempt has its own deadline.
//
// REVERT-PROOF: setting ioregAttempts to 1 fails the three "then succeeds"
// rows (id-source hostname, a WARN) and the call count of every two-attempt
// row; making runIoregOnce treat output that does not parse as a failed
// attempt fails the "garbage" and "placeholder" rows (two runs, a WARN);
// passing failed=false to notUsed in collectDarwin fails every row that
// fails twice (no WARN).
func TestDarwinIoregRetry(t *testing.T) {
	exitErr := exitError(t)
	ioregExits := func(context.Context) (string, error) { return "", exitErr }
	const timeout = 50 * time.Millisecond

	tests := []struct {
		name   string
		steps  []func(context.Context) (string, error)
		calls  int
		source string
		warn   string // the whole WARN line; "" for none
		debug  string
	}{
		{"succeeds", steps(ioregOK), 1, SourcePlatformUUID, "", ""},
		{"times out, then succeeds", steps(ioregTimesOut, ioregOK), 2, SourcePlatformUUID, "", ""},
		{"exits non-zero, then succeeds", steps(ioregExits, ioregOK), 2, SourcePlatformUUID, "", ""},
		{"cannot start, then succeeds", steps(ioregNoStart, ioregOK), 2, SourcePlatformUUID, "", ""},
		{"times out twice", steps(ioregTimesOut, ioregTimesOut), 2, SourceHostname,
			"[WARN] host identity: platform-uuid could not be read: ioreg timed out; id-source falls back to hostname, and fingerprint-signals has no machine-id",
			"[DEBUG] host identity: platform-uuid not used: ioreg timed out"},
		{"exits non-zero twice", steps(ioregExits, ioregExits), 2, SourceHostname,
			"[WARN] host identity: platform-uuid could not be read: ioreg exited with status 2; id-source falls back to hostname, and fingerprint-signals has no machine-id", ""},
		{"times out, then exits non-zero", steps(ioregTimesOut, ioregExits), 2, SourceHostname,
			"[WARN] host identity: platform-uuid could not be read: ioreg exited with status 2; id-source falls back to hostname, and fingerprint-signals has no machine-id", ""},
		{"cannot start twice", steps(ioregNoStart, ioregNoStart), 2, SourceHostname,
			"[WARN] host identity: platform-uuid could not be read: ioreg could not be run; id-source falls back to hostname, and fingerprint-signals has no machine-id", ""},
		{"garbage output is not retried", steps(ioregGarbage), 1, SourceHostname, "",
			"[DEBUG] host identity: platform-uuid not used: no valid uuid in the ioreg output"},
		{"placeholder uuid is not retried", steps(ioregPlaceholder), 1, SourceHostname, "",
			"[DEBUG] host identity: platform-uuid not used: no valid uuid in the ioreg output"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeIoreg{steps: tt.steps}
			c := collectFunc(func(ctx context.Context) Signals {
				return collectDarwin(ctx, f.run, timeout, fakePortable(nil, "mac-01"))
			})
			h, log, warns := discoverLog(t, c, "")
			assert.Equal(t, tt.calls, f.calls, "ioreg runs")
			assert.Equal(t, tt.source, h.IDSource)
			if tt.warn == "" {
				assert.Empty(t, warns, log)
			} else {
				assert.Equal(t, []string{tt.warn}, warns, "exactly one WARN")
			}
			if tt.debug != "" {
				assert.Contains(t, log, tt.debug)
			}
			for i, d := range f.deadline {
				assert.True(t, d > 0 && d <= timeout, "attempt %d has its own deadline within the timeout", i+1)
			}
			assert.NotContains(t, strings.ToLower(log), strings.ToLower(testDMIUUID), "no identifier value in the log")
		})
	}
}

// steps lists a fake ioreg's steps, one per call.
func steps(s ...func(context.Context) (string, error)) []func(context.Context) (string, error) {
	return s
}

// TestDarwinIoregNoRetryWhenCancelled: a run that is being cancelled does not
// run ioreg again; the reason says so.
//
// REVERT-PROOF: dropping the ctx.Err() check before the retry makes ioreg run
// twice.
func TestDarwinIoregNoRetryWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	f := &fakeIoreg{steps: steps(func(context.Context) (string, error) {
		cancel()
		return "", errors.New("signal: killed")
	}, ioregOK)}
	u, reason, failed := readPlatformUUID(ctx, f.run, time.Minute)
	assert.Empty(t, u)
	assert.Equal(t, "interrupted", reason)
	assert.True(t, failed)
	assert.Equal(t, 1, f.calls)
}

// TestDarwinIoregTimeout: the collector's per-attempt limit is longer than the
// 2 seconds that expired on a busy Mac, and each retry is bounded too, so a
// Mac whose ioreg hangs still finishes discovery.
//
// REVERT-PROOF: setting ioregTimeout back to 2 * time.Second fails the first
// assertion.
func TestDarwinIoregTimeout(t *testing.T) {
	assert.GreaterOrEqual(t, ioregTimeout, 5*time.Second)
	assert.LessOrEqual(t, ioregTimeout*ioregAttempts, 15*time.Second, "worst case before discovery carries on")
	assert.Equal(t, 2, ioregAttempts, "the first try and one retry")
}

// TestWindowsReadFailureWarns: on the Windows rules, a MachineGuid read that
// fails (any registry error but not found) is one WARN; a missing or invalid
// value is DEBUG only. A firmware table call that fails, when there is no
// MachineGuid, is a failure too; a table with no usable UUID is absence.
//
// REVERT-PROOF: passing failed=false to notUsed for machine-guid in
// collectWindows fails the four rows whose WARN names machine-guid; doing it
// for dmi-uuid fails the two whose WARN names dmi-uuid.
func TestWindowsReadFailureWarns(t *testing.T) {
	guid := func(v, reason string, failed bool) func() (string, string, bool) {
		return func() (string, string, bool) { return v, reason, failed }
	}
	tests := []struct {
		name      string
		container bool
		guid      func() (string, string, bool)
		smbios    func() (string, string, bool)
		override  string
		source    string
		warn      string
	}{
		{"guid read", false, guid(testDMIUUID, "", false), guid("", "unreadable", true), "", SourceMachineGUID, ""},
		{"guid access denied, falls back to the DMI UUID", false, guid("", "permission denied", true), guid(testDMIUUID, "", false), "", SourceDMIUUID,
			"[WARN] host identity: machine-guid could not be read: permission denied; id-source falls back to dmi-uuid, and fingerprint-signals has no machine-id"},
		{"guid and firmware table fail", false, guid("", "unreadable", true), guid("", "unreadable", true), "", SourceHostname,
			"[WARN] host identity: machine-guid could not be read: unreadable; dmi-uuid could not be read: unreadable; id-source falls back to hostname, and fingerprint-signals has no machine-id"},
		{"guid fails in a container", true, guid("", "unreadable", true), nil, "", SourceHostname,
			"[WARN] host identity: machine-guid could not be read: unreadable; id-source falls back to hostname, and fingerprint-signals has no machine-id"},
		{"guid fails, override", false, guid("", "unreadable", true), guid(testDMIUUID, "", false), "web-01", SourceOverride,
			"[WARN] host identity: machine-guid could not be read: unreadable; fingerprint-signals has no machine-id"},
		{"no guid, firmware table fails", false, guid("", "absent", false), guid("", "unreadable", true), "", SourceHostname,
			"[WARN] host identity: dmi-uuid could not be read: unreadable; id-source falls back to hostname"},
		{"no guid, firmware table fails, override", false, guid("", "absent", false), guid("", "unreadable", true), "web-01", SourceOverride, ""},
		{"no guid", false, guid("", "absent", false), guid(testDMIUUID, "", false), "", SourceDMIUUID, ""},
		{"placeholder guid", false, guid("", "placeholder value", false), guid(testDMIUUID, "", false), "", SourceDMIUUID, ""},
		{"no guid, no usable firmware uuid", false, guid("", "absent", false), guid("", "absent or placeholder value", false), "", SourceHostname, ""},
		{"no guid, firmware table malformed", false, guid("", "absent", false), guid("", "not a valid smbios table", false), "", SourceHostname, ""},
		{"no guid in a container", true, guid("", "absent", false), nil, "", SourceHostname, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			smbiosCalls := 0
			src := windowsSources{
				container:   func() bool { return tt.container },
				machineGUID: tt.guid,
				smbiosUUID: func() (string, string, bool) {
					smbiosCalls++
					return tt.smbios()
				},
				macs: func(portable) []string { return nil },
			}
			c := collectFunc(func(context.Context) Signals { return collectWindows(src, fakePortable(nil, "win-01")) })
			h, log, warns := discoverLog(t, c, tt.override)
			assert.Equal(t, tt.source, h.IDSource)
			if tt.warn == "" {
				assert.Empty(t, warns, log)
			} else {
				assert.Equal(t, []string{tt.warn}, warns, "exactly one WARN")
			}
			if tt.container {
				assert.Zero(t, smbiosCalls, "the firmware table is not read in a container")
			}
		})
	}
}

// TestFallbackWarningOncePerDiscovery: one discovery logs the fallback WARN
// once, however many sources failed; each discovery (each run) logs its own.
// It is never once per process: a later run that fails again must say so.
//
// REVERT-PROOF: logging the WARN once per DEBUG note in report, instead of
// once, fails the first count (two sources failed); guarding it with a
// package sync.Once fails the second.
func TestFallbackWarningOncePerDiscovery(t *testing.T) {
	root := t.TempDir()
	unreadable(t, root, "etc/machine-id")
	unreadable(t, root, "var/lib/dbus/machine-id")
	c := collectFunc(func(context.Context) Signals { return collectLinuxFS(root, fakePortable(nil, "web-01")) })

	var buf bytes.Buffer
	captureLog(t, &buf)
	discover(context.Background(), c, "", nil, "linux", "amd64")
	assert.Equal(t, 1, strings.Count(buf.String(), "[WARN]"), buf.String())
	discover(context.Background(), c, "", nil, "linux", "amd64")
	assert.Equal(t, 2, strings.Count(buf.String(), "[WARN]"), "a second run warns again:\n%s", buf.String())
}
