package syver

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/krameff/syver/internal/doctest"
	"github.com/krameff/syver/internal/vercmporacle"
	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// The package-versions examples: every YAML example on docs/package-versions.md,
// and every one other pages show for version-constraint, is a file in this
// directory, included into the page with pymdownx.snippets. Each file starts
// with a header the page does not show:
//
//	# example-manager: rpm | dpkg | apk | pacman | brew | none
//	# example-installed: <package> <version> [<version>...]   (repeatable)
//	# example-brew: formula <name> <keg>... | cask <token> <version> | alias <name> <formula>/<keg> | none
//	                (repeatable; brew only: the Homebrew installation the
//	                example runs against, built by fakeHomebrew; "none" is a
//	                Mac without one)
//	# example-expect: pass | fail | error <first line of the error> | count <n> failed <n>
//	# example-release: <x.y.z>   (optional: the page shows that release's output)
//
// then the spec between "# --8<-- [start:spec]" and "# --8<-- [end:spec]".
const pkgVersionExamples = "examples/package-versions"

type docExample struct {
	name      string
	manager   string
	installed map[string][]string
	brew      []string
	expect    string
	release   string
}

func readDocExample(t *testing.T, root, name string) docExample {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(pkgVersionExamples), name))
	if err != nil {
		t.Fatal(err)
	}
	ex := docExample{name: name, installed: map[string][]string{}}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	if !strings.Contains(text, "# --8<-- [start:spec]\n") || !strings.Contains(text, "# --8<-- [end:spec]\n") {
		t.Fatalf("%s: no spec section", name)
	}
	for _, line := range strings.Split(text, "\n") {
		key, val, ok := strings.Cut(strings.TrimPrefix(line, "# "), ": ")
		if !ok || !strings.HasPrefix(line, "# example-") {
			continue
		}
		switch key {
		case "example-manager":
			ex.manager = val
		case "example-installed":
			f := strings.Fields(val)
			if len(f) < 2 {
				t.Fatalf("%s: example-installed needs a name and a version: %q", name, line)
			}
			ex.installed[f[0]] = f[1:]
		case "example-brew":
			ex.brew = append(ex.brew, val)
		case "example-expect":
			ex.expect = val
		case "example-release":
			ex.release = val
		default:
			t.Fatalf("%s: unknown header %q", name, key)
		}
	}
	if ex.manager == "" || ex.expect == "" {
		t.Fatalf("%s: needs example-manager and example-expect", name)
	}
	if (ex.manager == "brew") != (len(ex.brew) > 0) || (ex.manager == "brew" && len(ex.installed) > 0) {
		t.Fatalf("%s: example-brew, and only example-brew, describes a brew host", name)
	}
	return ex
}

// exampleSystem is the host an example describes: a package backend that
// reports the header's installed versions, the real file backend, and the
// manager's ordering answered from the captured oracle tables. With manager
// "none" it is a host with no package manager. With manager "brew" it is the
// real Homebrew backend and ordering, reading a Homebrew installation built
// from the example-brew lines; ok is false when that needs a symbolic link
// this host cannot make.
func exampleSystem(t *testing.T, ex docExample) (sys *system.System, ok bool) {
	t.Helper()
	sys = &system.System{NewFile: system.NewDefFile}
	switch ex.manager {
	case "none":
		sys.NewPackage = system.NewNullPackage
		sys.NewPackageVersionScheme = func() (system.PackageVersionScheme, error) { return nil, system.ErrNoPackageManager }
		return sys, true
	case "brew":
		root, ok := t.TempDir(), true
		if !slices.Equal(ex.brew, []string{"none"}) {
			root, ok = fakeHomebrew(t, ex.brew)
		}
		sys.UseHomebrewRoot(root, "arm64")
		return sys, ok
	}
	scheme, err := vercmporacle.Load(ex.manager)
	if err != nil {
		t.Fatalf("%s: %v", ex.name, err)
	}
	sys.NewPackage = func(_ context.Context, name string, _ *system.System, _ util.Config) system.Package {
		return &examplePackage{name: name, versions: ex.installed[name]}
	}
	sys.NewPackageVersionScheme = func() (system.PackageVersionScheme, error) { return scheme, nil }
	return sys, true
}

type examplePackage struct {
	name     string
	versions []string
}

func (p *examplePackage) Name() string             { return p.name }
func (p *examplePackage) Exists() (bool, error)    { return p.Installed() }
func (p *examplePackage) Installed() (bool, error) { return len(p.versions) > 0, nil }
func (p *examplePackage) Versions() ([]string, error) {
	if len(p.versions) == 0 {
		return nil, system.ErrPackageVersionNotFound
	}
	return p.versions, nil
}

