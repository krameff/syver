package system

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"

	"github.com/shirou/gopsutil/v4/net"

	"github.com/krameff/syver/util"
)

type Port interface {
	Port() string
	Exists() (bool, error)
	Listening() (bool, error)
	IP() ([]string, error)
	PID() ([]int, error)
}

type DefPort struct {
	port     string // as written in the spec, with the default network filled in
	key      string // the GetPorts key to look up: port with its network resolved
	sysPorts map[string][]net.ConnectionStat
	err      error
}

// ErrUnknownPortNetwork is returned by every DefPort method when the port's
// network is not one GetPorts can answer for, such as a typo like "tpc:22".
// Before it existed such a port could never be found, so `listening: false`
// passed without checking anything (goss-org/goss#1006).
var ErrUnknownPortNetwork = errors.New("unknown port network")

// portNetworks maps each network a spec may name to the GetPorts key prefix
// that holds its listeners. "tcp4" and "udp4" are aliases, not approximations:
// GetPorts fills "tcp" and "udp" from the IPv4-only queries, plus two kinds of
// IPv6 socket that accept IPv4 too: a dual-stack [::] socket (addDualStack,
// where the OS lists it in the IPv6 table alone: Linux; Windows lists it in the
// IPv4 table itself) and a socket on an IPv4-mapped address, ::ffff:a.b.c.d
// (addMapped).
var portNetworks = map[string]string{
	"tcp": "tcp", "tcp4": "tcp", "tcp6": "tcp6",
	"udp": "udp", "udp4": "udp", "udp6": "udp6",
}

// portNetworkNames is the list the error message offers, in a fixed order.
const portNetworkNames = "tcp, tcp4, tcp6, udp, udp4, udp6"

func NewDefPort(_ context.Context, port string, system *System, config util.Config) Port {
	p := normalizePort(port)
	network, addr := splitPort(p)
	prefix, ok := portNetworks[network]
	if !ok {
		// Checked before system.Ports() so a mistyped spec is reported as
		// itself, never masked by an unrelated connection-table error.
		return &DefPort{
			port: p,
			err: fmt.Errorf("%w %q in port %q: must be one of %s",
				ErrUnknownPortNetwork, network, port, portNetworkNames),
		}
	}
	sysPorts, err := system.Ports()
	return &DefPort{
		port:     p,
		key:      prefix + ":" + addr,
		sysPorts: sysPorts,
		err:      err,
	}
}

func splitPort(fullport string) (network, port string) {
	split := strings.SplitN(fullport, ":", 2)
	if len(split) == 2 {
		return split[0], split[1]
	}
	return "tcp", fullport

}

func normalizePort(fullport string) string {
	net, addr := splitPort(fullport)
	return net + ":" + addr
}

func (p *DefPort) Port() string {
	return p.port
}

func (p *DefPort) Exists() (bool, error) { return p.Listening() }

func (p *DefPort) Listening() (bool, error) {
	if p.err != nil {
		return false, p.err
	}
	if _, ok := p.sysPorts[p.key]; ok {
		return true, nil
	}
	if rows := p.unconfirmed(); len(rows) > 0 {
		return false, p.unconfirmedErr(rows[0])
	}
	return false, nil
}

func (p *DefPort) IP() ([]string, error) {
	if p.err != nil {
		return nil, p.err
	}
	if rows := p.unconfirmed(); len(rows) > 0 {
		return nil, p.unconfirmedErr(rows[0])
	}
	var ips []string
	for _, entry := range p.sysPorts[p.key] {
		ips = append(ips, entry.Laddr.IP)
	}
	return ips, nil
}

// PID returns the owning PID of every connection bound to this port. A PID
// of 0 means gopsutil couldn't resolve an owner (e.g. insufficient
// permissions to map the socket inode to a process) and is omitted rather
// than reported as a spurious "pid: 0".
func (p *DefPort) PID() ([]int, error) {
	if p.err != nil {
		return nil, p.err
	}
	if rows := p.unconfirmed(); len(rows) > 0 {
		return nil, p.unconfirmedErr(rows[0])
	}
	var pids []int
	for _, entry := range p.sysPorts[p.key] {
		if entry.Pid == 0 {
			continue
		}
		pids = append(pids, int(entry.Pid))
	}
	return pids, nil
}

