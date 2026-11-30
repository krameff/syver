package system

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/krameff/syver/util"
)

// captureAddrLog redirects the standard logger for the rest of the test. Not
// parallel-safe: the logger is process-wide.
func captureAddrLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &buf
}

func newTestAddr(address string) Addr {
	return NewDefAddr(context.Background(), address, nil, util.Config{Timeout: time.Second})
}

func TestAddrReachable(t *testing.T) {
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	t.Cleanup(func() { _ = tcp.Close() })
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	t.Cleanup(func() { _ = udp.Close() })
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	closedAddr := closed.Addr().String()
	_ = closed.Close()

	tests := []struct {
		address       string
		wantReachable bool
		wantWarn      bool
	}{
		{"tcp://" + tcp.Addr().String(), true, false},
		{"tcp4://" + tcp.Addr().String(), true, false},
		{"udp://" + udp.LocalAddr().String(), true, false},
		{"udp4://" + udp.LocalAddr().String(), true, false},
		// Nothing listening, or a name that does not resolve, is a plain
		// "not reachable".
		{"tcp://" + closedAddr, false, false},
		{"tcp://name-that-does-not-exist.invalid:80", false, false},
		// No address in the requested family is "not reachable over this
		// network", not a mistake in the spec.
		{"tcp4://[::1]:22", false, false},
		{"tcp6://127.0.0.1:22", false, false},
		{"udp4://[::1]:53", false, false},
		// An address that can never be dialled as written is still not
		// reachable with no error, as `syver add addr 127.0.0.1` relies on,
		// but it is logged.
		{"tcp://127.0.0.1", false, true},
		{"tcp://::1:22", false, true},
		{"bogus://127.0.0.1:80", false, true},
		// A TCP local address on a unix socket: "mismatched local address type".
		{"unix://127.0.0.1:80", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			logs := captureAddrLog(t)
			reachable, err := newTestAddr(tt.address).Reachable()
			if reachable != tt.wantReachable {
				t.Errorf("reachable = %v, want %v", reachable, tt.wantReachable)
			}
			if err != nil {
				t.Errorf("err = %v, want nil", err)
			}
			warned := strings.Contains(logs.String(), "[WARN] addr "+tt.address)
			if warned != tt.wantWarn {
				t.Errorf("WARN logged = %v, want %v; log: %q", warned, tt.wantWarn, logs.String())
			}
		})
	}
}

func TestAddrReachableUDP6(t *testing.T) {
	udp, err := net.ListenPacket("udp6", "[::1]:0")
	if err != nil {
		t.Skipf("no IPv6 loopback: %v", err)
	}
	t.Cleanup(func() { _ = udp.Close() })

	reachable, err := newTestAddr("udp6://" + udp.LocalAddr().String()).Reachable()
	if !reachable || err != nil {
		t.Fatalf("Reachable() = %v, %v; want true, nil", reachable, err)
	}
}

