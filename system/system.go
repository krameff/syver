package system

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"sync"

	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"

	util2 "github.com/krameff/syver/util"
)

type Resource interface {
	Exists() (bool, error)
}

type System struct {
	NewPackage     func(context.Context, string, *System, util2.Config) Package
	NewFile        func(context.Context, string, *System, util2.Config) File
	NewAddr        func(context.Context, string, *System, util2.Config) Addr
	NewPort        func(context.Context, string, *System, util2.Config) Port
	NewService     func(context.Context, string, *System, util2.Config) Service
	NewUser        func(context.Context, string, *System, util2.Config) User
	NewGroup       func(context.Context, string, *System, util2.Config) Group
	NewCommand     func(context.Context, string, *System, util2.Config) Command
	NewDNS         func(context.Context, string, *System, util2.Config) DNS
	NewProcess     func(context.Context, string, *System, util2.Config) Process
	NewSyverfile   func(context.Context, string, *System, util2.Config) Syverfile
	NewKernelParam func(context.Context, string, *System, util2.Config) KernelParam
	NewMount       func(context.Context, string, *System, util2.Config) Mount
	NewInterface   func(context.Context, string, *System, util2.Config) Interface
	NewHTTP        func(context.Context, string, *System, util2.Config) HTTP
	NewRegistry    func(context.Context, string, *System, util2.Config) Registry
	ports          map[string][]net.ConnectionStat
	portsErr       error
	portsOnce      sync.Once
	procMap        map[string][]*process.Process
	procErr        error
	procOnce       sync.Once

	// NewPackageInventory resolves the host's package inventory backend. See
	// PackageInventory, which caches the enumeration in the fields below.
	NewPackageInventory func(context.Context) (PackageInventory, error)
	inventory           map[string][]string
	inventoryErr        error
	inventoryOnce       sync.Once

	// NewPackageVersionScheme returns how this host's package manager orders
	// versions, for package: version-constraint. New sets it to the scheme of
	// the manager NewPackage was chosen for, built once per System; see
	// PackageVersionScheme.
	NewPackageVersionScheme func() (PackageVersionScheme, error)
	// packageManager is the manager New resolved: rpm, dpkg, apk, pacman,
	// brew, or "" when there is none.
	packageManager string
	// homebrew finds, once, the Homebrew installation the brew backend
	// reads. Set only when packageManager is brew.
	homebrew func() (*homebrew, error)
}

func (s *System) Ports() (map[string][]net.ConnectionStat, error) {
	s.portsOnce.Do(func() {
		s.ports, s.portsErr = GetPorts()
	})

	return s.ports, s.portsErr
}

// ProcMap returns the process snapshot, taken once per System. The error is
// kept on the struct, as Ports does, so every caller sees a failed snapshot,
// not only the one that ran it. A caller that got nil back would otherwise read
// a failure as "no such process".
func (s *System) ProcMap() (map[string][]*process.Process, error) {
	s.procOnce.Do(func() {
		s.procMap, s.procErr = GetProcs()
	})

	return s.procMap, s.procErr
}

func New(packageManager string) *System {
	sys := &System{
		NewFile:        NewDefFile,
		NewAddr:        NewDefAddr,
		NewPort:        NewDefPort,
		NewUser:        NewDefUser,
		NewGroup:       NewDefGroup,
		NewCommand:     NewDefCommand,
		NewDNS:         NewDefDNS,
		NewProcess:     NewDefProcess,
		NewSyverfile:   NewDefSyverfile,
		NewKernelParam: NewDefKernelParam,
		NewMount:       NewDefMount,
		NewInterface:   NewDefInterface,
		NewHTTP:        NewDefHTTP,
		NewRegistry:    NewDefRegistry,
	}

	sys.detectService()
	sys.setPackageManager(resolvePackageManagerName(packageManager, DetectPackageManager))
	sys.NewPackageInventory = func(ctx context.Context) (PackageInventory, error) {
		manager, err := resolvePackageInventory(packageManager, DetectPackageManager, runtime.GOOS)
		if err != nil {
			return nil, err
		}
		return newPackageInventory(ctx, manager)
	}

	return sys
}

