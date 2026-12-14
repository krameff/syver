package syver

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

const (
	secondDocText = "a second YAML document starts here"
	afterDocText  = "the text after the first YAML document is not valid YAML"
)

// twoDocSpec is a real spec whose second document would be dropped: the
// file check in it passes, so only the guard can make the run fail.
func twoDocSpec(dir string) string {
	return "file:\n  " + filepath.ToSlash(dir) + ":\n    exists: true\n---\nfile:\n  /no/such/path:\n    exists: true\n"
}

// TestCheckSingleDocument is T-G1, decision 4's compatibility table row for
// row. Accepted rows load through readJSONData exactly what a plain decode
// of the first document loads; refused rows name the file and the line
// (as go.yaml.in/yaml/v3 reports it), or carry the decode error.
//
// REVERT-PROOF: making checkSingleDocument return nil fails every refused
// row; dropping the nullDocument check fails the trailing "---", "--- ~" and
// "---" + comment rows.
func TestCheckSingleDocument(t *testing.T) {
	const path = "spec.yaml"
	for _, tc := range []struct {
		name, in string
		line     int    // refused at this line; 0 = accepted
		decode   string // refused with the decode-error message holding this
	}{
		{name: "one document", in: "a: 1\n"},
		{name: "leading marker", in: "---\na: 1\n"},
		{name: "trailing marker", in: "a: 1\n---\n"},
		{name: "document end", in: "a: 1\n...\n"},
		{name: "marker then comment", in: "a: 1\n---\n# comment\n"},
		{name: "document end then comment", in: "a: 1\n...\n# comment\n"},
		{name: "trailing null document", in: "a: 1\n--- ~\n"},
		{name: "marker inside a block scalar", in: "a: |\n  x\n  ---\n  y\n"},
		{name: "indented marker", in: "a:\n  ---\n"},
		{name: "empty file", in: ""},
		{name: "comments only", in: "# nothing\n# here\n"},
		{name: "second document", in: "a: 1\n---\nb: 2\n", line: 3},
		{name: "CRLF second document", in: "a: 1\r\n---\r\nb: 2\r\n", line: 3},
		{name: "empty first document", in: "---\n---\na: 1\n", line: 3},
		{name: "document end then marker", in: "a: 1\n...\n---\nb: 2\n", line: 4},
		{name: "block scalar document", in: "a: 1\n--- |\n  x\n", line: 2},
		{name: "empty map document", in: "a: 1\n--- {}\n", line: 2},
		{name: "empty list document", in: "a: 1\n--- []\n", line: 2},
		{name: "empty string document", in: "a: 1\n--- \"\"\n", line: 2},
		{name: "BOM-only document", in: "a: 1\n---\n\ufeff\n", line: 3},
		{name: "alias document", in: "a: 1\n---\n*x\n", decode: "unknown anchor"},
		{name: "document end then content", in: "a: 1\n...\nb: 2\n", decode: "did not find expected <document start>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkSingleDocument([]byte(tc.in), path, false)
			switch {
			case tc.line > 0:
				require.Error(t, err)
				assert.Contains(t, err.Error(), fmt.Sprintf("%s:%d: %s", path, tc.line, secondDocText))
				assert.NotContains(t, err.Error(), renderedLinesHint)
			case tc.decode != "":
				require.Error(t, err)
				assert.Contains(t, err.Error(), path+": "+afterDocText)
				assert.Contains(t, err.Error(), tc.decode)
				assert.NotContains(t, err.Error(), "---", "the message must not tell the user to remove a marker the file may not have")
			default:
				require.NoError(t, err)
			}

			// Through the real load: an accepted row decodes exactly as the
			// first document always did; a refused row returns the guard's
			// error and nothing else.
			resetStoreState(t)
			outStoreFormat = YAML
			currentTemplateFilter = nil // the raw file: an earlier test may have left one set
			want := NewSyverConfig()
			require.NoError(t, unmarshalYAML([]byte(tc.in), want))
			want.SyverfileAlias = nil
			got, _, loadErr := readJSONData([]byte(tc.in), false, path, "")
			if err != nil {
				assert.Equal(t, err, loadErr)
				return
			}
			require.NoError(t, loadErr)
			assert.Equal(t, *want, got)
		})
	}

	t.Run("rendered hint", func(t *testing.T) {
		err := checkSingleDocument([]byte("a: 1\n---\nb: 2\n"), path, true)
		require.Error(t, err)
		assert.True(t, strings.HasSuffix(err.Error(), renderedLinesHint), err.Error())
		err = checkSingleDocument([]byte("a: 1\n...\nb: 2\n"), path, true)
		require.Error(t, err)
		assert.True(t, strings.HasSuffix(err.Error(), renderedLinesHint), err.Error())
	})
}

// resetStoreState restores the package-level load state a test changes.
func resetStoreState(t *testing.T) {
	t.Helper()
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
}