// localAddr is the address a check dials from. An unparsable local-address used
// to become a nil IP, which the dialer reads as "any local address", so the
// check passed whatever was written there.
func TestLocalAddr(t *testing.T) {
	tests := []struct {
		name     string
		network  string
		in       string
		wantIP   string // "" means a nil IP: dial from any local address
		wantZone string
		wantErr  error // nil: no error; errLocalAddressNotAnAddress: the WARN sentinel
		wantMsg  string
	}{
		{name: "empty tcp", network: "tcp", in: ""},
		{name: "empty udp", network: "udp", in: ""},
		{name: "ipv4 tcp", network: "tcp", in: "127.0.0.1", wantIP: "127.0.0.1"},
		{name: "ipv4 udp", network: "udp", in: "127.0.0.1", wantIP: "127.0.0.1"},
		{name: "ipv6 tcp6", network: "tcp6", in: "::1", wantIP: "::1"},
		{name: "zoned ipv6 tcp", network: "tcp", in: "fe80::1%eth0", wantIP: "fe80::1", wantZone: "eth0"},
		{name: "zoned ipv6 udp6", network: "udp6", in: "fe80::1%eth0", wantIP: "fe80::1", wantZone: "eth0"},
		{name: "not an ip", network: "tcp", in: "notanip", wantMsg: `"notanip"`},
		{name: "octet out of range", network: "tcp", in: "10.0.0.256", wantMsg: `"10.0.0.256"`},
		{name: "not an ip udp", network: "udp", in: "notanip", wantMsg: `"notanip"`},
		{name: "true", network: "tcp", in: "true", wantErr: errLocalAddressNotAnAddress},
		{name: "false", network: "tcp", in: "false", wantErr: errLocalAddressNotAnAddress},
		{name: "True", network: "udp", in: "True", wantErr: errLocalAddressNotAnAddress},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := localAddr(tt.network, tt.in)
			switch {
			case tt.wantMsg != "":
				if err == nil || errors.Is(err, errLocalAddressNotAnAddress) {
					t.Fatalf("localAddr(%q) err = %v, want an error naming the value", tt.in, err)
				}
				if !strings.Contains(err.Error(), tt.wantMsg) {
					t.Fatalf("localAddr(%q) err = %q, does not name %s", tt.in, err, tt.wantMsg)
				}
				return
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("localAddr(%q) err = %v, want %v", tt.in, err, tt.wantErr)
				}
			case err != nil:
				t.Fatalf("localAddr(%q) err = %v, want nil", tt.in, err)
			}

			var ip net.IP
			var zone string
			switch a := got.(type) {
			case *net.TCPAddr:
				if strings.HasPrefix(tt.network, "udp") {
					t.Fatalf("network %s got a *net.TCPAddr", tt.network)
				}
				ip, zone = a.IP, a.Zone
			case *net.UDPAddr:
				if !strings.HasPrefix(tt.network, "udp") {
					t.Fatalf("network %s got a *net.UDPAddr", tt.network)
				}
				ip, zone = a.IP, a.Zone
			default:
				t.Fatalf("localAddr(%q) = %T, want *net.TCPAddr or *net.UDPAddr", tt.in, got)
			}
			if tt.wantIP == "" {
				if ip != nil {
					t.Fatalf("IP = %v, want nil (any local address)", ip)
				}
			} else if !ip.Equal(net.ParseIP(tt.wantIP)) {
				t.Fatalf("IP = %v, want %s", ip, tt.wantIP)
			}
			if zone != tt.wantZone {
				t.Fatalf("Zone = %q, want %q", zone, tt.wantZone)
			}
		})
	}
}

// An invalid local-address fails the check, naming the value, instead of
// passing as reachable from any address.
func TestAddrInvalidLocalAddressIsAnError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	a := NewDefAddr(context.Background(), "tcp://"+ln.Addr().String(), nil,
		util.Config{Timeout: time.Second, LocalAddress: "notanip"})
	reachable, err := a.Reachable()
	if reachable {
		t.Errorf("reachable = true, want false")
	}
	if err == nil || !strings.Contains(err.Error(), `"notanip"`) {
		t.Fatalf("err = %v, want an error naming \"notanip\"", err)
	}
}

