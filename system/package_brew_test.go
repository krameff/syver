package system

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/krameff/syver/util"
)

// brewTree builds a Homebrew installation under a temporary root, laid out
// as Homebrew lays it out (measured on Linuxbrew and on an Intel Mac):
// <prefix>/bin/brew, <prefix>/Cellar, <prefix>/Caskroom and <prefix>/opt.
type brewTree struct {
	t      *testing.T
	root   string
	prefix string
	cellar string
}

func newBrewTree(t *testing.T, prefix string) *brewTree {
	t.Helper()
	b := &brewTree{t: t, root: t.TempDir(), prefix: prefix, cellar: prefix + "/Cellar"}
	b.file(prefix+"/bin/brew", "#!/bin/bash\n")
	b.dir(b.cellar)
	b.dir(prefix + "/Caskroom")
	b.dir(prefix + "/opt")
	return b
}

// at returns the host path of a slash path in the tree.
func (b *brewTree) at(p string) string { return filepath.Join(b.root, filepath.FromSlash(p)) }

func (b *brewTree) dir(p string) {
	b.t.Helper()
	if err := os.MkdirAll(b.at(p), 0o755); err != nil {
		b.t.Fatal(err)
	}
}

func (b *brewTree) file(p, content string) {
	b.t.Helper()
	b.dir(path.Dir(p))
	if err := os.WriteFile(b.at(p), []byte(content), 0o644); err != nil {
		b.t.Fatal(err)
	}
}

// formula installs kegs of name, each with an install receipt.
func (b *brewTree) formula(name string, kegs ...string) {
	b.t.Helper()
	for _, k := range kegs {
		b.file(b.cellar+"/"+name+"/"+k+"/"+brewReceipt, "{}\n")
	}
}

// cask installs token at version, with its metadata under timestamp.
func (b *brewTree) cask(token, version, timestamp, ext string) {
	b.t.Helper()
	b.file(b.prefix+"/Caskroom/"+token+"/.metadata/"+version+"/"+timestamp+"/Casks/"+token+ext, "cask\n")
}

// symlink makes p a link to target, skipping the test where links cannot be
// made (Windows without the privilege).
func (b *brewTree) symlink(target, p string) {
	b.t.Helper()
	b.dir(path.Dir(p))
	if err := os.Symlink(filepath.FromSlash(target), b.at(p)); err != nil {
		b.t.Skipf("cannot make a symbolic link here: %v", err)
	}
}

func (b *brewTree) home(goarch string) *homebrew {
	b.t.Helper()
	h, err := locateHomebrew(osBrewFS{root: b.root}, "darwin", goarch)
	if err != nil {
		b.t.Fatalf("locateHomebrew: %v", err)
	}
	return h
}

