package repotest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fixtureRoot holds the integration suite's specs and the script that
// regenerates the expected ones.
const fixtureRoot = "integration-tests/syver"

// nonLinuxFixtureDirs are run on a CI runner or a VM rather than in the
// suite's containers, so they are outside this test.
var nonLinuxFixtureDirs = map[string]bool{"windows": true, "darwin-amd64": true, "darwin-arm64": true}

// internetFixtures may name a host on the internet, by path under
// fixtureRoot. They check http and addr against google.com from the
// platforms that have no httpbin container to check against, and have not
// failed (FEAT-028 decision 9). Nothing else may.
var internetFixtures = map[string]bool{
	"linux-arm64/tests/addr.goss.yaml":   true,
	"linux-arm64/tests/http.goss.yaml":   true,
	"linux-ppc64le/tests/addr.goss.yaml": true,
	"linux-ppc64le/tests/http.goss.yaml": true,
	"linux-s390x/tests/addr.goss.yaml":   true,
	"linux-s390x/tests/http.goss.yaml":   true,
}

// localHosts are the hosts a Linux fixture may reach: the loopback addresses
// and the suite's own httpbin container.
var localHosts = map[string]bool{"127.0.0.1": true, "::1": true, "[::1]": true, "localhost": true, "httpbin": true}

var (
	// dnsServerRe finds a dns check's server, in a spec (`server: X`) or in
	// generate_goss.sh (`--server X`).
	dnsServerRe = regexp.MustCompile(`(?m)(?:^\s*server:|--server)\s+(\S+)`)
	// targetRe finds the host in an addr or http check's URL.
	targetRe = regexp.MustCompile(`(?:tcp6?|udp6?|https?)://(\[[^\]]*\]|[^/:"'\s]+)`)
)

// loopbackServer reports whether a dns server value, with or without a port,
// is a loopback address.
func loopbackServer(v string) bool {
	v = strings.Trim(v, `"'`)
	for _, ip := range []string{"127.0.0.1", "::1", "[::1]"} {
		if v == ip || strings.HasPrefix(v, ip+":") {
			return true
		}
	}
	return false
}

// TestIntegrationFixturesUseLocalDNS walks the Linux integration fixtures and
// generate_goss.sh and fails on a dns check whose server is not loopback, or
// an addr or http check aimed at a host outside the suite, so a run does not
// depend on the internet answering. The suite's dnsmasq listens on
// 127.0.0.1:8053 and already answers the PTR record for 54.243.154.1, which
// used to go to 8.8.8.8.
//
// It reads what the fixtures declare, not what a run sends: the Docker suite
// (make test-int-64) is the behavioural proof.
//
// REVERT-PROOF: restoring `server: 8.8.8.8` in any one file fails it with
// that file's name.
func TestIntegrationFixturesUseLocalDNS(t *testing.T) {
	servers := map[string]int{} // file -> dns server values checked
	err := filepath.WalkDir(fixtureRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(fixtureRoot, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if nonLinuxFixtureDirs[rel] {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(rel)
		if ext != ".yaml" && ext != ".yml" && rel != "generate_goss.sh" {
			return nil
		}
		// goss-generated-<arch>.yaml is what generate_goss.sh wrote on the
		// last local run: ignored by git, and rewritten on the next run.
		if strings.Contains(filepath.Base(rel), "generated") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := strings.ReplaceAll(string(b), "\r\n", "\n")

		for _, m := range dnsServerRe.FindAllStringSubmatch(text, -1) {
			servers[rel]++
			if !loopbackServer(m[1]) {
				t.Errorf("%s/%s: dns server %s is not the suite's local dnsmasq (127.0.0.1:8053)", fixtureRoot, rel, m[1])
			}
		}
		if internetFixtures[rel] {
			return nil
		}
		for _, m := range targetRe.FindAllStringSubmatch(text, -1) {
			if !localHosts[m[1]] {
				t.Errorf("%s/%s: %s reaches outside the suite; point it at httpbin or 127.0.0.1", fixtureRoot, rel, m[0])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// A walk that found no dns servers proves nothing. Every file that held
	// the PTR check must have been read and must still declare a server.
	want := []string{"generate_goss.sh", "goss-shared.yaml"}
	expected, err := filepath.Glob(filepath.Join(fixtureRoot, "*", "goss-expected*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range expected {
		rel, _ := filepath.Rel(fixtureRoot, p)
		want = append(want, filepath.ToSlash(rel))
	}
	if len(want) < 4 {
		t.Fatalf("found only %q; the fixture layout has changed", want)
	}
	for _, rel := range want {
		if servers[rel] == 0 {
			t.Errorf("%s/%s declares no dns server; the walk did not check it", fixtureRoot, rel)
		}
	}
}
