package system

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/krameff/syver/util"
)

// fakePath returns a hasCommand stand-in that reports only the named
// executables as present, so detection does not depend on what is installed
// on the machine running the tests.
func fakePath(cmds ...string) func(string) bool {
	return func(c string) bool {
		for _, have := range cmds {
			if c == have {
				return true
			}
		}
		return false
	}
}

func fixture(name string) string {
	return filepath.Join("testdata", "distros", name)
}

// TestDetectors pins the exact distro, package manager and service manager
// each fixture tree resolves to. Every row asserts all three, so gutting any
// one detector (or the distro detection the other two lean on) fails rows.
func TestDetectors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tree    string
		goos    string
		path    []string
		distro  string
		pkg     string
		service string
	}{
		// Container-style hosts with no systemctl on PATH: the service
		// manager comes from the distro.
		{"ubuntu, no systemctl", "ubuntu-22.04", "linux", nil, "ubuntu", "dpkg", "upstart"},
		{"debian, no systemctl", "debian-12", "linux", nil, "debian", "dpkg", "init"},
		{"alma, no systemctl", "alma-9", "linux", nil, "redhat", "rpm", "init"},
		{"amazon via system-release only", "amazon-2", "linux", nil, "redhat", "rpm", "init"},
		{"alpine", "alpine-3.20", "linux", nil, "alpine", "apk", "alpineinit"},
		{"arch, no systemctl", "arch", "linux", nil, "arch", "pacman", "systemd"},

		// Full hosts with systemctl: systemd wins over the distro default,
		// and Debian before 9 gets the legacy service checks.
		{"ubuntu with systemctl", "ubuntu-22.04", "linux", []string{"systemctl", "dpkg"}, "ubuntu", "dpkg", "systemd"},
		{"debian 12 with systemctl", "debian-12", "linux", []string{"systemctl"}, "debian", "dpkg", "systemd"},
		{"debian 8 with systemctl", "debian-8", "linux", []string{"systemctl"}, "debian", "dpkg", "systemdlegacy"},
		{"alma with systemctl", "alma-9", "linux", []string{"systemctl", "rpm"}, "redhat", "rpm", "systemd"},

		// The distro decides the package manager even when another
		// manager's binary is also on PATH.
		{"alma with dpkg also installed", "alma-9", "linux", []string{"dpkg"}, "redhat", "rpm", "init"},

		// No recognisable release files: fall back to binaries on PATH, in
		// dpkg, rpm, apk, pacman order.
		{"unknown, nothing on PATH", "empty", "linux", nil, "", "", "init"},
		{"unknown, rpm on PATH", "empty", "linux", []string{"rpm"}, "", "rpm", "init"},
		{"unknown, apk and pacman on PATH", "empty", "linux", []string{"pacman", "apk"}, "", "apk", "init"},
		{"unknown, dpkg wins the fallback order", "empty", "linux", []string{"pacman", "rpm", "dpkg"}, "", "dpkg", "init"},
		{"lsb-release without Ubuntu is not ubuntu", "mint-lsb", "linux", []string{"dpkg"}, "", "dpkg", "init"},

		// Windows short-circuits the service manager before anything else.
		{"windows", "empty", "windows", []string{"systemctl"}, "", "", "windows"},

		// So does macOS: launchd, even with a Homebrew systemctl on PATH.
		{"darwin, nothing on PATH", "empty", "darwin", nil, "", "", "launchd"},
		{"darwin with systemctl on PATH", "empty", "darwin", []string{"systemctl"}, "", "", "launchd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := detector{root: fixture(tt.tree), goos: tt.goos, hasCommand: fakePath(tt.path...)}
			if got := d.distro(); got != tt.distro {
				t.Errorf("distro() = %q, want %q", got, tt.distro)
			}
			if got := d.packageManager(); got != tt.pkg {
				t.Errorf("packageManager() = %q, want %q", got, tt.pkg)
			}
			if got := d.service(); got != tt.service {
				t.Errorf("service() = %q, want %q", got, tt.service)
			}
		})
	}
}

// TestDetectorsUseHost checks the exported functions are the host-rooted
// detector and nothing else.
func TestDetectorsUseHost(t *testing.T) {
	t.Parallel()
	h := hostDetector()
	if h.root != "" || h.goos != runtime.GOOS || h.goarch != runtime.GOARCH {
		t.Fatalf("hostDetector() = {root: %q, goos: %q, goarch: %q}, want {root: \"\", goos: %q, goarch: %q}", h.root, h.goos, h.goarch, runtime.GOOS, runtime.GOARCH)
	}
	if got, want := DetectDistro(), h.distro(); got != want {
		t.Errorf("DetectDistro() = %q, host detector says %q", got, want)
	}
	if got, want := DetectPackageManager(), h.packageManager(); got != want {
		t.Errorf("DetectPackageManager() = %q, host detector says %q", got, want)
	}
	if got, want := DetectService(), h.service(); got != want {
		t.Errorf("DetectService() = %q, host detector says %q", got, want)
	}
}

