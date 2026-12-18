package util

import (
	"bufio"
	"bytes"
	"crypto/fips140"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/krameff/syver/internal/doctest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// TestFIPS140StateFrom drives the mode and module rules with the inputs each
// kind of build and GODEBUG setting produces. Inputs measured on go1.27 for
// each GOFIPS140 value: fips140.Version() is "latest" for a plain build and
// for GOFIPS140=latest, "v1.0.0" for v1.0.0, "v1.26.0" for inprocess; the
// GOFIPS140 build setting is absent on a plain build.
//
// Revert-proofs, one mutation each:
//   - report fips140.Version() as Module whatever the build setting says: the
//     plain and latest rows fail (module=latest);
//   - check enabled before enforced: the "enabled and enforced" row fails
//     (mode=on);
//   - accept any GOFIPS140 value, not only one starting "v": the latest row
//     fails (module=latest);
//   - omit module-id from String(): the frozen-module rows fail.
func TestFIPS140StateFrom(t *testing.T) {
	fipsSetting := func(v string) []debug.BuildSetting {
		return []debug.BuildSetting{{Key: "-trimpath", Value: "true"}, {Key: "GOFIPS140", Value: v}}
	}
	plain := []debug.BuildSetting{{Key: "-trimpath", Value: "true"}, {Key: "CGO_ENABLED", Value: "0"}}

	for _, tc := range []struct {
		name              string
		enabled, enforced bool
		version           string
		settings          []debug.BuildSetting
		want              string
	}{
		{"plain build", false, false, "latest", plain, "mode=off module=none"},
		{"plain build, no build info", false, false, "latest", nil, "mode=off module=none"},
		{"plain build, GODEBUG=fips140=on", true, false, "latest", plain, "mode=on module=none"},
		// GODEBUG=fips140=debug sets the same two inputs as on.
		{"plain build, GODEBUG=fips140=debug", true, false, "latest", plain, "mode=on module=none"},
		{"plain build, enforced", false, true, "latest", plain, "mode=only module=none"},
		{"plain build, enabled and enforced", true, true, "latest", plain, "mode=only module=none"},
		{"GOFIPS140=v1.0.0", true, false, "v1.0.0", fipsSetting("v1.0.0-c2097c7c"), "mode=on module=v1.0.0 module-id=v1.0.0-c2097c7c"},
		{"GOFIPS140=v1.0.0, GODEBUG=fips140=off", false, false, "v1.0.0", fipsSetting("v1.0.0-c2097c7c"), "mode=off module=v1.0.0 module-id=v1.0.0-c2097c7c"},
		{"GOFIPS140=inprocess", true, false, "v1.26.0", fipsSetting("v1.26.0"), "mode=on module=v1.26.0 module-id=v1.26.0"},
		{"GOFIPS140=latest", true, false, "latest", fipsSetting("latest"), "mode=on module=none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := fips140StateFrom(tc.enabled, tc.enforced, tc.version, tc.settings)
			assert.Equal(t, tc.want, got.String())
		})
	}
}

// TestFIPS140StateJSON pins the JSON keys, which are hyphenated like syver's
// other JSON output, and that module-id is omitted when no module is linked.
// Revert-proof: drop omitempty from ModuleID; the "none" case gains
// "module-id":"".
func TestFIPS140StateJSON(t *testing.T) {
	b, err := json.Marshal(FIPS140State{Mode: "on", Module: "v1.26.0", ModuleID: "v1.26.0"})
	require.NoError(t, err)
	assert.JSONEq(t, `{"mode":"on","module":"v1.26.0","module-id":"v1.26.0"}`, string(b))

	b, err = json.Marshal(FIPS140State{Mode: "off", Module: "none"})
	require.NoError(t, err)
	assert.Equal(t, `{"mode":"off","module":"none"}`, string(b))
}

// TestFIPS140MatchesTheRunningProcess checks FIPS140() against the real
// crypto/fips140 calls, so it holds in the default pass and in each FIPS pass.
// Revert-proof: hard-code Mode "off" in FIPS140(); the GODEBUG=fips140=on and
// only passes fail.
func TestFIPS140MatchesTheRunningProcess(t *testing.T) {
	got := FIPS140()
	want := "off"
	switch {
	case fips140.Enforced():
		want = "only"
	case fips140.Enabled():
		want = "on"
	}
	assert.Equal(t, want, got.Mode)
	if got.Module == "none" {
		assert.Empty(t, got.ModuleID)
	} else {
		assert.Equal(t, fips140.Version(), got.Module)
	}
}

