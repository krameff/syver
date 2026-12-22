package repotest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// darwinFixtureFiles returns every file under fixtureRoot/<dir>, by path
// relative to it, with its text (CRLF folded, so a Windows checkout compares
// the same).
func darwinFixtureFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	root := filepath.Join(fixtureRoot, dir)
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = strings.ReplaceAll(string(b), "\r\n", "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// The Intel and Apple silicon fixture sets are one set: the same files, the
// same assertions, differing only in the binary they name. CI runs the arm64
// set on macos-latest and the amd64 set is run by hand on an Intel Mac, so a
// change made to one and not the other would go unseen until someone ran the
// other by hand.
//
// REVERT-PROOF: edit one fixture in one tree and this fails naming it.
func TestDarwinFixtureSetsMatch(t *testing.T) {
	amd := darwinFixtureFiles(t, "darwin-amd64")
	arm := darwinFixtureFiles(t, "darwin-arm64")
	if len(arm) == 0 {
		t.Fatal("no darwin-arm64 fixtures found")
	}
	var names []string
	for name := range amd {
		names = append(names, name)
	}
	for name := range arm {
		if _, ok := amd[name]; !ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		a, inAmd := amd[name]
		b, inArm := arm[name]
		switch {
		case !inAmd:
			t.Errorf("darwin-arm64/%s has no darwin-amd64 counterpart", name)
		case !inArm:
			t.Errorf("darwin-amd64/%s has no darwin-arm64 counterpart", name)
		case strings.ReplaceAll(a, "darwin-amd64", "darwin-arm64") != b:
			t.Errorf("darwin-amd64/%s and darwin-arm64/%s differ beyond the binary name", name, name)
		}
	}
}

// goInvocation matches a `go` command in shell text: go at the start of a
// line or after a separator, followed by a space, or inside $( ).
var goInvocation = regexp.MustCompile(`(^|[\s;&|(` + "`" + `])go\s`)

// run-serve-tests.sh runs where Go is not installed (a stock Mac, with the
// release binary copied in), so it must not ask Go anything. This is a string
// check and proves only that the text is gone; the run on an Intel Mac with no
// Go installed is what proves the script works there.
//
// REVERT-PROOF: put one `$(go env GOOS)` back and this fails.
func TestServeTestsNeedNoGo(t *testing.T) {
	const script = "integration-tests/run-serve-tests.sh"
	b, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if strings.Contains(line, "go env") || goInvocation.MatchString(line) {
			t.Errorf("%s:%d runs go: %s", script, i+1, strings.TrimSpace(line))
		}
	}
}