// runDocExample loads an example through the real loader, validates it on
// its described host, and returns the results and the default (rspecish)
// output with the duration zeroed. ok is false when this host cannot build
// the example's host (see exampleSystem); nothing was run.
func runDocExample(t *testing.T, root string, ex docExample) ([]resource.TestResult, string, bool) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(pkgVersionExamples), ex.name)
	cfg, err := loadSyverConfig(nil, "", path, nil, false)
	if err != nil {
		t.Fatalf("%s: load: %v", ex.name, err)
	}
	sys, ok := exampleSystem(t, ex)
	if !ok {
		return nil, "", false
	}
	out, err := runValidation(t.Context(), sys, *cfg, nil, 1)
	if err != nil {
		t.Fatalf("%s: %v", ex.name, err)
	}
	var results []resource.TestResult
	var groups [][]resource.TestResult
	for g := range out {
		results = append(results, g...)
		groups = append(groups, g)
	}
	replay := make(chan []resource.TestResult, len(groups))
	for _, g := range groups {
		replay <- g
	}
	close(replay)
	noColor := true
	outputer, err := getOutputer(&noColor, "rspecish")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	outputer.Output(&buf, replay, util.OutputConfig{})
	return results, zeroDuration(buf.String()), true
}

var durationLine = regexp.MustCompile(`(?m)^Total Duration: [0-9.]+s$`)

func zeroDuration(s string) string { return durationLine.ReplaceAllString(s, "Total Duration: 0.000s") }

// checkExpect compares results with an example-expect value.
func checkExpect(results []resource.TestResult, expect string) error {
	failed, errs := 0, []string{}
	for _, r := range results {
		if r.Result == resource.FAIL {
			failed++
			if r.Err != nil {
				errs = append(errs, strings.SplitN(r.Err.Error(), "\n", 2)[0])
			}
		}
	}
	kind, arg, _ := strings.Cut(expect, " ")
	switch kind {
	case "pass":
		if failed != 0 {
			return fmt.Errorf("want a pass, got %d failed (errors %q)", failed, errs)
		}
	case "fail":
		if failed == 0 || len(errs) != 0 {
			return fmt.Errorf("want a failure without an error, got %d failed, errors %q", failed, errs)
		}
	case "error":
		if !slices.Contains(errs, arg) {
			return fmt.Errorf("want an error %q, got %q", arg, errs)
		}
	case "count":
		var n, f int
		if _, err := fmt.Sscanf(arg, "%d failed %d", &n, &f); err != nil {
			return fmt.Errorf("bad count expectation %q", expect)
		}
		if len(results) != n || failed != f {
			return fmt.Errorf("want count %d failed %d, got count %d failed %d", n, f, len(results), failed)
		}
	default:
		return fmt.Errorf("unknown expectation %q", expect)
	}
	return nil
}

// docInclude is one place a page includes an example: the page, the file,
// and the console block that follows the include's yaml fence, if any.
type docInclude struct {
	page, file, console string
	hasConsole          bool
}

var includeRe = regexp.MustCompile(`^\s*--8<-- "` + pkgVersionExamples + `/([^"]+):spec"\s*$`)