// fipsPlatformChildEnv makes TestFIPSModeOnThisPlatform's test binary report
// its FIPS 140-3 state instead of running the test.
const fipsPlatformChildEnv = "SYVER_TEST_FIPS_PLATFORM_CHILD"

// platformOS maps runtime.GOOS to the OS column of docs/platforms.md's
// fips-platforms-table.
var platformOS = map[string]string{"linux": "Linux", "darwin": "macOS", "windows": "Windows"}

// TestFIPSModeOnThisPlatform: docs/platforms.md's fips-platforms-table says,
// per OS, whether a -fips binary is published and whether GODEBUG=fips140=on
// turns FIPS 140-3 mode on. The test binary re-runs itself with that setting
// and the child's reported mode must match the row for the OS it runs on
// (make test runs it on Linux, macOS and Windows in CI). The published column
// must match the -fips targets in .goreleaser.yaml.
//
// REVERT-PROOF: changing this OS's row to "no" in the mode column fails the
// mode check; adding darwin_arm64 to the binaries-fips targets fails the
// published check.
func TestFIPSModeOnThisPlatform(t *testing.T) {
	if os.Getenv(fipsPlatformChildEnv) == "1" {
		fmt.Printf("FIPS140STATE %s\n", FIPS140())
		return
	}
	rows := doctest.TableRows(doctest.Block(t, "docs/platforms.md", "fips-platforms-table"))
	require.GreaterOrEqual(t, len(rows), 2, "the table has no rows")
	require.Len(t, rows[0], 3, "header %q: want OS, published, mode", rows[0])
	table := map[string][]string{}
	for _, r := range rows[1:] {
		require.Len(t, r, 3, "row %q", r)
		table[r[0]] = r
	}
	assert.Len(t, table, len(platformOS), "the table lists %v; want a row for each of %v", rows[1:], platformOS)

	// The published column against the -fips build's targets.
	root, err := doctest.RepoRoot()
	require.NoError(t, err)
	b, err := os.ReadFile(filepath.Join(root, ".goreleaser.yaml"))
	require.NoError(t, err)
	var cfg struct {
		Builds []struct {
			ID      string   `yaml:"id"`
			Targets []string `yaml:"targets"`
		} `yaml:"builds"`
	}
	require.NoError(t, yaml.Unmarshal(b, &cfg))
	published := map[string]bool{}
	for _, bld := range cfg.Builds {
		if bld.ID == "binaries-fips" {
			for _, tgt := range bld.Targets {
				goos, _, _ := strings.Cut(tgt, "_")
				published[goos] = true
			}
		}
	}
	for goos, name := range platformOS {
		if r, ok := table[name]; ok {
			assert.Equal(t, published[goos], strings.HasPrefix(r[1], "yes"),
				"%s: the table says %q for a published -fips binary; .goreleaser.yaml binaries-fips targets it: %v", name, r[1], published[goos])
		}
	}

	name, ok := platformOS[runtime.GOOS]
	if !ok {
		t.Skipf("the table covers %v; this is %s", platformOS, runtime.GOOS)
	}
	row, ok := table[name]
	require.True(t, ok, "no row for %s", name)

	child := exec.Command(os.Args[0], "-test.run=^TestFIPSModeOnThisPlatform$", "-test.count=1")
	child.Env = append(os.Environ(), fipsPlatformChildEnv+"=1", "GODEBUG=fips140=on")
	var stderr bytes.Buffer
	child.Stderr = &stderr
	out, err := child.Output()
	require.NoError(t, err, "child with GODEBUG=fips140=on: %s", stderr.String())
	var state string
	for sc := bufio.NewScanner(bytes.NewReader(out)); sc.Scan(); {
		if s, ok := strings.CutPrefix(sc.Text(), "FIPS140STATE "); ok {
			state = s
		}
	}
	require.NotEmpty(t, state, "the child printed no state:\n%s", out)
	modeOn := strings.HasPrefix(state, "mode=on ")
	assert.Equal(t, strings.HasPrefix(row[2], "yes"), modeOn,
		"%s: the table says %q for GODEBUG=fips140=on; a child with it reports %q", name, row[2], state)
}
