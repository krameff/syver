package system

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/krameff/syver/util"
)

// initDir holds the init scripts. A variable so tests can point it elsewhere.
var initDir = "/etc/init.d"

type ServiceInit struct {
	windowsOnlyServiceAttrs // FEAT-014: the six Windows-only attributes, as errors
	noMaskConcept           // FEAT-019: masked is systemd-only
	// ctx bounds and cancels the `service ... status` subprocess in Running.
	// See the matching field on ServiceSystemd.
	ctx      context.Context
	service  string
	alpine   bool
	runlevel string
}

func NewServiceInit(ctx context.Context, service string, system *System, config util.Config) Service {
	return &ServiceInit{ctx: ctx, service: service}
}

func NewAlpineServiceInit(ctx context.Context, service string, system *System, config util.Config) Service {
	runlevel := config.RunLevel
	if runlevel == "" {
		runlevel = "sysinit"
	}
	return &ServiceInit{ctx: ctx, service: service, alpine: true, runlevel: runlevel}
}

func (s *ServiceInit) Service() string {
	return s.service
}

func (s *ServiceInit) Exists() (bool, error) {
	if invalidService(s.service) {
		return false, nil
	}
	if _, err := os.Stat(filepath.Join(initDir, s.service)); err == nil {
		return true, err
	}
	return false, nil
}

func (s *ServiceInit) Enabled() (bool, error) {
	if invalidService(s.service) {
		return false, nil
	}
	var runLevels []string
	var err error
	if s.alpine {
		runLevels, err = alpineServiceRunLevels(s.service)
	} else {
		runLevels, err = initServiceRunLevels(s.service)
	}
	return len(runLevels) != 0, err
}

func (s *ServiceInit) RunLevels() ([]string, error) {
	if invalidService(s.service) {
		return nil, nil
	}
	if s.alpine {
		return alpineServiceRunLevels(s.service)
	} else {
		return initServiceRunLevels(s.service)
	}
}

func (s *ServiceInit) Running() (bool, error) {
	if invalidService(s.service) {
		return false, nil
	}
	cmd, err := runHelperCommand(s.ctx, "service", s.service, "status")
	if err != nil {
		return false, err
	}
	if errors.Is(cmd.Err, exec.ErrNotFound) {
		// No `service` command (macOS, a container without openrc): ask the
		// init script itself, and a service with no script is not running.
		exists, err := s.Exists()
		if err != nil || !exists {
			return false, err
		}
		cmd, err = runHelperCommand(s.ctx, filepath.Join(initDir, s.service), "status")
		if err != nil {
			return false, err
		}
	}
	return statusRunning(cmd)
}

// statusRunning reads a `status` command's answer: running if it exited 0. A
// command that never started has status 0 too, and is an error, never running.
func statusRunning(cmd *util.Command) (bool, error) {
	var exitErr *exec.ExitError
	if cmd.Err != nil && !errors.As(cmd.Err, &exitErr) {
		return false, cmd.Err
	}
	return cmd.Status == 0, nil
}

func initServiceRunLevels(service string) ([]string, error) {
	var runLevels []string
	matches, err := filepath.Glob(fmt.Sprintf("/etc/rc*.d/S[0-9][0-9]%s", service))
	if err != nil {
		return nil, err
	}
	re := regexp.MustCompile("/etc/rc([0-9]+).d/")
	for _, m := range matches {
		matches := re.FindStringSubmatch(m)
		if matches != nil {
			runLevels = append(runLevels, matches[1])
		}
	}
	return runLevels, nil
}

func alpineServiceRunLevels(service string) ([]string, error) {
	var runLevels []string
	matches, err := filepath.Glob(fmt.Sprintf("/etc/runlevels/*/%s", service))
	if err != nil {
		return nil, err
	}
	re := regexp.MustCompile("/etc/runlevels/([^/]+)")
	for _, m := range matches {
		matches := re.FindStringSubmatch(m)
		if matches != nil {
			runLevels = append(runLevels, matches[1])
		}
	}
	return runLevels, nil
}
