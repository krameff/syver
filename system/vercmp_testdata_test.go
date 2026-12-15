package system

import (
	"embed"
	"io/fs"
	"strings"
	"testing"
)

// vercmpTestdata holds the captured oracle and verdict tables. They are
// compiled into the test binary rather than read from disk, because
// release/system-vercmp.test runs inside distro containers from a directory
// that is not this package's.
//
//go:embed testdata/vercmp/*.tsv
var vercmpTestdata embed.FS

// readVercmpTestdata returns one table from vercmpTestdata, with line endings
// normalised.
func readVercmpTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(vercmpTestdata, "testdata/vercmp/"+name)
	if err != nil {
		t.Fatalf("embedded %s: %v", name, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// The tables are read from the binary, not the working directory: this runs
// from an empty directory, as the test binary does in the integration images.
//
// REVERT-PROOF: reading the tables with os.ReadFile on a path relative to the
// working directory fails every table here ("no such file or directory").
func TestVercmpTestdataIndependentOfCwd(t *testing.T) {
	t.Chdir(t.TempDir())
	var names []string
	for _, m := range SupportedPackageManagers() {
		names = append(names, m+".tsv")
	}
	names = append(names, "dpkg-valid.tsv", "apk-valid.tsv")
	for _, name := range names {
		rows := 0
		for _, line := range strings.Split(readVercmpTestdata(t, name), "\n") {
			if line != "" && !strings.HasPrefix(line, "#") {
				rows++
			}
		}
		if rows == 0 {
			t.Errorf("%s: no rows", name)
		}
	}
}
