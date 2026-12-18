package util

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"syscall"
)

// ErrOutputLimit is wrapped by Command.Err when a command writes more than
// its MaxOutput to stdout or to stderr.
var ErrOutputLimit = errors.New("output exceeds the limit")

type Command struct {
	name           string
	Cmd            *exec.Cmd
	Stdout, Stderr bytes.Buffer
	Err            error
	Status         int

	// MaxOutput, when positive, is the most Run keeps of stdout and of
	// stderr, each. Output past it is read and discarded, so the child is
	// never blocked on a full pipe, and Run sets Err to an error wrapping
	// ErrOutputLimit whatever the exit status was. Zero keeps everything.
	MaxOutput int64
}

// cappedBuffer keeps the first max bytes written to it and records whether
// more arrived. exec.Cmd copies stdout and stderr from separate goroutines,
// each into its own writer, and Wait returns only once both copies are done,
// so neither buffer is read while it is still being written.
type cappedBuffer struct {
	buf  *bytes.Buffer
	max  int64
	over bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	room := c.max - int64(c.buf.Len())
	if room < int64(len(p)) {
		c.over = true
		if room > 0 {
			c.buf.Write(p[:room])
		}
		// Report the whole write as taken, so the copy keeps draining the
		// pipe instead of failing it.
		return len(p), nil
	}
	return c.buf.Write(p)
}

// NewCommandContext builds a command bound to ctx, so that cancelling the
// context kills the child process. There is deliberately no context-free
// constructor: a child with no cancellation and no bound wedges `serve`'s health
// endpoint for the life of the process, see system/helper_command.go.
//
// Only the `command:` resource needs this, because it is the only caller that
// imposes a timeout. runCommand (system/command.go) used to return on timeout
// while leaving the child running and its goroutine parked in Wait: the process
// was never signalled, so a command that hangs leaked one process and one
// goroutine every time it ran. Under `serve` that is once per cache refresh for
// the life of the daemon.
//
// Killing via the context rather than calling Process.Kill from the timeout
// goroutine avoids racing on Cmd.Process, which Start writes and Wait consumes.
func NewCommandContext(ctx context.Context, name string, arg ...string) *Command {
	command := new(Command)
	command.name = name
	command.Cmd = exec.CommandContext(ctx, name, arg...)
	configureProcessGroup(command.Cmd)

	return command
}

func (c *Command) Run() error {
	var capped []*cappedBuffer
	if c.MaxOutput > 0 {
		out := &cappedBuffer{buf: &c.Stdout, max: c.MaxOutput}
		errb := &cappedBuffer{buf: &c.Stderr, max: c.MaxOutput}
		capped = []*cappedBuffer{out, errb}
		c.Cmd.Stdout, c.Cmd.Stderr = out, errb
	} else {
		c.Cmd.Stdout = &c.Stdout
		c.Cmd.Stderr = &c.Stderr
	}

	// FIRST, and before the LookPath early return below: on Windows
	// configureProcessGroup has already created a Job Object handle, and every
	// path out of this function has to give it back. Releasing is idempotent and
	// a no-op when nothing was registered, so this is safe on the paths that
	// never start a process and on POSIX, where both hooks do nothing.
	//
	// kill=false because this is the ORDINARY exit. Terminating the tree is
	// cmd.Cancel's job and happens only on a timeout; doing it here would kill a
	// background process a successful command deliberately started.
	defer releaseProcessGroup(c.Cmd, false)

	if _, err := exec.LookPath(c.name); err != nil {
		c.Err = err
		return c.Err
	}

	if err := c.Cmd.Start(); err != nil {
		c.Err = err
		return c.Err
	}

	// A no-op unless configureProcessGroup registered something. On Windows
	// this is where the process joins its Job Object -- the earliest point at
	// which a process exists to assign. An assignment failure is not a check failure: the
	// command ran, and cmd.Cancel falls back to killing the direct child.
	_ = attachProcessGroup(c.Cmd)

	if err := c.Cmd.Wait(); err != nil {
		c.Err = err
		if exiterr, ok := err.(*exec.ExitError); ok {
			if status, ok := exiterr.Sys().(syscall.WaitStatus); ok {
				c.Status = status.ExitStatus()
			}
		}
	} else {
		c.Status = 0
	}
	for i, b := range capped {
		if b.over {
			stream := [...]string{"stdout", "stderr"}[i]
			c.Err = fmt.Errorf("%s: %s %w of %d bytes", c.name, stream, ErrOutputLimit, c.MaxOutput)
			break
		}
	}
	return c.Err
}
