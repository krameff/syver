package doctest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// docExampleOwners names, for every example marked in the docs, what runs it.
// A plain name is checked by a Go test, given as "<package dir>.<TestName>";
// an "e2e:" name is run by the script given, which must list the name. Add the
// row in the same change as the marker.
var docExampleOwners = map[string]string{
	// docs/fips.md
	"fips-md5-error":             "system.TestFIPSDocMd5Error",
	"fips-template-errors":       "internal/syver.TestFIPSDocTemplateErrors",
	"fips-tls-error":             "system.TestHTTPHandshakeFailureUnderFIPSOnly",
	"fips-tls-cert-error":        "system.TestHTTPWeakCertificateUnderFIPSOnly",
	"fips-tls-weak-key-error":    "system.TestHTTPWeakCertificateUnderFIPSOnly",
	"fips-floor-error":           "internal/repotest.TestFIPSReleaseBuild",
	"e2e:fips-mode-on":           "ci/fips-e2e.sh",
	"e2e:fips-debug":             "ci/fips-e2e.sh",
	"e2e:fips-godebug-invalid":   "ci/fips-e2e.sh",
	"e2e:fips-state-table":       "ci/fips-e2e.sh",
	"e2e:fips-command-check":     "ci/fips-e2e.sh",
	"e2e:fips-only-md5":          "ci/fips-e2e.sh",
	"e2e:fips-only-template":     "ci/fips-e2e.sh",
	"e2e:fips-host-check":        "ci/fips-e2e.sh",
	"e2e:fips-download":          "ci/fips-e2e.sh",
	"e2e:fips-install":           "ci/fips-e2e.sh",
	"e2e:fips-go-version-m":      "ci/fips-e2e.sh",
	"e2e:fips-self-build":        "ci/fips-e2e.sh",
	"e2e:fips-self-build-errors": "ci/fips-e2e.sh",
	"e2e:fips-older-checkout":    "ci/fips-e2e.sh",
	"e2e:fips-older-release":     "ci/fips-e2e.sh",
	"e2e:fips-sha256sum-errors":  "ci/fips-e2e.sh",
	// docs/installation.md
	"e2e:fips-goreleaser-build": "ci/fips-e2e.sh",
	"e2e:sig-rsa":               "ci/mldsa-interop.sh",
	"e2e:sig-ed25519":           "ci/mldsa-interop.sh",
	"e2e:sig-errors":            "ci/mldsa-interop.sh",
	"e2e:mldsa-verify":          "ci/mldsa-interop.sh",
	"e2e:mldsa-fingerprint":     "ci/mldsa-interop.sh",
	"e2e:mldsa-openssl-check":   "ci/mldsa-interop.sh",
	"e2e:mldsa-openssl30":       "ci/mldsa-interop.sh",
	"e2e:mldsa-container":       "ci/mldsa-interop.sh",
	"e2e:mldsa-errors":          "ci/mldsa-interop.sh",
	// docs/cli.md
	"e2e:fips-version-plain": "ci/fips-e2e.sh",
	"e2e:fips-version-fips":  "ci/fips-e2e.sh",
	// docs/platforms.md
	"fips-platforms-table": "util.TestFIPSModeOnThisPlatform",
	// docs/windows.md
	"fips-win-mode":        "internal/repotest.TestDocsFIPSWindowsExamples",
	"fips-win-verify":      "internal/repotest.TestDocsFIPSWindowsExamples",
	"fips-win-registry":    "internal/repotest.TestDocsFIPSWindowsExamples",
	"port-win-rpc":         "internal/syver.TestDocsPortWindowsExamples",
	"port-win-dualstack":   "internal/syver.TestDocsPortWindowsExamples",
	"port-win-v6only":      "internal/syver.TestDocsPortWindowsExamples",
	"port-win-netstat":     "internal/syver.TestDocsPortWindowsExamples",
	"port-win-unconfirmed": "internal/syver.TestDocsPortWindowsExamples",
	// docs/package-versions.md
	"pv-order-rpm":     "internal/syver.TestDocsOrderingTablesMatchOracle",
	"pv-order-dpkg":    "internal/syver.TestDocsOrderingTablesMatchOracle",
	"pv-order-apk":     "internal/syver.TestDocsOrderingTablesMatchOracle",
	"pv-order-pacman":  "internal/syver.TestDocsOrderingTablesMatchOracle",
	"pv-order-compare": "internal/syver.TestDocsOrderingTablesMatchOracle",
	"pv-order-brew":    "internal/syver.TestDocsBrewOrderingTable",
	// docs/container_image.md
	"e2e:fips-container": "ci/fips-e2e.sh",
	// README.md
	"e2e:fips-readme-version":    "ci/fips-e2e.sh",
	"e2e:fips-readme-host-check": "ci/fips-e2e.sh",
	"e2e:sig-readme-rsa":         "ci/mldsa-interop.sh",
	// docs/host-identity.md
	"spec-one-check":                  "outputs.TestDocHostIdentityExamples",
	"json-full":                       "outputs.TestDocHostIdentityExamples",
	"structured-full":                 "outputs.TestDocHostIdentityExamples",
	"junit-full":                      "outputs.TestDocHostIdentityExamples",
	"error-host-id":                   "cmd/syver.TestDocHostFlagErrors",
	"error-labels":                    "cmd/syver.TestDocHostFlagErrors",
	"spec-hostname":                   "internal/syver.TestDocHostnameExamples",
	"spec-hostname-rendered":          "internal/syver.TestDocHostnameExamples",
	"error-hostname":                  "internal/syver.TestDocHostnameExamples",
	"src-windows":                     "internal/hostinfo.TestWindowsCollectorLive",
	"src-macos":                       "internal/hostinfo.TestDarwinCollectorLive",
	"e2e:python-recipe":               "ci/host-identity-e2e.sh",
	"e2e:systemd-id128":               "ci/host-identity-e2e.sh",
	"e2e:regen-machine-id":            "ci/host-identity-e2e.sh",
	"e2e:dockerfile-empty-machine-id": "ci/host-identity-e2e.sh",
	"e2e:docker-env":                  "ci/host-identity-e2e.sh",
	"e2e:dsyver-opts":                 "ci/host-identity-e2e.sh",
	"e2e:dbus-uuidgen":                "ci/host-identity-e2e.sh",
	"e2e:host-id-flag":                "ci/host-identity-e2e.sh",
	"e2e:host-id-env":                 "ci/host-identity-e2e.sh",
	"e2e:labels":                      "ci/host-identity-e2e.sh",
	"e2e:exclude-host":                "ci/host-identity-e2e.sh",
	"e2e:serve-include-host":          "ci/host-identity-e2e.sh",
	"e2e:older-release":               "ci/host-identity-e2e.sh",
	"e2e:debug-sources":               "ci/host-identity-e2e.sh",
	// docs/gossfile.md
	"gossfile-hostname": "internal/syver.TestDocHostnameExamples",
	// docs/macos.md
	"macos-user":            "internal/syver.TestDocMacOSExamples",
	"macos-process":         "internal/syver.TestDocMacOSExamples",
	"macos-not-yet":         "internal/syver.TestDocMacOSExamples",
	"macos-not-yet-errors":  "internal/syver.TestDocMacOSExamples",
	"macos-command-checks":  "internal/syver.TestDocMacOSExamples",
	"macos-add-port":        "internal/syver.TestDocMacOSExamples",
	"macos-autoadd-launchd": "internal/syver.TestDocMacOSExamples",
}