// docIncludes finds every include of an example in every page under docs/.
// After the include's fence closes, a console fence that starts on the next
// non-blank line is that example's output; its "$ " lines are dropped.
func docIncludes(t *testing.T, root string) []docInclude {
	t.Helper()
	var incs []docInclude
	pages, err := filepath.Glob(filepath.Join(root, "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range pages {
		b, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
		for i, l := range lines {
			m := includeRe.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			inc := docInclude{page: filepath.Base(page), file: m[1]}
			j := i + 1
			for j < len(lines) && strings.TrimSpace(lines[j]) != "```" {
				j++
			}
			for j++; j < len(lines) && strings.TrimSpace(lines[j]) == ""; j++ {
			}
			if j < len(lines) && strings.TrimSpace(lines[j]) == "```console" {
				indent := lines[j][:len(lines[j])-len(strings.TrimLeft(lines[j], " "))]
				var body []string
				for j++; j < len(lines) && strings.TrimSpace(lines[j]) != "```"; j++ {
					l := strings.TrimPrefix(lines[j], indent)
					if !strings.HasPrefix(l, "$ ") {
						body = append(body, l)
					}
				}
				inc.console, inc.hasConsole = strings.Join(body, "\n"), true
			}
			incs = append(incs, inc)
		}
	}
	return incs
}

// T-D1: every example file runs through the real loader against the host its
// header describes, with orderings from the captured oracle tables, and gives
// exactly what its header expects; every page that shows an example's output
// shows what Syver prints; every file is on a page; and every yaml block on
// docs/package-versions.md is an included file, so no example there is
// unchecked. Output from another release (example-release) is checked by the
// gate instead, which runs that release.
//
// REVERT-PROOF: dropping the epoch rule makes rpm-epoch-error.yaml fail
// instead of erroring; changing one line of a console block on the page
// fails that example's comparison.
func TestDocsPackageVersionExamples(t *testing.T) {
	root, err := doctest.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(pkgVersionExamples)))
	if err != nil {
		t.Fatal(err)
	}
	incs := docIncludes(t, root)
	included := map[string]bool{}
	for _, inc := range incs {
		included[inc.file] = true
	}
	examples := map[string]docExample{}
	outputsByName := map[string]string{}
	unrunnable := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".yaml") {
			t.Errorf("%s: examples are .yaml files", name)
			continue
		}
		ex := readDocExample(t, root, name)
		examples[name] = ex
		if !included[name] {
			t.Errorf("%s is on no page under docs/", name)
		}
		results, out, ok := runDocExample(t, root, ex)
		if !ok {
			t.Logf("%s: not run, this host cannot make the symbolic link it needs", name)
			unrunnable[name] = true
			continue
		}
		outputsByName[name] = out
		if err := checkExpect(results, ex.expect); err != nil {
			t.Errorf("%s: %v\noutput:\n%s", name, err, out)
		}
	}
	for _, inc := range incs {
		ex, ok := examples[inc.file]
		if !ok {
			t.Errorf("%s includes %s, which does not exist", inc.page, inc.file)
			continue
		}
		if !inc.hasConsole || ex.release != "" || unrunnable[inc.file] {
			continue
		}
		got := strings.TrimRight(outputsByName[inc.file], "\n")
		want := zeroDuration(strings.TrimRight(inc.console, "\n"))
		if got != want {
			t.Errorf("%s: the console block after %s differs from what Syver prints.\n--- page:\n%s\n--- syver:\n%s", inc.page, inc.file, want, got)
		}
	}

	// Every yaml block on the page is an include.
	b, err := os.ReadFile(filepath.Join(root, "docs", "package-versions.md"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "```yaml" {
			continue
		}
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) != "```" {
			if !includeRe.MatchString(lines[j]) && strings.TrimSpace(lines[j]) != "" {
				t.Errorf("docs/package-versions.md:%d: a yaml block that is not an included example: %q", j+1, lines[j])
			}
			j++
		}
		i = j
	}
}

// orderingTables are the marked per-manager ordering tables on
// docs/package-versions.md.
var orderingTables = map[string]string{
	"pv-order-rpm":    "rpm",
	"pv-order-dpkg":   "dpkg",
	"pv-order-apk":    "apk",
	"pv-order-pacman": "pacman",
}

// orderingWords maps an ordering table's result words to oracle results.
var orderingWords = map[string]string{"newer": "1", "older": "-1", "same": "0", "refused": "error"}

