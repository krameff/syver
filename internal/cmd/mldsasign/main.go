// Command mldsasign signs release files with ML-DSA-87 (FIPS 204), and checks
// that a private key is the one a public key file publishes. The release
// workflow builds it from this tree and goreleaser runs it, once per signed
// file; it is not part of the syver binary.
//
//	mldsasign sign -o <signature file> <file>    # private key PEM on stdin
//	mldsasign check <public key PEM file>        # private key PEM on stdin
//
// The private key is a seed-only PKCS#8 PEM ("PRIVATE KEY"), as written by
// `openssl genpkey -algorithm ML-DSA-87 -provparam ml-dsa.output_formats=seed-only`.
// A signature is the raw FIPS 204 signature over the file's bytes: pure
// ML-DSA, empty context, hedged. It is what `openssl pkeyutl -verify -rawin
// -sigfile` reads.
//
// Exit status: 0 on success, 1 on any failure, 2 on a usage error. Messages
// go to stderr. Key material is never printed.
package main

import (
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// maxKeyInput bounds what is read from stdin. A seed-only ML-DSA PEM is about
// 130 bytes.
const maxKeyInput = 64 << 10

// secretHint names where the release workflow's key comes from.
const secretHint = "check that MLDSA_PRIVATE_KEY is set in the release environment"

// wantParams is the parameter set every key must use.
var wantParams = mldsa.MLDSA87()

// probeMessage is what `check` signs to prove the key can sign.
var probeMessage = []byte("mldsasign signing probe\n")

// mldsaOIDs maps the PKCS#8 algorithm identifiers of ML-DSA to their names.
var mldsaOIDs = map[string]string{
	"2.16.840.1.101.3.4.3.17": "ML-DSA-44",
	"2.16.840.1.101.3.4.3.18": "ML-DSA-65",
	"2.16.840.1.101.3.4.3.19": "ML-DSA-87",
}

const usageText = `usage:
  mldsasign sign -o <signature file> <file>    (private key PEM on stdin)
  mldsasign check <public key PEM file>        (private key PEM on stdin)
`

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	usage := func(msg string) int {
		fmt.Fprintf(stderr, "mldsasign: %s\n%s", msg, usageText)
		return 2
	}
	failed := func(err error) int {
		fmt.Fprintf(stderr, "mldsasign: %v\n", err)
		return 1
	}
	if len(args) == 0 {
		return usage("no command")
	}
	switch args[0] {
	case "sign":
		fs := flag.NewFlagSet("sign", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		out := fs.String("o", "", "signature file")
		if err := fs.Parse(args[1:]); err != nil {
			return usage("sign: " + err.Error())
		}
		if *out == "" || fs.NArg() != 1 {
			return usage("sign needs -o <signature file> and exactly one file to sign")
		}
		if err := signFile(stdin, fs.Arg(0), *out); err != nil {
			return failed(err)
		}
		return 0
	case "check":
		if len(args) != 2 {
			return usage("check needs exactly one public key file")
		}
		if err := checkKey(stdin, args[1], stdout); err != nil {
			return failed(err)
		}
		return 0
	default:
		return usage(fmt.Sprintf("unknown command %q", args[0]))
	}
}

// signFile signs file with the key on stdin and writes the signature to out.
// On any failure out is left as it was.
func signFile(stdin io.Reader, file, out string) error {
	sk, err := readPrivateKey(stdin)
	if err != nil {
		return err
	}
	msg, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("cannot read the file to sign: %w", err)
	}
	sig, err := signMessage(sk, msg, false)
	if err != nil {
		return fmt.Errorf("signing %s: %w", file, err)
	}
	// A fault check: the signature must verify with the key's own public key
	// before it is written.
	if err := mldsa.Verify(sk.PublicKey(), msg, sig, nil); err != nil {
		return fmt.Errorf("the signature made for %s does not verify: %w", file, err)
	}
	return writeAtomic(out, sig)
}

// checkKey checks that the key on stdin is the one published in pubPath and
// that a signature it makes verifies against that file's key.
func checkKey(stdin io.Reader, pubPath string, stdout io.Writer) error {
	sk, err := readPrivateKey(stdin)
	if err != nil {
		return err
	}
	pk, err := readPublicKey(pubPath)
	if err != nil {
		return err
	}
	want, err := fingerprint(pk)
	if err != nil {
		return err
	}
	if !sk.PublicKey().Equal(pk) {
		got, err := fingerprint(sk.PublicKey())
		if err != nil {
			return err
		}
		return fmt.Errorf("the private key on stdin is not the key published in %s: "+
			"its public key's SHA-256 is %s, and %s holds %s. Signatures made with it "+
			"cannot be verified by anyone. Replace the MLDSA_PRIVATE_KEY secret in the "+
			"release environment with the private key of %s",
			pubPath, got, pubPath, want, pubPath)
	}
	sig, err := signMessage(sk, probeMessage, false)
	if err != nil {
		return fmt.Errorf("signing probe: %w", err)
	}
	if err := mldsa.Verify(pk, probeMessage, sig, nil); err != nil {
		return fmt.Errorf("signing probe: the signature does not verify against %s: %w", pubPath, err)
	}
	fmt.Fprintf(stdout, "%s key matches %s, SHA-256 of the public key: %s\n", wantParams, pubPath, want)
	fmt.Fprintln(stdout, "Signing probe succeeded.")
	return nil
}

