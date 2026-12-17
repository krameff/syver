package hostinfo

import (
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// smbiosEndOfTable is the SMBIOS structure type that ends the table.
const smbiosEndOfTable = 127

// parseRawSMBIOSData splits the buffer GetSystemFirmwareTable('RSMB') fills, a
// RawSMBIOSData: Used20CallingMethod, SMBIOSMajorVersion, SMBIOSMinorVersion,
// DmiRevision, a little-endian uint32 Length, then Length bytes of structure
// table. It refuses a Length past the end of buf.
func parseRawSMBIOSData(buf []byte) (table []byte, major, minor byte, err error) {
	if len(buf) < 8 {
		return nil, 0, 0, fmt.Errorf("smbios: %d bytes, shorter than the 8-byte header", len(buf))
	}
	n := binary.LittleEndian.Uint32(buf[4:8])
	if uint64(n) > uint64(len(buf)-8) {
		return nil, 0, 0, fmt.Errorf("smbios: header says %d bytes of table, %d present", n, len(buf)-8)
	}
	return buf[8 : 8+int(n)], buf[1], buf[2], nil
}

// parseSMBIOSType1UUID returns the System Information (type 1) UUID from a
// raw SMBIOS structure table, formatted as the OS tools print it, or "" if
// the table has no usable type 1 UUID. It never reads out of range.
//
// Each structure is a type byte, a length byte (the formatted area, header
// included, at least 4), a handle, the rest of the formatted area, then a
// string set ending in two NULs. The walk stops at type 127 or the end of the
// table. A length under 4, a formatted area past the end, or a string set with
// no double NUL before the end is an error. The UUID is the 16 bytes at
// offset 0x08 of type 1, so its length must be at least 0x18, as Linux's
// dmi_save_uuid requires.
//
// Byte order follows dmi_save_uuid in Linux's drivers/firmware/dmi_scan.c:
// from SMBIOS 2.6 the first three fields are stored little-endian, so bytes
// 0-3, 4-5 and 6-7 are swapped for display; before 2.6 the bytes print as
// stored. All 00 and all FF mean "not settable" and "not present", and give
// "".
func parseSMBIOSType1UUID(table []byte, major, minor byte) (string, error) {
	for off := 0; off < len(table); {
		if len(table)-off < 4 {
			return "", fmt.Errorf("smbios: truncated structure header at offset %d", off)
		}
		typ, length := table[off], int(table[off+1])
		if length < 4 {
			return "", fmt.Errorf("smbios: structure at offset %d has length %d, under 4", off, length)
		}
		if length > len(table)-off {
			return "", fmt.Errorf("smbios: structure at offset %d runs %d bytes past the end", off, length-(len(table)-off))
		}
		formatted := table[off : off+length]
		if typ == smbiosEndOfTable {
			return "", nil
		}
		if typ == 1 {
			if length < 0x08+16 {
				return "", nil
			}
			return formatSMBIOSUUID(formatted[0x08:0x18], major, minor), nil
		}
		end, err := stringSetEnd(table, off+length)
		if err != nil {
			return "", fmt.Errorf("smbios: structure at offset %d: %w", off, err)
		}
		off = end
	}
	return "", nil
}

// stringSetEnd returns the offset just past the string set that starts at
// start: two NULs end it. An empty set is just the two NULs.
func stringSetEnd(table []byte, start int) (int, error) {
	for i := start; i+1 < len(table); i++ {
		if table[i] == 0 && table[i+1] == 0 {
			return i + 2, nil
		}
	}
	return 0, errors.New("string set has no terminating double NUL")
}

// formatSMBIOSUUID writes 16 UUID bytes as lowercase 8-4-4-4-12, swapping
// the first three fields for SMBIOS 2.6 and later. All-00 and all-FF give "".
func formatSMBIOSUUID(b []byte, major, minor byte) string {
	allZero, allFF := true, true
	for _, c := range b {
		if c != 0x00 {
			allZero = false
		}
		if c != 0xFF {
			allFF = false
		}
	}
	if allZero || allFF {
		return ""
	}
	u := make([]byte, 16)
	copy(u, b)
	if uint16(major)<<8|uint16(minor) >= 0x0206 {
		u[0], u[1], u[2], u[3] = b[3], b[2], b[1], b[0]
		u[4], u[5] = b[5], b[4]
		u[6], u[7] = b[7], b[6]
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}

// ioregUUIDRe matches the IOPlatformUUID line of
// `ioreg -rd1 -c IOPlatformExpertDevice`:
//
//	"IOPlatformUUID" = "4C4C4544-0042-3510-8052-B4C04F4E3732"
var ioregUUIDRe = regexp.MustCompile(`^\s*"IOPlatformUUID"\s*=\s*"([^"]*)"\s*$`)

// parseIOPlatformUUID returns the platform UUID from ioreg's output,
// lowercased, or an error if there is none, more than one, or the value is not
// a canonical UUID or is a placeholder.
func parseIOPlatformUUID(out string) (string, error) {
	var found []string
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if m := ioregUUIDRe.FindStringSubmatch(line); m != nil {
			found = append(found, m[1])
		}
	}
	switch len(found) {
	case 0:
		return "", errors.New("ioreg: no IOPlatformUUID")
	case 1:
	default:
		return "", fmt.Errorf("ioreg: %d IOPlatformUUID lines", len(found))
	}
	u, reason := validUUID(found[0])
	if u == "" {
		return "", fmt.Errorf("ioreg: IOPlatformUUID is %s", reason)
	}
	return u, nil
}

// The InterfaceAndOperStatusFlags bits of a Windows MIB_IF_ROW2.
const (
	ifFlagHardwareInterface = 0x01
	ifFlagFilterInterface   = 0x02
)

// isPhysicalWindowsIf reports whether a Windows interface is hardware-backed:
// HardwareInterface set and FilterInterface clear.
func isPhysicalWindowsIf(flags uint8) bool {
	return flags&ifFlagHardwareInterface != 0 && flags&ifFlagFilterInterface == 0
}
