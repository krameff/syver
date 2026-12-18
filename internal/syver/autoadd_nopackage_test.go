package syver

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// noPackageManagerSystem is this host with no package manager detected: the
// real backends for every type except package, which is NullPackage.
func noPackageManagerSystem(packageManager string) *system.System {
	sys := system.New(packageManager)
	sys.NewPackage = system.NewNullPackage
	return sys
}

// On a host with no package manager, `syver autoadd` skips the package type
// silently and goes on to the others, so a file path is still added, no
// package entry is written and nothing about packages is logged. (Other
// types may log their own skips: on macOS some report "not implemented
// yet".) Before, the package lookup's error aborted the run, which is how
// macOS autoadd broke when it stopped defaulting to rpm.
//
// REVERT-PROOF: removing the ErrNullPackage branch from
// AppendSysResourceIfExists fails this with "could not detect Package type";
// swallowing ErrNullPackage in NewPackage instead fails it on the logged
// "[WARN] autoadd: skipping ...: could not detect Package type" line.
func TestAutoAddSkipsPackageWithoutAPackageManager(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("on Windows a path-shaped name fails a later autoadd lookup with its own error")
	}
	prev := outStoreFormat
	outStoreFormat = YAML
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { outStoreFormat = prev; log.SetOutput(os.Stderr) })

	present := filepath.Join(t.TempDir(), "present")
	require.NoError(t, os.WriteFile(present, []byte("x"), 0o600))
	cfg, err := util.NewConfig()
	require.NoError(t, err)
	syverConfig := *NewSyverConfig()

	found, err := autoAddResource(filepath.Join(t.TempDir(), "syver.yaml"), syverConfig, present, cfg, noPackageManagerSystem(""))
	require.NoError(t, err)
	assert.True(t, found)
	assert.Contains(t, syverConfig.Files, present)
	assert.Empty(t, syverConfig.Packages)
	assert.NotContains(t, logged.String(), system.ErrNullPackage.Error())
}

// `syver add package` on the same host still fails with the error: it asked
// about a package, so "cannot tell" must not become "not installed". Nothing
// is written.
func TestAddPackageWithoutAPackageManagerFails(t *testing.T) {
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
	spec := filepath.Join(t.TempDir(), "syver.yaml")

	err := addResources(spec, "Package", []string{"telnetd"}, addCfg(t), noPackageManagerSystem)
	require.ErrorIs(t, err, system.ErrNullPackage)
	assert.NoFileExists(t, spec)
}
