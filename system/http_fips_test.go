package system

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/fips140"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/krameff/syver/internal/doctest"
	"github.com/krameff/syver/util"
)

// TestHTTPAllowInsecureUnderFIPSOnly checks that `allow-insecure: true` still
// lets an http check reach a server whose certificate does not verify when the
// binary runs with GODEBUG=fips140=only, and that without it the check fails
// on the certificate. docs/fips.md says allow-insecure keeps working in FIPS
// 140-3 mode for a certificate whose key FIPS 140-3 allows; this is the test
// behind that sentence (TestHTTPWeakCertificateUnderFIPSOnly covers one whose
// key it does not).
//
// The server's certificate is a self-signed ECDSA P-256 one, which the FIPS
// module accepts, so the only thing standing between the check and the server
// is the verification that allow-insecure turns off.
//
// It only runs in host-gate.sh's fips-only stage, which lists it by name in
// FIPS_ONLY_TESTS, so a skip there fails the gate.
//
// REVERT-PROOF (in the only-mode pass): setting InsecureSkipVerify to false in
// DefHTTP.setupReal fails the allow-insecure row with the x509 error.
func TestHTTPAllowInsecureUnderFIPSOnly(t *testing.T) {
	if !fips140.Enforced() {
		t.Skip("run with GODEBUG=fips140=only go test -count=1 -v -run TestHTTPAllowInsecureUnderFIPSOnly ./system/")
	}

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{selfSignedP256(t)}}
	// The refused handshake is the point of the second request; keep the
	// server's log of it out of the test output.
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	t.Cleanup(srv.Close)

	status := func(allowInsecure bool) (int, error) {
		h := NewDefHTTP(context.Background(), srv.URL, nil, util.Config{
			AllowInsecure: allowInsecure,
			Timeout:       5 * time.Second,
		})
		defer func() { _ = h.Close() }()
		return h.Status()
	}

	got, err := status(true)
	if err != nil || got != http.StatusOK {
		t.Errorf("allow-insecure: true under fips140=only: status %d, err %v; want 200 and no error", got, err)
	}

	got, err = status(false)
	if err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Errorf("allow-insecure: false under fips140=only: status %d, err %v; want a certificate error", got, err)
	}
}

// selfSignedP256 returns a certificate for 127.0.0.1 that no trust store
// knows, signed by its own ECDSA P-256 key.
func selfSignedP256(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "syver fips test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// tlsChildEnv makes a TLS test's own binary run as the test's TLS server
// instead of as the test. FIPS 140-3 mode applies to a whole process, so a
// server that FIPS mode would refuse must run in a child with the mode off:
// in-process, the server would refuse itself, and the test would then prove
// nothing about the check. The value says which server; tlsChildCertEnv names
// the file the child writes its certificate to, for `ca-file:`.
const (
	tlsChildEnv     = "SYVER_TEST_TLS_CHILD_SERVER"
	tlsChildCertEnv = "SYVER_TEST_TLS_CHILD_CERT"
)

// serveTLSChildIfAsked runs the child server when this process is the child,
// and reports whether it was. Call it first in a test that uses
// startTLSChild, before any skip.
func serveTLSChildIfAsked(t *testing.T) bool {
	kind := os.Getenv(tlsChildEnv)
	if kind == "" {
		return false
	}
	var cfg *tls.Config
	switch kind {
	case "x25519":
		// TLS 1.3 whose only key exchange is X25519.
		cfg = &tls.Config{Certificates: []tls.Certificate{selfSignedP256(t)}, MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.X25519}}
	case "rsa1024":
		// A certificate whose RSA key is 1024 bits.
		cfg = &tls.Config{Certificates: []tls.Certificate{selfSignedRSA(t, 1024)}}
	default:
		t.Fatalf("unknown %s=%s", tlsChildEnv, kind)
	}
	if f := os.Getenv(tlsChildCertEnv); f != "" {
		pemCert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cfg.Certificates[0].Certificate[0]})
		if err := os.WriteFile(f, pemCert, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srv.TLS = cfg
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	defer srv.Close()
	fmt.Printf("ADDR %s\n", srv.Listener.Addr())
	_, _ = io.Copy(io.Discard, os.Stdin)
	return true
}

// startTLSChild starts the test binary again as a TLS server of the given
// kind, with FIPS 140-3 mode off, and returns its address and the path of its
// certificate as PEM. The server stops when the test ends.
func startTLSChild(t *testing.T, kind string) (addr, certFile string) {
	t.Helper()
	certFile = filepath.Join(t.TempDir(), "server.pem")
	child := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1")
	child.Env = append(os.Environ(), tlsChildEnv+"="+kind, tlsChildCertEnv+"="+certFile, "GODEBUG=fips140=off")
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	child.Stderr = os.Stderr
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close() // the server stops at EOF on its stdin
		_ = child.Wait()
	})
	lines := bufio.NewScanner(stdout)
	for lines.Scan() {
		if a, ok := strings.CutPrefix(lines.Text(), "ADDR "); ok {
			addr = a
			break
		}
	}
	if addr == "" {
		t.Fatalf("the %s TLS server did not start: %v", kind, lines.Err())
	}
	go func() {
		for lines.Scan() { // drain, so the child never blocks on its stdout
		}
	}()
	return addr, certFile
}

