package syver

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// The payloads from the audit and the spec: a symlink target that prints,
// and the command-output line that split a spec into two YAML documents.
const (
	payloadF1 = `{{ printf "%s" "TEMPLATE-RAN" }}`
	payloadF2 = `{{ printf "x%c%c--- |%c  " 39 10 10 }}`
)

// escapeSeeds are resource package T-R1's rows: strings a host can hand
// `syver add`. The last is not valid UTF-8.
var escapeSeeds = []string{
	"no braces", "{{", "}}", "{{{", "{{{{", "{{`{{`}}", "`{{`", "{{-x -}}",
	"{{/* c */}}", "\t{{\"'", "a\r\n{{b\n", "a {{", `\{{`, payloadF1, payloadF2,
	"\xff{{x",
}

var storeFormats = map[string]int{"yaml": YAML, "json": JSON}

// jsonRoundTrip is what encoding/json makes of s: invalid UTF-8 becomes
// U+FFFD, as it always has in a JSON spec.
func jsonRoundTrip(t testing.TB, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	require.NoError(t, err)
	var out string
	require.NoError(t, json.Unmarshal(b, &out))
	return out
}

// roundTripWant is what a value s recorded by add must decode to after the
// spec is rendered: s itself, except that JSON cannot hold invalid UTF-8.
func roundTripWant(t testing.TB, s string, format int) string {
	if format == JSON && !utf8.ValidString(s) {
		return jsonRoundTrip(t, s)
	}
	return s
}

// installValidateFilter sets the template filter validate installs, and
// restores the package state afterwards.
func installValidateFilter(t testing.TB) {
	t.Helper()
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
	f, err := NewTemplateFilter(nil, "", nil)
	require.NoError(t, err)
	currentTemplateFilter = f
}

// recordedCommand is a Command as add records one whose name, stdout and
// stderr are s.
func recordedCommand(s string) *resource.Command {
	c := &resource.Command{ExitStatus: 0, Stdout: []string{s}, Stderr: []string{s}}
	c.SetID(s)
	return c
}

// TestAddEscapeRoundTrip is T-A1: a value add records, in the key or a
// field, written as YAML or JSON and loaded as validate loads it, comes back
// exactly as the host gave it, invalid UTF-8 included (in JSON, as
// encoding/json has always turned it), and no template runs.
//
// REVERT-PROOF: removing the escapeAddedResource call from UpsertLive fails
// the load of every "{{" row ("function \"printf\" ..." output or a template
// error); escaping invalid UTF-8 for YAML fails the "\xff{{x" yaml row
// (the token comes back inside the !!binary value).
func TestAddEscapeRoundTrip(t *testing.T) {
	for name, format := range storeFormats {
		for _, s := range escapeSeeds {
			t.Run(name+"/"+s, func(t *testing.T) {
				installValidateFilter(t)
				outStoreFormat = format
				spec := filepath.Join(t.TempDir(), "spec."+name)

				cfg := *NewSyverConfig()
				require.NoError(t, resource.UpsertLive(&cfg.Commands, recordedCommand(s), addEncoding()))
				f := &resource.File{Exists: true, LinkedTo: s, Owner: s}
				f.SetID(s)
				require.NoError(t, resource.UpsertLive(&cfg.Files, f, addEncoding()))
				require.NoError(t, WriteJSON(spec, cfg))

				got, err := ReadJSON(spec)
				require.NoError(t, err)
				want := roundTripWant(t, s, format)
				require.Contains(t, got.Commands, want)
				assert.Equal(t, []any{want}, got.Commands[want].Stdout)
				assert.Equal(t, []any{want}, got.Commands[want].Stderr)
				require.Contains(t, got.Files, want)
				assert.Equal(t, want, got.Files[want].LinkedTo)
				assert.Equal(t, want, got.Files[want].Owner)
			})
		}
	}
}

// addCfg is the config `syver add` builds, quiet.
func addCfg(t *testing.T) *util.Config {
	t.Helper()
	c, err := util.NewConfig()
	require.NoError(t, err)
	c.Timeout = 10 * time.Second
	return c
}

// addAsCLI runs addResources as the add subcommand does, with the real host.
// The template filter is cleared: an add process never renders.
func addAsCLI(t *testing.T, spec, resourceName string, keys []string) {
	t.Helper()
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
	currentTemplateFilter = nil
	require.NoError(t, addResources(spec, resourceName, keys, addCfg(t), system.New))
}

