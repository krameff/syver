package system

import (
	"context"
	"errors"
	"testing"

	"github.com/krameff/syver/util"
)

// Every ServiceLaunchd answer is an error naming the gap; none is a false
// that a `running: false` or `enabled: false` check could pass on.
//
// REVERT-PROOF: return false, nil from Running and the running case fails.
func TestServiceLaunchdErrors(t *testing.T) {
	s := NewServiceLaunchd(context.Background(), "com.apple.syslogd", nil, util.Config{})
	if s.Service() != "com.apple.syslogd" {
		t.Errorf("Service() = %q", s.Service())
	}
	const want = "service: not supported on macOS yet; Syver does not read launchd"
	for name, read := range map[string]func() (bool, error){
		"exists": s.Exists, "enabled": s.Enabled, "running": s.Running,
	} {
		v, err := read()
		if v || !errors.Is(err, ErrServiceUnsupported) {
			t.Errorf("%s = %v, %v; want false, ErrServiceUnsupported", name, v, err)
			continue
		}
		if err.Error() != want {
			t.Errorf("%s error = %q, want %q", name, err, want)
		}
	}
	if _, err := s.RunLevels(); !errors.Is(err, ErrServiceRunLevelsUnsupported) {
		t.Errorf("RunLevels error = %v, want ErrServiceRunLevelsUnsupported", err)
	}
	if _, err := s.Masked(); !errors.Is(err, ErrServiceMaskedUnsupported) {
		t.Errorf("Masked error = %v, want ErrServiceMaskedUnsupported", err)
	}
	windowsOnly := []error{}
	_, err := s.StartType()
	windowsOnly = append(windowsOnly, err)
	_, err = s.DelayedStart()
	windowsOnly = append(windowsOnly, err)
	_, err = s.RunAs()
	windowsOnly = append(windowsOnly, err)
	_, err = s.Dependencies()
	windowsOnly = append(windowsOnly, err)
	_, err = s.DisplayName()
	windowsOnly = append(windowsOnly, err)
	_, err = s.Pid()
	windowsOnly = append(windowsOnly, err)
	for i, err := range windowsOnly {
		if !errors.Is(err, ErrServiceWindowsAttrUnsupported) {
			t.Errorf("Windows-only attribute %d error = %v, want ErrServiceWindowsAttrUnsupported", i, err)
		}
	}
}