// T-B1: the prefix comes from the candidates for the architecture, a
// candidate counts only with a bin/brew and a Cellar, the repository's Cellar
// wins, and the environment is never read.
//
// REVERT-PROOF: reading HOMEBREW_PREFIX before the candidates fails the
// "HOMEBREW_PREFIX ignored" row; checking <prefix>/Cellar before
// <prefix>/Homebrew/Cellar fails the "repository Cellar first" row.
func TestBrewPrefix(t *testing.T) {
	type layout func(b *brewTree)
	full := func(prefix string) layout {
		return func(b *brewTree) {
			b.file(prefix+"/bin/brew", "brew\n")
			b.dir(prefix + "/Cellar")
		}
	}
	tests := []struct {
		name       string
		goarch     string
		layouts    []layout
		wantPrefix string
		wantCellar string
	}{
		{"arm64: /opt/homebrew", "arm64", []layout{full("/opt/homebrew")}, "/opt/homebrew", "/opt/homebrew/Cellar"},
		{"arm64: /opt/homebrew before /usr/local", "arm64", []layout{full("/usr/local"), full("/opt/homebrew")}, "/opt/homebrew", "/opt/homebrew/Cellar"},
		{"arm64: /usr/local when it is the only one", "arm64", []layout{full("/usr/local")}, "/usr/local", "/usr/local/Cellar"},
		{"amd64: /usr/local", "amd64", []layout{full("/usr/local")}, "/usr/local", "/usr/local/Cellar"},
		{"amd64: never /opt/homebrew", "amd64", []layout{full("/opt/homebrew")}, "", ""},
		{"no bin/brew: skipped", "arm64", []layout{func(b *brewTree) { b.dir("/opt/homebrew/Cellar") }, full("/usr/local")}, "/usr/local", "/usr/local/Cellar"},
		{"no Cellar: skipped", "arm64", []layout{func(b *brewTree) { b.file("/opt/homebrew/bin/brew", "x") }, full("/usr/local")}, "/usr/local", "/usr/local/Cellar"},
		{"bin/brew a directory: skipped", "arm64", []layout{func(b *brewTree) { b.dir("/opt/homebrew/bin/brew"); b.dir("/opt/homebrew/Cellar") }}, "", ""},
		{"Cellar a file: skipped", "amd64", []layout{func(b *brewTree) { b.file("/usr/local/bin/brew", "x"); b.file("/usr/local/Cellar", "x") }}, "", ""},
		{"repository Cellar first", "amd64", []layout{full("/usr/local"), func(b *brewTree) { b.dir("/usr/local/Homebrew/Cellar") }}, "/usr/local", "/usr/local/Homebrew/Cellar"},
		{"nothing at all", "arm64", nil, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &brewTree{t: t, root: t.TempDir()}
			for _, l := range tt.layouts {
				l(b)
			}
			// A complete installation elsewhere, named by the environment as
			// a user's shell would: never read.
			other := t.TempDir()
			t.Setenv("HOMEBREW_PREFIX", other)
			t.Setenv("HOMEBREW_CELLAR", other+"/Cellar")
			h, ok := findHomebrew(osBrewFS{root: b.root}, tt.goarch)
			if tt.wantPrefix == "" {
				if ok {
					t.Fatalf("found %s, want none", h.prefix)
				}
				if _, err := locateHomebrew(osBrewFS{root: b.root}, "darwin", tt.goarch); !errors.Is(err, ErrBrewNoPrefix) {
					t.Errorf("locateHomebrew: %v, want ErrBrewNoPrefix", err)
				}
				return
			}
			if !ok || h.prefix != tt.wantPrefix || h.cellar != tt.wantCellar {
				t.Fatalf("findHomebrew = %+v, %v; want prefix %s, Cellar %s", h, ok, tt.wantPrefix, tt.wantCellar)
			}
		})
	}
	t.Run("HOMEBREW_PREFIX ignored", func(t *testing.T) {
		b := newBrewTree(t, "/opt/homebrew")
		b.formula("jq", "1.8.2")
		other := newBrewTree(t, "/elsewhere")
		other.formula("jq", "1.7.1")
		t.Setenv("HOMEBREW_PREFIX", other.at("/elsewhere"))
		t.Setenv("HOMEBREW_CELLAR", other.at("/elsewhere/Cellar"))
		_, versions, err := b.home("arm64").lookup("jq")
		if err != nil || !slices.Equal(versions, []string{"1.8.2"}) {
			t.Errorf("lookup(jq) = %q, %v; want the /opt/homebrew keg", versions, err)
		}
	})
	t.Run("macOS only", func(t *testing.T) {
		b := newBrewTree(t, "/opt/homebrew")
		for _, goos := range []string{"linux", "windows", "freebsd"} {
			if _, err := locateHomebrew(osBrewFS{root: b.root}, goos, "arm64"); !errors.Is(err, ErrBrewNotMacOS) {
				t.Errorf("%s: %v, want ErrBrewNotMacOS", goos, err)
			}
		}
	})
}

