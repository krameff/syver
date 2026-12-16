package syver

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/system"
)

// fakeHomebrew builds a Homebrew installation at /opt/homebrew under a new
// temporary root and returns the root. Each entry is one of
//
//	formula <name> <keg>...
//	cask <token> <version>
//	alias <name> <formula>/<keg>
//
// laid out as Homebrew lays them out: kegs with an install receipt, cask
// install metadata, and an opt/ link for an alias. ok is false when this
// host cannot make a symbolic link, which only an alias needs.
func fakeHomebrew(t *testing.T, entries []string) (root string, ok bool) {
	t.Helper()
	root = t.TempDir()
	const prefix = "/opt/homebrew"
	put := func(p, content string) {
		host := filepath.Join(root, filepath.FromSlash(p))
		require.NoError(t, os.MkdirAll(filepath.Dir(host), 0o755))
		require.NoError(t, os.WriteFile(host, []byte(content), 0o644))
	}
	mkdir := func(p string) { require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.FromSlash(p)), 0o755)) }
	put(prefix+"/bin/brew", "#!/bin/bash\n")
	mkdir(prefix + "/Cellar")
	mkdir(prefix + "/Caskroom")
	mkdir(prefix + "/opt")
	ok = true
	for _, e := range entries {
		f := strings.Fields(e)
		require.GreaterOrEqual(t, len(f), 3, "bad Homebrew entry %q", e)
		switch f[0] {
		case "formula":
			for _, keg := range f[2:] {
				put(path.Join(prefix, "Cellar", f[1], keg, "INSTALL_RECEIPT.json"), "{}\n")
			}
		case "cask":
			put(path.Join(prefix, "Caskroom", f[1], ".metadata", f[2], "20250101000000.000", "Casks", f[1]+".json"), "{}\n")
		case "alias":
			link := filepath.Join(root, filepath.FromSlash(prefix+"/opt/"+f[1]))
			if err := os.Symlink(filepath.FromSlash("../Cellar/"+f[2]), link); err != nil {
				ok = false
			}
		default:
			t.Fatalf("bad Homebrew entry %q", e)
		}
	}
	return root, ok
}

// brewSystem is a host whose package manager is the Homebrew installation
// under root, with the real backends for every other type.
func brewSystem(root string) func(string) *system.System {
	return func(packageManager string) *system.System {
		sys := system.New(packageManager)
		sys.UseHomebrewRoot(root, "arm64")
		return sys
	}
}

// T-B8: `syver add package` on Homebrew raises syver-version: to the release
// with the Homebrew backend, and says so; on dpkg it does not.
//
// REVERT-PROOF: dropping package's SinceFor (or add.go's use of it) leaves
// the Homebrew file without syver-version:.
func TestAddRaisesSyverVersionForBrew(t *testing.T) {
	t.Cleanup(func() { outStoreFormat = UNSET })
	root, _ := fakeHomebrew(t, []string{"formula jq 1.8.2"})
	spec := filepath.Join(t.TempDir(), "syver.yaml")
	c := addCfg(t)
	c.AnnounceToCLI = true
	var err error
	out, _ := captureStdoutStderr(t, func() {
		err = addResources(spec, "Package", []string{"jq"}, c, brewSystem(root))
	})
	require.NoError(t, err)
	got := readSpec(t, spec)
	assert.True(t, strings.HasPrefix(got, "syver-version: 0.24.0\n"), got)
	assert.Contains(t, got, "  jq:\n    installed: true\n    versions:\n    - 1.8.2\n")
	assert.Equal(t, 1, strings.Count(out, "Setting syver-version: 0.24.0"), out)

	t.Run("not lowered", func(t *testing.T) {
		spec := writeSpecIn(t, t.TempDir(), "syver.yaml", "syver-version: 0.25.0\n"+okMatching)
		require.NoError(t, addResources(spec, "Package", []string{"jq"}, addCfg(t), brewSystem(root)))
		assert.True(t, strings.HasPrefix(readSpec(t, spec), "syver-version: 0.25.0\n"))
	})
	t.Run("not on dpkg", func(t *testing.T) {
		spec := filepath.Join(t.TempDir(), "syver.yaml")
		dpkg := func(string) *system.System { return system.New("dpkg") }
		require.NoError(t, addResources(spec, "Package", []string{"syver-test-no-such-package"}, addCfg(t), dpkg))
		assert.NotContains(t, readSpec(t, spec), "syver-version")
	})
}

// autoadd on a Mac with Homebrew: an installed formula is added; a path, which
// is not a Homebrew name, is not a package and the run goes on; an alias is
// skipped with a warning naming the formula, and does not abort the other
// types. `syver add package` with an alias still fails.
//
// REVERT-PROOF: removing the ErrInvalidPackageName branch from
// AppendSysResourceIfExists fails the path row with "invalid package name";
// removing the alias branch fails the alias row with the alias error.
func TestAutoAddOnBrew(t *testing.T) {
	// autoadd tries every name as every type, and on Windows the service
	// type stops the run for a name that is not a service, before the package
	// type's handling of a Homebrew name can be seen. Homebrew is macOS only,
	// and this test reads a fake Homebrew tree; it proves nothing about
	// Windows, where the package type has no backend.
	if runtime.GOOS == "windows" {
		t.Skip("on Windows the service type aborts autoadd for a non-service name first")
	}
	prev := outStoreFormat
	outStoreFormat = YAML
	logged := captureLog(t)
	t.Cleanup(func() { outStoreFormat = prev })
	root, canLink := fakeHomebrew(t, []string{"formula jq 1.8.2", "formula openssl@4 4.0.1", "alias openssl openssl@4/4.0.1"})
	sys := brewSystem(root)("")
	cfg := addCfg(t)
	syverConfig := *NewSyverConfig()
	spec := filepath.Join(t.TempDir(), "syver.yaml")

	found, err := autoAddResource(spec, syverConfig, "jq", cfg, sys)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Contains(t, syverConfig.Packages, "jq")

	present := filepath.Join(t.TempDir(), "present")
	require.NoError(t, os.WriteFile(present, []byte("x"), 0o600))
	found, err = autoAddResource(spec, syverConfig, present, cfg, sys)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Contains(t, syverConfig.Files, present)
	assert.NotContains(t, syverConfig.Packages, present)
	assert.NotContains(t, logged.String(), "invalid package name")

	if !canLink {
		t.Skip("cannot make a symbolic link here")
	}
	found, err = autoAddResource(spec, syverConfig, "openssl", cfg, sys)
	require.NoError(t, err)
	assert.False(t, found)
	assert.NotContains(t, syverConfig.Packages, "openssl")
	assert.Contains(t, logged.String(), `[WARN] autoadd: skipping "openssl": openssl is a Homebrew alias or former name of openssl@4; write openssl@4`)

	err = addResources(filepath.Join(t.TempDir(), "syver.yaml"), "Package", []string{"openssl"}, addCfg(t), brewSystem(root))
	var ae *system.BrewAliasError
	require.ErrorAs(t, err, &ae)
}
