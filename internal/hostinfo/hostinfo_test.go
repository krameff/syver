package hostinfo

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Throwaway identifiers made for these tests; none belongs to a real host.
const (
	testMachineID = "af59f69abef242e9bab6d718f81966ec"
	testDMIUUID   = "8f3e2a10-5b7c-4d9e-a1f2-03c4d5e6f708"
)

// TestResolveIDChain (T-H1): first hit wins: override, machine identifier,
// DMI UUID outside a container, valid host name, none.
//
// REVERT-PROOF: swapping the machine-id and DMI cases in resolve fails "machine
// id beats DMI" (id-source dmi-uuid).
func TestResolveIDChain(t *testing.T) {
	tests := []struct {
		name     string
		s        Signals
		override string
		wantID   string
		wantSrc  string
	}{
		{"override", Signals{MachineID: testMachineID, MachineIDSource: SourceMachineID, Hostname: "web-01"}, "inv/42", "inv/42", SourceOverride},
		{"machine id beats DMI", Signals{MachineID: testMachineID, MachineIDSource: SourceMachineID, DMIUUID: testDMIUUID, Hostname: "web-01"}, "", "1294892863a5484f87e694ce5ba41623", SourceMachineID},
		{"machine guid", Signals{MachineID: testDMIUUID, MachineIDSource: SourceMachineGUID}, "", "f2f95b3031734ea782b4835f65a8118b", SourceMachineGUID},
		{"DMI only", Signals{DMIUUID: testDMIUUID, Hostname: "web-01"}, "", "f2f95b3031734ea782b4835f65a8118b", SourceDMIUUID},
		{"hostname only", Signals{Hostname: "web-01"}, "", "web-01", SourceHostname},
		{"invalid hostname only", Signals{Hostname: "a:b"}, "", "", SourceNone},
		{"nothing", Signals{}, "", "", SourceNone},
		{"container with DMI set", Signals{DMIUUID: testDMIUUID, Container: true, Hostname: "0c7647189f09"}, "", "0c7647189f09", SourceHostname},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := resolve(tt.s, tt.override, nil, "linux", "amd64")
			assert.Equal(t, tt.wantID, h.ID)
			assert.Equal(t, tt.wantSrc, h.IDSource)
			assert.Equal(t, "linux", h.OS)
			assert.Equal(t, "amd64", h.Arch)
			assert.NotNil(t, h.Labels, "labels are {} when none, never null")
			assert.NotNil(t, h.FingerprintSignals)
		})
	}
}

// TestAppSpecificIDMatchesSystemd (T-H2): the derivation equals systemd's,
// with oracles from outside this code. The machine-id row: a throwaway
// machine-id, made with `systemd-id128 new`, bind-mounted as /etc/machine-id
// into ghcr.io/krameff/syver_rockylinux9 (systemd 252), then
// `systemd-id128 machine-id --app-specific=46a4608f00424c5b970a10d856676a20`
// printed the want value (2026-12-16, go-builder). The UUID row: the docs'
// Python recipe, run with python3 on go-builder the same day.
//
// REVERT-PROOF: dropping the two version/variant lines (b[6], b[8]) fails both
// rows.
func TestAppSpecificIDMatchesSystemd(t *testing.T) {
	assert.Equal(t, "46a4608f00424c5b970a10d856676a20", AppID, "the application id never changes")
	assert.Equal(t, "1294892863a5484f87e694ce5ba41623", appSpecificID(testMachineID))
	assert.Equal(t, "f2f95b3031734ea782b4835f65a8118b", appSpecificID("8F3E2A10-5B7C-4D9E-A1F2-03C4D5E6F708"))
	assert.Equal(t, "f2f95b3031734ea782b4835f65a8118b", appSpecificID(testDMIUUID), "case and dashes do not matter")
	assert.Empty(t, appSpecificID("not hex"))
	assert.Empty(t, appSpecificID("abcd"), "not 16 bytes")
}