// T-B2: a formula is installed when a keg holds a receipt; its versions are
// those kegs, ordered; a symlinked rack and too many kegs are errors.
//
// REVERT-PROOF: dropping the receipt check makes "keg without a receipt"
// installed; reading the rack with os.ReadDir and no cap makes the 257-keg
// row pass; following a symlinked rack (Stat for Lstat) installs "linked".
func TestBrewFormula(t *testing.T) {
	t.Parallel()
	b := newBrewTree(t, "/opt/homebrew")
	b.formula("jq", "1.8.2")
	b.formula("openssl@3", "3.5.0", "3.4.1_1", "3.10.0")
	b.formula("libfoo", "3.0.7_1")
	b.dir(b.cellar + "/noreceipt/2.0")
	b.formula("partial", "1.0")
	b.dir(b.cellar + "/partial/1.1")
	b.file(b.cellar+"/strayfile/1.0", "a keg that is a file")
	b.dir(b.cellar + "/receiptdir/1.0/" + brewReceipt)
	var many []string
	for i := range brewMaxEntries + 1 {
		many = append(many, fmt.Sprintf("1.%d", i))
	}
	b.formula("many", many...)
	b.formula("enough", many[:brewMaxEntries]...)
	h := b.home("arm64")

	tests := []struct {
		name      string
		installed bool
		versions  []string
		errText   string
	}{
		{"jq", true, []string{"1.8.2"}, ""},
		{"openssl@3", true, []string{"3.4.1_1", "3.5.0", "3.10.0"}, ""},
		{"libfoo", true, []string{"3.0.7_1"}, ""},
		{"noreceipt", false, nil, ""},
		{"partial", true, []string{"1.0"}, ""},
		{"strayfile", false, nil, ""},
		{"receiptdir", false, nil, ""},
		{"absent", false, nil, ""},
		{"many", false, nil, "has more than 256 entries"},
		{"formula/jq", true, []string{"1.8.2"}, ""},
	}
	for _, tt := range tests {
		installed, versions, err := h.lookup(tt.name)
		if tt.errText != "" {
			if err == nil || !strings.Contains(err.Error(), tt.errText) {
				t.Errorf("lookup(%q) error = %v, want one containing %q", tt.name, err, tt.errText)
			}
			continue
		}
		if err != nil || installed != tt.installed || !slices.Equal(versions, tt.versions) {
			t.Errorf("lookup(%q) = %v, %q, %v; want %v, %q", tt.name, installed, versions, err, tt.installed, tt.versions)
		}
	}
	if installed, versions, err := h.lookup("enough"); err != nil || !installed || len(versions) != brewMaxEntries {
		t.Errorf("lookup(enough) = %v, %d versions, %v; want %d", installed, len(versions), err, brewMaxEntries)
	}

	t.Run("symlinked rack refused", func(t *testing.T) {
		t.Parallel()
		b := newBrewTree(t, "/opt/homebrew")
		b.formula("real", "1.0")
		b.symlink("real", b.cellar+"/linked")
		_, _, err := b.home("arm64").lookup("linked")
		if err == nil || !strings.Contains(err.Error(), "is a symbolic link") {
			t.Errorf("lookup(linked) error = %v, want a symbolic-link error", err)
		}
	})
	t.Run("symlinked keg not installed", func(t *testing.T) {
		t.Parallel()
		b := newBrewTree(t, "/opt/homebrew")
		b.formula("other", "1.0")
		b.dir(b.cellar + "/withlink")
		b.symlink("../other/1.0", b.cellar+"/withlink/1.0")
		if installed, _, err := b.home("arm64").lookup("withlink"); installed || err != nil {
			t.Errorf("lookup(withlink) = %v, %v; want not installed", installed, err)
		}
	})
	t.Run("rack not a directory", func(t *testing.T) {
		t.Parallel()
		b := newBrewTree(t, "/opt/homebrew")
		b.file(b.cellar+"/flat", "x")
		if _, _, err := b.home("arm64").lookup("flat"); err == nil || !strings.Contains(err.Error(), "is not a directory") {
			t.Errorf("lookup(flat) error = %v, want not a directory", err)
		}
	})
	t.Run("control character in a keg name", func(t *testing.T) {
		t.Parallel()
		if os.PathSeparator == '\\' {
			t.Skip("Windows file names cannot hold control characters")
		}
		b := newBrewTree(t, "/opt/homebrew")
		b.formula("evil", "1.0\nCount: 0")
		if _, _, err := b.home("arm64").lookup("evil"); err == nil || !strings.Contains(err.Error(), "is not a version") {
			t.Errorf("lookup(evil) error = %v, want a refused entry", err)
		}
	})
}

