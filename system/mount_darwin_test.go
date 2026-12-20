//go:build darwin

package system

import (
	"context"
	"errors"
	"testing"
)

// On macOS opts and vfs-opts fail with an error that names the gap; the
// attributes Syver does read keep working.
//
// REVERT-PROOF: return nil from the darwin mountAttributeSupported and Opts
// returns [] with no error.
func TestDarwinMountOptsUnsupported(t *testing.T) {
	m := NewDefMount(context.Background(), "/", nil, newTestConfig(t))
	if _, err := m.Opts(); !errors.Is(err, ErrMountAttributeUnsupported) || err.Error() != "mount: opts is not supported on macOS yet" {
		t.Errorf("Opts() error = %v; want exactly \"mount: opts is not supported on macOS yet\", errors.Is ErrMountAttributeUnsupported", err)
	}
	if _, err := m.VfsOpts(); !errors.Is(err, ErrMountAttributeUnsupported) || err.Error() != "mount: vfs-opts is not supported on macOS yet" {
		t.Errorf("VfsOpts() error = %v; want exactly \"mount: vfs-opts is not supported on macOS yet\"", err)
	}
	if exists, err := m.Exists(); err != nil || !exists {
		t.Errorf("Exists() = %v, %v; want true, nil", exists, err)
	}
	if src, err := m.Source(); err != nil || src == "" {
		t.Errorf("Source() = %q, %v; want the device", src, err)
	}
	if fs, err := m.Filesystem(); err != nil || fs != "apfs" {
		t.Errorf("Filesystem() = %q, %v; want apfs", fs, err)
	}
	if _, err := m.Usage(); err != nil {
		t.Errorf("Usage() error = %v", err)
	}
}