// setPackageManager points the package backend and the version ordering at
// manager, a name resolvePackageManagerName returned. Both come from this one
// name, so versions are always ordered by the manager that reported them.
func (sys *System) setPackageManager(manager string) {
	sys.packageManager = manager
	sys.NewPackage = packageConstructor(manager)
	sys.homebrew = nil
	if manager == "brew" {
		sys.homebrew = sync.OnceValues(func() (*homebrew, error) {
			return locateHomebrew(osBrewFS{}, runtime.GOOS, runtime.GOARCH)
		})
	}
	sys.NewPackageVersionScheme = sync.OnceValues(func() (PackageVersionScheme, error) {
		switch manager {
		case "":
			return nil, ErrNoPackageManager
		case "brew":
			return brewScheme{}, nil
		}
		return newToolScheme(manager), nil
	})
}

// PackageManager names the package manager this System's package: checks
// use: rpm, dpkg, apk, pacman or brew, or "" when none was detected or given.
func (sys *System) PackageManager() string { return sys.packageManager }

// PackageVersionScheme returns how this host's package manager orders
// versions. It is the same scheme every time it is called on one System, so
// its tool is looked up once and each pair compared once. With no package
// manager it is ErrNoPackageManager.
func (sys *System) PackageVersionScheme() (PackageVersionScheme, error) {
	if sys.NewPackageVersionScheme == nil {
		return nil, errPackageVersionSchemeNotConfigured
	}
	return sys.NewPackageVersionScheme()
}

// resolvePackageManagerName decides which package manager package: checks
// use. It is pure: detect is a callback rather than a direct call to
// DetectPackageManager, so every branch is table-testable on any OS (see
// system/system_test.go).
//
// explicit is the --package flag value and wins whenever it is one of
// PackageManagers(), on every OS; detect is consulted only when it is not.
// (brew anywhere but macOS is refused by the CLI first, and by the brew
// backend itself.) When nothing is detected the answer is "", which
// packageConstructor maps to NullPackage on every OS: a package: check then
// fails saying so, rather than asking an absent rpm and reading its silence
// as "not installed".
func resolvePackageManagerName(explicit string, detect func() string) string {
	if IsPackageManager(explicit) {
		return explicit
	}
	if m := detect(); IsPackageManager(m) {
		return m
	}
	return ""
}

// packageConstructors maps each manager name to its package backend.
var packageConstructors = map[string]func(context.Context, string, *System, util2.Config) Package{
	"dpkg":   NewDebPackage,
	"apk":    NewAlpinePackage,
	"pacman": NewPacmanPackage,
	"rpm":    NewRpmPackage,
	"brew":   NewBrewPackage,
}

// packageConstructor returns the backend for a resolved manager name, and
// NullPackage for "" or any name without a backend.
func packageConstructor(manager string) func(context.Context, string, *System, util2.Config) Package {
	if f, ok := packageConstructors[manager]; ok {
		return f
	}
	return NewNullPackage
}

// detectService adds the correct service creation function to a System struct
func (sys *System) detectService() {
	switch DetectService() {
	case "upstart":
		sys.NewService = NewServiceUpstart
	case "systemd":
		sys.NewService = NewServiceSystemd
	case "systemdlegacy":
		sys.NewService = NewServiceSystemdLegacy
	case "alpineinit":
		sys.NewService = NewAlpineServiceInit
	case "windows":
		sys.NewService = NewServiceWindows
	case "launchd":
		sys.NewService = NewServiceLaunchd
	default:
		sys.NewService = NewServiceInit
	}
}

// SupportedPackageManagers lists the Linux package managers: the ones
// pkg-baseline and the package inventory accept. See PackageManagers for every
// --package value.
func SupportedPackageManagers() []string {
	return []string{"apk", "dpkg", "pacman", "rpm"}
}

// PackageManagers lists every value --package accepts: the Linux package
// managers and brew, which is macOS only.
func PackageManagers() []string {
	return []string{"apk", "brew", "dpkg", "pacman", "rpm"}
}

// IsPackageManager reports whether p is one of PackageManagers().
func IsPackageManager(p string) bool {
	for _, m := range PackageManagers() {
		if m == p {
			return true
		}
	}
	return false
}

// IsSupportedPackageManager determines if p is a supported package manager
func IsSupportedPackageManager(p string) bool {
	for _, m := range SupportedPackageManagers() {
		if m == p {
			return true
		}
	}

	return false
}

// detector holds everything the distro, package-manager and service-manager
// detection reads from the host, so tests can point it at a fixture tree and a
// fake PATH instead of the machine running the tests. root is prepended to
// every absolute path probed; the host detector uses "" so the paths read are
// exactly "/etc/...".
type detector struct {
	root       string
	goos       string
	goarch     string
	hasCommand func(string) bool
}

