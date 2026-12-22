package system

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"strings"
	"syscall"
	"testing"

	"github.com/shirou/gopsutil/v4/net"
	"gotest.tools/v3/assert"
)

// The buffers below are built from the documented layouts of
// MIB_TCPROW_OWNER_PID (24 bytes), MIB_TCP6ROW_OWNER_PID (56),
// MIB_UDPROW_OWNER_PID (12) and MIB_UDP6ROW_OWNER_PID (28), with literal
// offsets, not the decoder's constants, so the tests do not only prove that the
// code agrees with itself.

// dword is v as a little-endian DWORD.
func dword(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

// portDword is a port as a DWORD holding it in network order in its low 16 bits.
func portDword(p uint16) []byte { return []byte{byte(p >> 8), byte(p), 0, 0} }

func addr4(s string) []byte { a := netip.MustParseAddr(s).As4(); return a[:] }
func addr6(s string) []byte { a := netip.MustParseAddr(s).As16(); return a[:] }

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// tcp4Row is a MIB_TCPROW_OWNER_PID: state, local addr, local port, remote
// addr, remote port, pid.
func tcp4Row(state uint32, ip string, port uint16, pid uint32) []byte {
	return cat(dword(state), addr4(ip), portDword(port), dword(0), dword(0), dword(pid))
}

// tcp6Row is a MIB_TCP6ROW_OWNER_PID: local addr, local scope, local port,
// remote addr, remote scope, remote port, state, pid.
func tcp6Row(state uint32, ip string, port uint16, pid uint32) []byte {
	return cat(addr6(ip), dword(0), portDword(port), addr6("::"), dword(0), dword(0), dword(state), dword(pid))
}

func udp4Row(ip string, port uint16, pid uint32) []byte {
	return cat(addr4(ip), portDword(port), dword(pid))
}

func udp6Row(ip string, port uint16, pid uint32) []byte {
	return cat(addr6(ip), dword(0), portDword(port), dword(pid))
}

func table(rows ...[]byte) []byte { return cat(append([][]byte{dword(uint32(len(rows)))}, rows...)...) }

// TestDecodeIPHelperTables decodes hand-built tables of every layout.
//
// REVERT-PROOF: swap the two bytes of a port in iphlpPort, or read a pid at
// another offset, and the row's port or pid differs; remove the length check
// in tableRows and the truncated-buffer subtests get rows instead of an error.
func TestDecodeIPHelperTables(t *testing.T) {
	const listen, established = 2, 5
	type want struct {
		ip   string
		port uint32
		pid  int32
	}
	cases := []struct {
		name   string
		decode func([]byte) ([]net.ConnectionStat, error)
		buf    []byte
		status string
		family uint32
		want   []want
	}{
		{"tcp4", decodeTCP4, table(
			tcp4Row(listen, "0.0.0.0", 8080, 1234),
			tcp4Row(listen, "127.0.0.1", 135, 976)), "LISTEN", 2,
			[]want{{"0.0.0.0", 8080, 1234}, {"127.0.0.1", 135, 976}}},
		{"tcp6", decodeTCP6, table(
			tcp6Row(listen, "::", 8080, 1234),
			tcp6Row(listen, "::1", 135, 976),
			tcp6Row(listen, "::ffff:10.1.2.3", 7, 5)), "LISTEN", 23,
			[]want{{"::", 8080, 1234}, {"::1", 135, 976}, {"10.1.2.3", 7, 5}}},
		{"udp4", decodeUDP4, table(
			udp4Row("0.0.0.0", 5353, 1234),
			udp4Row("127.0.0.1", 53, 976)), "", 2,
			[]want{{"0.0.0.0", 5353, 1234}, {"127.0.0.1", 53, 976}}},
		{"udp6", decodeUDP6, table(
			udp6Row("::", 5353, 1234),
			udp6Row("::1", 53, 976)), "", 23,
			[]want{{"::", 5353, 1234}, {"::1", 53, 976}}},
		// A port above 255 puts a nonzero byte in both halves of its DWORD.
		{"high port and pid", decodeTCP4, table(tcp4Row(listen, "10.0.0.1", 65535, 0x01020304)), "LISTEN", 2,
			[]want{{"10.0.0.1", 65535, 0x01020304}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.decode(tc.buf)
			assert.NilError(t, err)
			assert.Equal(t, len(got), len(tc.want))
			for i, w := range tc.want {
				assert.Equal(t, got[i].Laddr.IP, w.ip)
				assert.Equal(t, got[i].Laddr.Port, w.port)
				assert.Equal(t, got[i].Pid, w.pid)
				assert.Equal(t, got[i].Status, tc.status)
				assert.Equal(t, got[i].Family, tc.family)
			}
		})
	}

	t.Run("a TCP row that is not listening is skipped", func(t *testing.T) {
		got, err := decodeTCP4(table(tcp4Row(established, "10.0.0.1", 80, 1), tcp4Row(listen, "10.0.0.1", 81, 2)))
		assert.NilError(t, err)
		assert.Equal(t, len(got), 1)
		assert.Equal(t, got[0].Laddr.Port, uint32(81))
		got, err = decodeTCP6(table(tcp6Row(established, "::1", 80, 1), tcp6Row(listen, "::1", 81, 2)))
		assert.NilError(t, err)
		assert.Equal(t, len(got), 1)
		assert.Equal(t, got[0].Laddr.Port, uint32(81))
	})

	t.Run("no rows is no rows and no error", func(t *testing.T) {
		for name, decode := range map[string]func([]byte) ([]net.ConnectionStat, error){
			"tcp4": decodeTCP4, "tcp6": decodeTCP6, "udp4": decodeUDP4, "udp6": decodeUDP6,
		} {
			got, err := decode(dword(0))
			assert.NilError(t, err, name)
			assert.Equal(t, len(got), 0, name)
		}
	})

	t.Run("a buffer one byte short of its rows is an error", func(t *testing.T) {
		for name, tc := range map[string]struct {
			decode func([]byte) ([]net.ConnectionStat, error)
			buf    []byte
		}{
			"tcp4": {decodeTCP4, table(tcp4Row(listen, "1.2.3.4", 1, 1), tcp4Row(listen, "1.2.3.4", 2, 1))},
			"tcp6": {decodeTCP6, table(tcp6Row(listen, "::", 1, 1), tcp6Row(listen, "::", 2, 1))},
			"udp4": {decodeUDP4, table(udp4Row("1.2.3.4", 1, 1), udp4Row("1.2.3.4", 2, 1))},
			"udp6": {decodeUDP6, table(udp6Row("::", 1, 1), udp6Row("::", 2, 1))},
		} {
			got, err := tc.decode(tc.buf[:len(tc.buf)-1])
			assert.Assert(t, err != nil, name)
			assert.Equal(t, len(got), 0, name)
			// The same buffer whole decodes.
			_, err = tc.decode(tc.buf)
			assert.NilError(t, err, name)
		}
	})

	t.Run("a buffer too short for dwNumEntries is an error", func(t *testing.T) {
		_, err := decodeTCP4([]byte{1, 0, 0})
		assert.Assert(t, err != nil)
	})

	t.Run("a huge dwNumEntries is an error, not an allocation", func(t *testing.T) {
		_, err := decodeUDP6(dword(0xffffffff))
		assert.Assert(t, err != nil)
	})
}

// TestReadTable drives the buffer loop with a fake call.
//
// REVERT-PROOF: return nil, nil on an unknown code and (c) fails; drop the
// retry and (a) fails; skip setting *size from the new buffer's length and (e)
// fails; drop the size checks and (f) fails or panics; treat size 0 as an empty
// table and (d) fails; drop the decode error and (g) fails.
func TestReadTable(t *testing.T) {
	good := table(udp4Row("0.0.0.0", 53, 7))
	fill := func(buf []byte, size *uint32) uint32 {
		copy(buf, good)
		*size = uint32(len(good))
		return 0
	}

	t.Run("(a) grows once and reads", func(t *testing.T) {
		calls := 0
		rows, err := readTable("GetExtendedUdpTable", "AF_INET", func(buf []byte, size *uint32) uint32 {
			calls++
			if len(buf) < len(good) {
				*size = uint32(len(good))
				return 122
			}
			return fill(buf, size)
		}, decodeUDP4)
		assert.NilError(t, err)
		assert.Equal(t, calls, 2)
		assert.Equal(t, len(rows), 1)
		assert.Equal(t, rows[0].Laddr.Port, uint32(53))
	})

	t.Run("(b) a table that keeps growing is an error after ten calls", func(t *testing.T) {
		calls := 0
		rows, err := readTable("GetExtendedUdpTable", "AF_INET", func(buf []byte, size *uint32) uint32 {
			calls++
			*size = uint32(len(buf)) + 100
			return 122
		}, decodeUDP4)
		assert.Assert(t, err != nil)
		assert.Equal(t, len(rows), 0)
		assert.Equal(t, calls, 10)
	})

	t.Run("(c) another code is an error wrapping it, naming the proc and family", func(t *testing.T) {
		rows, err := readTable("GetExtendedTcpTable", "AF_INET6", func([]byte, *uint32) uint32 { return 5 }, decodeTCP6)
		assert.Assert(t, err != nil)
		assert.Equal(t, len(rows), 0)
		assert.Assert(t, errors.Is(err, syscall.Errno(5)))
		assert.Assert(t, strings.Contains(err.Error(), "GetExtendedTcpTable") && strings.Contains(err.Error(), "AF_INET6"), err.Error())
	})

	t.Run("(d) size 0 on success is an error, not an empty table", func(t *testing.T) {
		rows, err := readTable("GetExtendedUdpTable", "AF_INET", func(_ []byte, size *uint32) uint32 {
			*size = 0
			return 0
		}, decodeUDP4)
		assert.Assert(t, err != nil)
		assert.Equal(t, len(rows), 0)
	})

	t.Run("(e) the retry is told its buffer's real length", func(t *testing.T) {
		calls := 0
		_, err := readTable("GetExtendedUdpTable", "AF_INET", func(buf []byte, size *uint32) uint32 {
			calls++
			if calls == 1 {
				*size = uint32(len(good))
				return 122
			}
			assert.Equal(t, *size, uint32(len(buf)), "the size argument of the second call")
			assert.Assert(t, len(buf) > len(good), "headroom")
			return fill(buf, size)
		}, decodeUDP4)
		assert.NilError(t, err)
		assert.Equal(t, calls, 2)
	})

	t.Run("(f) a size larger than the buffer, or fewer rows than dwNumEntries, is an error", func(t *testing.T) {
		rows, err := readTable("GetExtendedUdpTable", "AF_INET", func(buf []byte, size *uint32) uint32 {
			if len(buf) == 0 {
				*size = 12
				return 122
			}
			*size = uint32(len(buf)) + 1
			return 0
		}, decodeUDP4)
		assert.Assert(t, err != nil)
		assert.Equal(t, len(rows), 0)

		short := good[:len(good)-1]
		rows, err = readTable("GetExtendedUdpTable", "AF_INET", func(buf []byte, size *uint32) uint32 {
			if len(buf) == 0 {
				*size = uint32(len(short))
				return 122
			}
			copy(buf, short)
			*size = uint32(len(short))
			return 0
		}, decodeUDP4)
		assert.Assert(t, err != nil)
		assert.Equal(t, len(rows), 0)
	})

	t.Run("(g) a decode error is returned", func(t *testing.T) {
		boom := errors.New("boom")
		rows, err := readTable("GetExtendedUdpTable", "AF_INET", func(buf []byte, size *uint32) uint32 {
			if len(buf) == 0 {
				*size = 8
				return 122
			}
			*size = 8
			return 0
		}, func([]byte) ([]net.ConnectionStat, error) { return nil, boom })
		assert.Assert(t, errors.Is(err, boom))
		assert.Equal(t, len(rows), 0)
	})

	t.Run("an empty table is the header with no rows", func(t *testing.T) {
		rows, err := readTable("GetExtendedUdpTable", "AF_INET", func(buf []byte, size *uint32) uint32 {
			if len(buf) == 0 {
				*size = 4
				return 122
			}
			copy(buf, dword(0))
			*size = 4
			return 0
		}, decodeUDP4)
		assert.NilError(t, err)
		assert.Equal(t, len(rows), 0)
	})
}
