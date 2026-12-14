package system

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/krameff/syver/util"
	"github.com/miekg/dns"
)

func TestParseServerString(t *testing.T) {

	tables := []struct {
		x string
		n string
	}{
		{"127.0.0.1", "127.0.0.1:53"},
		{"127.0.0.1:53", "127.0.0.1:53"},
		{"127.0.0.1:8600", "127.0.0.1:8600"},
		{"1.1.1.1:53", "1.1.1.1:53"},
	}

	for _, table := range tables {
		output := parseServerString(table.x)
		if output != table.n {
			t.Errorf("parseServerString (%s) was incorrect, got: %s, want: %s.", table.x, output, table.n)
		}
	}
}

// bigTXT is longer than fits a 512-byte UDP answer, so a UDP reply carries the
// TC bit and no answer, as dnsmasq sends for a large TXT record.
var bigTXT = []string{strings.Repeat("a", 250), strings.Repeat("b", 250), strings.Repeat("c", 250)}

func txtAnswer(req *dns.Msg) *dns.Msg {
	m := new(dns.Msg)
	m.SetReply(req)
	m.Answer = append(m.Answer, &dns.TXT{
		Hdr: dns.RR_Header{Name: req.Question[0].Name, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 60},
		Txt: bigTXT,
	})
	return m
}

func truncatedAnswer(req *dns.Msg) *dns.Msg {
	m := new(dns.Msg)
	m.SetReply(req)
	m.Truncated = true
	return m
}

// listenUDPAndTCP binds UDP and TCP on the same local port, which is what a DNS
// server address names. It retries a few ports in case TCP's is taken.
func listenUDPAndTCP(t *testing.T) (net.PacketConn, net.Listener) {
	t.Helper()
	for i := 0; i < 20; i++ {
		pc, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen udp: %v", err)
		}
		ln, err := net.Listen("tcp", pc.LocalAddr().String())
		if err == nil {
			return pc, ln
		}
		_ = pc.Close()
	}
	t.Fatal("no local port free for both UDP and TCP")
	return nil, nil
}

func serveDNS(t *testing.T, srv *dns.Server) {
	t.Helper()
	started := make(chan struct{})
	srv.NotifyStartedFunc = func() { close(started) }
	go func() { _ = srv.ActivateAndServe() }()
	<-started
	t.Cleanup(func() { _ = srv.Shutdown() })
}

// A UDP answer with the TC bit set is incomplete: the record is there, but did
// not fit. It is asked again over TCP rather than read as "not resolvable".
func TestDNSTruncatedRetriesOverTCP(t *testing.T) {
	pc, ln := listenUDPAndTCP(t)
	serveDNS(t, &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		_ = w.WriteMsg(truncatedAnswer(req))
	})})
	serveDNS(t, &dns.Server{Listener: ln, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		_ = w.WriteMsg(txtAnswer(req))
	})})

	d := NewDefDNS(context.Background(), "TXT:big.test", nil, util.Config{Server: pc.LocalAddr().String(), Timeout: 2 * time.Second})
	resolvable, err := d.Resolvable()
	if !resolvable || err != nil {
		t.Fatalf("Resolvable() = %v, %v; want true, nil", resolvable, err)
	}
	addrs, _ := d.Addrs()
	if len(addrs) != len(bigTXT) {
		t.Fatalf("addrs = %d strings, want %d", len(addrs), len(bigTXT))
	}
}

// When the TCP retry fails, the question was never answered: that is an error,
// not the truncated UDP answer's empty "not resolvable".
func TestDNSTruncatedTCPFailureIsError(t *testing.T) {
	server := startFakeDNS(t, func(w dns.ResponseWriter, req *dns.Msg) {
		_ = w.WriteMsg(truncatedAnswer(req))
	})
	// Nothing listens on TCP at server's port, so the retry is refused.
	d := NewDefDNS(context.Background(), "TXT:big.test", nil, util.Config{Server: server, Timeout: 2 * time.Second})
	resolvable, err := d.Resolvable()
	if resolvable {
		t.Errorf("resolvable = true, want false")
	}
	if err == nil {
		t.Fatal("err = nil, want an error for a failed TCP retry")
	}
	if !strings.Contains(err.Error(), "DNS query TXT big.test. to "+server) {
		t.Fatalf("err = %q, does not name the query and server", err)
	}
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		t.Fatalf("errors.As(%v, *net.OpError) = false; the TCP retry's wrap must keep the cause", err)
	}
}

