package system

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/krameff/syver/util"
)

type Addr interface {
	Address() string
	Exists() (bool, error)
	Reachable() (bool, error)
}

type DefAddr struct {
	address      string
	LocalAddress string
	Timeout      int
}

func NewDefAddr(_ context.Context, address string, system *System, config util.Config) Addr {
	addr := normalizeAddress(address)
	return &DefAddr{
		address:      addr,
		LocalAddress: config.LocalAddress,
		Timeout:      config.TimeOutMilliSeconds(),
	}
}

func (a *DefAddr) ID() string {
	return a.address
}
func (a *DefAddr) Address() string {
	return a.address
}
func (a *DefAddr) Exists() (bool, error) { return a.Reachable() }

func (a *DefAddr) Reachable() (bool, error) {
	network, address := splitAddress(a.address)

	local, err := localAddr(network, a.LocalAddress)
	switch {
	case errors.Is(err, errLocalAddressNotAnAddress):
		// It dials from any local address, as it always has.
		if _, seen := warnedLocalAddress.LoadOrStore(a.address, struct{}{}); !seen {
			log.Printf("[WARN] addr %s: local-address %q has never selected an address; the check dials from any local address. "+
				"Remove it, or give it an IP address.", a.address, a.LocalAddress)
		}
	case err != nil:
		return false, err
	case a.LocalAddress != "":
		// A valid address the host cannot dial from would fail to bind, which
		// reads as "not reachable" and passes a `reachable: false` check.
		if err := checkLocalAddr(network, address, a.LocalAddress, hostAddrSource); err != nil {
			return false, err
		}
	}
	d := net.Dialer{LocalAddr: local, Timeout: time.Duration(a.Timeout) * time.Millisecond}
	conn, err := dial(&d, network, address)
	if err != nil {
		// A name whose addresses are all of the other family to local-address.
		if a.LocalAddress != "" && local != nil && isNoSuitableAddress(err) && !strings.ContainsAny(network, "46") {
			return false, fmt.Errorf("local-address %q: %s has no address of the same IP family", a.LocalAddress, address)
		}
		// Refused, timed out, no route, or a name that does not resolve:
		// that is the answer to "is it reachable", not a failure to ask.
		//
		// An address that can never be dialled as written is also reported
		// as not reachable, for compatibility: `syver add addr 127.0.0.1`
		// relies on it to write a `reachable: false` entry. It is logged so
		// it is no longer silent.
		if isAddrConfigError(err) {
			log.Printf("[WARN] addr %s can never be reached as written: %v", a.address, err)
		}
		return false, nil
	}
	conn.Close()
	return true, nil
}

// errLocalAddressNotAnAddress is localAddr's answer for a local-address of true
// or false. yaml decodes `local-address: true` into the string "true", which is
// not an IP address and so has always meant "any local address".
var errLocalAddressNotAnAddress = errors.New("local-address is a boolean, not an IP address")

// warnedLocalAddress holds the addr checks already warned about a boolean
// local-address, so each warns once per process, not once per run of the check.
var warnedLocalAddress sync.Map

// localAddr returns the address to dial network from. An empty value gives a nil
// IP, which the dialer reads as any local address. Anything else must be an IP
// address, optionally with an IPv6 zone (fe80::1%eth0). true and false give a
// nil IP and errLocalAddressNotAnAddress.
//
// The address must match the network's family: udp4 and udp6 with a TCPAddr
// fail before any packet is sent, which used to read as unreachable.
func localAddr(network, s string) (net.Addr, error) {
	udp := strings.HasPrefix(network, "udp")
	wrap := func(ip netip.Addr) net.Addr {
		if !ip.IsValid() {
			if udp {
				return &net.UDPAddr{}
			}
			return &net.TCPAddr{}
		}
		if udp {
			return net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, 0))
		}
		return net.TCPAddrFromAddrPort(netip.AddrPortFrom(ip, 0))
	}
	if s == "" {
		return wrap(netip.Addr{}), nil
	}
	if strings.EqualFold(s, "true") || strings.EqualFold(s, "false") {
		return wrap(netip.Addr{}), errLocalAddressNotAnAddress
	}
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return nil, fmt.Errorf("local-address %q is not an IP address", s)
	}
	return wrap(ip), nil
}