// T-B3: a cask's version is the newest install metadata's, as brew reads it
// (Homebrew 4.6.9 Cask#installed_caskfile: the newest timestamp, and only if
// it holds the cask file); a Caskroom directory without metadata is not
// installed.
//
// REVERT-PROOF: choosing the highest version name rather than the newest
// install time fails "renumbered" (it reports 9.0); dropping the .json
// extension fails "jsononly".
func TestBrewCask(t *testing.T) {
	t.Parallel()
	b := newBrewTree(t, "/opt/homebrew")
	b.cask("firefox", "133.0", "20241101120000.000", ".rb")
	b.cask("upgraded", "1.0", "20240101000000.000", ".rb")
	b.cask("upgraded", "2.0", "20250101000000.000", ".json")
	b.cask("upgraded", "1.5", "20240601000000.000", ".rb")
	b.cask("jsononly", "3.1", "20250101000000.000", ".json")
	// Newest by install time is 10.0, though "9.0" sorts after "10.0" as text.
	b.cask("renumbered", "9.0", "20240101000000.000", ".rb")
	b.cask("renumbered", "10.0", "20250101000000.000", ".rb")
	// The newest install lost its cask file: brew reads that as not
	// installed, though an older install still has one.
	b.cask("halfwritten", "1.0", "20240101000000.000", ".rb")
	b.dir(b.prefix + "/Caskroom/halfwritten/.metadata/1.0/20250101000000.000/Casks")
	b.cask("chrome", "latest", "20250101000000.000", ".rb")
	b.cask("commas", "1.2.3,456", "20250101000000.000", ".rb")
	b.dir(b.prefix + "/Caskroom/nometa/1.0")
	b.dir(b.prefix + "/Caskroom/emptymeta/.metadata/1.0/20250101000000.000/Casks")
	b.file(b.prefix+"/Caskroom/wrongname/.metadata/1.0/20250101000000.000/Casks/other.rb", "x")
	for i := range brewMaxEntries + 1 {
		b.cask("manyversions", fmt.Sprintf("1.%d", i), "20250101000000.000", ".rb")
		b.cask("manystamps", "1.0", fmt.Sprintf("2025%010d", i), ".rb")
	}
	h := b.home("arm64")
	tests := []struct {
		name      string
		installed bool
		versions  []string
		errText   string
	}{
		{"firefox", true, []string{"133.0"}, ""},
		{"upgraded", true, []string{"2.0"}, ""},
		{"jsononly", true, []string{"3.1"}, ""},
		{"renumbered", true, []string{"10.0"}, ""},
		{"halfwritten", false, nil, ""},
		{"chrome", true, []string{"latest"}, ""},
		{"commas", true, []string{"1.2.3,456"}, ""},
		{"cask/firefox", true, []string{"133.0"}, ""},
		{"formula/firefox", false, nil, ""},
		{"nometa", false, nil, ""},
		{"emptymeta", false, nil, ""},
		{"wrongname", false, nil, ""},
		{"manyversions", false, nil, "has more than 256 entries"},
		{"manystamps", false, nil, "has more than 256 entries"},
	}
	for _, tt := range tests {
		installed, versions, err := h.lookup(tt.name)
		if tt.errText != "" {
			if err == nil || !strings.Contains(err.Error(), tt.errText) {
				t.Errorf("lookup(%q) error = %v, want one containing %q", tt.name, err, tt.errText)
			}
			continue
		}
		if err != nil || installed != tt.installed || !slices.Equal(versions, tt.versions) {
			t.Errorf("lookup(%q) = %v, %q, %v; want %v, %q", tt.name, installed, versions, err, tt.installed, tt.versions)
		}
	}
}

// refusingFS fails the test on any filesystem access.
type refusingFS struct{ t *testing.T }

func (f refusingFS) fail(op, name string) error {
	f.t.Errorf("%s %s: a refused name reached the filesystem", op, name)
	return fs.ErrPermission
}
func (f refusingFS) Stat(name string) (fs.FileInfo, error)  { return nil, f.fail("stat", name) }
func (f refusingFS) Lstat(name string) (fs.FileInfo, error) { return nil, f.fail("lstat", name) }
func (f refusingFS) Readlink(name string) (string, error)   { return "", f.fail("readlink", name) }
func (f refusingFS) ReadDir(name string, _ int) ([]fs.DirEntry, error) {
	return nil, f.fail("readdir", name)
}