// When UDP answers quickly, the TCP retry still gets what is left of the
// timeout, not a fresh one: its timeout is below the client's.
//
// The UDP answer waits udpDelay first. Without it a loopback answer can take
// less than one tick of the Windows monotonic clock, time.Since reads 0, and
// the remaining budget equals the whole timeout, so the strict bound below
// failed on windows-latest. 50ms is still fast, and always measurable.
func TestDNSTCPRetryGetsRemainingBudgetWhenUDPIsFast(t *testing.T) {
	pc, ln := listenUDPAndTCP(t)
	const udpDelay = 50 * time.Millisecond
	serveDNS(t, &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		time.Sleep(udpDelay)
		_ = w.WriteMsg(truncatedAnswer(req))
	})})
	serveDNS(t, &dns.Server{Listener: ln, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		_ = w.WriteMsg(txtAnswer(req))
	})})
	var got []time.Duration
	orig := newTCPClient
	newTCPClient = func(timeout time.Duration) *dns.Client {
		got = append(got, timeout)
		return orig(timeout)
	}
	t.Cleanup(func() { newTCPClient = orig })

	const timeout = 2 * time.Second
	addrs, err := LookupTXT("big.test", pc.LocalAddr().String(), &dns.Client{Timeout: timeout}, new(dns.Msg))
	if err != nil || len(addrs) != len(bigTXT) {
		t.Fatalf("LookupTXT = %d strings, %v; want %d, nil", len(addrs), err, len(bigTXT))
	}
	if len(got) != 1 {
		t.Fatalf("TCP clients built = %d, want 1", len(got))
	}
	if got[0] <= 0 || got[0] >= timeout {
		t.Fatalf("TCP retry timeout = %s, want more than 0 and less than the client's %s", got[0], timeout)
	}
}

// LookupHost asks A then AAAA. With no address from either, a failed query
// is the answer: the question was not answered, so it is an error, not
// "not resolvable". An address from either family is still enough.
func TestLookupHostOneFamilyErrorOtherEmpty(t *testing.T) {
	tests := []struct {
		name      string
		fail      uint16 // the query type answered with SERVFAIL
		withAddr  bool   // the other type answers with an address
		wantErr   string
		wantAddrs int
	}{
		{name: "A fails, AAAA empty", fail: dns.TypeA, wantErr: "answered SERVFAIL for A"},
		{name: "AAAA fails, A empty", fail: dns.TypeAAAA, wantErr: "answered SERVFAIL for AAAA"},
		{name: "A fails, AAAA has an address", fail: dns.TypeA, withAddr: true, wantAddrs: 1},
		{name: "AAAA fails, A has an address", fail: dns.TypeAAAA, withAddr: true, wantAddrs: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := startFakeDNS(t, func(w dns.ResponseWriter, req *dns.Msg) {
				m := new(dns.Msg)
				q := req.Question[0]
				if q.Qtype == tt.fail {
					m.SetRcode(req, dns.RcodeServerFailure)
					_ = w.WriteMsg(m)
					return
				}
				m.SetReply(req)
				if tt.withAddr {
					hdr := dns.RR_Header{Name: q.Name, Rrtype: q.Qtype, Class: dns.ClassINET, Ttl: 60}
					if q.Qtype == dns.TypeA {
						m.Answer = append(m.Answer, &dns.A{Hdr: hdr, A: net.ParseIP("192.0.2.1")})
					} else {
						m.Answer = append(m.Answer, &dns.AAAA{Hdr: hdr, AAAA: net.ParseIP("2001:db8::1")})
					}
				}
				_ = w.WriteMsg(m)
			})
			addrs, err := LookupHost("onefamily.test", server, &dns.Client{Timeout: 2 * time.Second}, new(dns.Msg))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("LookupHost = %v, %v; want an error containing %q", addrs, err, tt.wantErr)
				}
				return
			}
			if err != nil || len(addrs) != tt.wantAddrs {
				t.Fatalf("LookupHost = %v, %v; want %d address, nil", addrs, err, tt.wantAddrs)
			}
		})
	}
}