// ErrPortUnconfirmed is returned for an IPv6 port key on Windows when the
// answer Linux would give depends on whether a socket in the IPv4 table is an
// IPv6 socket on an IPv4-mapped address, which Windows does not say.
var ErrPortUnconfirmed = errors.New("unable to confirm")

// unconfirmed returns the rows of the IPv4 key that might be IPv6 sockets on an
// IPv4-mapped address, for a DefPort on an IPv6 key (tcp6:N, udp6:N). Linux
// lists such a socket under the IPv6 key as well; Windows lists it in the IPv4
// table only, exactly like a plain IPv4 socket, so a row of the IPv4 key is
// unconfirmed unless it is explained: a 0.0.0.0 row whose pid also owns a "::"
// row of this key (the IPv4 half of a dual-stack socket, or the IPv4 socket of
// a program that opened one socket per family). Each "::" row explains at most
// one 0.0.0.0 row. One case this gets wrong: a process holding an IPv6-only
// [::]:N socket and an IPv4-mapped [::ffff:0.0.0.0]:N socket gives the same
// rows as a dual-stack socket, so the 0.0.0.0 row is taken as explained.
//
// It returns nil for an IPv4 key, and everywhere but Windows.
func (p *DefPort) unconfirmed() []net.ConnectionStat {
	if !windowsTables {
		return nil
	}
	var v4key string
	switch {
	case strings.HasPrefix(p.key, "tcp6:"):
		v4key = "tcp:" + strings.TrimPrefix(p.key, "tcp6:")
	case strings.HasPrefix(p.key, "udp6:"):
		v4key = "udp:" + strings.TrimPrefix(p.key, "udp6:")
	default:
		return nil
	}
	v6rows := p.sysPorts[p.key]
	used := make([]bool, len(v6rows))
	var rows []net.ConnectionStat
	for _, r4 := range p.sysPorts[v4key] {
		if r4.Laddr.IP == "0.0.0.0" {
			explained := false
			for i, r6 := range v6rows {
				if !used[i] && r6.Laddr.IP == "::" && r6.Pid == r4.Pid {
					used[i], explained = true, true
					break
				}
			}
			if explained {
				continue
			}
		}
		rows = append(rows, r4)
	}
	return rows
}

// unconfirmedErr is the error for the IPv4 row r that keeps p's answer from
// being confirmed.
func (p *DefPort) unconfirmedErr(r net.ConnectionStat) error {
	return fmt.Errorf("port %s: %w: Windows lists %s:%d in its IPv4 table only, and does not say "+
		"whether that socket is IPv4 or IPv6 on an IPv4-mapped address (::ffff:%s), "+
		"which Linux also lists under %s",
		p.port, ErrPortUnconfirmed, r.Laddr.IP, r.Laddr.Port, r.Laddr.IP, p.port)
}

// connectionsByKind is indirected through a package-level var so tests can
// substitute canned data without touching the real OS connection table. Its
// default is the OS's reader: port_conns_windows.go and port_conns_other.go.
var connectionsByKind = defaultConnections

// windowsTables is osTablesLikeWindows, indirected so the fake-table tests keep
// Linux's table shape on every OS and a Windows-shaped test can turn it on.
var windowsTables = osTablesLikeWindows

// socketTableReadable is portsSupported (port_darwin.go, port_other.go),
// indirected so a test that fakes connectionsByKind also runs on macOS, whose
// real socket table Syver does not read yet.
var socketTableReadable = portsSupported