// guardConfig is a validate config with json output to a discarded writer.
func guardConfig(t *testing.T, opts ...util.ConfigOption) *util.Config {
	t.Helper()
	c, err := util.NewConfig(append([]util.ConfigOption{util.WithOutputFormat("json"), util.WithNoColor()}, opts...)...)
	require.NoError(t, err)
	c.OutputWriter = io.Discard
	return c
}

// TestGuardRenderedPayload is T-G2: template output that opens a second
// document (the F2 shape) is refused on validate, and the message says the
// line counts the rendered text.
//
// REVERT-PROOF: removing the checkSingleDocument call from readJSONData
// makes validate pass with one check (the stdout check of "echo a"): the
// require.Error fails.
func TestGuardRenderedPayload(t *testing.T) {
	spec := writeSpecIn(t, t.TempDir(), "syver.yaml",
		"command:\n"+
			"  echo a:\n"+
			"    exit-status: 0\n"+
			"    stdout:\n"+
			"    - '"+`{{ printf "x%c%c--- |%c  " 39 10 10 }}`+"'\n"+
			"  zzz-false:\n"+
			"    exec: \"false\"\n"+
			"    exit-status: 0\n")
	code, err := Validate(t.Context(), guardConfig(t, util.WithSpecFile(spec)))
	require.Error(t, err)
	assert.Equal(t, 78, code)
	assert.Contains(t, err.Error(), spec+":6: "+secondDocText)
	assert.True(t, strings.HasSuffix(err.Error(), renderedLinesHint), err.Error())
}

// TestGuardInclude is T-G3: a gossfile: include holding two documents is
// refused, and the guard's own message names the include, not the parent.
//
// REVERT-PROOF: passing "" instead of path to checkSingleDocument in
// readJSONData makes the message say "spec:5:" and fails the include-path
// assertion.
func TestGuardInclude(t *testing.T) {
	dir := t.TempDir()
	incl := writeSpecIn(t, dir, "include.yaml", twoDocSpec(dir))
	parent := writeSpecIn(t, dir, "syver.yaml", "gossfile:\n  include.yaml: {}\n")
	code, err := Validate(t.Context(), guardConfig(t, util.WithSpecFile(parent)))
	require.Error(t, err)
	assert.Equal(t, 78, code)
	assert.Contains(t, err.Error(), "could not read json data in "+incl+": "+incl+":5: "+secondDocText)
	assert.NotContains(t, err.Error(), parent+":")
}

// TestGuardStdin is T-G4: -g - with two documents is refused, labelled STDIN.
func TestGuardStdin(t *testing.T) {
	resetStdinOnce(t)
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stdin = r
	go func() {
		_, _ = w.Write([]byte(twoDocSpec(t.TempDir())))
		_ = w.Close()
	}()
	code, err := Validate(t.Context(), guardConfig(t, util.WithSpecFile("-")))
	require.Error(t, err)
	assert.Equal(t, 78, code)
	assert.Contains(t, err.Error(), "STDIN:5: "+secondDocText)
}

// TestGuardAddKeepsFile is T-G5: add on a two-document spec returns the
// error and leaves the file byte for byte as it was. Before, it wrote back
// the first document only.
//
// REVERT-PROOF: removing the checkSingleDocument call from readJSONData
// makes addResources succeed and rewrite the file without its second
// document.
func TestGuardAddKeepsFile(t *testing.T) {
	resetStoreState(t)
	t.Cleanup(func() { outStoreFormat = UNSET })
	currentTemplateFilter = nil // as in a `syver add` process: add never renders
	dir := t.TempDir()
	content := twoDocSpec(dir)
	spec := writeSpecIn(t, dir, "syver.yaml", content)
	c := addConfig(t, util.Config{})
	n := 0
	var err error
	captureStdoutStderr(t, func() {
		err = addResources(spec, "PkgBaseline", nil, c, fakeHost(hostPkgs, &n))
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), spec+":5: "+secondDocText)
	assert.NotContains(t, err.Error(), renderedLinesHint, "add reads the file raw")
	assert.Equal(t, content, readSpec(t, spec))
	assert.Zero(t, n, "the host was enumerated for a spec that cannot be read")
}

// TestGuardServeAndDiscover is T-G6: serve refuses to start on a
// two-document spec, before it listens, and a --discover file with two
// documents is refused.
func TestGuardServeAndDiscover(t *testing.T) {
	t.Run("serve", func(t *testing.T) {
		dir := t.TempDir()
		spec := writeSpecIn(t, dir, "syver.yaml", twoDocSpec(dir))
		c := guardConfig(t, util.WithSpecFile(spec))
		c.ListenAddress = "127.0.0.1:0"
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		err := Serve(ctx, c)
		require.Error(t, err)
		assert.Contains(t, err.Error(), spec+":5: "+secondDocText)
	})
	t.Run("discover", func(t *testing.T) {
		dir := t.TempDir()
		spec := writeSpecIn(t, dir, "syver.yaml", "file:\n  "+filepath.ToSlash(dir)+":\n    exists: true\n")
		disc := writeSpecIn(t, dir, "discover.yaml",
			"discovery:\n  file:\n    "+filepath.ToSlash(dir)+":\n      exists: true\n      register: d\n---\nfile:\n  /x:\n    exists: true\n")
		code, err := Validate(t.Context(), guardConfig(t, util.WithSpecFile(spec), util.WithDiscoverFile(disc)))
		require.Error(t, err)
		assert.Equal(t, 78, code)
		assert.Contains(t, err.Error(), "discover gossfile: "+disc+":7: "+secondDocText)
	})
}

