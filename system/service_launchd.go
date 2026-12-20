package system

import (
	"context"
	"errors"

	"github.com/krameff/syver/util"
)

// ErrServiceUnsupported is what service: enabled and running report on macOS,
// where Syver does not read launchd yet. Its own text is the message. This
// file is replaced when macOS support lands: ServiceLaunchd's methods then
// read the launchd system domain, and the sentinel goes.
var ErrServiceUnsupported = errors.New("service: not supported on macOS yet; Syver does not read launchd")

// ServiceLaunchd is the macOS service backend. Until Syver reads launchd,
// every answer is an error, so `running: false` or `enabled: false` cannot
// pass without anything having been checked: macOS used to fall through to the
// SysV backend, which read every label as disabled and stopped.
//
// Untagged, so its tests run on every platform; DetectService chooses it only
// on darwin.
type ServiceLaunchd struct {
	windowsOnlyServiceAttrs // the six Windows-only attributes, as errors
	noMaskConcept           // masked is systemd-only
	ctx                     context.Context
	service                 string
}

func NewServiceLaunchd(ctx context.Context, service string, system *System, config util.Config) Service {
	return &ServiceLaunchd{ctx: ctx, service: service}
}

func (s *ServiceLaunchd) Service() string { return s.service }

func (s *ServiceLaunchd) Exists() (bool, error) { return false, ErrServiceUnsupported }

func (s *ServiceLaunchd) Enabled() (bool, error) { return false, ErrServiceUnsupported }

func (s *ServiceLaunchd) Running() (bool, error) { return false, ErrServiceUnsupported }

// RunLevels: launchd has no runlevels, now or once it is read.
func (s *ServiceLaunchd) RunLevels() ([]string, error) {
	return nil, ErrServiceRunLevelsUnsupported
}
