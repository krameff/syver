package system

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"syscall"

	"github.com/shirou/gopsutil/v4/net"
)

// This file reads the tables GetExtendedTcpTable and GetExtendedUdpTable
// return. It has no build tag and no unsafe so its buffer loop and decoders run
// everywhere; the call itself is in port_conns_windows.go.

const (
	// errInsufficientBuffer is ERROR_INSUFFICIENT_BUFFER: the buffer was too
	// small and the size argument now holds the size the table needs.
	errInsufficientBuffer = 122

	// tableMaxCalls bounds readTable's calls: the first one only learns the
	// size, and a table that keeps growing between calls must not loop forever.
	tableMaxCalls = 10

	// tableHeadroom is added to the size Windows reports so a table that grows
	// by a few rows between two calls does not use up the retries.
	tableHeadroom = 4096

	// tableHeader is the size of dwNumEntries, which starts every table.
	tableHeader = 4

	// mibTCPStateListen is MIB_TCP_STATE_LISTEN.
	mibTCPStateListen = 2

	// Row sizes, in bytes, of MIB_TCPROW_OWNER_PID, MIB_TCP6ROW_OWNER_PID,
	// MIB_UDPROW_OWNER_PID and MIB_UDP6ROW_OWNER_PID.
	tcp4RowSize = 24
	tcp6RowSize = 56
	udp4RowSize = 12
	udp6RowSize = 28

	// Windows' own values for the Family and Type of a net.ConnectionStat, so
	// a decoded row is the same on every OS.
	winAFInet    = 2
	winAFInet6   = 23
	winSockStrm  = 1
	winSockDgram = 2
)

// readTable calls call until the buffer is large enough, at most tableMaxCalls
// times, and decodes the result. call has the shape of GetExtendedTcpTable
// without its fixed arguments: it fills buf, reads and writes *size, and
// returns the Windows error code. name and family label an error. It never
// returns a partial table: every failure is an error, and an empty table is
// only the four-byte header with no rows.
func readTable(name, family string, call func(buf []byte, size *uint32) uint32,
	decode func([]byte) ([]net.ConnectionStat, error)) ([]net.ConnectionStat, error) {
	var buf []byte
	for range tableMaxCalls {
		size := uint32(len(buf))
		switch code := call(buf, &size); code {
		case 0:
			if int64(size) > int64(len(buf)) {
				return nil, fmt.Errorf("%s(%s): returned a table of %d bytes into a buffer of %d",
					name, family, size, len(buf))
			}
			if size < tableHeader {
				return nil, fmt.Errorf("%s(%s): returned %d bytes, too few for a table", name, family, size)
			}
			rows, err := decode(buf[:size])
			if err != nil {
				return nil, fmt.Errorf("%s(%s): %w", name, family, err)
			}
			return rows, nil
		case errInsufficientBuffer:
			// The size argument is what the caller must now allocate; the next
			// call must be told the buffer's real length, headroom included.
			buf = make([]byte, int(size)+tableHeadroom)
		default:
			return nil, fmt.Errorf("%s(%s): %w", name, family, syscall.Errno(code))
		}
	}
	return nil, fmt.Errorf("%s(%s): the table kept growing; gave up after %d calls", name, family, tableMaxCalls)
}

// tableRows checks b is a table of rowSize-byte rows and returns the rows. A
// buffer shorter than its dwNumEntries claims is an error, never a partial
// table.
func tableRows(b []byte, rowSize int) ([][]byte, error) {
	if len(b) < tableHeader {
		return nil, fmt.Errorf("table of %d bytes has no dwNumEntries", len(b))
	}
	n := uint64(binary.LittleEndian.Uint32(b))
	if need := uint64(tableHeader) + n*uint64(rowSize); need > uint64(len(b)) {
		return nil, fmt.Errorf("table of %d bytes holds fewer than its %d rows of %d bytes", len(b), n, rowSize)
	}
	var rows [][]byte
	for i := range int(n) {
		start := tableHeader + i*rowSize
		rows = append(rows, b[start:start+rowSize])
	}
	return rows, nil
}

