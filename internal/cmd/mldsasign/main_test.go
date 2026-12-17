package main

import (
	"bytes"
	"crypto/mldsa"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixtures under testdata/ were made by OpenSSL (testdata/README.md), so
// these tests compare the signer with OpenSSL rather than with itself.

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// message is message.txt with LF line endings, whatever the checkout did.
func message(t *testing.T) []byte {
	t.Helper()
	return bytes.ReplaceAll(readFixture(t, "message.txt"), []byte("\r\n"), []byte("\n"))
}

func hexFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.TrimSpace(string(readFixture(t, name))))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return b
}

func fixtureKey(t *testing.T) *mldsa.PrivateKey {
	t.Helper()
	sk, err := readPrivateKey(bytes.NewReader(readFixture(t, "openssl-test-key.pem")))
	if err != nil {
		t.Fatal(err)
	}
	return sk
}

func fixturePublicKey(t *testing.T) *mldsa.PublicKey {
	t.Helper()
	pk, err := readPublicKey(filepath.Join("testdata", "openssl-test-key.pub.pem"))
	if err != nil {
		t.Fatal(err)
	}
	return pk
}

func runCmd(t *testing.T, stdin []byte, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	rc := run(args, bytes.NewReader(stdin), &stdout, &stderr)
	return rc, stdout.String(), stderr.String()
}

func requireParts(t *testing.T, what, got string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Errorf("%s: %q does not contain %q", what, got, p)
		}
	}
}