// T-D2: every row of every ordering table on docs/package-versions.md is in
// the manager's oracle table with the same answer. The oracle tables hold
// each tool's own answers, and TestVersionComparerVectors checks Syver
// against the same rows with the real tools.
//
// REVERT-PROOF: flipping one cell (pacman, 1.0a against 1.0, to "newer")
// fails that row.
func TestDocsOrderingTablesMatchOracle(t *testing.T) {
	t.Parallel()
	oracle := func(manager string) *vercmporacle.Scheme {
		s, err := vercmporacle.Load(manager)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	check := func(table, manager, a, b, word string) {
		want, ok := orderingWords[word]
		if !ok {
			t.Errorf("%s: %s %s against %s: %q is not newer, older, same or refused", table, manager, a, b, word)
			return
		}
		got, ok := oracle(manager).Answer(a, b)
		switch {
		case !ok:
			t.Errorf("%s: %s %s against %s is not in the oracle table", table, manager, a, b)
		case got != want:
			t.Errorf("%s: %s %s against %s: the page says %s, %s's own tool says %s", table, manager, a, b, word, manager, got)
		}
	}
	unquote := func(s string) string { return strings.Trim(s, "`") }
	for name, manager := range orderingTables {
		rows := doctest.TableRows(doctest.Block(t, "docs/package-versions.md", name))
		if !slices.Equal(rows[0], []string{"a", "b", "result"}) {
			t.Fatalf("%s: header %q, want a, b, result", name, rows[0])
		}
		if len(rows) < 3 {
			t.Errorf("%s has %d rows", name, len(rows)-1)
		}
		for _, r := range rows[1:] {
			check(name, manager, unquote(r[0]), unquote(r[1]), r[2])
		}
	}
	if len(orderingTables) != len(system.SupportedPackageManagers()) {
		t.Errorf("orderingTables covers %d managers, want every one", len(orderingTables))
	}
	rows := doctest.TableRows(doctest.Block(t, "docs/package-versions.md", "pv-order-compare"))
	header := []string{"a", "b", "rpm", "dpkg", "apk", "pacman"}
	if !slices.Equal(rows[0], header) {
		t.Fatalf("pv-order-compare: header %q, want %q", rows[0], header)
	}
	for _, r := range rows[1:] {
		for i, manager := range header[2:] {
			check("pv-order-compare", manager, unquote(r[0]), unquote(r[1]), r[i+2])
		}
	}
}

// The Homebrew ordering table on docs/package-versions.md is what Syver's
// Homebrew ordering answers, through the same scheme a brew host uses.
// Homebrew ships no tool that orders versions, so there is no captured oracle
// table for it; TestBrewNumericOrdering (system) holds the rows checked
// against Homebrew's own rules.
//
// REVERT-PROOF: flipping one cell (3.0.7_1 against 3.0.7, to "same") fails
// that row.
func TestDocsBrewOrderingTable(t *testing.T) {
	t.Parallel()
	sys := &system.System{}
	sys.UseHomebrewRoot(t.TempDir(), "arm64")
	scheme, err := sys.PackageVersionScheme()
	if err != nil {
		t.Fatal(err)
	}
	rows := doctest.TableRows(doctest.Block(t, "docs/package-versions.md", "pv-order-brew"))
	if !slices.Equal(rows[0], []string{"a", "b", "result"}) {
		t.Fatalf("pv-order-brew: header %q, want a, b, result", rows[0])
	}
	if len(rows) < 3 {
		t.Errorf("pv-order-brew has %d rows", len(rows)-1)
	}
	for _, r := range rows[1:] {
		a, b := strings.Trim(r[0], "`"), strings.Trim(r[1], "`")
		want, ok := orderingWords[r[2]]
		if !ok {
			t.Errorf("pv-order-brew: %s against %s: %q is not newer, older, same or refused", a, b, r[2])
			continue
		}
		n, err := scheme.Compare(t.Context(), a, b)
		got := strconv.Itoa(n)
		if err != nil {
			got = "error"
		}
		if got != want {
			t.Errorf("pv-order-brew: %s against %s: the page says %s, Syver says %s (%v)", a, b, r[2], got, err)
		}
	}
}

// T-D3: the error messages the pages quote are the ones Syver prints.
//
// REVERT-PROOF: rewording resource.ErrVersionConstraintOutsidePackage fails
// its two rows; rewording system.ErrBrewNoPrefix fails its two.
func TestDocsQuoteErrorText(t *testing.T) {
	t.Parallel()
	root, err := doctest.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	epochFormat := (&system.EpochError{Package: "P", Installed: "I", Epoch: "E", Operand: "O", Operator: ">="}).Error()
	_, epochTail, _ := strings.Cut(epochFormat, "(epoch E); ")
	epochTail, _, _ = strings.Cut(epochTail, `"`)
	// The Homebrew messages as the pages quote them, for the names they use.
	alias := (&system.BrewAliasError{Name: "openssl", Formula: "openssl@3"}).Error()
	ambiguous := (&system.BrewAmbiguousError{Name: "docker"}).Error()
	unorderable := (&system.UnorderableVersionError{Package: "openssh", Version: "10.2p1"}).Error()
	for _, q := range []struct {
		text  string
		pages []string
	}{
		{system.ErrNullPackage.Error(), []string{"package-versions.md", "gossfile.md", "windows.md", "cli.md"}},
		{resource.ErrVersionConstraintOutsidePackage.Error(), []string{"package-versions.md", "gossfile.md"}},
		{epochTail, []string{"package-versions.md"}},
		{`has no operator; use "=" for an exact version`, []string{"package-versions.md"}},
		{system.ErrBrewNoPrefix.Error(), []string{"package-versions.md", "cli.md"}},
		{system.ErrBrewNotMacOS.Error(), []string{"package-versions.md", "cli.md"}},
		{alias, []string{"package-versions.md"}},
		{ambiguous, []string{"package-versions.md"}},
		{unorderable, []string{"package-versions.md"}},
	} {
		for _, page := range q.pages {
			b, err := os.ReadFile(filepath.Join(root, "docs", page))
			if err != nil {
				t.Fatal(err)
			}
			// Prose wraps lines; compare with runs of whitespace folded.
			if !strings.Contains(strings.Join(strings.Fields(string(b)), " "), q.text) {
				t.Errorf("docs/%s does not quote %s", page, strconv.Quote(q.text))
			}
		}
	}
}
