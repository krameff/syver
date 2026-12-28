//go:build darwin

package system

import (
	"slices"
	"testing"

	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/unix"
)

// No process whose kernel record can still be read is left out of the
// snapshot. The order matters: list the pids, take the snapshot, then re-read
// the kernel record of every listed pid the snapshot lacks. A record that can
// no longer be read means the process exited in between, and is ignored; one
// that can be read is a process the snapshot dropped.
//
// Also: diskarbitrationd, a long-named root daemon on every Mac, is found and
// owned by root. As a normal user 0.24.0 could not see it.
//
// REVERT-PROOF: platformProcessName = p.Name() on darwin, and run as a normal
// user: about a sixth of the processes are dropped (112 of 659 on the Intel
// Mac), diskarbitrationd among them.
func TestDarwinProcessesNotDropped(t *testing.T) {
	pids, err := process.Pids()
	if err != nil {
		t.Fatalf("process.Pids: %v", err)
	}
	pmap, err := GetProcs()
	if err != nil {
		t.Fatalf("GetProcs: %v", err)
	}
	inMap := map[int32]bool{}
	for _, procs := range pmap {
		for _, p := range procs {
			inMap[p.Pid] = true
		}
	}
	dropped := 0
	for _, pid := range pids {
		// pid 0 is kernel_task. gopsutil's Processes never lists it (its
		// PidExists refuses pid <= 0), so it is outside the snapshot before
		// any name is read.
		if inMap[pid] || pid == 0 {
			continue
		}
		k, err := unix.SysctlKinfoProc("kern.proc.pid", int(pid))
		if err != nil {
			continue // exited between the listing and now
		}
		dropped++
		if dropped <= 20 {
			t.Errorf("pid %d (%s) is running but not in the snapshot", pid, unix.ByteSliceToString(k.Proc.P_comm[:]))
		}
	}
	if dropped > 20 {
		t.Errorf("... %d processes dropped in all", dropped)
	}

	procs, ok := pmap["diskarbitrationd"]
	if !ok {
		t.Fatal("diskarbitrationd is not in the snapshot")
	}
	var users []string
	for _, p := range procs {
		u, err := processUser(p)
		if err != nil {
			t.Fatalf("user of diskarbitrationd pid %d: %v", p.Pid, err)
		}
		users = append(users, u)
	}
	if !slices.Contains(users, "root") {
		t.Errorf("diskarbitrationd is owned by %q, want root", users)
	}
}