// TestSignMatchesOpenSSL (T1): the deterministic path gives OpenSSL's
// deterministic signature byte for byte, so the framing (pure ML-DSA-87, empty
// context, the message's bytes) is OpenSSL's; and OpenSSL's hedged signature
// verifies, and stops verifying when the message changes.
//
// REVERT-PROOF: a context on the deterministic path, signing sha256(msg), or
// signing with another parameter set changes the bytes and fails the first
// check.
func TestSignMatchesOpenSSL(t *testing.T) {
	sk, msg := fixtureKey(t), message(t)
	got, err := signMessage(sk, msg, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := hexFixture(t, "message.openssl-det.sig.hex"); !bytes.Equal(got, want) {
		t.Errorf("deterministic signature differs from OpenSSL's: %d bytes, want %d; first bytes %x, want %x",
			len(got), len(want), got[:min(16, len(got))], want[:min(16, len(want))])
	}

	pk := fixturePublicKey(t)
	hedged := hexFixture(t, "message.openssl.sig.hex")
	if err := mldsa.Verify(pk, msg, hedged, nil); err != nil {
		t.Errorf("OpenSSL's hedged signature does not verify: %v", err)
	}
	changed := bytes.Clone(msg)
	changed[0] ^= 1
	if err := mldsa.Verify(pk, changed, hedged, nil); err == nil {
		t.Error("OpenSSL's hedged signature verifies on a changed message")
	}
}

// TestReadPrivateKey (T2): the seed-only ML-DSA-87 key is read, with or
// without its last newline and with a blank line added; every other input
// fails with a message naming what is wrong.
//
// REVERT-PROOF: wantParams = mldsa.MLDSA65() fails the valid rows; removing
// the structural 0x04 case fails the expanded-only row on its message.
func TestReadPrivateKey(t *testing.T) {
	valid := readFixture(t, "openssl-test-key.pem")
	trimmed := bytes.TrimRight(valid, "\r\n")
	pub := readFixture(t, "openssl-test-key.pub.pem")
	big := append(bytes.Repeat([]byte("x"), maxKeyInput), valid...)

	for _, tc := range []struct {
		name  string
		input []byte
		want  []string // empty: must succeed
	}{
		{"seed-only", valid, nil},
		{"seed-only without the last newline", trimmed, nil},
		{"seed-only with a blank line added", append(bytes.Clone(valid), '\n', '\n'), nil},
		{"empty", nil, []string{`no PEM "PRIVATE KEY" block on stdin`, "check that MLDSA_PRIVATE_KEY is set in the release environment"}},
		{"not PEM", []byte("this is not a key\n"), []string{`no PEM "PRIVATE KEY" block on stdin`, "MLDSA_PRIVATE_KEY"}},
		{"two PEM blocks", append(bytes.Clone(valid), valid...), []string{"expected exactly one PEM block"}},
		{"a PUBLIC KEY block", pub, []string{`no PEM "PRIVATE KEY" block on stdin`, `"PUBLIC KEY"`}},
		{"over 64 KiB", big, []string{"expected exactly one PEM block", "65536"}},
		{"seed and expanded", readFixture(t, "seed-and-expanded-key.pem"),
			[]string{"not a seed-only ML-DSA key (it holds the seed and the expanded key)", "-provparam ml-dsa.output_formats=seed-only"}},
		{"expanded only", readFixture(t, "expanded-only-key.pem"),
			[]string{"not a seed-only ML-DSA key (it holds only the expanded key, without the seed)", "generate a new key"}},
		{"ed25519", readFixture(t, "ed25519-key.pem"), []string{"is not an ML-DSA key"}},
		{"ML-DSA-65", readFixture(t, "mldsa65-key.pem"), []string{"is ML-DSA-65, want ML-DSA-87"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sk, err := readPrivateKey(bytes.NewReader(tc.input))
			if len(tc.want) == 0 {
				if err != nil {
					t.Fatalf("readPrivateKey: %v", err)
				}
				if !sk.PublicKey().Equal(fixturePublicKey(t)) {
					t.Error("the key read is not the fixture's key")
				}
				return
			}
			if err == nil {
				t.Fatal("readPrivateKey succeeded, want an error")
			}
			requireParts(t, "error", err.Error(), tc.want...)
		})
	}
}

// TestCheck (T3): check accepts the key's own public PEM and prints its
// fingerprint, and refuses any other key, naming both fingerprints and the
// secret to replace.
//
// REVERT-PROOF: skipping the Equal comparison fails the other-key row (no
// fingerprints in the message); wantParams = mldsa.MLDSA65() fails the
// matching row.
func TestCheck(t *testing.T) {
	key := readFixture(t, "openssl-test-key.pem")
	pubPath := filepath.Join("testdata", "openssl-test-key.pub.pem")
	otherPath := filepath.Join("testdata", "other-key.pub.pem")
	want, err := fingerprint(fixturePublicKey(t))
	if err != nil {
		t.Fatal(err)
	}
	otherPK, err := readPublicKey(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	other, err := fingerprint(otherPK)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("matching", func(t *testing.T) {
		rc, stdout, stderr := runCmd(t, key, "check", pubPath)
		if rc != 0 {
			t.Fatalf("rc %d, stderr %q", rc, stderr)
		}
		requireParts(t, "stdout", stdout,
			"ML-DSA-87 key matches "+pubPath+", SHA-256 of the public key: "+want+"\n",
			"Signing probe succeeded.\n")
	})
	t.Run("other key", func(t *testing.T) {
		rc, _, stderr := runCmd(t, key, "check", otherPath)
		if rc != 1 {
			t.Fatalf("rc %d, want 1", rc)
		}
		requireParts(t, "stderr", stderr, want, other, otherPath,
			"Replace the MLDSA_PRIVATE_KEY secret in the release environment")
	})
	t.Run("ML-DSA-65 public key", func(t *testing.T) {
		p := filepath.Join("testdata", "mldsa65-key.pub.pem")
		rc, _, stderr := runCmd(t, key, "check", p)
		if rc != 1 {
			t.Fatalf("rc %d, want 1", rc)
		}
		requireParts(t, "stderr", stderr, p, "ML-DSA-65", "want ML-DSA-87")
	})
	t.Run("missing public key file", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "missing.pem")
		rc, _, stderr := runCmd(t, key, "check", p)
		if rc != 1 {
			t.Fatalf("rc %d, want 1", rc)
		}
		requireParts(t, "stderr", stderr, p)
	})
	t.Run("no arguments", func(t *testing.T) {
		if rc, _, _ := runCmd(t, key, "check"); rc != 2 {
			t.Errorf("rc %d, want 2", rc)
		}
	})
}

