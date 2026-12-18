package hostinfo

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// ioregRunner runs `/usr/sbin/ioreg -rd1 -c IOPlatformExpertDevice` under ctx
// and returns its standard output. The darwin collector passes the real one;
// tests pass their own, so these rules run on every OS.
type ioregRunner func(ctx context.Context) (string, error)

// ioregTimeout bounds each ioreg attempt. ioreg normally answers in about a
// tenth of a second (0.14 s over 15 timed runs on an Intel Mac), but on a busy
// Mac a 2 second limit was seen to expire, which moved that run's id to the
// host name. 5 seconds is over 30 times the usual time. With one retry, a Mac
// whose ioreg never answers spends at most two attempts of 5 seconds, plus
// the runner's 1 second wait for output after each, before discovery carries
// on: once per run, and only on such a Mac.
const ioregTimeout = 5 * time.Second

// ioregAttempts is how many times ioreg is run before the platform UUID is
// given up: the first try and one retry, after a timeout, a non-zero exit or a
// failure to start. Output that runs fine but holds no valid IOPlatformUUID is
// not retried: running it again gives the same output.
const ioregAttempts = 2

// collectDarwin gathers macOS signals: the platform UUID through run, each
// attempt bounded by timeout, and the en* interfaces with a globally
// administered address. macOS has no container of its own: a Linux container
// on a Mac reports as Linux.
func collectDarwin(ctx context.Context, run ioregRunner, timeout time.Duration, p portable) Signals {
	var s Signals
	if u, reason, failed := readPlatformUUID(ctx, run, timeout); u != "" {
		s.MachineID, s.MachineIDSource = u, SourcePlatformUUID
	} else {
		s.notUsed(SourcePlatformUUID, reason, failed)
	}
	s.MACs, _, _ = darwinMACs(p)
	if len(s.MACs) == 0 {
		s.skip("mac", "no counted network interface")
	}
	s.hostnameSignal(p)
	return s
}

// readPlatformUUID returns the validated platform UUID, or "" with the reason
// for the DEBUG line, and failed set when ioreg itself failed on every attempt
// rather than printing no usable UUID.
func readPlatformUUID(ctx context.Context, run ioregRunner, timeout time.Duration) (uuid, reason string, failed bool) {
	var out string
	for attempt := 1; ; attempt++ {
		var err error
		out, reason, err = runIoregOnce(ctx, run, timeout)
		if err == nil {
			break
		}
		// A cancelled run is ending: no retry.
		if attempt == ioregAttempts || ctx.Err() != nil {
			return "", reason, true
		}
	}
	u, err := parseIOPlatformUUID(out)
	if err != nil {
		return "", "no valid uuid in the ioreg output", false
	}
	return u, "", false
}

// runIoregOnce runs ioreg once under its own deadline. On failure it returns
// the reason and the error.
func runIoregOnce(ctx context.Context, run ioregRunner, timeout time.Duration) (string, string, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := run(attemptCtx)
	if err != nil {
		return "", ioregFailure(ctx, attemptCtx, err), err
	}
	return out, "", nil
}

// ioregFailure is the reason one ioreg attempt failed. A process killed at
// its deadline returns an exit error, so the deadline is checked first.
func ioregFailure(parent, attempt context.Context, err error) string {
	var exit *exec.ExitError
	switch {
	case parent.Err() != nil:
		return "interrupted"
	case errors.Is(attempt.Err(), context.DeadlineExceeded):
		return "ioreg timed out"
	case errors.As(err, &exit) && exit.ExitCode() >= 0:
		return fmt.Sprintf("ioreg exited with status %d", exit.ExitCode())
	case errors.As(err, &exit):
		return "ioreg was stopped by a signal"
	}
	return "ioreg could not be run"
}

// darwinMACs returns the counted MACs, and the names of the interfaces
// counted and skipped, for the live test's log.
func darwinMACs(p portable) (macs, counted, skipped []string) {
	ifs, err := p.interfaces()
	if err != nil {
		return nil, nil, nil
	}
	for _, ifc := range ifs {
		if darwinCountsInterface(ifc.Name, ifc.HardwareAddr) {
			macs = append(macs, ifc.HardwareAddr.String())
			counted = append(counted, ifc.Name)
		} else {
			skipped = append(skipped, ifc.Name)
		}
	}
	return macs, counted, skipped
}
