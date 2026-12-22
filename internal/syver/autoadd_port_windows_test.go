//go:build windows

package syver

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// captureStderrOf runs fn with os.Stderr replaced by a file and returns what was
// written to it. add and autoadd install their log filter on os.Stderr when
// they start, so redirecting the logger alone would not catch their lines.
func captureStderrOf(t *testing.T, fn func()) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stderr")
	require.NoError(t, err)
	prev := os.Stderr
	os.Stderr = f
	defer func() {
		os.Stderr = prev
		_ = f.Close()
	}()
	fn()
	b, err := os.ReadFile(f.Name())
	require.NoError(t, err)
	return string(b)
}

// logCfg is addCfg logging at INFO, so a [WARN] line reaches the log.
func logCfg(t *testing.T) *util.Config {
	t.Helper()
	c := addCfg(t)
	c.LogLevel = "INFO"
	return c
}

func listenPort(t *testing.T, network, addr string) int {
	t.Helper()
	l, err := net.Listen(network, addr)
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	return l.Addr().(*net.TCPAddr).Port
}

// Autoadd of a process that listens on every address writes its port under
// both tcp:P and tcp6:P, and does not warn that the ports were left out.
//
// REVERT-PROOF: make system.GetPorts fail on Windows again (set
// defaultConnections to net.ConnectionsWithoutUids in
// system/port_conns_windows.go): the ports are missing from the written spec
// and "without its listening ports" is logged.
func TestAutoAddProcessWritesWindowsPorts(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	name := filepath.Base(exe)
	port := strconv.Itoa(listenPort(t, "tcp", ":0"))

	spec := filepath.Join(t.TempDir(), "syver.yaml")
	cfg := logCfg(t)
	var runErr error
	logged := captureStderrOf(t, func() { runErr = AutoAddResources(spec, []string{name}, cfg) })
	require.NoError(t, runErr, logged)

	got, err := ReadJSON(spec)
	require.NoError(t, err)
	require.Contains(t, got.Processes, name)
	// Other listeners of this process, if any, are not asserted on.
	for key, ip := range map[string]string{"tcp:" + port: "0.0.0.0", "tcp6:" + port: "::"} {
		p, ok := got.Ports[key]
		if !assert.True(t, ok, "%s missing from the written spec; ports: %v", key, got.Ports) {
			continue
		}
		assert.Equal(t, "true", fmt.Sprint(p.Listening), key)
		assert.Contains(t, fmt.Sprint(p.IP), ip, key)
	}
	assert.NotContains(t, logged, "without its listening ports")
}

// TestAddPortWindows: `syver add port` writes what the socket tables say, and
// refuses what Windows cannot confirm.
func TestAddPortWindows(t *testing.T) {
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })
	currentTemplateFilter = nil

	// REVERT-PROOF: make system.GetPorts fail on Windows again: AddResources
	// returns "not implemented yet" and writes nothing. Make DefPort's
	// unconfirmed() return nil: nothing here changes, T5b and T5c fail.
	t.Run("an IPv6-only listener is written under tcp6 only, and a closed IPv4 key as false", func(t *testing.T) {
		port := strconv.Itoa(listenPort(t, "tcp6", "[::]:0"))
		spec := filepath.Join(t.TempDir(), "syver.yaml")
		var err error
		logged := captureStderrOf(t, func() {
			err = AddResources(spec, "Port", []string{"tcp:" + port, "tcp6:" + port}, addCfg(t))
		})
		require.NoError(t, err, logged)
		got, err := ReadJSON(spec)
		require.NoError(t, err)
		v4, v6 := got.Ports["tcp:"+port], got.Ports["tcp6:"+port]
		require.NotNil(t, v4)
		require.NotNil(t, v6)
		assert.Equal(t, "false", fmt.Sprint(v4.Listening))
		assert.Nil(t, v4.IP)
		assert.Equal(t, "true", fmt.Sprint(v6.Listening))
		assert.Equal(t, "[::]", fmt.Sprint(v6.IP))
	})

	// REVERT-PROOF (T5b): make unconfirmed() return nil: tcp6:P is written as
	// listening: false and AddResources returns nil.
	t.Run("a tcp6 key Windows cannot confirm is refused and nothing is written", func(t *testing.T) {
		port := strconv.Itoa(listenPort(t, "tcp4", "127.0.0.1:0"))
		spec := filepath.Join(t.TempDir(), "syver.yaml")
		var err error
		logged := captureStderrOf(t, func() {
			err = AddResources(spec, "Port", []string{"tcp6:" + port}, addCfg(t))
		})
		require.Error(t, err, logged)
		assert.ErrorIs(t, err, system.ErrPortUnconfirmed)
		assert.NoFileExists(t, spec)
	})

	// REVERT-PROOF (T5c): remove the [WARN] in resource.NewPort: no
	// "unable to confirm" line is logged.
	t.Run("an unconfirmed ip is left out, with a warning", func(t *testing.T) {
		var port string
		for range 20 {
			l6, err := net.Listen("tcp6", "[::1]:0")
			require.NoError(t, err)
			t.Cleanup(func() { _ = l6.Close() })
			p := l6.Addr().(*net.TCPAddr).Port
			l4, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(p))
			if err != nil {
				_ = l6.Close()
				continue
			}
			t.Cleanup(func() { _ = l4.Close() })
			port = strconv.Itoa(p)
			break
		}
		if port == "" {
			t.Skip("could not bind ::1 and 127.0.0.1 to one port")
		}
		spec := filepath.Join(t.TempDir(), "syver.yaml")
		var err error
		logged := captureStderrOf(t, func() {
			err = AddResources(spec, "Port", []string{"tcp6:" + port}, logCfg(t))
		})
		require.NoError(t, err, logged)
		got, err := ReadJSON(spec)
		require.NoError(t, err)
		p := got.Ports["tcp6:"+port]
		require.NotNil(t, p)
		assert.Equal(t, "true", fmt.Sprint(p.Listening))
		assert.Nil(t, p.IP)
		warns := 0
		for _, line := range strings.Split(logged, "\n") {
			if strings.Contains(line, "[WARN]") && strings.Contains(line, "tcp6:"+port) && strings.Contains(line, "unable to confirm") {
				warns++
			}
		}
		assert.Equal(t, 1, warns, "log: %q", logged)
	})
}