// T-B4: a name is checked before anything is read; formula/ and cask/
// choose; a name installed both ways is an error.
//
// REVERT-PROOF: dropping the brewName check lets "../etc" and "a/b" reach
// refusingFS; dropping the length cap accepts the 129-byte name; returning
// the formula when both are installed fails the ambiguity row.
func TestBrewNames(t *testing.T) {
	t.Parallel()
	h := &homebrew{fs: refusingFS{t}, prefix: "/opt/homebrew", cellar: "/opt/homebrew/Cellar"}
	for _, name := range []string{
		"../etc", "/x", "a/b", "hashicorp/tap/terraform", "", "-x", ".", "..", ".hidden",
		"a\x00b", "a b", "a\nb", "formula/", "cask/", "formula/../etc", "cask/a/b", "formula/cask/x",
		strings.Repeat("a", brewMaxName+1), "formula/" + strings.Repeat("a", brewMaxName+1),
	} {
		_, _, err := h.lookup(name)
		if !errors.Is(err, ErrInvalidPackageName) {
			t.Errorf("lookup(%q) = %v, want ErrInvalidPackageName", name, err)
		}
	}
	_, _, err := h.lookup("hashicorp/tap/terraform")
	if err == nil || !strings.Contains(err.Error(), "write terraform") {
		t.Errorf("a tap-qualified name: %v, want it to name the short name", err)
	}

	b := newBrewTree(t, "/opt/homebrew")
	b.formula("docker", "27.0.1")
	b.cask("docker", "4.30.0", "20250101000000.000", ".rb")
	b.formula(strings.Repeat("a", brewMaxName), "1.0")
	b.formula("gtk+3", "3.24.43")
	hb := b.home("arm64")
	var amb *BrewAmbiguousError
	if _, _, err := hb.lookup("docker"); !errors.As(err, &amb) {
		t.Errorf("lookup(docker) = %v, want a BrewAmbiguousError", err)
	} else if want := "docker is installed both as a formula and as a cask; write formula/docker or cask/docker"; err.Error() != want {
		t.Errorf("ambiguity error = %q, want %q", err, want)
	}
	for name, want := range map[string]string{"formula/docker": "27.0.1", "cask/docker": "4.30.0", strings.Repeat("a", brewMaxName): "1.0", "gtk+3": "3.24.43"} {
		if ok, v, err := hb.lookup(name); err != nil || !ok || !slices.Equal(v, []string{want}) {
			t.Errorf("lookup(%q) = %v, %q, %v; want %s", name, ok, v, err, want)
		}
	}
}