// TestOverrideKeepsRealFingerprint (T-H3): the override changes the id, never
// the fingerprint.
//
// REVERT-PROOF: writing the override into the fingerprint text (passing it to
// fingerprint and adding an "override=" line) fails the first assertion.
func TestOverrideKeepsRealFingerprint(t *testing.T) {
	a := Signals{MachineID: testMachineID, MachineIDSource: SourceMachineID, MACs: []string{"52:54:00:12:34:56"}, Hostname: "web-01"}
	b := Signals{MachineID: "0123456789abcdef0123456789abcdef", MachineIDSource: SourceMachineID, Hostname: "web-02"}
	plain := resolve(a, "", nil, "linux", "amd64")
	over := resolve(a, "web-01", nil, "linux", "amd64")
	assert.Equal(t, plain.Fingerprint, over.Fingerprint)
	assert.Equal(t, SourceOverride, over.IDSource)
	otherOver := resolve(b, "web-01", nil, "linux", "amd64")
	assert.Equal(t, over.ID, otherOver.ID)
	assert.NotEqual(t, over.Fingerprint, otherOver.Fingerprint, "two hosts with one override keep two fingerprints")
}

// TestFingerprintCanonical (T-H4): MAC order and case do not matter; a MAC or
// a host name change does; the DMI UUID never does. One row's oracle is
// sha256sum over the documented text, computed outside this code:
//
//	printf "syver-fingerprint-v1\nmachine-id=af59f69abef242e9bab6d718f81966ec\nmac=52:54:00:12:34:56\nmac=aa:bb:cc:dd:ee:01\nhostname=web-01\n" | sha256sum
//
// REVERT-PROOF: removing the sort fails "order and case"; adding a
// "dmi-uuid=" line to fingerprintText fails "DMI never counts" and the oracle
// row.
func TestFingerprintCanonical(t *testing.T) {
	base := Signals{MachineID: testMachineID, MACs: []string{"aa:bb:cc:dd:ee:01", "52:54:00:12:34:56"}, Hostname: "web-01"}
	fp, _ := fingerprint(base)
	assert.Equal(t, "3d6833052a5ff710b460cdd61f253aa9d5a942ecea6ca5390e934730cfc5e88e", fp, "sha256sum oracle")

	t.Run("order and case", func(t *testing.T) {
		s := base
		s.MACs = []string{"52:54:00:12:34:56", "AA:BB:CC:DD:EE:01", "aa:bb:cc:dd:ee:01"}
		got, _ := fingerprint(s)
		assert.Equal(t, fp, got)
	})
	t.Run("host name case", func(t *testing.T) {
		s := base
		s.Hostname = "WEB-01"
		got, _ := fingerprint(s)
		assert.Equal(t, fp, got)
	})
	t.Run("a MAC added", func(t *testing.T) {
		s := base
		s.MACs = append([]string{"02:00:00:00:00:01"}, s.MACs...)
		got, _ := fingerprint(s)
		assert.NotEqual(t, fp, got)
	})
	t.Run("host name changed", func(t *testing.T) {
		s := base
		s.Hostname = "web-02"
		got, _ := fingerprint(s)
		assert.NotEqual(t, fp, got)
	})
	t.Run("DMI never counts", func(t *testing.T) {
		s := base
		s.DMIUUID = testDMIUUID
		got, _ := fingerprint(s)
		assert.Equal(t, fp, got)
		assert.NotContains(t, fingerprintText(s), "8f3e2a10")
	})
	t.Run("shape kept when empty", func(t *testing.T) {
		assert.Equal(t, "syver-fingerprint-v1\nmachine-id=\nmac=\nhostname=\n", fingerprintText(Signals{}))
	})
}