// renderedSpec renders spec as `syver render` does and decodes the output.
func renderedSpec(t *testing.T, spec string) SyverConfig {
	t.Helper()
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
	c, err := util.NewConfig(util.WithSpecFile(spec))
	require.NoError(t, err)
	out, err := RenderJSON(t.Context(), c)
	require.NoError(t, err)
	got := NewSyverConfig()
	require.NoError(t, unmarshalYAML([]byte(out), got))
	return *got
}

// TestAddSymlinkCarrier is T-A2: a symlink whose target is a template, added
// with `syver add file` and `syver autoadd`, renders as the literal target.
//
// REVERT-PROOF: removing the escapeAddedResource call from UpsertLive makes
// the add subtest render "TEMPLATE-RAN"; removing it from
// AppendSysResourceIfExists does the same to the autoadd subtest.
func TestAddSymlinkCarrier(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating a symlink needs a privilege on Windows")
	}
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(payloadF1, link))

	t.Run("add", func(t *testing.T) {
		spec := filepath.Join(t.TempDir(), "syver.yaml")
		addAsCLI(t, spec, "File", []string{link})
		got := renderedSpec(t, spec)
		require.Contains(t, got.Files, link)
		assert.Equal(t, payloadF1, got.Files[link].LinkedTo)
	})
	t.Run("autoadd", func(t *testing.T) {
		spec := filepath.Join(t.TempDir(), "syver.yaml")
		prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
		t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
		currentTemplateFilter = nil
		require.NoError(t, AutoAddResources(spec, []string{link}, addCfg(t)))
		got := renderedSpec(t, spec)
		require.Contains(t, got.Files, link)
		assert.Equal(t, payloadF1, got.Files[link].LinkedTo)
	})
}

// catCommand is a command that prints the file at path.
func catCommand(path string) string {
	if runtime.GOOS == "windows" {
		return `type "` + path + `"`
	}
	return "cat '" + path + "'"
}

// jsonRun is the part of validate's json output these tests read.
type jsonRun struct {
	Results []struct {
		ResourceID    string `json:"resource-id"`
		Property      string `json:"property"`
		Successful    bool   `json:"successful"`
		MatcherResult struct {
			Expected any `json:"expected"`
		} `json:"matcher-result"`
	} `json:"results"`
	Summary struct {
		TestCount   int `json:"test-count"`
		FailedCount int `json:"failed-count"`
	} `json:"summary"`
}

// validateJSON validates spec with json output and returns it decoded.
func validateJSON(t *testing.T, spec string) (jsonRun, int) {
	t.Helper()
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
	var out bytes.Buffer
	c, err := util.NewConfig(util.WithSpecFile(spec), util.WithOutputFormat("json"), util.WithNoColor())
	require.NoError(t, err)
	c.OutputWriter = &out
	code, err := Validate(t.Context(), c)
	require.NoError(t, err)
	var run jsonRun
	require.NoError(t, json.Unmarshal(out.Bytes(), &run), out.String())
	return run, code
}

// TestAddCommandCarrier is T-A3: a line of command output that is a
// template is recorded and checked as the literal line.
//
// REVERT-PROOF: removing the escapeAddedResource call from UpsertLive makes
// validate fail to load the spec (the payload splits it into two YAML
// documents): validateJSON's require.NoError fails.
func TestAddCommandCarrier(t *testing.T) {
	dir := t.TempDir()
	payload := filepath.Join(dir, "payload.txt")
	require.NoError(t, os.WriteFile(payload, []byte(payloadF2+"\n"), 0o644))
	spec := filepath.Join(dir, "syver.yaml")
	cmd := catCommand(payload)
	addAsCLI(t, spec, "Command", []string{cmd})

	run, code := validateJSON(t, spec)
	assert.Equal(t, 0, code)
	found := false
	for _, r := range run.Results {
		if r.ResourceID == cmd && r.Property == "stdout" {
			found = true
			assert.True(t, r.Successful)
			assert.Equal(t, []any{payloadF2}, r.MatcherResult.Expected)
		}
	}
	assert.True(t, found, "no stdout result for %q: %+v", cmd, run)
}

