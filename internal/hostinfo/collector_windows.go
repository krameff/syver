//go:build windows

package hostinfo

import (
	"context"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// windowsCollector reads MachineGuid and ContainerType from the registry, the
// SMBIOS system UUID from the firmware table, and which interfaces are
// hardware-backed from GetIfEntry2Ex. Each is readable by a standard user.
// How they combine is in windowsrules.go, untagged, so it is tested on every
// OS.
type windowsCollector struct{}

func newCollector() collector { return windowsCollector{} }

// rsmbProvider is the 'RSMB' firmware table provider signature.
const rsmbProvider = 0x52534D42

// ifTypeIEEE80211 is IF_TYPE_IEEE80211, a wireless interface.
const ifTypeIEEE80211 = 71

// smbiosSizeCap bounds the firmware table buffer.
const smbiosSizeCap = 1 << 20

var procGetSystemFirmwareTable = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemFirmwareTable")

func (windowsCollector) collect(context.Context) Signals {
	return collectWindows(windowsSources{
		container:   windowsContainer,
		machineGUID: readMachineGUID,
		smbiosUUID:  readSMBIOSUUID,
		macs: func(p portable) []string {
			macs, _, _ := windowsMACs(p)
			return macs
		},
	}, defaultPortable())
}

// windowsContainer reports whether HKLM\SYSTEM\CurrentControlSet\Control has
// a ContainerType value, which Windows sets inside a container.
func windowsContainer() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return false
	}
	defer k.Close()
	// Any type of value marks a container; a nil buffer only asks its size.
	_, _, err = k.GetValue("ContainerType", nil)
	return err == nil
}

// readMachineGUID reads HKLM\SOFTWARE\Microsoft\Cryptography MachineGuid from
// the 64-bit view, and validates it.
func readMachineGUID() (guid, reason string, failed bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		reason, failed = registryReason(err)
		return "", reason, failed
	}
	defer k.Close()
	v, _, err := k.GetStringValue("MachineGuid")
	if err != nil {
		reason, failed = registryReason(err)
		return "", reason, failed
	}
	guid, reason = validUUID(v)
	return guid, reason, false
}

// registryReason is the reason a registry read failed, and whether that is a
// failure. Only a missing key or value is absence. Anything else (access
// denied, a value of the wrong type, any other error) is a failure: the key
// is readable by every user on a normal install.
func registryReason(err error) (reason string, failed bool) {
	switch {
	case errors.Is(err, registry.ErrNotExist):
		return reasonAbsent, false
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return reasonPermission, true
	}
	return reasonUnreadable, true
}

// readSMBIOSUUID reads the raw SMBIOS table through
// GetSystemFirmwareTable('RSMB'): a size query, then a buffer of that size,
// refusing a size over smbiosSizeCap; then the type 1 UUID, validated. The
// call failing is a failure; a table it returns that holds no usable UUID is
// absence.
func readSMBIOSUUID() (uuid, reason string, failed bool) {
	buf, err := firmwareTable()
	if err != nil {
		return "", reasonUnreadable, true
	}
	table, major, minor, err := parseRawSMBIOSData(buf)
	if err != nil {
		return "", "not a valid smbios table", false
	}
	u, err := parseSMBIOSType1UUID(table, major, minor)
	if err != nil {
		return "", "not a valid smbios table", false
	}
	if u == "" {
		return "", "absent or placeholder value", false
	}
	uuid, reason = validUUID(u)
	return uuid, reason, false
}

func firmwareTable() ([]byte, error) {
	if err := procGetSystemFirmwareTable.Find(); err != nil {
		return nil, err
	}
	n, _, err := procGetSystemFirmwareTable.Call(rsmbProvider, 0, 0, 0)
	if n == 0 {
		return nil, fmt.Errorf("GetSystemFirmwareTable size query: %w", err)
	}
	if n > smbiosSizeCap {
		return nil, fmt.Errorf("GetSystemFirmwareTable: %d bytes, over the %d cap", n, smbiosSizeCap)
	}
	buf := make([]byte, n)
	got, _, err := procGetSystemFirmwareTable.Call(rsmbProvider, 0, uintptr(unsafe.Pointer(&buf[0])), n)
	if got == 0 || got > n {
		return nil, fmt.Errorf("GetSystemFirmwareTable: %w", err)
	}
	return buf[:got], nil
}

// windowsMACs returns the counted MACs, and the names of the interfaces
// counted and skipped, for the live test's log.
func windowsMACs(p portable) (macs, counted, skipped []string) {
	ifs, err := p.interfaces()
	if err != nil {
		return nil, nil, nil
	}
	for _, ifc := range ifs {
		row := windows.MibIfRow2{InterfaceIndex: uint32(ifc.Index)}
		if err := windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &row); err != nil {
			skipped = append(skipped, ifc.Name)
			continue
		}
		if isPhysicalWindowsIf(row.InterfaceAndOperStatusFlags) && countsMAC("windows", row.Type == ifTypeIEEE80211, ifc.HardwareAddr) {
			macs = append(macs, ifc.HardwareAddr.String())
			counted = append(counted, ifc.Name)
		} else {
			skipped = append(skipped, ifc.Name)
		}
	}
	return macs, counted, skipped
}
