package hostinfo

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// readCap bounds every file read under /etc, /var, /sys and /proc: each holds
// a line or a short list, so anything larger is not what it should be.
const readCap = 4 << 10

// netDirCap bounds how many entries of sys/class/net are looked at.
const netDirCap = 1024

// cgroupV1ContainerPaths are the cgroup v1 path fragments a container runtime
// puts pid 1 under. cgroup v2 shows "0::/" inside a container, which tells
// nothing, so v2 lines are not read.
var cgroupV1ContainerPaths = []string{"/docker/", "/kubepods", "/containerd", "/lxc/", "/libpod-"}

// collectLinuxFS gathers Linux signals from the files under root ("/" on a
// real host, a test's temporary tree otherwise). It only reads files, so it is
// untagged and its tests run on every OS.
//
// A missing file, or one holding no valid value, is absence: a container or a
// minimal image has no machine-id on every run. Any other error reading a
// machine-id file, permission denied included, is a failure: systemd creates
// both world-readable, so the read failing means the same host may read it
// next time. The DMI UUID is readable by root only, so permission denied
// there is absence, the normal state for every other user.
func collectLinuxFS(root string, p portable) Signals {
	var s Signals
	s.Container = linuxContainer(root, p)

	if id, reason, failed := readValidMachineID(root, "etc/machine-id"); id != "" {
		s.MachineID, s.MachineIDSource = id, SourceMachineID
	} else {
		s.notUsed("machine-id", reason, failed)
		if id, reason, failed := readValidMachineID(root, "var/lib/dbus/machine-id"); id != "" {
			s.MachineID, s.MachineIDSource = id, SourceMachineID
		} else {
			s.notUsed("dbus-machine-id", reason, failed)
		}
	}

	// The DMI UUID is only the id when there is no machine-id. Inside a
	// container it is never read: a rootful container reads the host's.
	if s.MachineID == "" {
		if s.Container {
			s.skip(SourceDMIUUID, "in a container")
		} else {
			text, reason := readCapped(root, "sys/class/dmi/id/product_uuid")
			failed := reason == reasonUnreadable
			if reason == "" {
				var u string
				if u, reason = validUUID(text); u != "" {
					s.DMIUUID = u
				}
			}
			if reason != "" {
				s.notUsed(SourceDMIUUID, reason, failed)
			}
		}
	}

	s.MACs = linuxMACs(root, &s)
	if len(s.MACs) == 0 {
		s.skip("mac", "no counted network interface")
	}
	s.hostnameSignal(p)
	return s
}

// readValidMachineID reads and validates a machine-id file. failed is set when
// the read itself failed for any reason but the file not existing.
func readValidMachineID(root, rel string) (id, reason string, failed bool) {
	text, reason := readCapped(root, rel)
	if reason != "" {
		return "", reason, reason != reasonAbsent
	}
	id, reason = validMachineID(text)
	return id, reason, false
}

// The reasons readCapped gives.
const (
	reasonAbsent     = "absent"
	reasonPermission = "permission denied"
	reasonUnreadable = "unreadable"
)

// readCapped reads at most readCap bytes of root/rel. On failure it returns
// a reason for the DEBUG line: "absent", "permission denied" or "unreadable".
func readCapped(root, rel string) (string, string) {
	f, err := os.Open(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "", openReason(err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, readCap))
	if err != nil {
		return "", openReason(err)
	}
	return string(b), ""
}

func openReason(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return reasonAbsent
	case errors.Is(err, fs.ErrPermission):
		return reasonPermission
	}
	return reasonUnreadable
}

// exists reports whether root/rel exists, without following a final symlink.
func exists(root, rel string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

// linuxContainer reports whether any container marker is present: Docker's
// /.dockerenv, podman's /run/.containerenv, a non-empty "container"
// environment variable in Syver's own environment or (when readable) pid 1's,
// KUBERNETES_SERVICE_HOST, or a container runtime's cgroup v1 path for pid 1.
// Mount points are not used: an overlay root is also how some hosts boot.
func linuxContainer(root string, p portable) bool {
	if exists(root, ".dockerenv") || exists(root, "run/.containerenv") {
		return true
	}
	if p.getenv("container") != "" || p.getenv("KUBERNETES_SERVICE_HOST") != "" {
		return true
	}
	if env, reason := readCapped(root, "proc/1/environ"); reason == "" {
		for _, kv := range strings.Split(env, "\x00") {
			if strings.HasPrefix(kv, "container=") {
				return true
			}
		}
	}
	if cg, reason := readCapped(root, "proc/1/cgroup"); reason == "" {
		for _, line := range strings.Split(cg, "\n") {
			parts := strings.SplitN(line, ":", 3)
			if len(parts) != 3 || (parts[0] == "0" && parts[1] == "") {
				continue // malformed, or cgroup v2
			}
			for _, frag := range cgroupV1ContainerPaths {
				if strings.Contains(parts[2], frag) {
					return true
				}
			}
		}
	}
	return false
}

// linuxMACs lists the counted MAC addresses from root/sys/class/net. An
// interface is hardware-backed when it has a device link (every virtual
// interface, docker0, veth and bridges included, lives under
// /sys/devices/virtual/net and has none), and wireless when it has a wireless
// or phy80211 entry. Interfaces count whether up or down.
func linuxMACs(root string, s *Signals) []string {
	dir, err := os.Open(filepath.Join(root, "sys", "class", "net"))
	if err != nil {
		return nil
	}
	defer dir.Close()
	names, _ := dir.Readdirnames(netDirCap + 1)
	if len(names) > netDirCap {
		names = names[:netDirCap]
		s.skip("mac", "sys/class/net has over 1024 entries; the rest were not read")
	}
	var macs []string
	for _, name := range names {
		base := "sys/class/net/" + name
		if !exists(root, base+"/device") {
			continue
		}
		text, reason := readCapped(root, base+"/address")
		if reason != "" {
			continue
		}
		mac, err := net.ParseMAC(string(bytes.TrimSpace([]byte(text))))
		if err != nil {
			continue
		}
		wireless := exists(root, base+"/wireless") || exists(root, base+"/phy80211")
		if countsMAC("linux", wireless, mac) {
			macs = append(macs, mac.String())
		}
	}
	return macs
}