// TestDocExamplesAreOwned (T-DOC0): every example marker in README.md and
// under docs/ has an owner in docExampleOwners, every owner's marker is in the
// docs exactly once, and every owner exists: a Go owner is a test function in
// that package that names the example, and a script owner lists the name.
//
// REVERT-PROOF: adding a marker to a page with no row fails the first check;
// deleting a marker whose row stays fails the second; renaming an owner test
// function, or removing a name from ci/fips-e2e.sh's KNOWN list, fails the
// third.
func TestDocExamplesAreOwned(t *testing.T) {
	root, err := RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	pages := []string{"README.md"}
	err = filepath.WalkDir(filepath.Join(root, "docs"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			pages = append(pages, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	found := map[string][]string{} // name -> pages marking it
	for _, page := range pages {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(page)))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range Markers(string(b)) {
			found[name] = append(found[name], page)
		}
	}

	for name, at := range found {
		if _, ok := docExampleOwners[name]; !ok {
			t.Errorf("example %q (%s) has no owner in docExampleOwners", name, strings.Join(at, ", "))
		}
		if len(at) > 1 {
			t.Errorf("example %q is marked %d times (%s); names must be unique", name, len(at), strings.Join(at, ", "))
		}
	}

	testFuncRe := regexp.MustCompile(`(?m)^func (Test\w+)\(`)
	knownRe := regexp.MustCompile(`(?m)^KNOWN="([^"]*)"`)
	for name, owner := range docExampleOwners {
		if _, ok := found[name]; !ok {
			t.Errorf("docExampleOwners lists %q, but no page marks it", name)
		}
		if strings.HasPrefix(name, "e2e:") {
			if !strings.HasPrefix(owner, "ci/") {
				t.Errorf("example %q is an e2e example but its owner %q is not a script under ci/", name, owner)
				continue
			}
			b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(owner)))
			if err != nil {
				t.Errorf("example %q: owner %v", name, err)
				continue
			}
			// The script's KNOWN="..." list names every example it runs; the
			// script itself fails a listed name it never reaches.
			known := knownRe.FindSubmatch(b)
			if known == nil {
				t.Errorf("example %q: %s has no KNOWN=\"...\" list of the examples it runs", name, owner)
				continue
			}
			if !slices.Contains(strings.Fields(string(known[1])), strings.TrimPrefix(name, "e2e:")) {
				t.Errorf("example %q: %s does not list %s in KNOWN", name, owner, strings.TrimPrefix(name, "e2e:"))
			}
			continue
		}
		dir, fn, ok := strings.Cut(owner, ".")
		if !ok {
			t.Errorf("example %q: owner %q is not <package dir>.<TestName>", name, owner)
			continue
		}
		files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(dir), "*_test.go"))
		if err != nil || len(files) == 0 {
			t.Errorf("example %q: no test files in %s", name, dir)
			continue
		}
		var funcs []string
		named := false
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range testFuncRe.FindAllStringSubmatch(string(b), -1) {
				funcs = append(funcs, m[1])
			}
			if strings.Contains(string(b), `"`+name+`"`) {
				named = true
			}
		}
		if !slices.Contains(funcs, fn) {
			t.Errorf("example %q: owner %s has no func %s", name, dir, fn)
		}
		if !named {
			t.Errorf("example %q: no test file in %s names it", name, dir)
		}
	}
}
