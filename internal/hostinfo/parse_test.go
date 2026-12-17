package hostinfo

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// uuidBytes are the 16 type 1 bytes the built tables carry, as stored.
var uuidBytes = []byte{0x10, 0x2a, 0x3e, 0x8f, 0x7c, 0x5b, 0x9e, 0x4d, 0xa1, 0xf2, 0x03, 0xc4, 0xd5, 0xe6, 0xf7, 0x08}

// smbiosStruct builds one SMBIOS structure: type, length, a zero handle, the
// rest of the formatted area from body (padded or cut to length), then the
// strings and the double NUL.
func smbiosStruct(typ byte, length int, body []byte, strs ...string) []byte {
	b := []byte{typ, byte(length), 0, 0}
	f := make([]byte, length-4)
	copy(f, body)
	b = append(b, f...)
	if len(strs) == 0 {
		return append(b, 0, 0)
	}
	for _, s := range strs {
		b = append(b, s...)
		b = append(b, 0)
	}
	return append(b, 0)
}

// type1 is a type 1 structure of the given length with uuid at offset 0x08.
func type1(length int, uuid []byte) []byte {
	body := make([]byte, 0x19)
	body[0x04-4] = 1 // manufacturer string index
	copy(body[0x08-4:], uuid)
	return smbiosStruct(1, length, body, "Syver Test Co")
}

func concat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var (
	type0   = smbiosStruct(0, 0x18, nil, "Vendor", "1.0")
	type127 = smbiosStruct(127, 4, nil)
)