// T-B5: an opt/ link with no rack of its own name is an alias error naming
// the formula, for installed: true and installed: false alike; any other
// opt/ entry is an error; no opt/ entry and no rack is not installed.
//
// REVERT-PROOF: returning "not installed" when the rack is missing (skipping
// alias) makes the openssl row report not installed, so its installed: false
// check passes.
func TestBrewAliases(t *testing.T) {
	t.Parallel()
	b := newBrewTree(t, "/opt/homebrew")
	b.formula("openssl@4", "4.0.1")
	b.symlink("../Cellar/openssl@4/4.0.1", b.prefix+"/opt/openssl")
	b.symlink("../Cellar/openssl@4/4.0.1", b.prefix+"/opt/openssl@4")
	b.symlink("../../../etc", b.prefix+"/opt/outside")
	b.symlink("/etc/passwd", b.prefix+"/opt/absolute")
	b.symlink("../Cellar/openssl@4", b.prefix+"/opt/rackonly")
	b.symlink("../Cellar/openssl@4/4.0.1/bin", b.prefix+"/opt/deeper")
	b.symlink("../Cellar/gone/1.0", b.prefix+"/opt/gone")
	b.file(b.prefix+"/opt/plainfile", "x")
	h := b.home("arm64")

	_, _, err := h.lookup("openssl")
	var ae *BrewAliasError
	if !errors.As(err, &ae) || ae.Formula != "openssl@4" {
		t.Fatalf("lookup(openssl) = %v, want an alias error naming openssl@4", err)
	}
	if want := "openssl is a Homebrew alias or former name of openssl@4; write openssl@4"; err.Error() != want {
		t.Errorf("alias error = %q, want %q", err, want)
	}
	if _, _, err := h.lookup("formula/openssl"); !errors.As(err, &ae) {
		t.Errorf("lookup(formula/openssl) = %v, want the alias error", err)
	}
	if ok, _, err := h.lookup("cask/openssl"); ok || err != nil {
		t.Errorf("lookup(cask/openssl) = %v, %v; want not installed (casks have no opt links)", ok, err)
	}
	if ok, v, err := h.lookup("openssl@4"); !ok || err != nil || !slices.Equal(v, []string{"4.0.1"}) {
		t.Errorf("lookup(openssl@4) = %v, %q, %v; want the formula itself", ok, v, err)
	}
	for _, name := range []string{"outside", "absolute", "rackonly", "deeper", "plainfile"} {
		_, _, err := h.lookup(name)
		if err == nil || errors.As(err, &ae) || !strings.Contains(err.Error(), "/opt/"+name) {
			t.Errorf("lookup(%q) = %v, want an error naming its opt path", name, err)
		}
	}
	if _, _, err := h.lookup("gone"); err == nil || !strings.Contains(err.Error(), "has no Cellar rack") {
		t.Errorf("lookup(gone) = %v, want a stale-link error", err)
	}
	if ok, _, err := h.lookup("neverheardof"); ok || err != nil {
		t.Errorf("lookup(neverheardof) = %v, %v; want not installed", ok, err)
	}

	// Through the package backend, as a check sees it: both installed: true
	// and installed: false get the error, so neither can pass.
	sys := &System{}
	sys.UseHomebrewRoot(b.root, "arm64")
	pkg := sys.NewPackage(context.Background(), "openssl", sys, util.Config{})
	if ok, err := pkg.Installed(); ok || !errors.As(err, &ae) {
		t.Errorf("Installed() = %v, %v; want the alias error", ok, err)
	}
	if _, err := pkg.Versions(); !errors.As(err, &ae) {
		t.Errorf("Versions() error = %v, want the alias error", err)
	}
}

// The backend as a System uses it: installed, versions, not installed, and
// no Homebrew at all.
func TestBrewPackage(t *testing.T) {
	t.Parallel()
	b := newBrewTree(t, "/opt/homebrew")
	b.formula("jq", "1.7.1", "1.8.2")
	sys := &System{}
	sys.UseHomebrewRoot(b.root, "arm64")
	if sys.PackageManager() != "brew" {
		t.Fatalf("PackageManager() = %q", sys.PackageManager())
	}
	pkg := sys.NewPackage(context.Background(), "jq", sys, util.Config{})
	if ok, err := pkg.Installed(); !ok || err != nil {
		t.Errorf("jq Installed() = %v, %v", ok, err)
	}
	if v, err := pkg.Versions(); err != nil || !slices.Equal(v, []string{"1.7.1", "1.8.2"}) {
		t.Errorf("jq Versions() = %q, %v", v, err)
	}
	if ok, err := pkg.Exists(); !ok || err != nil {
		t.Errorf("jq Exists() = %v, %v", ok, err)
	}
	none := sys.NewPackage(context.Background(), "absent", sys, util.Config{})
	if ok, err := none.Installed(); ok || err != nil {
		t.Errorf("absent Installed() = %v, %v", ok, err)
	}
	if _, err := none.Versions(); !errors.Is(err, ErrPackageVersionNotFound) {
		t.Errorf("absent Versions() error = %v", err)
	}

	empty := &System{}
	empty.UseHomebrewRoot(t.TempDir(), "arm64")
	p := empty.NewPackage(context.Background(), "jq", empty, util.Config{})
	if ok, err := p.Installed(); ok || !errors.Is(err, ErrBrewNoPrefix) {
		t.Errorf("no prefix: Installed() = %v, %v; want ErrBrewNoPrefix", ok, err)
	}
	if _, err := p.Versions(); !errors.Is(err, ErrBrewNoPrefix) {
		t.Errorf("no prefix: Versions() error = %v; want ErrBrewNoPrefix", err)
	}
	unconfigured := &System{NewPackage: NewBrewPackage}
	if _, err := unconfigured.NewPackage(context.Background(), "jq", unconfigured, util.Config{}).Installed(); !errors.Is(err, errBrewNotConfigured) {
		t.Errorf("unconfigured: %v", err)
	}
}