// GetPorts returns the set of listening TCP/UDP ports known to the OS's
// connection-table backend. The "tcp" and "udp" keys also hold the IPv6
// sockets that accept IPv4: dual-stack [::] sockets, as 0.0.0.0, and sockets
// on an IPv4-mapped address, as that IPv4 address. On Windows the IPv4 table
// already lists a dual-stack [::] socket as 0.0.0.0 and leaves an IPv6-only one
// out, so nothing is added for it (addDualStack does not run), and an
// IPv4-mapped socket is in the IPv4 table only (DefPort deals with the IPv6
// keys: unconfirmed). Failures from individual protocol lookups are
// joined and returned rather than silently discarded. On Windows a socket table
// that cannot be read is an error, so the check fails instead of reading the
// table as empty. On Linux a missing/unreadable
// /proc/net/{tcp,udp}{,6} file is treated as "no ports" with no error, but a
// file that's readable yet contains a line that can't be parsed (e.g. an
// unexpected IP/port encoding) does return an error, which would otherwise
// present as every port on that protocol simply not listening. Each protocol
// is queried separately (rather than via a single "all" call) specifically
// to preserve this per-protocol error isolation. The separate queries also
// keep an IPv4-mapped socket apart from a native IPv4 socket on the same
// address: gopsutil prints both as "a.b.c.d" and drops duplicates within one
// call by address string, not family, so a single "tcp" or "all" call would
// silently lose one of the two.
func GetPorts() (map[string][]net.ConnectionStat, error) {
	ports := make(map[string][]net.ConnectionStat)
	if err := socketTableReadable(); err != nil {
		return ports, err
	}
	var errs []error

	addConns := func(kind, prefix string, listenOnly bool) {
		conns, err := connectionsByKind(kind)
		errs = append(errs, err)
		for _, entry := range conns {
			if listenOnly && entry.Status != "LISTEN" {
				continue
			}
			port := strconv.FormatUint(uint64(entry.Laddr.Port), 10)
			ports[prefix+":"+port] = append(ports[prefix+":"+port], entry)
		}
	}

	addConns("tcp4", "tcp", true)
	addConns("tcp6", "tcp6", true)
	addConns("udp4", "udp", false)
	addConns("udp6", "udp6", false)

	if !windowsTables {
		addDualStack(ports, "tcp", "tcp6", protoTCP)
		addDualStack(ports, "udp", "udp6", protoUDP)
	}
	addMapped(ports, "tcp", "tcp6")
	addMapped(ports, "udp", "udp6")

	return ports, errors.Join(errs...)
}

// v6onlyState says whether a socket on the IPv6 unspecified address "::"
// also accepts IPv4.
type v6onlyState int

const (
	v6onlyUnknown v6onlyState = iota // the kernel could not say
	v6onlyOff                        // dual-stack: accepts IPv4 too
	v6onlyOn                         // IPv6 only
)

// IP protocol numbers passed to wildcardV6Only.
const (
	protoTCP uint8 = 6
	protoUDP uint8 = 17
)

// wildcardV6OnlyFn is indirected through a package-level var so tests can
// substitute canned states without asking the kernel.
var wildcardV6OnlyFn = wildcardV6Only

