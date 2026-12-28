//go:build windows

package syver

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/internal/doctest"
	"github.com/krameff/syver/util"
)

// portDocRun is the part of validate's json output TestDocsPortWindowsExamples
// reads.
type portDocRun struct {
	Results []struct {
		ResourceID string  `json:"resource-id"`
		Property   string  `json:"property"`
		Result     int     `json:"result"`
		Err        *string `json:"err"`
	} `json:"results"`
}

// validatePortDoc validates a spec in-process and returns its results and exit
// code.
func validatePortDoc(t *testing.T, body string) (portDocRun, int) {
	t.Helper()
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
	spec := writeDocSpec(t, body)
	var out bytes.Buffer
	c, err := util.NewConfig(util.WithSpecFile(spec), util.WithOutputFormat("json"), util.WithNoColor())
	require.NoError(t, err)
	c.OutputWriter = &out
	code, err := Validate(t.Context(), c)
	require.NoError(t, err)
	var run portDocRun
	require.NoError(t, json.Unmarshal(out.Bytes(), &run), out.String())
	require.NotEmpty(t, run.Results)
	return run, code
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// squash collapses every run of whitespace to one space, so a message the docs
// wrap over several lines compares with the one syver prints.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

// TestDocsPortWindowsExamples: every example in the `port:` on Windows section
// of docs/windows.md does what the page says, on the Windows host running the
// test.
//
// REVERT-PROOF: edit a block (`ip` 0.0.0.0 to 127.0.0.1 in port-win-dualstack,
// or :8080 to :8081 in the netstat pattern) and its subtest fails; reverting
// the Windows reader (system/port_conns_windows.go) fails every subtest. The
// dual-stack guard in system.GetPorts is not covered here, because the results
// are the same without it: TestGetPortsWindowsTables and
// TestGetPortsWindowsSockets cover it.
func TestDocsPortWindowsExamples(t *testing.T) {
	quietLogs(t)
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
	currentTemplateFilter = nil
	block := func(name string) string { return doctest.Block(t, "docs/windows.md", name) }

	t.Run("port-win-rpc", func(t *testing.T) {
		run, code := validatePortDoc(t, block("port-win-rpc"))
		for _, r := range run.Results {
			assert.Equal(t, 0, r.Result, "%s %s: err %v", r.ResourceID, r.Property, deref(r.Err))
		}
		assert.Equal(t, 0, code)
	})

	// written reads back what `syver add port` writes for tcp:P and tcp6:P.
	written := func(t *testing.T, port string) string {
		t.Helper()
		spec := filepath.Join(t.TempDir(), "syver.yaml")
		require.NoError(t, AddResources(spec, "Port", []string{"tcp:" + port, "tcp6:" + port}, addCfg(t)))
		b, err := os.ReadFile(spec)
		require.NoError(t, err)
		return strings.TrimRight(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	}

	var dualPort string
	t.Run("port-win-dualstack", func(t *testing.T) {
		dualPort = strconv.Itoa(listenPort(t, "tcp", ":0"))
		want := strings.ReplaceAll(block("port-win-dualstack"), "8080", dualPort)
		assert.Equal(t, want, written(t, dualPort))
	})

	t.Run("port-win-v6only", func(t *testing.T) {
		port := strconv.Itoa(listenPort(t, "tcp6", "[::]:0"))
		want := strings.ReplaceAll(block("port-win-v6only"), "8081", port)
		assert.Equal(t, want, written(t, port))
	})

	// The pattern matches the local-address column; this reads the rows for the
	// dual-stack listener the way the page says to, and never the state column,
	// whose words are translated.
	t.Run("port-win-netstat", func(t *testing.T) {
		port := strconv.Itoa(listenPort(t, "tcp", ":0"))
		script := strings.ReplaceAll(block("port-win-netstat"), "8080", port)
		out, err := exec.CommandContext(t.Context(), "powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
		require.NoError(t, err, string(out))
		locals := map[string]bool{}
		for _, line := range strings.Split(string(out), "\n") {
			if f := strings.Fields(line); len(f) >= 2 {
				locals[f[1]] = true
			}
		}
		assert.True(t, locals["0.0.0.0:"+port], "no 0.0.0.0:%s row in:\n%s", port, out)
		assert.True(t, locals["[::]:"+port], "no [::]:%s row in:\n%s", port, out)
	})

	t.Run("port-win-unconfirmed", func(t *testing.T) {
		port := strconv.Itoa(listenPort(t, "tcp4", "127.0.0.1:0"))
		text := strings.ReplaceAll(block("port-win-unconfirmed"), "8080", port)
		spec, said, ok := strings.Cut(text, "# syver validate fails the check with:")
		require.True(t, ok, text)
		var msg []string
		for _, line := range strings.Split(said, "\n") {
			msg = append(msg, strings.TrimPrefix(strings.TrimSpace(line), "#"))
		}

		run, code := validatePortDoc(t, spec)
		assert.Equal(t, 1, code)
		var errs []string
		for _, r := range run.Results {
			if r.Err != nil {
				errs = append(errs, squash(*r.Err))
			}
		}
		assert.Equal(t, []string{squash(strings.Join(msg, " "))}, errs)
	})
}
