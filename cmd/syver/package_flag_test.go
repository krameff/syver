package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/krameff/syver/internal/doctest"
	"github.com/krameff/syver/system"
)

// T-B7, the CLI half: --package lists brew, and brew is a usage error on any
// OS but macOS, before anything runs. Any other value passes the flag, as an
// unknown one always has (it is ignored and the manager detected).
//
// REVERT-PROOF: removing the Validator from the package flag lets
// `--package brew` run on Linux; listing system.SupportedPackageManagers() in
// the usage again drops brew from it and from docs/cli.md's --help block.
func TestPackageFlag(t *testing.T) {
	var flag *cli.StringFlag
	for _, f := range newApp().Flags {
		if sf, ok := f.(*cli.StringFlag); ok && sf.Name == "package" {
			flag = sf
		}
	}
	if flag == nil {
		t.Fatal("no --package flag")
	}
	const usage = "Package type to use [apk, brew, dpkg, pacman, rpm]"
	if flag.Usage != usage {
		t.Errorf("--package usage = %q, want %q", flag.Usage, usage)
	}

	for _, tt := range []struct {
		goos, value string
		want        error
	}{
		{"linux", "brew", system.ErrBrewNotMacOS},
		{"windows", "brew", system.ErrBrewNotMacOS},
		{"darwin", "brew", nil},
		{"linux", "rpm", nil},
		{"darwin", "rpm", nil},
		{"linux", "not-a-manager", nil},
	} {
		if err := packageFlagValidator(tt.goos)(tt.value); !errors.Is(err, tt.want) {
			t.Errorf("%s --package %s: %v, want %v", tt.goos, tt.value, err, tt.want)
		}
	}

	// Through the real flag set, on this OS.
	ran := false
	cmd := &cli.Command{
		Name:   "syver",
		Flags:  newApp().Flags,
		Action: func(context.Context, *cli.Command) error { ran = true; return nil },
	}
	err := cmd.Run(context.Background(), []string{"syver", "--package", "brew"})
	if runtime.GOOS == "darwin" {
		if err != nil || !ran {
			t.Errorf("--package brew on macOS: %v, ran %v", err, ran)
		}
	} else if err == nil || ran || !strings.Contains(err.Error(), "brew is supported on macOS only") {
		t.Errorf("--package brew on %s: %v, ran %v; want the usage error and no run", runtime.GOOS, err, ran)
	}

	// docs/cli.md's --help block shows the same usage.
	root, err := doctest.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "docs", "cli.md"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--package string") {
			found = true
			if !strings.HasSuffix(strings.TrimSpace(line), usage) {
				t.Errorf("docs/cli.md: %q does not end with %q", strings.TrimSpace(line), usage)
			}
		}
	}
	if !found {
		t.Error("docs/cli.md has no --package line in its --help block")
	}
}
