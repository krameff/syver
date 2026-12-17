package repotest

import (
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/krameff/syver/internal/doctest"
)

// mldsaKeyFile is the published ML-DSA public key, at the repository root and
// in every release from 0.24.0.
const mldsaKeyFile = "krameff-syver-key-mldsa.pem"

// mldsaInteropScript runs the docs' signature examples (ci/mldsa-interop.sh).
const mldsaInteropScript = "ci/mldsa-interop.sh"

// TestPublishedMLDSAKey (T7): the published key is one PKIX ML-DSA-87 public
// key; its fingerprint, the SHA-256 of that DER, is the one RELEASES.md and
// the installation docs publish; the release publishes it beside the binaries
// and lists it in the signed checksum file; and git does not ignore it.
//
// REVERT-PROOF: changing a digit of the fingerprint in RELEASES.md or in
// docs/installation.md fails the second check; removing the PEM's glob from
// published_extra_files fails the third.
func TestPublishedMLDSAKey(t *testing.T) {
	b, err := os.ReadFile(mldsaKeyFile)
	if err != nil {
		t.Fatal(err)
	}
	blk, rest := pem.Decode(b)
	if blk == nil || blk.Type != "PUBLIC KEY" {
		t.Fatalf("%s: want a PEM \"PUBLIC KEY\" block", mldsaKeyFile)
	}
	if more, _ := pem.Decode(rest); more != nil {
		t.Errorf("%s holds a second PEM block (%q)", mldsaKeyFile, more.Type)
	}
	key, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		t.Fatalf("%s: %v", mldsaKeyFile, err)
	}
	pk, ok := key.(*mldsa.PublicKey)
	if !ok {
		t.Fatalf("%s is a %T, want an ML-DSA public key", mldsaKeyFile, key)
	}
	if p := pk.Parameters(); p != mldsa.MLDSA87() {
		t.Errorf("%s is %s, want ML-DSA-87", mldsaKeyFile, p)
	}

	// 2. The published fingerprint.
	sum := sha256.Sum256(blk.Bytes)
	fpr := hex.EncodeToString(sum[:])
	for _, doc := range []string{"RELEASES.md", "docs/installation.md"} {
		if !strings.Contains(readText(t, doc), fpr) {
			t.Errorf("%s does not publish %s's fingerprint %s", doc, mldsaKeyFile, fpr)
		}
	}

	// 3. Published with the release, and in its checksum file.
	cfg := readGoreleaserConfig(t)
	if !slices.Contains(expandGlobs(t, cfg.Checksum.ExtraFiles), mldsaKeyFile) {
		t.Errorf("no checksum.extra_files glob (published_extra_files) matches %s", mldsaKeyFile)
	}

	// 4. Not ignored by git, so it can be committed without -f.
	checkNotIgnored(t, mldsaKeyFile)
}

// checkNotIgnored fails if git would ignore path. Without git, or outside a
// work tree, there is nothing to check.
func checkNotIgnored(t *testing.T, paths ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Log("git not found: not checking .gitignore")
		return
	}
	if err := exec.Command("git", "rev-parse", "--is-inside-work-tree").Run(); err != nil {
		t.Log("not a git work tree: not checking .gitignore")
		return
	}
	for _, p := range paths {
		// Exit 0 without -v means ignored; -v would also report a negated
		// (un-ignoring) pattern with exit 0.
		if exec.Command("git", "check-ignore", "-q", "--no-index", p).Run() == nil {
			out, _ := exec.Command("git", "check-ignore", "-v", "--no-index", p).Output()
			t.Errorf("git ignores %s (%s); it must be committed", p, strings.TrimSpace(string(out)))
		}
	}
}

// TestMLDSAFixturesNotIgnored: mldsasign's OpenSSL fixtures are committed,
// though the repository ignores *.pem everywhere else.
func TestMLDSAFixturesNotIgnored(t *testing.T) {
	m, err := filepath.Glob(filepath.Join("internal", "cmd", "mldsasign", "testdata", "*.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m) == 0 {
		t.Fatal("no internal/cmd/mldsasign/testdata/*.pem fixtures")
	}
	for i := range m {
		m[i] = filepath.ToSlash(m[i])
	}
	checkNotIgnored(t, m...)
}

// docSection returns the lines of a Markdown file from the heading line
// starting with heading up to the next heading of the same or a higher level,
// and the 1-based number of its first line.
func docSection(t *testing.T, path, heading string) ([]string, int) {
	t.Helper()
	lines := strings.Split(readText(t, path), "\n")
	level := strings.Index(heading, " ")
	for i, l := range lines {
		if !strings.HasPrefix(l, heading) {
			continue
		}
		end := len(lines)
		inFence := false
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(strings.TrimLeft(lines[j], " \t"), "```") {
				inFence = !inFence
				continue
			}
			if h := strings.Index(lines[j], " "); !inFence && h > 0 && h <= level && strings.Trim(lines[j][:h], "#") == "" {
				end = j
				break
			}
		}
		return lines[i:end], i + 1
	}
	t.Fatalf("%s has no heading %q", path, heading)
	return nil, 0
}

var (
	exampleMarkerRe = regexp.MustCompile(`^\s*<!-- example: (\S+) -->\s*$`)
	knownListRe     = regexp.MustCompile(`(?m)^KNOWN="([^"]*)"`)
	setsSyverVerRe  = regexp.MustCompile(`(?m)^(\$ )?SYVER_VER=v[0-9]`)
	bareEnvVerRe    = regexp.MustCompile(`-e SYVER_VER(\s|$)`)
)