// readPrivateKey reads one seed-only PKCS#8 "PRIVATE KEY" PEM block holding an
// ML-DSA-87 key. The key's form is read from the PKCS#8 structure itself, so
// each unusable form gets its own message.
func readPrivateKey(r io.Reader) (*mldsa.PrivateKey, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxKeyInput+1))
	if err != nil {
		return nil, fmt.Errorf("reading the private key from stdin: %w", err)
	}
	if len(b) > maxKeyInput {
		return nil, fmt.Errorf("stdin holds more than %d bytes; expected exactly one PEM block", maxKeyInput)
	}
	blocks := pemBlocks(b)
	switch {
	case len(blocks) > 1:
		return nil, fmt.Errorf("stdin holds %d PEM blocks; expected exactly one PEM block, a \"PRIVATE KEY\"", len(blocks))
	case len(blocks) == 0:
		return nil, fmt.Errorf("no PEM \"PRIVATE KEY\" block on stdin; %s", secretHint)
	case blocks[0].Type != "PRIVATE KEY":
		return nil, fmt.Errorf("no PEM \"PRIVATE KEY\" block on stdin (found %q); %s", blocks[0].Type, secretHint)
	}
	der := blocks[0].Bytes

	var pk8 struct {
		Version    int
		Algo       pkix.AlgorithmIdentifier
		PrivateKey []byte
	}
	if _, err := asn1.Unmarshal(der, &pk8); err != nil {
		return nil, fmt.Errorf("the PRIVATE KEY block on stdin is not a PKCS#8 key: %w", err)
	}
	name, ok := mldsaOIDs[pk8.Algo.Algorithm.String()]
	if !ok {
		return nil, fmt.Errorf("the key on stdin is not an ML-DSA key (its algorithm is OID %s)", pk8.Algo.Algorithm)
	}
	if len(pk8.PrivateKey) == 0 {
		return nil, fmt.Errorf("the %s key on stdin is empty", name)
	}
	switch pk8.PrivateKey[0] {
	case 0x80: // [0] IMPLICIT OCTET STRING: the seed
	case 0x30:
		return nil, errors.New("the key on stdin is not a seed-only ML-DSA key (it holds the seed and the expanded key); " +
			"convert it with `openssl pkey -provparam ml-dsa.output_formats=seed-only`")
	case 0x04:
		return nil, errors.New("the key on stdin is not a seed-only ML-DSA key (it holds only the expanded key, without the seed); " +
			"the seed cannot be recovered from it, so generate a new key")
	default:
		return nil, fmt.Errorf("the %s key on stdin is malformed (its private key starts with tag 0x%02x)", name, pk8.PrivateKey[0])
	}
	if name != wantParams.String() {
		return nil, fmt.Errorf("the key on stdin is %s, want %s", name, wantParams)
	}
	key, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("the %s key on stdin does not parse: %w", name, err)
	}
	sk, ok := key.(*mldsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("the key on stdin is not an ML-DSA key (%T)", key)
	}
	if p := sk.PublicKey().Parameters(); p != wantParams {
		return nil, fmt.Errorf("the key on stdin is %s, want %s", p, wantParams)
	}
	return sk, nil
}

// readPublicKey reads a file holding exactly one "PUBLIC KEY" PEM block, a
// PKIX ML-DSA-87 public key.
func readPublicKey(path string) (*mldsa.PublicKey, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the public key: %w", err)
	}
	blocks := pemBlocks(b)
	if len(blocks) != 1 || blocks[0].Type != "PUBLIC KEY" {
		return nil, fmt.Errorf("%s: want exactly one PEM \"PUBLIC KEY\" block, found %d PEM blocks", path, len(blocks))
	}
	key, err := x509.ParsePKIXPublicKey(blocks[0].Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	pk, ok := key.(*mldsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("%s is not an ML-DSA public key (%T)", path, key)
	}
	if p := pk.Parameters(); p != wantParams {
		return nil, fmt.Errorf("%s holds an %s public key, want %s", path, p, wantParams)
	}
	return pk, nil
}

// pemBlocks returns every PEM block in b, skipping any text around them.
func pemBlocks(b []byte) []*pem.Block {
	var blocks []*pem.Block
	for {
		var blk *pem.Block
		blk, b = pem.Decode(b)
		if blk == nil {
			return blocks
		}
		blocks = append(blocks, blk)
	}
}

// fingerprint is the lowercase hex SHA-256 of the key's PKIX DER encoding, as
// `openssl pkey -pubin -outform DER | sha256sum` prints it.
func fingerprint(pk *mldsa.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(pk)
	if err != nil {
		return "", fmt.Errorf("encoding the public key: %w", err)
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:]), nil
}

// signMessage signs msg with pure ML-DSA and an empty context. Hedged signing
// is the default; deterministic signing gives the bytes OpenSSL gives with
// `-pkeyopt deterministic:1`.
func signMessage(sk *mldsa.PrivateKey, msg []byte, deterministic bool) ([]byte, error) {
	opts := &mldsa.Options{}
	if deterministic {
		return sk.SignDeterministic(msg, opts)
	}
	return sk.Sign(rand.Reader, msg, opts)
}

// writeAtomic writes data to a new file in path's directory and renames it
// onto path, so path is either left as it was or holds all of data. The file
// is closed before the rename, which Windows requires, and removed on any
// failure.
func writeAtomic(path string, data []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".mldsasign-*")
	if err != nil {
		return fmt.Errorf("cannot write the signature to %s: %w", path, err)
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return fmt.Errorf("cannot write the signature to %s: %w", path, err)
	}
	if err = f.Sync(); err != nil {
		return fmt.Errorf("cannot write the signature to %s: %w", path, err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("cannot write the signature to %s: %w", path, err)
	}
	if err = os.Chmod(tmp, 0o644); err != nil {
		return fmt.Errorf("cannot write the signature to %s: %w", path, err)
	}
	if err = os.Rename(tmp, path); err != nil {
		return fmt.Errorf("cannot write the signature to %s: %w", path, err)
	}
	return nil
}
