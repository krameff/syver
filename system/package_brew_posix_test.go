//go:build !windows

package system

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/krameff/syver/util"
)

// T-B2, the permission rows: a rack Syver cannot read is an error, not "not
// installed", so installed: false cannot pass on it. POSIX only, because
// os.Chmod on Windows toggles only the read-only bit; skipped as root, who
// reads it anyway.
//
// REVERT-PROOF: treating a ReadDir error on the rack as "no kegs" makes the
// formula read as not installed with no error.
func TestBrewUnreadableRack(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a mode 000 directory")
	}
	b := newBrewTree(t, "/opt/homebrew")
	b.formula("locked", "1.0")
	rack := b.at(b.cellar + "/locked")
	if err := os.Chmod(rack, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(rack, 0o755) })

	sys := &System{}
	sys.UseHomebrewRoot(b.root, "arm64")
	ok, err := sys.NewPackage(context.Background(), "locked", sys, util.Config{}).Installed()
	if ok || err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("Installed() = %v, %v; want a permission error", ok, err)
	}

	// A Caskroom that cannot be listed is an error the same way.
	b.cask("lockedcask", "1.0", "20250101000000.000", ".rb")
	meta := b.at(b.prefix + "/Caskroom/lockedcask/.metadata")
	if err := os.Chmod(meta, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(meta, 0o755) })
	ok, err = sys.NewPackage(context.Background(), "lockedcask", sys, util.Config{}).Installed()
	if ok || err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("cask Installed() = %v, %v; want a permission error", ok, err)
	}
}