// TestParseSMBIOSType1UUID (T-P1).
//
// The winvm row is testdata/winvm-rsmb.bin: the RawSMBIOSData buffer
// GetSystemFirmwareTable('RSMB') returned in the winvm guest (Windows Server
// 2025 under QEMU), captured 2026-12-16 with the type 1 UUID bytes replaced in
// the guest by uuidBytes and every string's characters replaced by 'x' (same
// lengths), so no machine's identifiers are in the file; the structure walk is
// the guest's.
//
// REVERT-PROOF: dropping the version condition on the swap (always swapping)
// fails the "2.5 no swap" row; never swapping fails the "2.6" and winvm rows.
func TestParseSMBIOSType1UUID(t *testing.T) {
	const swapped = "8f3e2a10-5b7c-4d9e-a1f2-03c4d5e6f708"
	const asStored = "102a3e8f-7c5b-9e4d-a1f2-03c4d5e6f708"
	tests := []struct {
		name         string
		table        []byte
		major, minor byte
		want         string
		wantErr      string
	}{
		{"2.6 swaps", concat(type0, type1(0x1b, uuidBytes), type127), 2, 6, swapped, ""},
		{"3.0 swaps", concat(type0, type1(0x1b, uuidBytes), type127), 3, 0, swapped, ""},
		{"2.5 no swap", concat(type0, type1(0x19, uuidBytes), type127), 2, 5, asStored, ""},
		{"no type 1", concat(type0, type127), 2, 8, "", ""},
		{"type 1 after end of table", concat(type0, type127, type1(0x1b, uuidBytes)), 2, 8, "", ""},
		{"no end marker", concat(type0, type1(0x1b, uuidBytes)), 2, 8, swapped, ""},
		{"short type 1 (0x17)", concat(type0, type1(0x17, uuidBytes), type127), 2, 8, "", ""},
		{"type 1 length 0x18 holds the UUID", concat(type0, type1(0x18, uuidBytes), type127), 2, 8, swapped, ""},
		{"all 00", concat(type1(0x1b, make([]byte, 16)), type127), 2, 8, "", ""},
		{"all FF", concat(type1(0x1b, []byte(strings.Repeat("\xff", 16))), type127), 2, 8, "", ""},
		{"truncated formatted area", concat(type0, type1(0x1b, uuidBytes)[:10]), 2, 8, "", "past the end"},
		{"missing double NUL", concat(type0[:len(type0)-1]), 2, 8, "", "double NUL"},
		{"length under 4", concat([]byte{0, 3, 0, 0, 0, 0}, type1(0x1b, uuidBytes)), 2, 8, "", "under 4"},
		{"truncated header", []byte{1, 0x1b}, 2, 8, "", "truncated structure header"},
		{"empty", nil, 2, 8, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSMBIOSType1UUID(tt.table, tt.major, tt.minor)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Empty(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("winvm capture", func(t *testing.T) {
		buf, err := os.ReadFile(filepath.Join("testdata", "winvm-rsmb.bin"))
		require.NoError(t, err)
		table, major, minor, err := parseRawSMBIOSData(buf)
		require.NoError(t, err)
		got, err := parseSMBIOSType1UUID(table, major, minor)
		require.NoError(t, err)
		assert.Equal(t, swapped, got)
	})
}

// TestParseRawSMBIOSData: the 8-byte header's Length must fit the buffer.
//
// REVERT-PROOF: dropping the Length check makes "length past the end" panic.
func TestParseRawSMBIOSData(t *testing.T) {
	table := concat(type1(0x1b, uuidBytes), type127)
	buf := make([]byte, 8, 8+len(table))
	buf[1], buf[2] = 3, 0
	binary.LittleEndian.PutUint32(buf[4:], uint32(len(table)))
	buf = append(buf, table...)
	got, major, minor, err := parseRawSMBIOSData(buf)
	require.NoError(t, err)
	assert.Equal(t, table, got)
	assert.Equal(t, byte(3), major)
	assert.Equal(t, byte(0), minor)

	binary.LittleEndian.PutUint32(buf[4:], uint32(len(table)+1))
	_, _, _, err = parseRawSMBIOSData(buf)
	assert.ErrorContains(t, err, "present")
	_, _, _, err = parseRawSMBIOSData(buf[:7])
	assert.ErrorContains(t, err, "shorter than the 8-byte header")
}

// ioregSample is the shape of `ioreg -rd1 -c IOPlatformExpertDevice` output,
// with an invented UUID and serial.
const ioregSample = `+-o MacBookPro16,1  <class IOPlatformExpertDevice, id 0x100000110, registered, matched, active, busy 0 (175 ms), retain 39>
    {
      "IOPolledInterface" = "AppleARMWatchdogTimerHibernateHandler is not serializable"
      "IOPlatformSerialNumber" = "C00000000000"
      "IOPlatformUUID" = "8F3E2A10-5B7C-4D9E-A1F2-03C4D5E6F708"
      "model" = <"MacBookPro16,1">
    }
`

// TestParseIOPlatformUUID (T-P2).
//
// REVERT-PROOF: returning found[0] without validUUID fails the "not a UUID"
// and "placeholder" rows.
func TestParseIOPlatformUUID(t *testing.T) {
	got, err := parseIOPlatformUUID(ioregSample)
	require.NoError(t, err)
	assert.Equal(t, testDMIUUID, got)

	got, err = parseIOPlatformUUID(strings.ReplaceAll(ioregSample, "\n", "\r\n"))
	require.NoError(t, err)
	assert.Equal(t, testDMIUUID, got, "CRLF")

	for name, out := range map[string]string{
		"absent":      strings.ReplaceAll(ioregSample, `"IOPlatformUUID"`, `"IOPlatformUUIDX"`),
		"malformed":   strings.ReplaceAll(ioregSample, `"IOPlatformUUID" = "`, `"IOPlatformUUID" = `),
		"two matches": ioregSample + `      "IOPlatformUUID" = "8F3E2A10-5B7C-4D9E-A1F2-03C4D5E6F708"` + "\n",
		"not a UUID":  strings.ReplaceAll(ioregSample, "8F3E2A10-5B7C-4D9E-A1F2-03C4D5E6F708", "not-a-uuid"),
		"placeholder": strings.ReplaceAll(ioregSample, "8F3E2A10-5B7C-4D9E-A1F2-03C4D5E6F708", "00000000-0000-0000-0000-000000000000"),
		"empty":       "",
	} {
		got, err := parseIOPlatformUUID(out)
		assert.Error(t, err, name)
		assert.Empty(t, got, name)
	}
}

// TestIsPhysicalWindowsIf (T-P3).
//
// REVERT-PROOF: ignoring the filter bit fails the "hardware and filter" row.
func TestIsPhysicalWindowsIf(t *testing.T) {
	assert.True(t, isPhysicalWindowsIf(0x01), "hardware")
	assert.False(t, isPhysicalWindowsIf(0x03), "hardware and filter")
	assert.False(t, isPhysicalWindowsIf(0x02), "filter")
	assert.False(t, isPhysicalWindowsIf(0x00), "neither")
	assert.True(t, isPhysicalWindowsIf(0x05), "other bits do not matter")
}