// local-address: true (or false) has never selected an address. It keeps
// dialling from any address, as it always has, and says so once per resource,
// not once per run of the check.
func TestAddrBooleanLocalAddressWarnsOnce(t *testing.T) {
	warnedLocalAddress.Range(func(k, _ any) bool { warnedLocalAddress.Delete(k); return true })
	t.Cleanup(func() {
		warnedLocalAddress.Range(func(k, _ any) bool { warnedLocalAddress.Delete(k); return true })
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	logs := captureAddrLog(t)
	address := "tcp://" + ln.Addr().String()
	// Twice through a fresh DefAddr, as serve builds one per sweep.
	for i := 0; i < 2; i++ {
		a := NewDefAddr(context.Background(), address, nil,
			util.Config{Timeout: time.Second, LocalAddress: "true"})
		for j := 0; j < 2; j++ {
			reachable, err := a.Reachable()
			if !reachable || err != nil {
				t.Fatalf("Reachable() = %v, %v; want true, nil", reachable, err)
			}
		}
	}
	if n := strings.Count(logs.String(), "[WARN] addr "+address+": local-address"); n != 1 {
		t.Fatalf("WARN count = %d, want 1; log: %q", n, logs.String())
	}
	// Once per resource, not once per process: a second address warns too.
	other := "udp://" + ln.Addr().String()
	if _, err := NewDefAddr(context.Background(), other, nil,
		util.Config{Timeout: time.Second, LocalAddress: "false"}).Reachable(); err != nil {
		t.Fatalf("second resource: %v", err)
	}
	if n := strings.Count(logs.String(), "[WARN] addr "+other+": local-address"); n != 1 {
		t.Fatalf("second resource WARN count = %d, want 1; log: %q", n, logs.String())
	}
	if !strings.Contains(logs.String(), "has never selected an address") {
		t.Fatalf("WARN does not say the value has never selected an address: %q", logs.String())
	}
}

// fakeHost is a set of interfaces and their addresses, served as an addrSource.
type fakeHost struct {
	ifs   []net.Interface
	addrs map[string][]string // interface name -> CIDRs
	err   error               // returned by every listing
}

func (f fakeHost) source() addrSource {
	cidrs := func(name string) []net.Addr {
		var out []net.Addr
		for _, c := range f.addrs[name] {
			ip, ipn, err := net.ParseCIDR(c)
			if err != nil {
				panic(err)
			}
			ipn.IP = ip
			out = append(out, ipn)
		}
		return out
	}
	return addrSource{
		all: func() ([]net.Addr, error) {
			if f.err != nil {
				return nil, f.err
			}
			var out []net.Addr
			for _, ifc := range f.ifs {
				out = append(out, cidrs(ifc.Name)...)
			}
			return out, nil
		},
		zone: func(zone string) (*net.Interface, error) {
			if f.err != nil {
				return nil, f.err
			}
			for i, ifc := range f.ifs {
				if ifc.Name == zone || strconv.Itoa(ifc.Index) == zone {
					return &f.ifs[i], nil
				}
			}
			return nil, errNoSuchZone
		},
		of: func(ifc *net.Interface) ([]net.Addr, error) {
			if f.err != nil {
				return nil, f.err
			}
			return cidrs(ifc.Name), nil
		},
		each: func() ([]net.Interface, error) { return f.ifs, f.err },
	}
}

// standardHost has a loopback, an Ethernet interface with IPv4, link-local and
// global IPv6 addresses, and a second interface with no address.
func standardHost() fakeHost {
	return fakeHost{
		ifs: []net.Interface{{Index: 1, Name: "lo"}, {Index: 2, Name: "eth0"}, {Index: 3, Name: "eth1"}},
		addrs: map[string][]string{
			"lo":   {"127.0.0.1/8", "::1/128"},
			"eth0": {"192.0.2.10/24", "fe80::10/64", "2001:db8::10/64"},
		},
	}
}

// checkLocalAddr decides whether this host can dial from a local-address
// that parses: assigned to an interface, a zone naming an interface that has
// it, a link-local address with a zone, and the right family.
func TestCheckLocalAddr(t *testing.T) {
	v4LoopbackOnly := fakeHost{ // IPv6 off: no ::1
		ifs:   []net.Interface{{Index: 1, Name: "lo"}},
		addrs: map[string][]string{"lo": {"127.0.0.1/8"}},
	}
	loopbackHostOnly := fakeHost{ // lo carries 127.0.0.1 alone
		ifs:   []net.Interface{{Index: 1, Name: "lo"}},
		addrs: map[string][]string{"lo": {"127.0.0.1/32"}},
	}
	twoLinkLocal := fakeHost{
		ifs:   []net.Interface{{Index: 2, Name: "eth0"}, {Index: 3, Name: "eth1"}},
		addrs: map[string][]string{"eth0": {"fe80::10/64"}, "eth1": {"fe80::10/64"}},
	}
	failing := fakeHost{ifs: standardHost().ifs, err: errors.New("netlink: no buffer space")}

	tests := []struct {
		host                    fakeHost
		network, address, local string
		wantErr                 string // "" means usable
	}{
		{standardHost(), "tcp", "127.0.0.1:22", "127.0.0.1", ""},
		{standardHost(), "tcp", "127.0.0.1:22", "127.0.0.2", ""}, // in loopback's listed range
		{standardHost(), "tcp", "192.0.2.1:22", "192.0.2.10", ""},
		{standardHost(), "udp4", "192.0.2.1:53", "192.0.2.10", ""},
		{standardHost(), "tcp6", "[::1]:22", "::1", ""},
		{standardHost(), "tcp", "[fe80::1%eth0]:22", "fe80::10%eth0", ""},
		{standardHost(), "tcp", "[fe80::1%2]:22", "fe80::10%2", ""}, // zone as an index, as on Windows
		{standardHost(), "tcp", "[2001:db8::1]:22", "2001:db8::10", ""},
		{standardHost(), "tcp", "host.example:22", "192.0.2.10", ""}, // a name: family left to the dial
		{standardHost(), "tcp", "127.0.0.1:22", "0.0.0.0", ""},       // unspecified means any
		{standardHost(), "tcp", "[::1]:22", "::", ""},
		{standardHost(), "tcp", "127.0.0.1:22", "::ffff:127.0.0.1", ""}, // mapped counts as IPv4
		{standardHost(), "unix", "127.0.0.1:80", "10.255.255.1", ""},    // not an IP network: left to the dial
		{v4LoopbackOnly, "tcp", "127.0.0.1:22", "127.255.255.254", ""},
		{failing, "tcp", "127.0.0.1:22", "0.0.0.0", ""}, // nothing to list

		{standardHost(), "tcp", "127.0.0.1:22", "10.255.255.1", `"10.255.255.1" is not assigned to any interface`},
		{standardHost(), "tcp", "[fe80::1%eth0]:22", "fe80::1%nosuchif", `zone "nosuchif" names no interface`},
		{standardHost(), "tcp", "[fe80::1%eth0]:22", "fe80::1%99", `zone "99" names no interface`},
		{standardHost(), "tcp", "[fe80::1%eth1]:22", "fe80::10%eth1", `"fe80::10%eth1" is not assigned to interface eth1`},
		{standardHost(), "tcp", "127.0.0.1:22", "::1", `"::1" is not the same IP family as 127.0.0.1`},
		{standardHost(), "tcp", "[::1]:22", "127.0.0.1", `"127.0.0.1" is not the same IP family as ::1`},
		{standardHost(), "tcp4", "host.example:22", "::1", `"::1" is not an IPv4 address`},
		{standardHost(), "udp6", "host.example:53", "127.0.0.1", `"127.0.0.1" is not an IPv6 address`},
		// Only a link-local address takes a zone.
		{standardHost(), "tcp6", "[::1]:22", "::1%lo", `"::1%lo" has a zone, which only a link-local address takes`},
		{standardHost(), "tcp", "[2001:db8::1]:22", "2001:db8::10%eth0", `has a zone, which only a link-local address takes`},
		// A loopback address counts only when the host lists it or its range.
		{v4LoopbackOnly, "tcp6", "[::1]:22", "::1", `"::1" is not assigned to any interface`},
		{loopbackHostOnly, "tcp", "127.0.0.1:22", "127.0.0.2", `"127.0.0.2" is not assigned to any interface`},
		// A listing that fails is an error, not "not assigned".
		{failing, "tcp", "127.0.0.1:22", "127.0.0.1", "cannot list this host's interface addresses: netlink: no buffer space"},
		{failing, "tcp", "[fe80::1%eth0]:22", "fe80::10%eth0", `cannot look up interface "eth0": netlink: no buffer space`},
		// The link-local hint names the one interface that has the address.
		{standardHost(), "tcp", "[fe80::1%eth0]:22", "fe80::10", `needs a zone naming its interface, such as fe80::10%eth0`},
		{standardHost(), "tcp", "[fe80::1%eth0]:22", "fe80::99", `such as fe80::99%<interface>`},
		{twoLinkLocal, "tcp", "[fe80::1%eth0]:22", "fe80::10", `such as fe80::10%<interface>`},
	}
	for _, tt := range tests {
		t.Run(tt.network+"/"+tt.address+"/"+tt.local, func(t *testing.T) {
			err := checkLocalAddr(tt.network, tt.address, tt.local, tt.host.source())
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want it to contain %s", err, tt.wantErr)
			}
		})
	}
}

// Each check reads the host's addresses with one listing, whatever the number
// of interfaces: every address at once without a zone, or the zone's own
// interface with one. Listing interface by interface made a check cost one
// netlink dump per interface on Linux.
func TestCheckLocalAddrListsOncePerCheck(t *testing.T) {
	var all, of, each int
	orig := hostAddrSource
	t.Cleanup(func() { hostAddrSource = orig })
	hostAddrSource = addrSource{
		all:  func() ([]net.Addr, error) { all++; return orig.all() },
		zone: orig.zone,
		of:   func(ifc *net.Interface) ([]net.Addr, error) { of++; return orig.of(ifc) },
		each: func() ([]net.Interface, error) { each++; return orig.each() },
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	reachable, err := NewDefAddr(context.Background(), "tcp://"+ln.Addr().String(), nil,
		util.Config{Timeout: time.Second, LocalAddress: "127.0.0.1"}).Reachable()
	if !reachable || err != nil {
		t.Fatalf("Reachable() = %v, %v; want true, nil", reachable, err)
	}
	if all != 1 || of != 0 || each != 0 {
		t.Fatalf("listings without a zone: all=%d of=%d each=%d; want 1, 0, 0", all, of, each)
	}

	// With a zone: a link-local address of this host, by its interface index.
	ifs, err := net.Interfaces()
	if err != nil {
		t.Fatalf("interfaces: %v", err)
	}
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, ad := range addrs {
			ipn, ok := ad.(*net.IPNet)
			if !ok {
				continue
			}
			ip, _ := netip.AddrFromSlice(ipn.IP)
			if !ip.Is6() || !ip.IsLinkLocalUnicast() {
				continue
			}
			local := ip.WithZone(strconv.Itoa(ifc.Index)).String()
			hl, err := net.Listen("tcp", net.JoinHostPort(local, "0"))
			if err != nil {
				continue // the host cannot listen on it (tentative, deprecated)
			}
			t.Cleanup(func() { _ = hl.Close() })
			all, of, each = 0, 0, 0
			reachable, err = NewDefAddr(context.Background(), "tcp://"+hl.Addr().String(), nil,
				util.Config{Timeout: 2 * time.Second, LocalAddress: local}).Reachable()
			if !reachable || err != nil {
				t.Fatalf("Reachable() from %s = %v, %v; want true, nil", local, reachable, err)
			}
			if all != 0 || of != 1 || each != 0 {
				t.Fatalf("listings with a zone: all=%d of=%d each=%d; want 0, 1, 0", all, of, each)
			}
			return
		}
	}
	t.Log("no link-local address to listen on; the zoned listing is covered by TestCheckLocalAddr only")
}

// A name whose addresses are all of the other family to local-address cannot
// be dialled from it. The net package says "no suitable address found", which
// used to read as "not reachable".
func TestAddrHostnameWithoutSameFamilyIsAnError(t *testing.T) {
	orig := dial
	dial = func(*net.Dialer, string, string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: &net.AddrError{Err: noSuitableAddress, Addr: "ip6only.test"}}
	}
	t.Cleanup(func() { dial = orig })

	reachable, err := NewDefAddr(context.Background(), "tcp://ip6only.test:22", nil,
		util.Config{Timeout: time.Second, LocalAddress: "127.0.0.1"}).Reachable()
	if reachable {
		t.Errorf("reachable = true, want false")
	}
	want := `local-address "127.0.0.1": ip6only.test:22 has no address of the same IP family`
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}

	// Without local-address the same dial failure is still "not reachable".
	reachable, err = NewDefAddr(context.Background(), "tcp://ip6only.test:22", nil,
		util.Config{Timeout: time.Second}).Reachable()
	if reachable || err != nil {
		t.Fatalf("without local-address: Reachable() = %v, %v; want false, nil", reachable, err)
	}
}