// T-B7: on macOS the package manager is Homebrew when a prefix is found,
// and otherwise none; a dpkg or rpm on PATH changes nothing. An explicit
// --package still wins, and --package brew without Homebrew fails every
// check.
//
// REVERT-PROOF: letting darwin fall through to the PATH fallback resolves
// the "dpkg on PATH, no Homebrew" row to dpkg.
func TestResolveDarwin(t *testing.T) {
	t.Parallel()
	withBrew := newBrewTree(t, "/opt/homebrew")
	intel := newBrewTree(t, "/usr/local")
	without := t.TempDir()
	tests := []struct {
		name   string
		root   string
		goarch string
		path   []string
		want   string
	}{
		{"Homebrew", withBrew.root, "arm64", nil, "brew"},
		{"Homebrew, dpkg and rpm on PATH", withBrew.root, "arm64", []string{"dpkg", "rpm"}, "brew"},
		{"Intel Homebrew", intel.root, "amd64", []string{"rpm"}, "brew"},
		{"Apple silicon Homebrew read on Intel", withBrew.root, "amd64", nil, ""},
		{"dpkg on PATH, no Homebrew", without, "arm64", []string{"dpkg"}, ""},
		{"rpm, apk, pacman on PATH, no Homebrew", without, "amd64", []string{"rpm", "apk", "pacman"}, ""},
		{"nothing", without, "arm64", nil, ""},
	}
	for _, tt := range tests {
		d := detector{root: tt.root, goos: "darwin", goarch: tt.goarch, hasCommand: fakePath(tt.path...)}
		got := d.packageManager()
		if got != tt.want {
			t.Errorf("%s: packageManager() = %q, want %q", tt.name, got, tt.want)
		}
		if name := resolvePackageManagerName("", func() string { return got }); name != tt.want {
			t.Errorf("%s: resolved %q, want %q", tt.name, name, tt.want)
		}
		if ctor := packageConstructor(got); tt.want == "" && !funcEqual(ctor, NewNullPackage) {
			t.Errorf("%s: backend %s, want NullPackage", tt.name, funcName(ctor))
		}
	}
	for _, explicit := range []string{"rpm", "dpkg", "brew"} {
		if got := resolvePackageManagerName(explicit, func() string { return "brew" }); got != explicit {
			t.Errorf("--package %s on darwin resolved %q", explicit, got)
		}
	}

	// --package brew where there is no Homebrew: every check errors.
	sys := &System{}
	sys.UseHomebrewRoot(without, "arm64")
	for _, name := range []string{"jq", "openssl", "cask/firefox"} {
		if _, err := sys.NewPackage(context.Background(), name, sys, util.Config{}).Installed(); !errors.Is(err, ErrBrewNoPrefix) {
			t.Errorf("--package brew without Homebrew, %s: %v", name, err)
		}
	}
	if want := "--package brew: no Homebrew prefix found at /opt/homebrew or /usr/local"; ErrBrewNoPrefix.Error() != want {
		t.Errorf("ErrBrewNoPrefix = %q", ErrBrewNoPrefix)
	}
	// --package brew anywhere else: the backend refuses it too.
	linux := &System{}
	linux.setPackageManager("brew")
	linux.homebrew = func() (*homebrew, error) { return locateHomebrew(osBrewFS{root: withBrew.root}, "linux", "amd64") }
	if _, err := linux.NewPackage(context.Background(), "jq", linux, util.Config{}).Installed(); !errors.Is(err, ErrBrewNotMacOS) {
		t.Errorf("brew on linux: %v, want ErrBrewNotMacOS", err)
	}
}

// The manager lists: --package takes brew, pkg-baseline and the inventory
// do not.
func TestPackageManagerLists(t *testing.T) {
	t.Parallel()
	if got := PackageManagers(); !slices.Equal(got, []string{"apk", "brew", "dpkg", "pacman", "rpm"}) {
		t.Errorf("PackageManagers() = %q", got)
	}
	if IsSupportedPackageManager("brew") || !IsPackageManager("brew") {
		t.Error("brew must be a --package value and not a Linux package manager")
	}
	for _, m := range SupportedPackageManagers() {
		if !IsPackageManager(m) {
			t.Errorf("%s is not a --package value", m)
		}
	}
}