// addDualStack counts a dual-stack socket for its IPv4 key. It runs only where
// the OS lists such a socket in the IPv6 table alone: on Linux a socket
// on [::] with IPV6_V6ONLY=0 also accepts IPv4, but the kernel lists it only
// in the IPv6 table. For every port in v6 with such a socket, a copy of each
// [::] entry is added under v4 with the address 0.0.0.0, unless v4 already
// holds a 0.0.0.0 entry for that port. Where the kernel cannot say whether a
// socket is dual-stack, nothing is added and the reason is logged at DEBUG;
// that is never an error.
func addDualStack(ports map[string][]net.ConnectionStat, v4, v6 string, proto uint8) {
	var wild []string
	for key, entries := range ports {
		if !strings.HasPrefix(key, v6+":") {
			continue
		}
		for _, e := range entries {
			if e.Laddr.IP == "::" {
				wild = append(wild, key)
				break
			}
		}
	}
	if len(wild) == 0 {
		return
	}
	if hp := os.Getenv("HOST_PROC"); hp != "" && path.Clean(hp) != "/proc" {
		// gopsutil reads that /proc, possibly another network namespace,
		// while sock_diag answers for this process's own. HOST_PROC is a
		// Linux path, so path.Clean: filepath.Clean turns "/proc/" into
		// "\proc" on Windows.
		debugOnce("[DEBUG] port: HOST_PROC is set; dual-stack listeners are not counted for tcp:/udp:")
		return
	}
	states, err := wildcardV6OnlyFn(proto)
	if err != nil {
		debugOnce(fmt.Sprintf("[DEBUG] port: could not read IPV6_V6ONLY for %s sockets on [::]: %v; "+
			"dual-stack listeners are not counted for %s:N, so those results are unchanged (check %s:N)", v4, err, v4, v6))
		return
	}
	for _, key := range wild {
		port := strings.TrimPrefix(key, v6+":")
		v4key := v4 + ":" + port
		if hasIP(ports[v4key], "0.0.0.0") {
			continue
		}
		for _, e := range ports[key] {
			if e.Laddr.IP != "::" {
				continue
			}
			switch states[e.Laddr.Port] {
			case v6onlyOn:
				continue
			case v6onlyUnknown:
				debugOnce(fmt.Sprintf("[DEBUG] port: [::]:%s has no IPV6_V6ONLY from sock_diag; not counted for %s (check %s)",
					port, v4key, key))
				continue
			}
			c := e
			c.Laddr.IP = "0.0.0.0"
			ports[v4key] = append(ports[v4key], c)
		}
	}
}

// mappedIPv4 reports whether ip, an address from the IPv6 connection table,
// is IPv4-mapped (::ffff:a.b.c.d), and returns the IPv4 address. gopsutil
// prints such an address in dotted form ("127.0.0.1"); the "::ffff:" form is
// accepted too.
func mappedIPv4(ip string) (string, bool) {
	a, err := netip.ParseAddr(ip)
	if err != nil || (!a.Is4() && !a.Is4In6()) {
		return "", false
	}
	return a.Unmap().String(), true
}

// addMapped counts a socket on an IPv4-mapped address for its IPv4 key. On
// Linux an IPv6 socket bound to ::ffff:a.b.c.d accepts IPv4 connections to
// a.b.c.d (every IPv4 address for ::ffff:0.0.0.0) and no IPv6 ones, but the
// kernel lists it only in the IPv6 table. The kernel refuses such a bind on
// an IPV6_V6ONLY socket and refuses to set IPV6_V6ONLY once a socket is
// bound, so no sock_diag read is needed. For every such entry in v6, a copy
// with the IPv4 address is added under v4, unless v4 already holds an entry
// for that address. It reads only the table gopsutil returned, so it runs
// whether or not HOST_PROC is set, and it never logs.
func addMapped(ports map[string][]net.ConnectionStat, v4, v6 string) {
	type copyTo struct {
		key string
		c   net.ConnectionStat
	}
	var add []copyTo
	for key, entries := range ports {
		if !strings.HasPrefix(key, v6+":") {
			continue
		}
		for _, e := range entries {
			ip, ok := mappedIPv4(e.Laddr.IP)
			if !ok {
				continue
			}
			c := e
			c.Laddr.IP = ip
			add = append(add, copyTo{v4 + ":" + strings.TrimPrefix(key, v6+":"), c})
		}
	}
	// Appended after the scan, so no key is added to ports while ranging it.
	// The guard sees the copies already appended, so two mapped entries on
	// one address give one copy.
	for _, a := range add {
		if hasIP(ports[a.key], a.c.Laddr.IP) {
			continue
		}
		ports[a.key] = append(ports[a.key], a.c)
	}
}

func hasIP(entries []net.ConnectionStat, ip string) bool {
	for _, e := range entries {
		if e.Laddr.IP == ip {
			return true
		}
	}
	return false
}

// debugLogged holds the DEBUG lines already written, so each is logged once
// per process even when GetPorts runs more than once (add and autoadd).
var debugLogged sync.Map

func debugOnce(msg string) {
	if _, dup := debugLogged.LoadOrStore(msg, true); !dup {
		log.Print(msg)
	}
}