// TestMLDSAInteropScript (T6): the docs and ci/mldsa-interop.sh agree. The
// installation page has exactly one ML-DSA recipe line and one container
// line, written the way the script greps them; the script's negative checks
// require OpenSSL's rejection text; every code block in the signature
// sections of docs/installation.md and README.md carries an example marker;
// the script runs exactly the sig-* and mldsa-* examples those pages mark;
// and every example that uses SYVER_VER sets it.
//
// REVERT-PROOF: deleting one block's marker fails the marker check, naming
// the block's line; renaming a marker in the docs only fails the names check,
// naming both sides; dropping the Ed25519 example's SYVER_VER= line fails the
// last check; changing the container line to -e SYVER_VER with no value fails
// the first.
func TestMLDSAInteropScript(t *testing.T) {
	doc := readText(t, "docs/installation.md")
	script := readText(t, mldsaInteropScript)

	// 1. The two lines the script reads from the page.
	const recipe = "openssl pkeyutl -verify -pubin -inkey krameff-syver-key-mldsa.pem -rawin "
	const container = `docker run --rm -e SYVER_VER="$SYVER_VER" `
	for _, prefix := range []string{recipe, container} {
		n := 0
		for _, l := range strings.Split(doc, "\n") {
			if strings.HasPrefix(l, prefix) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("docs/installation.md has %d lines starting %q, want exactly one", n, prefix)
		}
		if !strings.Contains(script, prefix) {
			t.Errorf("%s does not read the line starting %q", mldsaInteropScript, prefix)
		}
	}
	for i, l := range strings.Split(doc, "\n") {
		if strings.HasPrefix(l, "docker run") && bareEnvVerRe.MatchString(l) {
			t.Errorf("docs/installation.md line %d passes -e SYVER_VER with no value, which passes nothing for a variable that is not exported", i+1)
		}
	}

	// 2. A rejection must be OpenSSL's, not a missing file or a bad option.
	start := strings.Index(script, "expect_rejected() {")
	if start < 0 {
		t.Fatalf("%s has no expect_rejected function", mldsaInteropScript)
	}
	body := script[start:]
	if end := strings.Index(body, "\n}\n"); end >= 0 {
		body = body[:end]
	}
	for _, text := range []string{"Signature Verification Failure", "Can't open", "Can't set parameter"} {
		if !strings.Contains(body, text) {
			t.Errorf("%s's expect_rejected does not check for %q", mldsaInteropScript, text)
		}
	}

	// 3. Every code block in the two sections is a marked example.
	type section struct{ path, heading string }
	sections := []section{
		{"docs/installation.md", "## Verifying release signatures"},
		{"README.md", "## Signed releases"},
	}
	for _, s := range sections {
		lines, first := docSection(t, s.path, s.heading)
		inFence := false
		for i, l := range lines {
			body := strings.TrimLeft(l, " \t")
			if !strings.HasPrefix(body, "```") {
				continue
			}
			if inFence {
				inFence = false
				continue
			}
			inFence = true
			var m []string
			if i > 0 {
				m = exampleMarkerRe.FindStringSubmatch(lines[i-1])
			}
			if m == nil || (!strings.HasPrefix(m[1], "e2e:sig-") && !strings.HasPrefix(m[1], "e2e:mldsa-")) {
				what := ""
				if i+1 < len(lines) {
					what = lines[i+1]
				}
				t.Errorf("%s line %d: the code block starting %q has no <!-- example: e2e:sig-NAME --> or e2e:mldsa-NAME marker",
					s.path, first+i, what)
			}
		}
	}

	// 4. The docs' names and the script's names are the same.
	known := knownListRe.FindStringSubmatch(script)
	if known == nil {
		t.Fatalf("%s has no KNOWN=\"...\" list", mldsaInteropScript)
	}
	scriptNames := strings.Fields(known[1])
	slices.Sort(scriptNames)
	var docNames []string
	nameAt := map[string]string{}
	for _, path := range []string{"docs/installation.md", "README.md"} {
		for _, n := range doctest.Markers(readText(t, path)) {
			if strings.HasPrefix(n, "e2e:sig-") || strings.HasPrefix(n, "e2e:mldsa-") {
				n = strings.TrimPrefix(n, "e2e:")
				docNames = append(docNames, n)
				nameAt[n] = path
			}
		}
	}
	slices.Sort(docNames)
	for _, n := range docNames {
		if !slices.Contains(scriptNames, n) {
			t.Errorf("%s marks e2e:%s, which %s's KNOWN does not list", nameAt[n], n, mldsaInteropScript)
		}
	}
	for _, n := range scriptNames {
		if !slices.Contains(docNames, n) {
			t.Errorf("%s's KNOWN lists %s, which neither docs/installation.md nor README.md marks", mldsaInteropScript, n)
		}
	}

	// 5. An example that uses SYVER_VER sets it, so it can be copied alone.
	for _, n := range docNames {
		block, err := doctest.Extract(readText(t, nameAt[n]), "e2e:"+n)
		if err != nil {
			t.Errorf("%s: %v", nameAt[n], err)
			continue
		}
		if strings.HasPrefix(block, "|") {
			continue // a table of messages, not commands
		}
		if strings.Contains(block, "SYVER_VER") && !setsSyverVerRe.MatchString(block) {
			t.Errorf("%s: example e2e:%s uses SYVER_VER but does not set it", nameAt[n], n)
		}
	}
	if len(docNames) == 0 {
		t.Error("no e2e:sig-* or e2e:mldsa-* examples in docs/installation.md or README.md")
	}
}
