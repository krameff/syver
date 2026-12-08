//go:build !windows
// +build !windows

package util

import (
	"os/exec"
	"syscall"
	"time"
)

// killGroup is syscall.Kill. It is a variable so that a test can make the
// first group kill miss a member, as darwin's can for a child still inside
// fork().
var killGroup = syscall.Kill

// The re-kill schedule after the first group kill: at most a second in all.
const (
	rekillInterval = 25 * time.Millisecond
	rekillAttempts = 40
)

// configureProcessGroup puts the child into its own process group and makes
// context cancellation kill that entire group rather than just the child.
//
// Killing only the direct child is not enough for the `command:` resource.
// Commands run through `sh -c`, so the process we start is the shell and the
// thing that actually hangs is the shell's own child. exec.CommandContext's
// default cancel kills the shell alone, which leaves that child running and
// reparented to init -- measurably so: a `sleep 300` behind a 1.5s timeout
// survived the run until this was added. The kill is repeated for a short
// while, because on darwin one group kill can miss a child that is being
// forked; see rekillGroup.
//
// KNOWN LIMITATION, verified rather than assumed: this reaches the group, and a
// process that has left the group is out of reach. setsid, nohup and most
// daemons start a new session precisely so that signals to the old group miss
// them. Measured on this tree: `setsid sleep 4242 &` behind a 500ms timeout was
// still alive, already reparented, two seconds after the command reported the
// timeout, and outlived the run.
//
// There is no portable fix. The escaped process is in a session syver never
// learns the id of, so there is nothing to signal; finding it again would mean
// cgroup or job-object tracking, which is per-platform and much larger than the
// bound this file provides. The cost is one process, one goroutine and two fds
// per timed-out command that daemonises -- bounded per event, unbounded over the
// lifetime of `serve`. Documented for users at docs/gossfile.md's command
// timeout note.
func configureProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		// Negative pid addresses the whole process group. killGroup is read
		// once, here, and handed to the goroutine, so the goroutine never
		// reads the variable a test may be restoring.
		pgid, kill := cmd.Process.Pid, killGroup
		err := kill(-pgid, syscall.SIGKILL)
		if err == nil {
			go rekillGroup(kill, pgid)
		}
		// The first kill's result, as before: exec reports it from Wait.
		return err
	}
}

// rekillGroup repeats the group SIGKILL until the group has no live member.
//
// One kill is not always enough on darwin. A child still inside fork() is
// already in the group but cannot be referenced yet, so the group kill skips
// it without an error, and its parent, the shell, dies only once fork returns.
// The new child then runs on as an orphan holding the command's stdout and
// stderr, and Wait blocks for the whole WaitDelay (the command's timeout).
// By the time the shell has died its fork has finished, so a later kill
// reaches the child. Linux closes this race in the kernel, so there an extra
// kill finds no member that the first one missed.
//
// The loop stops at the first error: ESRCH means the group is gone, and EPERM
// on darwin means only zombies are left. On Linux a group that holds only
// zombies still accepts the signal, so the loop runs until they are reaped,
// normally within milliseconds. When nothing reaps them, as when syver runs as
// PID 1 in a container with no init, it runs all rekillAttempts times, a
// second in all, and stops. So it never signals a group id again
// after the group has been seen to be gone. The id could only name a new
// group if every member exited and the pid counter wrapped round to it within
// one rekillInterval.
func rekillGroup(kill func(int, syscall.Signal) error, pgid int) {
	for i := 0; i < rekillAttempts; i++ {
		time.Sleep(rekillInterval)
		if kill(-pgid, syscall.SIGKILL) != nil {
			return
		}
	}
}

// attachProcessGroup is a no-op on POSIX. The group is configured before Start
// via SysProcAttr.Setpgid, so there is nothing to do once the process exists.
// It exists so that util.Command.Run has one shape on every platform; Windows
// cannot assign a process to its Job Object until Start has run.
func attachProcessGroup(cmd *exec.Cmd) error { return nil }

// releaseProcessGroup is a no-op on POSIX. Killing the group is driven entirely
// by cmd.Cancel above, and there is no handle to release afterwards.
func releaseProcessGroup(cmd *exec.Cmd, kill bool) error { return nil }