// countDials counts the dials Reachable makes for the rest of the test.
func countDials(t *testing.T) *int {
	t.Helper()
	n := new(int)
	orig := dial
	dial = func(d *net.Dialer, network, address string) (net.Conn, error) {
		*n++
		return orig(d, network, address)
	}
	t.Cleanup(func() { dial = orig })
	return n
}

// A valid address the host cannot dial from used to fail to bind, which read
// as "not reachable" and so passed a `reachable: false` check. It is an error
// naming the value, found before any dial, on the real host's interfaces.
func TestAddrUnbindableLocalAddressIsAnError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	target := "tcp://" + ln.Addr().String()

	for _, local := range []string{"fe80::1%nosuchif", "10.255.255.1", "::1"} {
		t.Run(local, func(t *testing.T) {
			dials := countDials(t)
			a := NewDefAddr(context.Background(), target, nil, util.Config{Timeout: time.Second, LocalAddress: local})
			reachable, err := a.Reachable()
			if reachable {
				t.Errorf("reachable = true, want false")
			}
			if err == nil || !strings.Contains(err.Error(), strconv.Quote(local)) {
				t.Fatalf("err = %v, want an error naming %q", err, local)
			}
			if *dials != 0 {
				t.Fatalf("dials = %d, want 0: the address is checked before dialling", *dials)
			}
		})
	}

	// The real host's own addresses, link-local ones with their zone (by name
	// and by index), still dial: a listener on the address is reached from it.
	ifs, err := net.Interfaces()
	if err != nil {
		t.Fatalf("interfaces: %v", err)
	}
	tried := map[string]bool{}
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, ad := range addrs {
			ipn, ok := ad.(*net.IPNet)
			if !ok {
				continue
			}
			ip, _ := netip.AddrFromSlice(ipn.IP)
			ip = ip.Unmap()
			kind := "ipv4"
			var locals []string
			switch {
			case ip.Is4():
				locals = []string{ip.String()}
			case ip.IsLinkLocalUnicast():
				kind = "link-local"
				locals = []string{ip.WithZone(ifc.Name).String(), ip.WithZone(strconv.Itoa(ifc.Index)).String()}
			default:
				kind = "ipv6"
				locals = []string{ip.String()}
			}
			if ifc.Flags&net.FlagLoopback != 0 {
				kind = "loopback-" + kind
			}
			if tried[kind] {
				continue
			}
			// A host can hold an address it cannot listen on (tentative,
			// deprecated); that is the host, not the check.
			hl, err := net.Listen("tcp", net.JoinHostPort(locals[0], "0"))
			if err != nil {
				continue
			}
			tried[kind] = true
			for _, local := range locals {
				t.Run("host/"+kind+"/"+local, func(t *testing.T) {
					a := NewDefAddr(context.Background(), "tcp://"+hl.Addr().String(), nil,
						util.Config{Timeout: 2 * time.Second, LocalAddress: local})
					reachable, err := a.Reachable()
					if !reachable || err != nil {
						t.Fatalf("Reachable() from %s to %s = %v, %v; want true, nil", local, hl.Addr(), reachable, err)
					}
				})
			}
			_ = hl.Close()
		}
	}
	if !tried["loopback-ipv4"] {
		t.Fatal("no loopback IPv4 address could be listened on")
	}
	t.Logf("host address kinds proven: %v", tried)
}
