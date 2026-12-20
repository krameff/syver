//go:build darwin

package syver

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/internal/doctest"
	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// macosRun is the part of validate's json output TestDocMacOSExamples reads.
type macosRun struct {
	Results []struct {
		ResourceID string  `json:"resource-id"`
		Property   string  `json:"property"`
		Result     int     `json:"result"`
		Err        *string `json:"err"`
	} `json:"results"`
}

// validateDocBlock validates a docs/macos.md example in-process and returns
// its results and exit code.
func validateDocBlock(t *testing.T, name string) (macosRun, int) {
	t.Helper()
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
	spec := writeDocSpec(t, doctest.Block(t, "docs/macos.md", name))
	var out bytes.Buffer
	c, err := util.NewConfig(util.WithSpecFile(spec), util.WithOutputFormat("json"), util.WithNoColor())
	require.NoError(t, err)
	c.OutputWriter = &out
	code, err := Validate(t.Context(), c)
	require.NoError(t, err)
	var run macosRun
	require.NoError(t, json.Unmarshal(out.Bytes(), &run), out.String())
	require.NotEmpty(t, run.Results, name)
	return run, code
}

// TestDocMacOSExamples (T-22): every example on docs/macos.md behaves as the
// page says, on the Mac running the test.
//
// REVERT-PROOF: break any one documented line (a shell, a group, an error
// text) and the matching subtest fails.
func TestDocMacOSExamples(t *testing.T) {
	quietLogs(t)

	for _, name := range []string{"macos-user", "macos-process", "macos-command-checks"} {
		t.Run(name, func(t *testing.T) {
			run, code := validateDocBlock(t, name)
			for _, r := range run.Results {
				assert.Equal(t, 0, r.Result, "%s %s: err %v", r.ResourceID, r.Property, r.Err)
			}
			assert.Equal(t, 0, code)
		})
	}

	t.Run("macos-not-yet", func(t *testing.T) {
		run, code := validateDocBlock(t, "macos-not-yet")
		assert.Equal(t, 1, code)
		got := map[string]bool{}
		for _, r := range run.Results {
			if r.Property == "exists" {
				assert.Equal(t, 0, r.Result, "%s exists", r.ResourceID)
				continue
			}
			if assert.NotNil(t, r.Err, "%s %s failed without an error", r.ResourceID, r.Property) {
				assert.Equal(t, 1, r.Result, "%s %s", r.ResourceID, r.Property)
				got[*r.Err] = true
			}
		}
		want := strings.Split(doctest.Block(t, "docs/macos.md", "macos-not-yet-errors"), "\n")
		assert.Len(t, got, len(want), "distinct errors %v", got)
		for _, line := range want {
			assert.True(t, got[line], "documented error %q is not one the example produced: %v", line, got)
		}
	})

	// The page shows what a reader sees running `syver autoadd launchd` in a
	// directory with no spec file. The CLI then passes "./syver.yaml"
	// (cmd/syver), announces each resource and logs at INFO; this runs the same
	// call with stdout and stderr captured into one stream, in order, and
	// compares it with the block after taking off the log timestamps.
	t.Run("macos-autoadd-launchd", func(t *testing.T) {
		prevFormat := outStoreFormat
		t.Cleanup(func() { outStoreFormat = prevFormat })
		// Read the block first: doctest finds the docs from the working
		// directory, which the run below moves.
		want := doctest.Block(t, "docs/macos.md", "macos-autoadd-launchd")
		t.Chdir(t.TempDir())
		cfg := addCfg(t)
		cfg.AnnounceToCLI = true // the CLI's settings: announce each resource,
		cfg.LogLevel = "INFO"    // and log at INFO (the library default is ERROR)

		r, w, err := os.Pipe()
		require.NoError(t, err)
		stdout, stderr := os.Stdout, os.Stderr
		os.Stdout, os.Stderr = w, w
		got := make(chan []byte, 1)
		go func() { b, _ := io.ReadAll(r); got <- b }()
		err = autoAddResources("./syver.yaml", []string{"launchd"}, cfg, system.New)
		os.Stdout, os.Stderr = stdout, stderr
		log.SetOutput(&bytes.Buffer{})
		require.NoError(t, w.Close())
		out := <-got
		require.NoError(t, err, string(out))

		stamp := regexp.MustCompile(`(?m)^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ `)
		text := strings.TrimRight(stamp.ReplaceAllString(string(out), ""), "\n")
		assert.Equal(t, want, text)
		assert.FileExists(t, "syver.yaml")
	})

	t.Run("macos-add-port", func(t *testing.T) {
		prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
		t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
		spec := filepath.Join(t.TempDir(), "syver.yaml")
		err := addResources(spec, "Port", []string{"tcp:22"}, addCfg(t), system.New)
		require.Error(t, err)
		assert.Equal(t, doctest.Block(t, "docs/macos.md", "macos-add-port"), err.Error())
		assert.NoFileExists(t, spec)
	})
}
