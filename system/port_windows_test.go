//go:build windows

package system

import (
	"encoding/binary"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"

	gnet "github.com/shirou/gopsutil/v4/net"
	"golang.org/x/sys/windows"
	"gotest.tools/v3/assert"

	"github.com/krameff/syver/util"
)

func portString(p uint32) string { return strconv.FormatUint(uint64(p), 10) }

func tcpListen(t *testing.T, network, addr string) uint32 {
	t.Helper()
	l, err := net.Listen(network, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return uint32(l.Addr().(*net.TCPAddr).Port)
}

func udpListen(t *testing.T, network, addr string) uint32 {
	t.Helper()
	c, err := net.ListenPacket(network, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return uint32(c.LocalAddr().(*net.UDPAddr).Port)
}

// mappedListen binds a socket to [::ffff:127.0.0.1]:0 with IPV6_V6ONLY off, as
// Go's net package cannot: it turns ::ffff:a.b.c.d into an IPv4 address.
// proto is IPPROTO_TCP or IPPROTO_UDP.
func mappedListen(t *testing.T, proto int) uint32 {
	t.Helper()
	typ := windows.SOCK_STREAM
	if proto == windows.IPPROTO_UDP {
		typ = windows.SOCK_DGRAM
	}
	fd, err := windows.Socket(windows.AF_INET6, typ, proto)
	if err != nil {
		t.Skipf("no IPv6 sockets: %v", err)
	}
	t.Cleanup(func() { _ = windows.Closesocket(fd) })
	if err := windows.SetsockoptInt(fd, windows.IPPROTO_IPV6, windows.IPV6_V6ONLY, 0); err != nil {
		t.Fatal(err)
	}
	if err := windows.Bind(fd, &windows.SockaddrInet6{Addr: [16]byte{10: 0xff, 11: 0xff, 12: 127, 15: 1}}); err != nil {
		t.Fatal(err)
	}
	if proto == windows.IPPROTO_TCP {
		if err := windows.Listen(fd, 8); err != nil {
			t.Fatal(err)
		}
	}
	sa, err := windows.Getsockname(fd)
	if err != nil {
		t.Fatal(err)
	}
	return uint32(sa.(*windows.SockaddrInet6).Port)
}

// ownedBy reports whether entries holds a row on ip owned by this process.
func ownedBy(entries []gnet.ConnectionStat, ip string) bool {
	for _, e := range entries {
		if e.Laddr.IP == ip && e.Pid == int32(os.Getpid()) {
			return true
		}
	}
	return false
}

// TestGetPortsWindowsSockets opens real sockets and reads them back through
// the real IP Helper reader.
//
// REVERT-PROOF: (a) set defaultConnections to gopsutil's ConnectionsWithoutUids:
// GetPorts errors "not implemented yet". (b) set osTablesLikeWindows to false in
// port_conns_windows.go, or remove the guard in GetPorts: wildcardV6OnlyFn is
// called for the IPv6-only socket and a sock_diag line is logged, and the
// mapped socket's tcp6:P reads false instead of "unable to confirm".
func TestGetPortsWindowsSockets(t *testing.T) {
	calls := map[uint8]int{}
	fakeV6Only(t, nil, nil, calls)
	logged := capturePortLog(t)

	dualTCP := tcpListen(t, "tcp", ":0")
	v6TCP := tcpListen(t, "tcp6", "[::]:0")
	v4TCP := tcpListen(t, "tcp4", "127.0.0.1:0")
	loopTCP := tcpListen(t, "tcp6", "[::1]:0")
	dualUDP := udpListen(t, "udp", ":0")
	v6UDP := udpListen(t, "udp6", "[::]:0")
	mappedTCP := mappedListen(t, windows.IPPROTO_TCP)
	mappedUDP := mappedListen(t, windows.IPPROTO_UDP)

	ports, err := GetPorts()
	assert.NilError(t, err)

	key := func(prefix string, port uint32) string { return prefix + ":" + portString(port) }
	has := func(prefix string, port uint32, ip string) bool { return ownedBy(ports[key(prefix, port)], ip) }
	absent := func(prefix string, port uint32) bool { _, ok := ports[key(prefix, port)]; return !ok }

	assert.Assert(t, has("tcp", dualTCP, "0.0.0.0"), "dual-stack TCP under tcp")
	assert.Assert(t, has("tcp6", dualTCP, "::"), "dual-stack TCP under tcp6")
	assert.Assert(t, has("udp", dualUDP, "0.0.0.0"), "dual-stack UDP under udp")
	assert.Assert(t, has("udp6", dualUDP, "::"), "dual-stack UDP under udp6")
	assert.Assert(t, has("tcp6", v6TCP, "::") && absent("tcp", v6TCP), "IPv6-only TCP under tcp6 only")
	assert.Assert(t, has("udp6", v6UDP, "::") && absent("udp", v6UDP), "IPv6-only UDP under udp6 only")
	assert.Assert(t, has("tcp", v4TCP, "127.0.0.1") && absent("tcp6", v4TCP), "127.0.0.1 under tcp only")
	assert.Assert(t, has("tcp6", loopTCP, "::1") && absent("tcp", loopTCP), "::1 under tcp6 only")
	assert.Assert(t, has("tcp", mappedTCP, "127.0.0.1") && absent("tcp6", mappedTCP), "mapped TCP under tcp only")
	assert.Assert(t, has("udp", mappedUDP, "127.0.0.1") && absent("udp6", mappedUDP), "mapped UDP under udp only")
	assert.DeepEqual(t, calls, map[uint8]int{})
	assert.Equal(t, strings.Contains(logged.String(), "IPV6_V6ONLY"), false, logged.String())

	sys := &System{}
	for _, tc := range []struct {
		network string
		port    uint32
	}{
		{"tcp6", dualTCP}, {"udp6", dualUDP},
	} {
		p := NewDefPort(t.Context(), tc.network+":"+portString(tc.port), sys, util.Config{})
		listening, err := p.Listening()
		assert.NilError(t, err, tc.network)
		assert.Equal(t, listening, true, tc.network)
		ips, err := p.IP()
		assert.NilError(t, err, tc.network)
		assert.DeepEqual(t, ips, []string{"::"})
	}
	for _, tc := range []struct {
		network string
		port    uint32
	}{
		{"tcp6", mappedTCP}, {"udp6", mappedUDP}, {"tcp6", v4TCP},
	} {
		p := NewDefPort(t.Context(), tc.network+":"+portString(tc.port), sys, util.Config{})
		_, err := p.Listening()
		assert.Assert(t, errors.Is(err, ErrPortUnconfirmed), "%s:%d: %v", tc.network, tc.port, err)
	}
}

// TestGetPortsWindowsTableError makes the real reader's IPv6 TCP table fail,
// and checks that every port check on that host fails with it instead of
// reading the table as empty.
//
// REVERT-PROOF: make defaultConnections return nil, nil when readTable fails
// (gopsutil's behaviour): GetPorts has no error and Listening is false in both
// subtests.
func TestGetPortsWindowsTableError(t *testing.T) {
	open := tcpListen(t, "tcp4", "127.0.0.1:0")

	for _, tc := range []struct {
		name string
		hook func(real func(*windows.LazyProc, uintptr, uintptr, []byte, *uint32) uint32,
			proc *windows.LazyProc, family, class uintptr, buf []byte, size *uint32) uint32
		is error
	}{
		{"access denied", func(_ func(*windows.LazyProc, uintptr, uintptr, []byte, *uint32) uint32,
			_ *windows.LazyProc, _, _ uintptr, _ []byte, _ *uint32) uint32 {
			return uint32(windows.ERROR_ACCESS_DENIED)
		}, syscall.Errno(windows.ERROR_ACCESS_DENIED)},
		{"a buffer one row short of its dwNumEntries", func(real func(*windows.LazyProc, uintptr, uintptr, []byte, *uint32) uint32,
			proc *windows.LazyProc, family, class uintptr, buf []byte, size *uint32) uint32 {
			code := real(proc, family, class, buf, size)
			if code == 0 && *size >= 4 {
				binary.LittleEndian.PutUint32(buf, binary.LittleEndian.Uint32(buf)+1)
			}
			return code
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			realCall := iphlpCall
			iphlpCall = func(proc *windows.LazyProc, family, class uintptr, buf []byte, size *uint32) uint32 {
				if proc == procGetExtendedTcpTable && family == windows.AF_INET6 {
					return tc.hook(realCall, proc, family, class, buf, size)
				}
				return realCall(proc, family, class, buf, size)
			}
			t.Cleanup(func() { iphlpCall = realCall })

			_, err := GetPorts()
			assert.Assert(t, err != nil)
			if tc.is != nil {
				assert.Assert(t, errors.Is(err, tc.is), "%v", err)
			}
			sys := &System{}
			for _, port := range []string{"tcp:" + portString(open), "tcp6:" + portString(open)} {
				p := NewDefPort(t.Context(), port, sys, util.Config{})
				listening, err := p.Listening()
				assert.Assert(t, err != nil, "%s: listening %v with no error", port, listening)
			}
		})
	}
}