// checkStatus runs an http check against url with cfg and returns its result.
func checkStatus(url string, cfg util.Config) (int, error) {
	cfg.Timeout = 5 * time.Second
	h := NewDefHTTP(context.Background(), url, nil, cfg)
	defer func() { _ = h.Close() }()
	return h.Status()
}

// assertDocError checks err against a docs/fips.md example of the form
// `Get "https://<host>/...": <error>`: the error must be `Get "<url>": ` and
// then the documented error text, whatever host the docs use.
func assertDocError(t *testing.T, name, url string, err error) {
	t.Helper()
	doc := doctest.Block(t, "docs/fips.md", name)
	docURL, docErr, ok := strings.Cut(doc, `": `)
	if !ok || !strings.HasPrefix(docURL, `Get "https://`) {
		t.Fatalf("docs/fips.md %s is %q; want `Get \"<url>\": <error>`", name, doc)
	}
	if err == nil {
		t.Fatalf("the check succeeded; docs/fips.md (%s) says it fails with\n%s", name, doc)
	}
	if want := `Get "` + url + `": ` + docErr; err.Error() != want {
		t.Errorf("the check's error is\n%s\ndocs/fips.md (%s, with this test's URL) says\n%s", err, name, want)
	}
}

// TestHTTPHandshakeFailureUnderFIPSOnly: in FIPS mode an http check against a
// server that offers nothing FIPS 140-3 approves fails its handshake, with
// the error docs/fips.md quotes as the fips-tls-error example. The server is
// TLS 1.3 with X25519 as its only key exchange, which FIPS mode does not
// allow.
//
// FIPS-only: it runs in host-gate.sh's fips-only stage, which lists it in
// FIPS_ONLY_TESTS, so a skip there fails the gate.
//
// REVERT-PROOF: run with the skip removed and FIPS mode off (plain
// `go test -run TestHTTPHandshakeFailureUnderFIPSOnly ./system/`): the check
// gets status 200 and the test fails.
func TestHTTPHandshakeFailureUnderFIPSOnly(t *testing.T) {
	if serveTLSChildIfAsked(t) {
		return
	}
	if !fips140.Enforced() {
		t.Skip("run with GODEBUG=fips140=only go test -count=1 -v -run TestHTTPHandshakeFailureUnderFIPSOnly ./system/")
	}
	addr, _ := startTLSChild(t, "x25519")
	url := "https://" + addr + "/x25519only"
	_, err := checkStatus(url, util.Config{AllowInsecure: true})
	assertDocError(t, "fips-tls-error", url, err)
}

// TestHTTPWeakCertificateUnderFIPSOnly: under GODEBUG=fips140=only a server
// whose certificate has a key FIPS 140-3 does not allow (RSA, 1024 bits) fails
// the check twice over, as docs/fips.md says: with `ca-file:` trusting it, the
// chain is refused (fips-tls-cert-error); with `allow-insecure: true`, the
// server's signature is refused (fips-tls-weak-key-error).
//
// FIPS-only: it runs in host-gate.sh's fips-only stage, which lists it in
// FIPS_ONLY_TESTS, so a skip there fails the gate.
//
// REVERT-PROOF: run with the skip removed and FIPS mode off: both checks get
// status 200 and the test fails.
func TestHTTPWeakCertificateUnderFIPSOnly(t *testing.T) {
	if serveTLSChildIfAsked(t) {
		return
	}
	if !fips140.Enforced() {
		t.Skip("run with GODEBUG=fips140=only go test -count=1 -v -run TestHTTPWeakCertificateUnderFIPSOnly ./system/")
	}
	addr, certFile := startTLSChild(t, "rsa1024")
	url := "https://" + addr + "/"
	_, err := checkStatus(url, util.Config{CAFile: certFile})
	assertDocError(t, "fips-tls-cert-error", url, err)
	_, err = checkStatus(url, util.Config{AllowInsecure: true})
	assertDocError(t, "fips-tls-weak-key-error", url, err)
}

// TestHTTPWeakCertificateUnderFIPS: in FIPS 140-3 mode `on` (a -fips build,
// or GODEBUG=fips140=on) the same RSA-1024 server fails a verified check with
// the fips-tls-cert-error text, while `allow-insecure: true` still reaches
// it, as docs/fips.md says.
//
// It runs in host-gate.sh's fips-module pass (a GOFIPS140 build, mode on),
// which requires it to PASS.
//
// REVERT-PROOF: run with the skip removed and FIPS mode off: the verified
// check gets status 200 and the test fails.
func TestHTTPWeakCertificateUnderFIPS(t *testing.T) {
	if serveTLSChildIfAsked(t) {
		return
	}
	if !fips140.Enabled() || fips140.Enforced() {
		t.Skip("run with GODEBUG=fips140=on go test -count=1 -v -run TestHTTPWeakCertificateUnderFIPS$ ./system/")
	}
	addr, certFile := startTLSChild(t, "rsa1024")
	url := "https://" + addr + "/"
	_, err := checkStatus(url, util.Config{CAFile: certFile})
	assertDocError(t, "fips-tls-cert-error", url, err)
	if status, err := checkStatus(url, util.Config{AllowInsecure: true}); err != nil || status != http.StatusOK {
		t.Errorf("allow-insecure: true in FIPS mode on: status %d, err %v; want 200, as docs/fips.md says", status, err)
	}
}

// selfSignedRSA returns a self-signed certificate for 127.0.0.1 with an RSA
// key of the given size, signed with SHA-256.
func selfSignedRSA(t *testing.T, bits int) tls.Certificate {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "syver fips test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
