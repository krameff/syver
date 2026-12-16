package system

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/krameff/syver/util"
)

// The Homebrew backend reads Homebrew's directories and never runs brew.
// Run from a root Syver, brew would trust whoever owns the Homebrew prefix to
// run code as root; reading files hands them nothing. What it reads:
//
//	<prefix>/bin/brew                      that this is a Homebrew prefix
//	<cellar>/<formula>/<keg>/INSTALL_RECEIPT.json   an installed formula
//	<prefix>/opt/<name>                    an alias or former name
//	<prefix>/Caskroom/<token>/.metadata/<version>/<timestamp>/Casks/<token>.{rb,json}
//
// A receipt is never parsed, an opt link is read but never followed, and
// every directory listing is capped before it is read.

const (
	// brewMaxName is the longest formula or cask name accepted, in bytes.
	brewMaxName = 128
	// brewMaxEntries caps each directory listing: the kegs of one formula,
	// the versions of one cask, and the install timestamps of one version.
	brewMaxEntries = 256
	brewReceipt    = "INSTALL_RECEIPT.json"
)

// brewName is a formula or cask name: what Homebrew names a Cellar rack or a
// Caskroom directory. It cannot be "." or "..", or hold a "/".
var brewName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9@+._-]*$`)

var (
	// ErrBrewNoPrefix is what every package: check reports with --package
	// brew on a Mac where no Homebrew installation is found.
	ErrBrewNoPrefix = errors.New("--package brew: no Homebrew prefix found at /opt/homebrew or /usr/local")
	// ErrBrewNotMacOS is --package brew on any OS but macOS.
	ErrBrewNotMacOS = errors.New("brew is supported on macOS only")
	// ErrInvalidPackageName is wrapped by the error for a name a package
	// backend refuses before looking anything up.
	ErrInvalidPackageName = errors.New("invalid package name")
	// errBrewNotConfigured is a System whose package manager is brew but
	// which was built without a way to find Homebrew, such as a struct
	// literal in a test.
	errBrewNotConfigured = errors.New("homebrew: no Homebrew installation is configured on this system")
)

// BrewAliasError is a name Homebrew knows only as an alias or a former name
// of another formula: <prefix>/opt/<name> links to that formula's keg and
// there is no Cellar rack of the name itself. Syver does not follow it, as an
// alias can move to another formula (openssl from openssl@3 to openssl@4)
// and a check would then quietly check something else.
type BrewAliasError struct {
	Name    string
	Formula string
}

func (e *BrewAliasError) Error() string {
	return fmt.Sprintf("%s is a Homebrew alias or former name of %s; write %s", e.Name, e.Formula, e.Formula)
}

// BrewAmbiguousError is a name installed both as a formula and as a cask.
type BrewAmbiguousError struct {
	Name string
}

func (e *BrewAmbiguousError) Error() string {
	return fmt.Sprintf("%s is installed both as a formula and as a cask; write formula/%s or cask/%s", e.Name, e.Name, e.Name)
}

// brewFS is the filesystem the Homebrew backend reads, as slash-separated
// absolute paths. Tests substitute it to count or refuse every access.
type brewFS interface {
	Stat(name string) (fs.FileInfo, error)
	Lstat(name string) (fs.FileInfo, error)
	Readlink(name string) (string, error)
	// ReadDir reads at most n entries of the directory name, in directory
	// order, so a cap applies before a whole directory is read.
	ReadDir(name string, n int) ([]fs.DirEntry, error)
}

// osBrewFS is the host filesystem, with root put in front of every path; the
// host itself is root "".
type osBrewFS struct{ root string }

func (f osBrewFS) path(name string) string { return filepath.Join(f.root, filepath.FromSlash(name)) }

func (f osBrewFS) Stat(name string) (fs.FileInfo, error)  { return os.Stat(f.path(name)) }
func (f osBrewFS) Lstat(name string) (fs.FileInfo, error) { return os.Lstat(f.path(name)) }

func (f osBrewFS) Readlink(name string) (string, error) {
	t, err := os.Readlink(f.path(name))
	return filepath.ToSlash(t), err
}

func (f osBrewFS) ReadDir(name string, n int) ([]fs.DirEntry, error) {
	d, err := os.Open(f.path(name))
	if err != nil {
		return nil, err
	}
	defer d.Close()
	entries, err := d.ReadDir(n)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return entries, err
}

// homebrew is one Homebrew installation.
type homebrew struct {
	fs     brewFS
	prefix string
	cellar string
}

// brewPrefixCandidates are where Homebrew installs, in the order it is looked
// for. On Apple silicon it is /opt/homebrew, and an Intel Homebrew under
// Rosetta may also be at /usr/local; on Intel it is /usr/local only.
func brewPrefixCandidates(goarch string) []string {
	if goarch == "arm64" {
		return []string{"/opt/homebrew", "/usr/local"}
	}
	return []string{"/usr/local"}
}

// findHomebrew returns the first Homebrew installation among goarch's
// candidates: one with a bin/brew and a Cellar, which is <prefix>/Homebrew/Cellar
// when that is a directory (an Intel install keeps its repository there)
// and <prefix>/Cellar otherwise. It reads nothing from the environment, so
// HOMEBREW_PREFIX and HOMEBREW_CELLAR cannot point it anywhere else.
func findHomebrew(fsys brewFS, goarch string) (*homebrew, bool) {
	for _, prefix := range brewPrefixCandidates(goarch) {
		if fi, err := fsys.Stat(prefix + "/bin/brew"); err != nil || fi.IsDir() {
			continue
		}
		for _, cellar := range []string{prefix + "/Homebrew/Cellar", prefix + "/Cellar"} {
			if fi, err := fsys.Stat(cellar); err == nil && fi.IsDir() {
				return &homebrew{fs: fsys, prefix: prefix, cellar: cellar}, true
			}
		}
	}
	return nil, false
}

// brewLogged holds the prefixes already logged, so each is logged once per
// process rather than once per validate attempt or serve sweep.
var brewLogged sync.Map

// locateHomebrew finds the installation the brew backend reads on an OS
// goos of architecture goarch.
func locateHomebrew(fsys brewFS, goos, goarch string) (*homebrew, error) {
	if goos != "darwin" {
		return nil, ErrBrewNotMacOS
	}
	h, ok := findHomebrew(fsys, goarch)
	if !ok {
		return nil, ErrBrewNoPrefix
	}
	if _, seen := brewLogged.LoadOrStore(h.cellar, true); !seen {
		log.Printf("[DEBUG] homebrew: prefix %s, Cellar %s", h.prefix, h.cellar)
	}
	return h, nil
}

// UseHomebrewRoot points this System's package: checks at the Homebrew
// installation under root, read the way a Mac of architecture goarch reads
// its own, so a Homebrew layout can be checked from any OS. The documentation
// tests use it; system.New never does.
func (sys *System) UseHomebrewRoot(root, goarch string) {
	sys.setPackageManager("brew")
	sys.homebrew = sync.OnceValues(func() (*homebrew, error) {
		return locateHomebrew(osBrewFS{root: root}, "darwin", goarch)
	})
}

// parseBrewName splits an optional formula/ or cask/ selector off name and
// checks what is left, before anything is read.
func parseBrewName(name string) (kind, short string, err error) {
	short = name
	for _, k := range []string{"formula", "cask"} {
		if s, ok := strings.CutPrefix(name, k+"/"); ok {
			kind, short = k, s
			break
		}
	}
	if len(short) <= brewMaxName && brewName.MatchString(short) {
		return kind, short, nil
	}
	if parts := strings.Split(name, "/"); kind == "" && len(parts) == 3 && brewName.MatchString(parts[2]) && len(parts[2]) <= brewMaxName {
		return "", "", fmt.Errorf("%w %q: Syver reads Homebrew's Cellar, which is keyed by short name; write %s", ErrInvalidPackageName, name, parts[2])
	}
	return "", "", fmt.Errorf("%w %q: a Homebrew formula or cask name is letters, digits and @ + . _ -, starting with a letter or digit, at most %d bytes; formula/<name> or cask/<name> chooses one",
		ErrInvalidPackageName, name, brewMaxName)
}

// lookup reports whether name is installed and its versions: a formula's
// kegs with an install receipt, newest last, or a cask's installed version.
func (h *homebrew) lookup(name string) (bool, []string, error) {
	kind, short, err := parseBrewName(name)
	if err != nil {
		return false, nil, err
	}
	var racked bool
	var kegs []string
	if kind != "cask" {
		if racked, kegs, err = h.formula(short); err != nil {
			return false, nil, err
		}
	}
	var caskVersion string
	if kind != "formula" {
		if caskVersion, err = h.cask(short); err != nil {
			return false, nil, err
		}
	}
	switch {
	case len(kegs) > 0 && caskVersion != "":
		return false, nil, &BrewAmbiguousError{Name: short}
	case len(kegs) > 0:
		return true, kegs, nil
	case caskVersion != "":
		return true, []string{caskVersion}, nil
	case kind != "cask" && !racked:
		if err := h.alias(short); err != nil {
			return false, nil, err
		}
	}
	return false, nil, nil
}

// readDirCapped lists dir, refusing one with more than brewMaxEntries
// entries without reading the rest.
func (h *homebrew) readDirCapped(dir string) ([]fs.DirEntry, error) {
	entries, err := h.fs.ReadDir(dir, brewMaxEntries+1)
	if err != nil {
		return nil, fmt.Errorf("homebrew: %w", err)
	}
	if len(entries) > brewMaxEntries {
		return nil, fmt.Errorf("homebrew: %s has more than %d entries", dir, brewMaxEntries)
	}
	return entries, nil
}

// realDir reports whether p is a directory and not a link to one. A missing
// p is (false, nil); any other error, or something at p that is not a real
// directory, is an error naming p.
func (h *homebrew) realDir(p string) (bool, error) {
	fi, err := h.fs.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("homebrew: %w", err)
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return false, fmt.Errorf("homebrew: %s is a symbolic link; Homebrew does not create one there", p)
	}
	if !fi.IsDir() {
		return false, fmt.Errorf("homebrew: %s is not a directory", p)
	}
	return true, nil
}

// checkEntryName refuses a directory entry name with a control character,
// which would otherwise reach the output as a version.
func checkEntryName(dir, name string) error {
	if strings.IndexFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return fmt.Errorf("homebrew: %s has an entry %q that is not a version", dir, name)
	}
	return nil
}

// formula reads the Cellar rack of name: whether it exists, and the kegs
// that hold an install receipt. A keg without one is not installed (brew
// writes it last).
func (h *homebrew) formula(name string) (bool, []string, error) {
	rack := h.cellar + "/" + name
	ok, err := h.realDir(rack)
	if !ok || err != nil {
		return false, nil, err
	}
	entries, err := h.readDirCapped(rack)
	if err != nil {
		return true, nil, err
	}
	var kegs []string
	for _, e := range entries {
		keg := rack + "/" + e.Name()
		fi, err := h.fs.Lstat(keg)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return true, nil, fmt.Errorf("homebrew: %w", err)
		}
		if !fi.IsDir() {
			continue
		}
		ri, err := h.fs.Lstat(keg + "/" + brewReceipt)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return true, nil, fmt.Errorf("homebrew: %w", err)
		}
		if !ri.Mode().IsRegular() {
			continue
		}
		if err := checkEntryName(rack, e.Name()); err != nil {
			return true, nil, err
		}
		kegs = append(kegs, e.Name())
	}
	sortBrewVersions(kegs)
	return true, kegs, nil
}

// cask returns the installed version of the cask token, or "" when it is
// not installed, the way brew finds it: the install with the newest
// timestamp, .metadata/<version>/<timestamp>, is the installed one, and only
// when it holds Casks/<token>.rb or .json. A Caskroom directory without that
// metadata is not installed.
func (h *homebrew) cask(token string) (string, error) {
	room := h.prefix + "/Caskroom/" + token
	if ok, err := h.realDir(room); !ok || err != nil {
		return "", err
	}
	meta := room + "/.metadata"
	if ok, err := h.realDir(meta); !ok || err != nil {
		return "", err
	}
	versions, err := h.readDirCapped(meta)
	if err != nil {
		return "", err
	}
	var best, bestStamp string
	for _, v := range versions {
		if !v.IsDir() {
			continue
		}
		stamps, err := h.readDirCapped(meta + "/" + v.Name())
		if err != nil {
			return "", err
		}
		for _, s := range stamps {
			if !s.IsDir() {
				continue
			}
			if s.Name() > bestStamp || (s.Name() == bestStamp && v.Name() > best) {
				best, bestStamp = v.Name(), s.Name()
			}
		}
	}
	if best == "" {
		return "", nil
	}
	found, err := h.caskFile(meta+"/"+best+"/"+bestStamp+"/Casks", token)
	if err != nil || !found {
		return "", err
	}
	if err := checkEntryName(meta, best); err != nil {
		return "", err
	}
	return best, nil
}

// caskFile reports whether dir holds <token>.rb or <token>.json as a regular
// file.
func (h *homebrew) caskFile(dir, token string) (bool, error) {
	for _, ext := range []string{".rb", ".json"} {
		fi, err := h.fs.Lstat(dir + "/" + token + ext)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("homebrew: %w", err)
		}
		if fi.Mode().IsRegular() {
			return true, nil
		}
	}
	return false, nil
}

// alias checks <prefix>/opt/<name> for a name with no Cellar rack. Nothing
// there: not installed (nil). A link Homebrew made for an alias or former
// name, to <cellar>/<formula>/<keg>: a *BrewAliasError naming the formula.
// Anything else is an error naming the path. The link is read, never
// followed.
func (h *homebrew) alias(name string) error {
	link := h.prefix + "/opt/" + name
	fi, err := h.fs.Lstat(link)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("homebrew: %w", err)
	}
	if fi.Mode()&fs.ModeSymlink == 0 {
		return fmt.Errorf("homebrew: %s is not a link, and %s has no Cellar rack", link, name)
	}
	target, err := h.fs.Readlink(link)
	if err != nil {
		return fmt.Errorf("homebrew: %w", err)
	}
	resolved := path.Clean(target)
	if !path.IsAbs(target) {
		resolved = path.Join(h.prefix+"/opt", target)
	}
	rel, inCellar := strings.CutPrefix(resolved, h.cellar+"/")
	parts := strings.Split(rel, "/")
	if !inCellar || len(parts) != 2 || !brewName.MatchString(parts[0]) || len(parts[0]) > brewMaxName || parts[1] == "" {
		return fmt.Errorf("homebrew: %s links to %q, which is not a keg in %s", link, target, h.cellar)
	}
	if parts[0] == name {
		return fmt.Errorf("homebrew: %s links to %q, but %s has no Cellar rack", link, target, name)
	}
	return &BrewAliasError{Name: name, Formula: parts[0]}
}

// homebrewInstall returns the Homebrew installation this System's brew
// backend reads, found once per System.
func (sys *System) homebrewInstall() (*homebrew, error) {
	if sys.homebrew == nil {
		return nil, errBrewNotConfigured
	}
	return sys.homebrew()
}

// BrewPackage is a formula or cask, read from the Homebrew installation the
// System found.
type BrewPackage struct {
	sys       *System
	name      string
	loaded    bool
	installed bool
	versions  []string
	err       error
}

// NewBrewPackage returns the Homebrew backend for name. It reads nothing
// until asked.
func NewBrewPackage(_ context.Context, name string, sys *System, _ util.Config) Package {
	return &BrewPackage{sys: sys, name: name}
}

func (p *BrewPackage) setup() {
	if p.loaded {
		return
	}
	p.loaded = true
	h, err := p.sys.homebrewInstall()
	if err != nil {
		p.err = err
		return
	}
	p.installed, p.versions, p.err = h.lookup(p.name)
}

func (p *BrewPackage) Name() string { return p.name }

func (p *BrewPackage) Exists() (bool, error) { return p.Installed() }

func (p *BrewPackage) Installed() (bool, error) {
	p.setup()
	return p.installed, p.err
}

func (p *BrewPackage) Versions() ([]string, error) {
	p.setup()
	if p.err != nil {
		return nil, p.err
	}
	if len(p.versions) == 0 {
		return nil, ErrPackageVersionNotFound
	}
	return p.versions, nil
}