// TestFingerprintSignalsList (T-H5): names exactly the non-empty inputs, in
// order, never dmi-uuid.
//
// REVERT-PROOF: appending "dmi-uuid" when DMIUUID is set fails the "DMI" row.
func TestFingerprintSignalsList(t *testing.T) {
	tests := []struct {
		s    Signals
		want []string
	}{
		{Signals{}, []string{}},
		{Signals{MachineID: testMachineID, MACs: []string{"52:54:00:12:34:56"}, Hostname: "h"}, []string{"machine-id", "mac", "hostname"}},
		{Signals{MACs: []string{"52:54:00:12:34:56"}}, []string{"mac"}},
		{Signals{Hostname: "h", DMIUUID: testDMIUUID}, []string{"hostname"}},
	}
	for _, tt := range tests {
		_, got := fingerprint(tt.s)
		assert.Equal(t, tt.want, got)
	}
}

// TestRejectsPlaceholderIDs (T-H6): placeholders and malformed values never
// become an id.
//
// REVERT-PROOF: removing the OEM value from placeholderUUIDs fails its row;
// removing the all-zero case from validMachineID fails "32 zeros".
func TestRejectsPlaceholderIDs(t *testing.T) {
	for _, v := range []string{"", "\n", "uninitialized", "uninitialized\n", strings.Repeat("0", 32), "abc", strings.Repeat("g", 32)} {
		got, reason := validMachineID(v)
		assert.Empty(t, got, "machine-id %q", v)
		assert.NotEmpty(t, reason)
	}
	got, _ := validMachineID(strings.ToUpper(testMachineID) + "\n")
	assert.Equal(t, testMachineID, got)

	for _, v := range []string{"", "00000000-0000-0000-0000-000000000000", "FFFFFFFF-FFFF-FFFF-FFFF-FFFFFFFFFFFF",
		"03000200-0400-0500-0006-000700080009", "8f3e2a10-5b7c-4d9e-a1f2-03c4d5e6f70", "8f3e2a105b7c4d9ea1f203c4d5e6f708", "8f3e2a10-5b7c-4d9e-a1f2_03c4d5e6f708"} {
		got, reason := validUUID(v)
		assert.Empty(t, got, "uuid %q", v)
		assert.NotEmpty(t, reason)
	}
	got, _ = validUUID(" 8F3E2A10-5B7C-4D9E-A1F2-03C4D5E6F708\r\n")
	assert.Equal(t, testDMIUUID, got)
}

// TestCountsMAC (T-H7): wired counts whatever the locally administered bit;
// wireless and every macOS interface need a globally administered address;
// zero and non-6-byte addresses never count.
//
// REVERT-PROOF: dropping the `|| wireless` condition fails the wireless LAA
// rows; applying the global rule to wired fails the wired LAA rows.
func TestCountsMAC(t *testing.T) {
	laa := net.HardwareAddr{0x52, 0x54, 0x00, 0x12, 0x34, 0x56}
	global := net.HardwareAddr{0x00, 0x1a, 0x2b, 0x3c, 0x4d, 0x5e}
	zero := net.HardwareAddr{0, 0, 0, 0, 0, 0}
	long := net.HardwareAddr{0x00, 0x1a, 0x2b, 0x3c, 0x4d, 0x5e, 0x6f, 0x70}
	tests := []struct {
		goos     string
		wireless bool
		mac      net.HardwareAddr
		want     bool
	}{
		{"linux", false, laa, true},
		{"windows", false, laa, true},
		{"linux", false, global, true},
		{"windows", false, global, true},
		{"linux", true, laa, false},
		{"windows", true, laa, false},
		{"linux", true, global, true},
		{"windows", true, global, true},
		{"darwin", false, laa, false},
		{"darwin", false, global, true},
		{"linux", false, zero, false},
		{"windows", false, zero, false},
		{"darwin", false, zero, false},
		{"linux", false, long, false},
		{"windows", false, nil, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, countsMAC(tt.goos, tt.wireless, tt.mac), "%s wireless=%t %v", tt.goos, tt.wireless, tt.mac)
	}
}