// TestGuardJSONUntouched is T-G8: a JSON spec with trailing data keeps the
// error encoding/json has always given.
func TestGuardJSONUntouched(t *testing.T) {
	dir := t.TempDir()
	spec := writeSpecIn(t, dir, "syver.json", `{"file": {}} {"file": {}}`)
	code, err := Validate(t.Context(), guardConfig(t, util.WithSpecFile(spec)))
	require.Error(t, err)
	assert.Equal(t, 78, code)
	assert.Contains(t, err.Error(), "invalid character '{' after top-level value")
	assert.NotContains(t, err.Error(), "YAML document")
}

// TestGuardAddRawTemplatedSpec is T-G9: add reads a templated spec raw, and
// one whose raw text is not YAML keeps the decode error it always gave,
// rather than a misleading message about documents; the file is unchanged.
//
// REVERT-PROOF: moving the checkSingleDocument call before unmarshal in
// readJSONData changes the error to the guard's and fails the equality.
func TestGuardAddRawTemplatedSpec(t *testing.T) {
	resetStoreState(t)
	t.Cleanup(func() { outStoreFormat = UNSET })
	currentTemplateFilter = nil // as in a `syver add` process: add never renders
	content := "---\n" +
		"{{ if eq .Vars.firewall \"firewalld\" }}\n" +
		"command:\n" +
		"  firewall-cmd --state:\n" +
		"    exit-status: 0\n" +
		"{{ end }}\n"
	spec := writeSpecIn(t, t.TempDir(), "syver.yaml", content)

	today := unmarshalYAML([]byte(content), NewSyverConfig())
	require.Error(t, today, "the fixture must not parse raw, or it tests nothing")

	c := addConfig(t, util.Config{})
	var err error
	captureStdoutStderr(t, func() {
		err = addResources(spec, "Command", []string{"true"}, c, func(string) *system.System {
			t.Fatal("the host was used for a spec that cannot be read")
			return nil
		})
	})
	require.Error(t, err)
	assert.Equal(t, today.Error(), err.Error())
	assert.NotContains(t, err.Error(), "YAML document")
	assert.Equal(t, content, readSpec(t, spec))
}

// TestGuardStopsInlineDiscovery: the guard runs on validate's peek pass too,
// so the inline discovery: checks of a spec holding a second document do not
// run before the spec is refused. The discovery check writes a marker file;
// the control, the same spec without the second document, proves it does.
//
// REVERT-PROOF: skipping the guard on the peek pass
// (`if format == YAML && !quietDecode {` in readJSONData) lets the discovery
// command run before the real load refuses the spec: the marker exists.
func TestGuardStopsInlineDiscovery(t *testing.T) {
	spec := func(marker string, second bool) string {
		exec := "touch '" + marker + "'"
		if runtime.GOOS == "windows" {
			exec = `type nul > "` + marker + `"`
		}
		s := "discovery:\n" +
			"  command:\n" +
			"    marker:\n" +
			"      exec: " + strconv.Quote(exec) + "\n" +
			"      exit-status: 0\n" +
			"      register: ran\n" +
			"file:\n" +
			"  " + strconv.Quote(filepath.ToSlash(filepath.Dir(marker))) + ":\n" +
			"    exists: true\n"
		if second {
			s += "---\nfile:\n  /no/such/path:\n    exists: true\n"
		}
		return s
	}

	t.Run("control: the discovery command runs", func(t *testing.T) {
		dir := t.TempDir()
		marker := filepath.Join(dir, "marker")
		path := writeSpecIn(t, dir, "syver.yaml", spec(marker, false))
		code, err := Validate(t.Context(), guardConfig(t, util.WithSpecFile(path)))
		require.NoError(t, err)
		assert.Equal(t, 0, code)
		_, statErr := os.Stat(marker)
		require.NoError(t, statErr, "the discovery command did not run, so the test below proves nothing")
	})

	t.Run("a second document stops it", func(t *testing.T) {
		dir := t.TempDir()
		marker := filepath.Join(dir, "marker")
		path := writeSpecIn(t, dir, "syver.yaml", spec(marker, true))
		code, err := Validate(t.Context(), guardConfig(t, util.WithSpecFile(path)))
		require.Error(t, err)
		assert.Equal(t, 78, code)
		assert.Contains(t, err.Error(), path+":11: "+secondDocText)
		_, statErr := os.Stat(marker)
		assert.True(t, os.IsNotExist(statErr), "the discovery command ran on a spec that was refused (stat: %v)", statErr)
	})
}