func hostDetector() detector {
	return detector{root: "", goos: runtime.GOOS, goarch: runtime.GOARCH, hasCommand: HasCommand}
}

func (d detector) readFile(name string) ([]byte, error) {
	return os.ReadFile(d.root + name)
}

func (d detector) exists(name string) bool {
	_, err := os.Stat(d.root + name)
	return err == nil
}

// DetectPackageManager attempts to detect whether or not the system is using
// "dpkg", "rpm", "apk", or "pacman" package managers. It first attempts to
// detect the distro. If that fails, it falls back to finding package manager
// executables. If that fails, it returns the empty string. On macOS it is
// "brew" when a Homebrew installation is found, and otherwise "".
func DetectPackageManager() string {
	return hostDetector().packageManager()
}

func (d detector) packageManager() string {
	if d.goos == "darwin" {
		// Homebrew, found by its directories, and nothing else. A dpkg or rpm
		// on PATH on a Mac is a Homebrew formula with an empty database: it
		// must not become the package manager, and the answer must not depend
		// on whose PATH runs Syver.
		if _, ok := findHomebrew(osBrewFS{root: d.root}, d.goarch); ok {
			return "brew"
		}
		return ""
	}
	switch d.distro() {
	case "ubuntu":
		return "dpkg"
	case "redhat":
		return "rpm"
	case "alpine":
		return "apk"
	case "arch":
		return "pacman"
	case "debian":
		return "dpkg"
	}
	for _, manager := range []string{"dpkg", "rpm", "apk", "pacman"} {
		if d.hasCommand(manager) {
			return manager
		}
	}
	return ""
}

// DetectService attempts to detect what kind of service management the system
// is using, "systemd", "upstart", "alpineinit", or "init". It looks for systemctl
// command to detect systemd, and falls back on DetectDistro otherwise. If it can't
// decide, it returns "init". Windows is "windows" and macOS is "launchd", whatever
// is on PATH.
func DetectService() string {
	return hostDetector().service()
}

func (d detector) service() string {
	if d.goos == "windows" {
		return "windows"
	}
	// Before the systemctl check: a Homebrew systemctl on a Mac's PATH must
	// not change its answer. macOS used to fall through to "init", whose SysV
	// lookup finds no init script and reads every service as disabled and
	// stopped.
	if d.goos == "darwin" {
		return "launchd"
	}
	if d.hasCommand("systemctl") {
		if d.isLegacySystemd() {
			return "systemdlegacy"
		}
		return "systemd"
	}
	// Centos Docker container doesn't run systemd, so we detect it or use init.
	switch d.distro() {
	case "ubuntu":
		return "upstart"
	case "alpine":
		return "alpineinit"
	case "arch":
		return "systemd"
	}
	return "init"
}

// DetectDistro attempts to detect which Linux distribution this computer is
// using. One of "ubuntu", "redhat" (including Centos), "alpine", "arch", or
// "debian". If it can't decide, it returns an empty string.
func DetectDistro() string {
	return hostDetector().distro()
}

func (d detector) distro() string {
	if b, e := d.readFile("/etc/lsb-release"); e == nil && bytes.Contains(b, []byte("Ubuntu")) {
		return "ubuntu"
	} else if d.isRedhat() {
		return "redhat"
	} else if d.exists("/etc/alpine-release") {
		return "alpine"
	} else if d.exists("/etc/arch-release") {
		return "arch"
	} else if d.exists("/etc/debian_version") {
		return "debian"
	}
	return ""
}

// HasCommand returns whether or not an executable by this name is on the PATH.
func HasCommand(cmd string) bool {
	if _, err := exec.LookPath(cmd); err == nil {
		return true
	}
	return false
}

func (d detector) isLegacySystemd() bool {
	if b, err := d.readFile("/etc/debian_version"); err == nil {
		return isLegacyDebianVersion(b)
	}
	return false
}

// isLegacyDebianVersion reports whether the contents of /etc/debian_version
// name a Debian release older than 9 (stretch), whose systemd needs the legacy
// service checks. Anything without a numeric major before a "." is not legacy.
func isLegacyDebianVersion(b []byte) bool {
	i := bytes.Index(b, []byte("."))
	if i < 0 {
		return false
	}
	if major, err := strconv.Atoi(string(b[:i])); err == nil {
		return major < 9
	}
	return false
}

func (d detector) isRedhat() bool {
	return d.exists("/etc/redhat-release") || d.exists("/etc/system-release")
}