// The TCP retry gets what is left of the timeout, not a fresh one: after a UDP
// answer that took udpDelay, the TCP client's timeout is at most
// timeout-udpDelay. Read from the client, not the wall clock, so -race and a
// slow host cannot move it; LookupTXT is called directly so DNSlookup's own
// bound cannot hide a fresh budget.
func TestDNSTCPRetryStaysInBudget(t *testing.T) {
	pc, ln := listenUDPAndTCP(t)
	const (
		timeout  = 2 * time.Second
		udpDelay = 1500 * time.Millisecond
	)
	serveDNS(t, &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		time.Sleep(udpDelay)
		_ = w.WriteMsg(truncatedAnswer(req))
	})})
	// A TCP listener that accepts and never answers.
	hang := make(chan struct{})
	t.Cleanup(func() { close(hang); _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { <-hang; _ = conn.Close() }()
		}
	}()
	var got []time.Duration
	orig := newTCPClient
	newTCPClient = func(d time.Duration) *dns.Client {
		got = append(got, d)
		return orig(d)
	}
	t.Cleanup(func() { newTCPClient = orig })

	_, err := LookupTXT("big.test", pc.LocalAddr().String(), &dns.Client{Timeout: timeout}, new(dns.Msg))
	if err == nil {
		t.Fatal("err = nil, want a timeout from the hanging TCP retry")
	}
	if len(got) != 1 {
		t.Fatalf("TCP clients built = %d, want 1", len(got))
	}
	if got[0] <= 0 || got[0] > timeout-udpDelay {
		t.Fatalf("TCP retry timeout = %s, want more than 0 and at most %s (the %s timeout less the %s UDP answer)",
			got[0], timeout-udpDelay, timeout, udpDelay)
	}
}

// A transport error names the query and the server, and still unwraps to the
// underlying error. An invalid port fails the dial at once on every platform;
// a closed UDP port does not (Windows reports no refusal, so it times out).
func TestDNSTransportErrorNamesQuery(t *testing.T) {
	const server = "127.0.0.1:99999"
	_, err := DNSlookup("example.test", server, "A", 2000)
	if err == nil {
		t.Fatal("err = nil, want a transport error")
	}
	want := "DNS query A example.test. to " + server + " failed: "
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want it to contain %q", err, want)
	}
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		t.Fatalf("errors.As(%v, *net.OpError) = false; the wrap must keep the cause", err)
	}
}

// A timeout names the query and the server too. The query is stubbed to hang so
// that DNSlookup's own bound is what ends it, every time.
func TestDNSTimeoutNamesQuery(t *testing.T) {
	hang := make(chan struct{})
	orig := queryDNS
	queryDNS = func(func(string) ([]string, error), string, string, string, time.Duration) ([]string, error) {
		<-hang
		return nil, nil
	}
	t.Cleanup(func() { queryDNS = orig; close(hang) })

	tests := []struct {
		host, server, qtype string
		want                []string
	}{
		{"example.test", "192.0.2.53", "MX", []string{"DNS query MX example.test. to 192.0.2.53 timed out (200ms)"}},
		{"example.test", "192.0.2.53:5353", "", []string{"DNS query A/AAAA example.test. to 192.0.2.53:5353 timed out"}},
		{"example.test", "", "", []string{"DNS query A/AAAA example.test. to the system resolver timed out"}},
	}
	for _, tt := range tests {
		t.Run(tt.qtype+"/"+tt.server, func(t *testing.T) {
			_, err := DNSlookup(tt.host, tt.server, tt.qtype, 200)
			if err == nil {
				t.Fatal("err = nil, want a timeout")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("err = %q, does not contain %q", err, want)
				}
			}
		})
	}
}