// TestDarwinInterfaces: on macOS only en* interfaces with a globally
// administered address count, and never the T2 chip's interface, whose
// address every T2 Mac shares (measured on an Intel Mac, 2026-12-16: its en6
// carried ac:de:48:00:11:22 and was the only en* with a global address).
//
// REVERT-PROOF: dropping the t2BridgeMAC comparison fails the "T2 bridge" row.
func TestDarwinInterfaces(t *testing.T) {
	global := net.HardwareAddr{0x00, 0x1a, 0x2b, 0x3c, 0x4d, 0x5e}
	t2, err := net.ParseMAC("AC:DE:48:00:11:22")
	require.NoError(t, err)
	assert.True(t, darwinCountsInterface("en0", global))
	assert.True(t, darwinCountsInterface("en12", global))
	assert.False(t, darwinCountsInterface("en6", t2), "T2 bridge")
	assert.False(t, darwinCountsInterface("en0", net.HardwareAddr{0xda, 0xa1, 0x19, 0, 0, 1}), "private Wi-Fi address")
	for _, name := range []string{"bridge0", "utun0", "awdl0", "llw0", "anpi0", "ap1", "gif0", "stf0", "en", "en0x", "xen0"} {
		assert.False(t, darwinCountsInterface(name, global), name)
	}
}

// TestHostnameMemoised (T-H8): the memo calls its source once.
//
// REVERT-PROOF: building NewHostnameFunc's result without sync.OnceValues
// (calling src each time) fails the count.
func TestHostnameMemoised(t *testing.T) {
	calls := 0
	f := NewHostnameFunc(func() (string, error) { calls++; return "web-01", nil })
	for range 10 {
		name, err := f()
		require.NoError(t, err)
		assert.Equal(t, "web-01", name)
	}
	assert.Equal(t, 1, calls)
}

// failingCollector is a collector whose every source fails, through the same
// Linux code path a real host takes.
type failingCollector struct{ root string }

func (c failingCollector) collect(context.Context) Signals {
	return collectLinuxFS(c.root, portable{
		getenv:     func(string) string { return "" },
		hostname:   NewHostnameFunc(func() (string, error) { return "", errors.New("no name") }),
		interfaces: func() ([]net.Interface, error) { return nil, errors.New("no interfaces") },
	})
}

// panickingCollector stands for a collector bug.
type panickingCollector struct{}

func (panickingCollector) collect(context.Context) Signals { panic("parser bug") }

// TestDiscoverNeverFails (T-H9): every source failing gives id-source none and
// an empty id; a panicking collector gives the same instead of a crash.
//
// REVERT-PROOF: removing the recover in safeCollect fails the panic row with a
// panic.
func TestDiscoverNeverFails(t *testing.T) {
	quietLog(t)
	for _, c := range []collector{failingCollector{root: t.TempDir()}, panickingCollector{}} {
		h := discover(context.Background(), c, "", nil, "linux", "amd64")
		assert.Equal(t, SourceNone, h.IDSource)
		assert.Empty(t, h.ID)
		assert.Empty(t, h.Hostname)
		assert.Equal(t, []string{}, h.FingerprintSignals)
		assert.Len(t, h.Fingerprint, 64)
	}
}

// TestHostnameRule (T-H10).
//
// REVERT-PROOF: accepting ':' in validHostname fails the "a:b" row.
func TestHostnameRule(t *testing.T) {
	label63 := strings.Repeat("a", 63)
	name253 := strings.Join([]string{label63, label63, label63, strings.Repeat("b", 61)}, ".")
	require.Len(t, name253, 253)
	for _, ok := range []string{"web-01", "a.b.c", "WIN_X", "a", label63, name253, "WIN-U1MUKFHKJDA", "0c7647189f09"} {
		assert.True(t, validHostname(ok), "%q should be valid", ok)
	}
	for _, bad := range []string{"", name253 + "c", "evil\ninjected: x", "a:b", "a b", "-a", "a-", "a..b", ".a", "a.",
		strings.Repeat("a", 64), "héte", "a#b", "a{b", `a"b`, "a'b", "a/b"} {
		assert.False(t, validHostname(bad), "%q should be invalid", bad)
	}
}