// tempFiles lists the files writeAtomic's temporary names would leave in dir.
func tempFiles(t *testing.T, dir string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, ".mldsasign-*"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestSign (T4): sign, the path goreleaser runs, writes a signature that
// verifies with the public key and an empty context; on any failure it exits
// non-zero and leaves no file at -o and no temporary file behind.
//
// REVERT-PROOF: a context on the hedged path, signing sha256(msg), or writing
// base64 fails the verify; os.WriteFile onto -o before signing completes
// fails "no file at -o"; not removing the temporary file on error fails "no
// temporary file"; returning 0 on a read error fails the missing-file row.
func TestSign(t *testing.T) {
	key := readFixture(t, "openssl-test-key.pem")
	pk := fixturePublicKey(t)
	msg := message(t)

	newFile := func(t *testing.T) (dir, file string) {
		t.Helper()
		dir = t.TempDir()
		file = filepath.Join(dir, "syver_0.0.0_SHA256SUMS")
		if err := os.WriteFile(file, msg, 0o644); err != nil {
			t.Fatal(err)
		}
		return dir, file
	}
	noFile := func(t *testing.T, path string) {
		t.Helper()
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s exists after a failed sign", path)
		}
	}
	noTemp := func(t *testing.T, dir string) {
		t.Helper()
		if m := tempFiles(t, dir); len(m) > 0 {
			t.Errorf("temporary files left behind: %q", m)
		}
	}

	t.Run("signs", func(t *testing.T) {
		dir, file := newFile(t)
		out := file + ".mldsa.sig"
		rc, _, stderr := runCmd(t, key, "sign", "-o", out, file)
		if rc != 0 {
			t.Fatalf("rc %d, stderr %q", rc, stderr)
		}
		sig, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if len(sig) != mldsa.MLDSA87SignatureSize {
			t.Errorf("signature is %d bytes, want %d", len(sig), mldsa.MLDSA87SignatureSize)
		}
		if err := mldsa.Verify(pk, msg, sig, nil); err != nil {
			t.Errorf("the signature does not verify with an empty context: %v", err)
		}
		noTemp(t, dir)
	})
	t.Run("replaces an existing signature", func(t *testing.T) {
		dir, file := newFile(t)
		out := file + ".mldsa.sig"
		if err := os.WriteFile(out, []byte("stale"), 0o644); err != nil {
			t.Fatal(err)
		}
		if rc, _, stderr := runCmd(t, key, "sign", "-o", out, file); rc != 0 {
			t.Fatalf("rc %d, stderr %q", rc, stderr)
		}
		sig, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if err := mldsa.Verify(pk, msg, sig, nil); err != nil {
			t.Errorf("the replaced signature does not verify: %v", err)
		}
		noTemp(t, dir)
	})
	t.Run("file to sign missing", func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "missing")
		out := file + ".mldsa.sig"
		rc, _, stderr := runCmd(t, key, "sign", "-o", out, file)
		if rc != 1 {
			t.Fatalf("rc %d, want 1", rc)
		}
		requireParts(t, "stderr", stderr, file)
		noFile(t, out)
		noTemp(t, dir)
	})
	t.Run("output directory missing", func(t *testing.T) {
		_, file := newFile(t)
		out := filepath.Join(t.TempDir(), "no-such-dir", "f.mldsa.sig")
		rc, _, stderr := runCmd(t, key, "sign", "-o", out, file)
		if rc != 1 {
			t.Fatalf("rc %d, want 1", rc)
		}
		requireParts(t, "stderr", stderr, out)
		noFile(t, out)
	})
	t.Run("bad key", func(t *testing.T) {
		dir, file := newFile(t)
		out := file + ".mldsa.sig"
		rc, _, stderr := runCmd(t, nil, "sign", "-o", out, file)
		if rc != 1 {
			t.Fatalf("rc %d, want 1", rc)
		}
		requireParts(t, "stderr", stderr, `no PEM "PRIVATE KEY" block on stdin`)
		noFile(t, out)
		noTemp(t, dir)
	})
	t.Run("usage", func(t *testing.T) {
		_, file := newFile(t)
		for _, args := range [][]string{
			{"sign", file},
			{"sign", "-o", file + ".sig"},
			{"sign", "-o", file + ".sig", file, "extra"},
			{"sign", "-x", file},
			{},
			{"verify", file},
		} {
			if rc, _, _ := runCmd(t, key, args...); rc != 2 {
				t.Errorf("%q: rc %d, want 2", args, rc)
			}
		}
	})
}

// TestWriteAtomicFailureLeavesNothing: a rename that cannot happen (the target
// is a directory) leaves the target as it was and no temporary file.
func TestWriteAtomicFailureLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sig")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "keep"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(target, []byte("data")); err == nil {
		t.Fatal("writeAtomic onto a non-empty directory succeeded")
	}
	if fi, err := os.Stat(target); err != nil || !fi.IsDir() {
		t.Errorf("the target changed: %v", err)
	}
	if m := tempFiles(t, dir); len(m) > 0 {
		t.Errorf("temporary files left behind: %q", m)
	}
}