// iphlpPort reads a port from the low 16 bits of a DWORD, which holds it in
// network order.
func iphlpPort(b []byte) uint32 { return uint32(binary.BigEndian.Uint16(b)) }

// iphlpAddr4 formats an IPv4 address held as its four bytes in network order.
func iphlpAddr4(b []byte) string { return netip.AddrFrom4([4]byte(b)).String() }

// iphlpAddr6 formats an IPv6 address held as its sixteen bytes in network
// order. An IPv4-mapped address prints in dotted form, as the Linux table
// reader prints it.
func iphlpAddr6(b []byte) string { return netip.AddrFrom16([16]byte(b)).Unmap().String() }

// decodeTCP4 decodes a MIB_TCPTABLE_OWNER_PID. Rows that are not listening are
// skipped, and the rest get Status "LISTEN".
func decodeTCP4(b []byte) ([]net.ConnectionStat, error) {
	rows, err := tableRows(b, tcp4RowSize)
	if err != nil {
		return nil, err
	}
	var out []net.ConnectionStat
	for _, r := range rows {
		if binary.LittleEndian.Uint32(r[0:]) != mibTCPStateListen {
			continue
		}
		out = append(out, net.ConnectionStat{
			Family: winAFInet,
			Type:   winSockStrm,
			Laddr:  net.Addr{IP: iphlpAddr4(r[4:8]), Port: iphlpPort(r[8:10])},
			Status: "LISTEN",
			Pid:    int32(binary.LittleEndian.Uint32(r[20:])),
		})
	}
	return out, nil
}

// decodeTCP6 decodes a MIB_TCP6TABLE_OWNER_PID, as decodeTCP4 does.
func decodeTCP6(b []byte) ([]net.ConnectionStat, error) {
	rows, err := tableRows(b, tcp6RowSize)
	if err != nil {
		return nil, err
	}
	var out []net.ConnectionStat
	for _, r := range rows {
		if binary.LittleEndian.Uint32(r[48:]) != mibTCPStateListen {
			continue
		}
		out = append(out, net.ConnectionStat{
			Family: winAFInet6,
			Type:   winSockStrm,
			Laddr:  net.Addr{IP: iphlpAddr6(r[0:16]), Port: iphlpPort(r[20:22])},
			Status: "LISTEN",
			Pid:    int32(binary.LittleEndian.Uint32(r[52:])),
		})
	}
	return out, nil
}

// decodeUDP4 decodes a MIB_UDPTABLE_OWNER_PID. A UDP row has no state, so
// Status is empty and every row is kept.
func decodeUDP4(b []byte) ([]net.ConnectionStat, error) {
	rows, err := tableRows(b, udp4RowSize)
	if err != nil {
		return nil, err
	}
	var out []net.ConnectionStat
	for _, r := range rows {
		out = append(out, net.ConnectionStat{
			Family: winAFInet,
			Type:   winSockDgram,
			Laddr:  net.Addr{IP: iphlpAddr4(r[0:4]), Port: iphlpPort(r[4:6])},
			Pid:    int32(binary.LittleEndian.Uint32(r[8:])),
		})
	}
	return out, nil
}

// decodeUDP6 decodes a MIB_UDP6TABLE_OWNER_PID, as decodeUDP4 does.
func decodeUDP6(b []byte) ([]net.ConnectionStat, error) {
	rows, err := tableRows(b, udp6RowSize)
	if err != nil {
		return nil, err
	}
	var out []net.ConnectionStat
	for _, r := range rows {
		out = append(out, net.ConnectionStat{
			Family: winAFInet6,
			Type:   winSockDgram,
			Laddr:  net.Addr{IP: iphlpAddr6(r[0:16]), Port: iphlpPort(r[20:22])},
			Pid:    int32(binary.LittleEndian.Uint32(r[24:])),
		})
	}
	return out, nil
}
