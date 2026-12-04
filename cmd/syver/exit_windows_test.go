//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// TestCtrlBreakExits130: Ctrl-Break while a check runs exits 130, as Ctrl-C
// does. It needs a console to deliver the event, which a remote session (such
// as the Windows gate's WinRM run) does not have, so it runs only with
// SYVER_REQUIRE_CONSOLE_TESTS=1, from an interactive console.
//
// REVERT-PROOF: drop the interruptCode check in validateAction and the code is
// the result's (1).
func TestCtrlBreakExits130(t *testing.T) {
	if os.Getenv("SYVER_REQUIRE_CONSOLE_TESTS") != "1" {
		t.Skip("needs an interactive console; set SYVER_REQUIRE_CONSOLE_TESTS=1 to run it")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "started")
	spec := specFile(t, "command:\n  slow:\n    exec: 'type nul > \""+marker+"\" & ping -n 30 127.0.0.1 > nul'\n    exit-status: 0\n")
	cmd := helperCommand(t, "main", "-g", spec, "validate", "-f", "json")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	require.NoError(t, cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	deadline := time.Now().Add(30 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			<-done
			t.Fatalf("the check never started; stderr:\n%s", e.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	require.NoError(t, windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(cmd.Process.Pid)))
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		t.Fatalf("no exit within 15s of Ctrl-Break; stderr:\n%s", e.String())
	}
	assert.Equal(t, 130, cmd.ProcessState.ExitCode(), "stderr:\n%s", e.String())
	assert.Contains(t, e.String(), "Error: interrupted (interrupt signal received)")
}
