//go:build windows

package hostinfo

import (
	"context"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/krameff/syver/internal/doctest"
)

var hex32 = regexp.MustCompile(`^[0-9a-f]{32}$`)

// powershell runs a command and returns its trimmed output.
func powershell(t *testing.T, command string) string {
	t.Helper()
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", command).Output()
	require.NoError(t, err, "powershell %s", command)
	return strings.TrimSpace(string(out))
}

// TestWindowsCollectorLive (T-W3): on a real Windows host (winvm, CI's
// windows-latest), the id comes from MachineGuid, the wired hardware NIC
// counts whatever its locally administered bit, there is no container, and
// the DMI UUID never enters the fingerprint. The documented command gives the
// MachineGuid the id is derived from. Elevated, the firmware table parser
// agrees with Windows' own Win32_ComputerSystemProduct.UUID. No identifier is
// printed: shapes and equality only.
//
// REVERT-PROOF: applying the global-address rule to wired NICs (countsMAC
// returning `global` for every OS) drops winvm's VirtIO NIC, whose address is
// locally administered: "mac" leaves fingerprint-signals.
func TestWindowsCollectorLive(t *testing.T) {
	quietLog(t)
	s := newCollector().collect(context.Background())
	h := resolve(s, "", nil, runtime.GOOS, runtime.GOARCH)
	assert.Equal(t, SourceMachineGUID, h.IDSource)
	assert.Regexp(t, hex32, h.ID)
	assert.False(t, h.Container)
	assert.Contains(t, h.FingerprintSignals, "mac")
	assert.NotContains(t, h.FingerprintSignals, "dmi-uuid")
	assert.Len(t, h.Fingerprint, 64)

	_, counted, skipped := windowsMACs(defaultPortable())
	t.Logf("interfaces counted: %v; skipped: %v", counted, skipped)

	// The documented PowerShell that prints the MachineGuid the id is
	// derived from, as a reader copies it.
	guid := powershell(t, doctest.Block(t, "docs/host-identity.md", "src-windows"))
	assert.Equal(t, 36, len(guid), "the documented command prints a GUID")
	assert.True(t, appSpecificID(guid) == h.ID, "the recipe on the documented MachineGuid gives host.id")

	elevated := windows.GetCurrentProcessToken().IsElevated()
	if !elevated {
		t.Log("not elevated: the SMBIOS parser is not compared with Win32_ComputerSystemProduct")
		return
	}
	parsed, reason, _ := readSMBIOSUUID()
	wmi := strings.ToLower(powershell(t, "(Get-CimInstance Win32_ComputerSystemProduct).UUID"))
	if slices.Contains(placeholderUUIDs, wmi) {
		// winvm (QEMU without -uuid) reports all zeros: the parser must give
		// nothing, not the placeholder.
		t.Logf("Win32_ComputerSystemProduct.UUID is a placeholder; parser: %q", reason)
		assert.Empty(t, parsed)
		return
	}
	require.NotEmpty(t, parsed, "SMBIOS UUID not read: %s", reason)
	assert.True(t, parsed == wmi, "the SMBIOS parser's UUID (%d chars) differs from Win32_ComputerSystemProduct.UUID (%d chars)", len(parsed), len(wmi))
}

// TestRegistryReasonFailureOrAbsence: a key or value that does not exist is
// absence; access denied, a value of the wrong type, or any other registry
// error is a failure. The not-found and wrong-type errors are the ones the
// registry package returns for real reads on this host.
//
// REVERT-PROOF: returning failed=false from registryReason for every error
// fails the access-denied, wrong-type and other rows.
func TestRegistryReasonFailureOrAbsence(t *testing.T) {
	_, notFound := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Syver-hostinfo-test-no-such-key`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	require.Error(t, notFound)

	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	require.NoError(t, err)
	defer k.Close()
	_, _, noValue := k.GetStringValue("Syver-hostinfo-test-no-such-value")
	require.Error(t, noValue)
	// MachineGuid is a string: reading it as an integer is a wrong-type error.
	_, _, wrongType := k.GetIntegerValue("MachineGuid")
	require.Error(t, wrongType)

	for _, tt := range []struct {
		name       string
		err        error
		reason     string
		wantFailed bool
	}{
		{"key not found", notFound, "absent", false},
		{"value not found", noValue, "absent", false},
		{"access denied", windows.ERROR_ACCESS_DENIED, "permission denied", true},
		{"wrong type", wrongType, "unreadable", true},
		{"other", windows.ERROR_INVALID_DATA, "unreadable", true},
	} {
		reason, failed := registryReason(tt.err)
		assert.Equal(t, tt.reason, reason, tt.name)
		assert.Equal(t, tt.wantFailed, failed, tt.name)
	}
}