func TestIsLegacyDebianVersion(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want bool
	}{
		{"7.11\n", true},
		{"8.11\n", true},
		{"8.0", true},
		{"9.0\n", false},
		{"9.13\n", false},
		{"10.13\n", false},
		{"12.5\n", false},
		{"0.1", true},
		{"bookworm/sid\n", false},
		{"trixie/sid", false},
		{"", false},
		{".5", false},
		{"x.5", false},
		{" 8.11", false},
	}
	for _, tt := range tests {
		if got := isLegacyDebianVersion([]byte(tt.in)); got != tt.want {
			t.Errorf("isLegacyDebianVersion(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestHasCommand(t *testing.T) {
	t.Parallel()
	if !HasCommand("sh") {
		t.Error("System didn't have sh!")
	}
}

// funcName returns a human-readable identity for a Package constructor, for
// use in test failure messages -- the constructors themselves are not
// comparable with %v.
func funcName(f func(context.Context, string, *System, util.Config) Package) string {
	return runtime.FuncForPC(reflect.ValueOf(f).Pointer()).Name()
}

// funcEqual compares two Package constructors by underlying function
// pointer, which is the standard idiom for asserting func equality in Go
// tests.
func funcEqual(a, b func(context.Context, string, *System, util.Config) Package) bool {
	return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}

// legacyResolveNewPackage is resolveNewPackage as it stood before package:
// version-constraint, kept here as the reference the new resolver
// must agree with on every row it does not change on purpose.
func legacyResolveNewPackage(explicit string, detect func() string, goos string) func(context.Context, string, *System, util.Config) Package {
	p := explicit
	if p != "dpkg" && p != "apk" && p != "pacman" && p != "rpm" {
		p = detect()
	}
	switch p {
	case "dpkg":
		return NewDebPackage
	case "apk":
		return NewAlpinePackage
	case "pacman":
		return NewPacmanPackage
	case "rpm":
		return NewRpmPackage
	}
	if goos == "windows" {
		return NewNullPackage
	}
	return NewRpmPackage
}

// T-A12: resolvePackageManagerName over every GOOS x explicit x detected
// combination. The name decides both the backend and the version ordering;
// the backend it maps to must be the one the old resolver returned, except
// where nothing is detected on a host that is not Windows: that was rpm, which
// is never there, so every installed: false passed having checked nothing,
// and is NullPackage now, as Windows already was; and wherever the name is
// brew (given with --package, or detected on a Mac with Homebrew), which the
// old resolver did not know. Which name darwin detects is TestResolveDarwin's.
//
// REVERT-PROOF: restoring the rpm default (packageConstructor returning
// NewRpmPackage for "") fails every "nothing detected" row on linux and
// darwin; consulting detect before a valid explicit value fails the rows
// whose detect calls t.Fatal.
func TestResolvePackageManagerName(t *testing.T) {
	t.Parallel()
	explicits := []string{"", "rpm", "dpkg", "apk", "pacman", "not-a-real-manager", "brew", "yum"}
	detected := []string{"", "rpm", "dpkg", "apk", "pacman", "brew"}
	for _, goos := range []string{"linux", "darwin", "windows", "freebsd"} {
		for _, explicit := range explicits {
			for _, det := range detected {
				name := fmt.Sprintf("%s/explicit=%q/detected=%q", goos, explicit, det)
				t.Run(name, func(t *testing.T) {
					detect := func() string {
						if IsPackageManager(explicit) {
							t.Fatal("detect must not be called when explicit is valid")
						}
						return det
					}
					got := resolvePackageManagerName(explicit, detect)
					want := explicit
					if !IsPackageManager(explicit) {
						want = det
					}
					if got != want {
						t.Fatalf("resolvePackageManagerName(%q) = %q, want %q", explicit, got, want)
					}
					legacy := legacyResolveNewPackage(explicit, func() string { return det }, goos)
					wantCtor := legacy
					switch got {
					case "":
						// A change on purpose: nothing detected and no valid
						// --package is NullPackage on every OS.
						wantCtor = NewNullPackage
					case "brew":
						// The other: Homebrew, which had no backend.
						wantCtor = NewBrewPackage
					}
					if ctor := packageConstructor(got); !funcEqual(ctor, wantCtor) {
						t.Errorf("packageConstructor(%q) = %s, want %s", got, funcName(ctor), funcName(wantCtor))
					}
				})
			}
		}
	}
}

// The System New builds orders versions with the manager its package backend
// was chosen for, builds that scheme once, and with no manager has neither a
// backend nor an ordering (T-A11, the system half).
func TestSystemPackageManager(t *testing.T) {
	t.Parallel()
	for _, m := range PackageManagers() {
		sys := &System{}
		sys.setPackageManager(m)
		if sys.PackageManager() != m {
			t.Errorf("PackageManager() = %q, want %q", sys.PackageManager(), m)
		}
		s1, err := sys.PackageVersionScheme()
		if err != nil || s1.Manager() != m {
			t.Fatalf("%s: PackageVersionScheme() = %v, %v", m, s1, err)
		}
		if s2, _ := sys.PackageVersionScheme(); s2 != s1 {
			t.Errorf("%s: a second PackageVersionScheme() built a new scheme", m)
		}
		if !funcEqual(sys.NewPackage, packageConstructors[m]) {
			t.Errorf("%s: NewPackage = %s", m, funcName(sys.NewPackage))
		}
	}
	sys := &System{}
	sys.setPackageManager("")
	if s, err := sys.PackageVersionScheme(); !errors.Is(err, ErrNoPackageManager) {
		t.Errorf("no manager: PackageVersionScheme() = %v, %v; want ErrNoPackageManager", s, err)
	}
	if !funcEqual(sys.NewPackage, NewNullPackage) {
		t.Errorf("no manager: NewPackage = %s, want NullPackage", funcName(sys.NewPackage))
	}
	if _, err := (&System{}).PackageVersionScheme(); err == nil {
		t.Error("a System literal without NewPackageVersionScheme ordered versions")
	}
}
