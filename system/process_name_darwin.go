//go:build darwin

package system

import (
	"path/filepath"

	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/unix"
)

// platformProcessName names a macOS process the way Linux names one: its
// kernel name (p_comm, at most 16 characters), extended to the base name of
// argv[0], or, when that cannot be read, of the executable's path, when that
// starts with the kernel name. See darwinLongName.
//
// gopsutil's own Name fails outright for a long-named process of another user
// when Syver is not root (it reads argv[0], which macOS keeps from other
// users), so such processes used to be left out of the snapshot. The kernel
// name and the executable's path are readable for every process, so a process
// whose kernel record can be read is never dropped for its name.
//
// It calls only gopsutil methods that use nothing but p.Pid, so the rule in
// process.go about handed-out pointers holds.
func platformProcessName(p *process.Process) (string, error) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", int(p.Pid))
	if err != nil {
		// The process has gone; GetProcs skips it.
		return "", err
	}
	comm := unix.ByteSliceToString(k.Proc.P_comm[:])
	argv0 := func() (string, error) {
		args, err := p.CmdlineSlice()
		if err != nil || len(args) == 0 || args[0] == "" {
			return "", err
		}
		return filepath.Base(args[0]), nil
	}
	exe := func() (string, error) {
		path, err := p.Exe()
		if err != nil || path == "" {
			return "", err
		}
		return filepath.Base(path), nil
	}
	return darwinLongName(comm, argv0, exe), nil
}