// dial is the dialer Reachable uses. A variable so tests can count dials.
var dial = func(d *net.Dialer, network, address string) (net.Conn, error) {
	return d.Dial(network, address)
}

// addrSource is where checkLocalAddr reads the host's addresses from. Each
// check makes one listing: every address at once for an address without a
// zone, or the zone's interface and its addresses for one with a zone. On
// Linux each listing is one netlink dump, whatever the number of interfaces.
type addrSource struct {
	all  func() ([]net.Addr, error)                // every address on the host
	zone func(zone string) (*net.Interface, error) // the interface a zone names
	of   func(*net.Interface) ([]net.Addr, error)  // one interface's addresses
	each func() ([]net.Interface, error)           // every interface: error hint only
}

// errNoSuchZone is addrSource.zone's answer for a zone that names no interface.
var errNoSuchZone = errors.New("no such interface")

// hostAddrSource reads this host. A variable so tests can count and fake it.
var hostAddrSource = addrSource{
	all:  net.InterfaceAddrs,
	zone: interfaceForZone,
	of:   (*net.Interface).Addrs,
	each: net.Interfaces,
}

// interfaceForZone finds the interface a zone names: by name, then by index,
// as the net package reads a zone when dialling.
func interfaceForZone(zone string) (*net.Interface, error) {
	ifc, err := net.InterfaceByName(zone)
	if err == nil {
		return ifc, nil
	}
	if !strings.Contains(err.Error(), "no such network interface") {
		return nil, err
	}
	idx, aerr := strconv.Atoi(zone)
	if aerr != nil || idx <= 0 {
		return nil, errNoSuchZone
	}
	if ifc, err = net.InterfaceByIndex(idx); err != nil {
		if strings.Contains(err.Error(), "no such network interface") {
			return nil, errNoSuchZone
		}
		return nil, err
	}
	return ifc, nil
}

// assignedIn reports whether ip is one of addrs, or inside a loopback range
// one of them lists (127.0.0.1/8 makes 127.0.0.2 assigned). A loopback address
// the host does not list, such as ::1 with IPv6 off, is not assigned.
func assignedIn(addrs []net.Addr, ip netip.Addr) bool {
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		have, ok := netip.AddrFromSlice(ipn.IP)
		if !ok {
			continue
		}
		have = have.Unmap()
		if have == ip {
			return true
		}
		ones, bits := ipn.Mask.Size()
		if have.Is4() && bits == 128 {
			ones -= 96
		}
		if have.IsLoopback() && bits != 0 && netip.PrefixFrom(have, ones).Contains(ip) {
			return true
		}
	}
	return false
}