// TestAddFalsePassRegression is T-A4, the measured whole-run false PASS: a
// recorded command-output line that, run as a template, ended the YAML
// document and dropped every later check. With the fix the run checks
// exactly as many things as a control built from harmless output, and the
// later check that should fail does.
//
// REVERT-PROOF, both halves: removing the escapeAddedResource call from
// UpsertLive makes the load fail on the document guard (validateJSON's
// require.NoError); removing it and the checkSingleDocument call from
// readJSONData makes the attack run report fewer tests and no failure.
func TestAddFalsePassRegression(t *testing.T) {
	run := func(t *testing.T, payloadLine string) (jsonRun, int, string) {
		t.Helper()
		dir := t.TempDir()
		payload := filepath.Join(dir, "payload.txt")
		state := filepath.Join(dir, "state.txt")
		require.NoError(t, os.WriteFile(payload, []byte(payloadLine+"\n"), 0o644))
		require.NoError(t, os.WriteFile(state, []byte("before\n"), 0o644))
		spec := filepath.Join(dir, "syver.yaml")
		addAsCLI(t, spec, "Command", []string{catCommand(payload), catCommand(state)})
		require.NoError(t, os.WriteFile(state, []byte("after\n"), 0o644))
		r, code := validateJSON(t, spec)
		return r, code, catCommand(state)
	}
	control, controlCode, _ := run(t, "x")
	attack, attackCode, stateCmd := run(t, payloadF2)

	require.Equal(t, 1, control.Summary.FailedCount, "the control must fail on the changed state")
	require.Equal(t, 1, controlCode)
	assert.Equal(t, control.Summary.TestCount, attack.Summary.TestCount, "checks were dropped")
	assert.Equal(t, 1, attack.Summary.FailedCount)
	assert.Equal(t, 1, attackCode)
	for _, r := range attack.Results {
		if !r.Successful {
			assert.Equal(t, stateCmd, r.ResourceID)
			assert.Equal(t, "stdout", r.Property)
		}
	}
}

// TestAddPkgBaselineEscapeThroughFile is T-A5: package names and versions
// with "{{" in them, added and re-added over the written file, render back
// as the names the host gave.
//
// REVERT-PROOF: dropping the esc calls from PkgBaseline.readd writes the
// re-added names raw, and the render runs `printf`: the names come back
// as "xy".
func TestAddPkgBaselineEscapeThroughFile(t *testing.T) {
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
	currentTemplateFilter = nil
	const braced = `x{{ printf "y" }}`
	pkgs := map[string][]string{braced: {"1{{a"}, "bash": {"5"}}
	spec := filepath.Join(t.TempDir(), "syver.yaml")
	c := addConfig(t, util.Config{PkgBaselineVersions: "exact"})
	n := 0
	for range 2 {
		var err error
		captureStdoutStderr(t, func() {
			err = addResources(spec, "PkgBaseline", nil, c, fakeHost(pkgs, &n))
		})
		require.NoError(t, err)
		c = addConfig(t, util.Config{})
	}
	require.Equal(t, 2, n)
	assert.Contains(t, readSpec(t, spec), "x{{`{{`}} printf")

	got := renderedSpec(t, spec)
	b := got.PkgBaselines["rpm"]
	require.NotNil(t, b)
	assert.Equal(t, map[string]any{"consist-of": []any{"bash", braced}}, b.Installed)
	assert.Equal(t, map[string][]string{"bash": {"5"}, braced: {"1{{a"}}, b.Versions)
}

// namedGroup is a host group whose name is name.
type namedGroup struct{ name string }

func (g namedGroup) Groupname() string   { return g.name }
func (namedGroup) Exists() (bool, error) { return true, nil }
func (namedGroup) GID() (int, error)     { return 7, nil }

// TestAutoAddGenericPassesEncoding: autoadd's reflective path
// (appendIfExistsGeneric, used for group, package, service and user) hands
// the spec's encoding through to AppendSysResourceIfExists. Only a string
// that is not valid UTF-8 shows the difference: it is escaped for a JSON spec
// and left alone for YAML, which writes it as !!binary.
//
// REVERT-PROOF: passing reflect.ValueOf(resource.AddYAML) instead of
// reflect.ValueOf(enc) in appendIfExistsGeneric leaves the JSON key raw.
func TestAutoAddGenericPassesEncoding(t *testing.T) {
	const name = "\xff{{x"
	sys := &system.System{NewGroup: func(context.Context, string, *system.System, util.Config) system.Group {
		return namedGroup{name: name}
	}}
	for _, tc := range []struct {
		enc  resource.AddEncoding
		want string
	}{
		{resource.AddJSON, "\xff{{`{{`}}x"},
		{resource.AddYAML, name},
	} {
		cfg := *NewSyverConfig()
		res, ok, err := appendIfExistsGeneric(configAccessors["group"].Field(&cfg), "x", sys, tc.enc)
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, tc.want, res.ID(), "encoding %d", tc.enc)
		require.Len(t, cfg.Groups, 1)
		assert.Contains(t, cfg.Groups, tc.want, "encoding %d", tc.enc)
	}
}