// TestInvalidHostnameNeverUsed (T-H11): a host name that would forge a
// fingerprint line is never used: hostname "", the id chain passes it, the
// fingerprint text has an empty hostname= line and no forged mac= line.
//
// REVERT-PROOF: making NewHostnameFunc return the name without checking
// validHostname fails the Signals assertions.
func TestInvalidHostnameNeverUsed(t *testing.T) {
	evil := "evil\nmac=00:11:22:33:44:55"
	s := collectLinuxFS(t.TempDir(), portable{
		getenv:   func(string) string { return "" },
		hostname: NewHostnameFunc(func() (string, error) { return evil, nil }),
	})
	assert.Empty(t, s.Hostname)
	assert.Equal(t, evil, s.invalidHostname, "kept for the one WARN")
	text := fingerprintText(s)
	assert.Contains(t, text, "\nhostname=\n")
	assert.NotContains(t, text, "00:11:22:33:44:55")
	h := resolve(s, "", nil, "linux", "amd64")
	assert.Empty(t, h.Hostname)
	assert.Equal(t, SourceNone, h.IDSource)

	// resolve checks again, whatever a collector passes it.
	h = resolve(Signals{Hostname: evil}, "", nil, "linux", "amd64")
	assert.Empty(t, h.Hostname)
	assert.Equal(t, SourceNone, h.IDSource)
}

// TestDiagnosticLines (T-H12): one DEBUG line per source not used, in the
// documented form, never the value; an invalid host name WARNs once per
// process, escaped.
//
// REVERT-PROOF: adding the machine-id text to the machine-id note's reason
// (logging the value) fails the NotContains assertion.
func TestDiagnosticLines(t *testing.T) {
	assert.Equal(t, "[DEBUG] host identity: dmi-uuid not used: in a container", debugLine(note{"dmi-uuid", "in a container"}))

	root := t.TempDir()
	writeFile(t, root, "etc/machine-id", "uninitialized\n")
	writeFile(t, root, "var/lib/dbus/machine-id", strings.Repeat("0", 32)+"\n")
	writeFile(t, root, "sys/class/dmi/id/product_uuid", "03000200-0400-0500-0006-000700080009\n")
	evil := "evil\ninjected: x"
	var buf bytes.Buffer
	captureLog(t, &buf)
	invalidHostnameWarned = sync.Once{}
	c := fsCollector{root: root, p: portable{
		getenv:   func(string) string { return "" },
		hostname: NewHostnameFunc(func() (string, error) { return evil, nil }),
	}}
	discover(context.Background(), c, "", nil, "linux", "amd64")
	discover(context.Background(), c, "", nil, "linux", "amd64")
	out := buf.String()
	for _, want := range []string{
		"[DEBUG] host identity: machine-id not used: placeholder value\n",
		"[DEBUG] host identity: dbus-machine-id not used: placeholder value\n",
		"[DEBUG] host identity: dmi-uuid not used: placeholder value\n",
		"[DEBUG] host identity: mac not used: no counted network interface\n",
		"[DEBUG] host identity: hostname not used: not a valid host name\n",
		"[DEBUG] host identity: id-source none, fingerprint signals [], container false\n",
	} {
		assert.Contains(t, out, want)
	}
	assert.NotContains(t, out, "03000200")
	assert.Equal(t, 1, strings.Count(out, "is not a valid host name; not used"), "the WARN is once per process")
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "[WARN]") {
			assert.Equal(t, `[WARN] the system host name "evil\ninjected: x" is not a valid host name; not used`, line)
		}
	}
}

// fsCollector runs the Linux file reads on a fake root.
type fsCollector struct {
	root string
	p    portable
}

func (c fsCollector) collect(context.Context) Signals { return collectLinuxFS(c.root, c.p) }

// captureLog sends the standard logger to w for the test, with no prefix.
func captureLog(t *testing.T, w *bytes.Buffer) {
	t.Helper()
	prevOut, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(w)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(prevOut); log.SetFlags(prevFlags) })
}

func quietLog(t *testing.T) {
	t.Helper()
	var b bytes.Buffer
	captureLog(t, &b)
}
