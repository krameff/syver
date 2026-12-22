//go:build windows

package system

import (
	"fmt"
	"unsafe"

	"github.com/shirou/gopsutil/v4/net"
	"golang.org/x/sys/windows"
)

var (
	iphlpapi                = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
	procGetExtendedUdpTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

const (
	// TCP_TABLE_OWNER_PID_LISTENER: the listening TCP sockets, with their
	// owning process.
	tcpTableOwnerPidListener = 3
	// UDP_TABLE_OWNER_PID: every UDP socket, with its owning process.
	udpTableOwnerPid = 1
)

// iphlpTable says how to read one of the four kinds GetPorts asks for.
type iphlpTable struct {
	proc   *windows.LazyProc
	family uintptr // AF_INET or AF_INET6
	class  uintptr // the table class
	label  string  // the family, for an error
	decode func([]byte) ([]net.ConnectionStat, error)
}

var iphlpTables = map[string]iphlpTable{
	"tcp4": {procGetExtendedTcpTable, windows.AF_INET, tcpTableOwnerPidListener, "AF_INET", decodeTCP4},
	"tcp6": {procGetExtendedTcpTable, windows.AF_INET6, tcpTableOwnerPidListener, "AF_INET6", decodeTCP6},
	"udp4": {procGetExtendedUdpTable, windows.AF_INET, udpTableOwnerPid, "AF_INET", decodeUDP4},
	"udp6": {procGetExtendedUdpTable, windows.AF_INET6, udpTableOwnerPid, "AF_INET6", decodeUDP6},
}

// iphlpCall is the one call into IP Helper: it asks proc for the table of the
// given family and class, unsorted, and returns the Windows error code. It is
// a var so a test can make a table fail.
var iphlpCall = callIPHelper

func callIPHelper(proc *windows.LazyProc, family, class uintptr, buf []byte, size *uint32) uint32 {
	// unsafe.SliceData of an empty buffer is nil, so the first call passes NULL
	// and Windows answers with the size it needs. The conversions are written
	// inside the Call argument list, which is what keeps buf and size alive
	// and in place for the duration of the call.
	r, _, _ := proc.Call(
		uintptr(unsafe.Pointer(unsafe.SliceData(buf))),
		uintptr(unsafe.Pointer(size)),
		0, // bOrder: unsorted
		family,
		class,
		0, // Reserved
	)
	return uint32(r)
}

// defaultConnections reads one socket table through IP Helper and returns
// every failure: a table Windows does not return is an error, never an empty
// table. kind is "tcp4", "tcp6", "udp4" or "udp6"; any other kind is an error.
// TCP uses the listener-only class, so every row is a listening socket.
// gopsutil's own Windows reader is not used: it skips a table it cannot read
// and reports no error, so a port in that table would read as not listening.
func defaultConnections(kind string) ([]net.ConnectionStat, error) {
	t, ok := iphlpTables[kind]
	if !ok {
		return nil, fmt.Errorf("port: unknown connection kind %q", kind)
	}
	name := t.proc.Name
	if err := t.proc.Find(); err != nil {
		return nil, fmt.Errorf("%s(%s): %w", name, t.label, err)
	}
	return readTable(name, t.label, func(buf []byte, size *uint32) uint32 {
		return iphlpCall(t.proc, t.family, t.class, buf, size)
	}, t.decode)
}

// osTablesLikeWindows is true because Windows lists a socket on [::] that also
// accepts IPv4 in its IPv4 table too, as 0.0.0.0, leaves an IPv6-only one out
// of it, and lists a socket on an IPv4-mapped address in its IPv4 table only.
// GetPorts has nothing to detect or add; DefPort answers the IPv6 keys with
// "unable to confirm" where that last fact matters (ErrPortUnconfirmed).
const osTablesLikeWindows = true
