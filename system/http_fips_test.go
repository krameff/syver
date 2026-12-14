package system

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/fips140"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/krameff/syver/util"
)

// TestHTTPAllowInsecureUnderFIPSOnly checks that `allow-insecure: true` still
// lets an http check reach a server whose certificate does not verify when the
// binary runs with GODEBUG=fips140=only, and that without it the check fails
// on the certificate. docs/installation.md says allow-insecure keeps working
// in FIPS 140-3 mode; this is the test behind that sentence.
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