// checkLocalAddr reports whether s, a local-address localAddr has parsed, is
// one this host can dial address over network from. It must be assigned to
// an interface (any address in a loopback range the host lists counts), a
// zone must name an interface (by name or index) that has the address, an
// IPv6 link-local address needs a zone and no other address takes one, and the family must match the network
// and an IP-literal target. The unspecified addresses (0.0.0.0, ::) mean "any"
// and are not checked.
func checkLocalAddr(network, address, s string, src addrSource) error {
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return fmt.Errorf("local-address %q is not an IP address", s)
	}
	zone := ip.Zone()
	ip = ip.WithZone("").Unmap()
	if ip.IsUnspecified() {
		return nil
	}
	if !strings.HasPrefix(network, "tcp") && !strings.HasPrefix(network, "udp") {
		return nil
	}

	// Family: the network's suffix, then an IP-literal target.
	switch {
	case strings.HasSuffix(network, "4") && !ip.Is4():
		return fmt.Errorf("local-address %q is not an IPv4 address, and %s dials over IPv4", s, network)
	case strings.HasSuffix(network, "6") && ip.Is4():
		return fmt.Errorf("local-address %q is not an IPv6 address, and %s dials over IPv6", s, network)
	}
	if host, _, err := net.SplitHostPort(address); err == nil {
		if target, err := netip.ParseAddr(host); err == nil && target.Unmap().Is4() != ip.Is4() {
			return fmt.Errorf("local-address %q is not the same IP family as %s", s, host)
		}
	}

	if zone != "" {
		// Only a link-local address is scoped to an interface. Windows will not
		// dial from any other address with a zone.
		if !ip.IsLinkLocalUnicast() {
			return fmt.Errorf("local-address %q has a zone, which only a link-local address takes; remove %%%s", s, zone)
		}
		ifc, err := src.zone(zone)
		if errors.Is(err, errNoSuchZone) {
			return fmt.Errorf("local-address %q: zone %q names no interface on this host", s, zone)
		}
		if err != nil {
			return fmt.Errorf("local-address %q: cannot look up interface %q: %w", s, zone, err)
		}
		addrs, err := src.of(ifc)
		if err != nil {
			return fmt.Errorf("local-address %q: cannot list the addresses of interface %s: %w", s, ifc.Name, err)
		}
		if !assignedIn(addrs, ip) {
			return fmt.Errorf("local-address %q is not assigned to interface %s", s, ifc.Name)
		}
		return nil
	}
	if ip.Is6() && ip.IsLinkLocalUnicast() {
		return fmt.Errorf("local-address %q is a link-local address and needs a zone naming its interface, such as %s",
			s, linkLocalHint(ip, src))
	}
	addrs, err := src.all()
	if err != nil {
		return fmt.Errorf("local-address %q: cannot list this host's interface addresses: %w", s, err)
	}
	if !assignedIn(addrs, ip) {
		return fmt.Errorf("local-address %q is not assigned to any interface on this host", s)
	}
	return nil
}

// linkLocalHint suggests ip with a zone: the one interface that has it, or a
// placeholder when none or several do. It lists every interface, so it runs
// only on this error path.
func linkLocalHint(ip netip.Addr, src addrSource) string {
	generic := ip.String() + "%<interface>"
	ifs, err := src.each()
	if err != nil {
		return generic
	}
	var found string
	for i := range ifs {
		addrs, err := src.of(&ifs[i])
		if err != nil || !assignedIn(addrs, ip) {
			continue
		}
		if found != "" {
			return generic
		}
		found = ifs[i].Name
	}
	if found == "" {
		return generic
	}
	return ip.WithZone(found).String()
}

// isNoSuitableAddress reports whether a dial failed because the target has
// no address in the family asked for.
func isNoSuitableAddress(err error) bool {
	var addrErr *net.AddrError
	return errors.As(err, &addrErr) && addrErr.Err == noSuitableAddress
}

// isAddrConfigError reports whether a dial failed because of the address as
// written rather than the state of the network: an unknown network name, a
// missing or invalid port, a malformed host, or a local address that does not
// fit the network. Those can never succeed, however the network behaves.
//
// One *net.AddrError is excluded: "no suitable address found" means the host
// has no address in the requested family (tcp4 to an IPv6 literal or an
// AAAA-only name, tcp6 to an IPv4 one). That is a real "not reachable over
// this network" answer. The net package does not export that error, so it is
// matched by its message.
func isAddrConfigError(err error) bool {
	var unknownNet net.UnknownNetworkError
	if errors.As(err, &unknownNet) {
		return true
	}
	var addrErr *net.AddrError
	return errors.As(err, &addrErr) && addrErr.Err != noSuitableAddress
}

const noSuitableAddress = "no suitable address found"

func splitAddress(fulladdress string) (network, address string) {
	split := strings.SplitN(fulladdress, "://", 2)
	if len(split) == 2 {
		return split[0], split[1]
	}
	return "tcp", fulladdress
}

func normalizeAddress(fulladdress string) string {
	net, addr := splitAddress(fulladdress)
	return net + "://" + addr
}
