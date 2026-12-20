//go:build darwin

package system

import (
	"errors"
	"strings"
	"testing"
)

// On macOS GetPorts says once that the socket table is not read, instead of
// gopsutil's "not implemented yet" four times over.
//
// REVERT-PROOF: remove the portsSupported guard and the error is four joined
// gopsutil errors.
func TestDarwinPortsUnsupported(t *testing.T) {
	_, err := GetPorts()
	if !errors.Is(err, ErrPortUnsupported) {
		t.Fatalf("GetPorts() error = %v; want ErrPortUnsupported", err)
	}
	if got, want := err.Error(), "port: not supported on macOS yet; Syver does not read the socket table"; got != want {
		t.Errorf("GetPorts() error = %q, want %q", got, want)
	}
	if strings.Contains(err.Error(), "not implemented yet") {
		t.Errorf("GetPorts() error still carries gopsutil's text: %q", err)
	}
}
