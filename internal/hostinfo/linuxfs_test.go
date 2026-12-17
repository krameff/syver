package hostinfo

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeFile writes body to root/rel, making its directories.
func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
}

// mkdir makes root/rel. A plain directory stands in for the device, wireless
// and phy80211 symlinks: only their existence is checked.
func mkdir(t *testing.T, root, rel string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755))
}

// nic adds an interface under root/sys/class/net.
func nic(t *testing.T, root, name, mac string, device, wireless bool) {
	t.Helper()
	base := "sys/class/net/" + name
	writeFile(t, root, base+"/address", mac+"\n")
	if device {
		mkdir(t, root, base+"/device")
	}
	if wireless {
		mkdir(t, root, base+"/wireless")
	}
}

// fakePortable is a portable with an empty environment and the given name.
func fakePortable(env map[string]string, name string) portable {
	return portable{
		getenv:   func(k string) string { return env[k] },
		hostname: NewHostnameFunc(func() (string, error) { return name, nil }),
		interfaces: func() ([]net.Interface, error) {
			return nil, nil
		},
	}
}

// TestLinuxMachineIDPreferred (T-L1): /etc/machine-id wins over the dbus id
// and the DMI UUID; the dbus id is used when /etc/machine-id is empty.
//
// REVERT-PROOF: reading var/lib/dbus/machine-id before etc/machine-id fails
// the first assertion.
func TestLinuxMachineIDPreferred(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "etc/machine-id", testMachineID+"\n")
	writeFile(t, root, "var/lib/dbus/machine-id", "0123456789abcdef0123456789abcdef\n")
	writeFile(t, root, "sys/class/dmi/id/product_uuid", testDMIUUID+"\n")
	s := collectLinuxFS(root, fakePortable(nil, "web-01"))
	assert.Equal(t, testMachineID, s.MachineID)
	assert.Equal(t, SourceMachineID, s.MachineIDSource)
	assert.Empty(t, s.DMIUUID, "not read when a machine-id exists")

	writeFile(t, root, "etc/machine-id", "")
	s = collectLinuxFS(root, fakePortable(nil, "web-01"))
	assert.Equal(t, "0123456789abcdef0123456789abcdef", s.MachineID)
}

// TestLinuxUnreadableDMIIsAbsence (T-L2): a product_uuid the user cannot read
// is absence, not an error: the id falls to the host name.
//
// REVERT-PROOF: none in syver code beyond readCapped's error path; returning
// the open error's text as a value would make DMIUUID non-empty here.
func TestLinuxUnreadableDMIIsAbsence(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes do not restrict reading on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads a mode-0000 file")
	}
	root := t.TempDir()
	writeFile(t, root, "sys/class/dmi/id/product_uuid", testDMIUUID+"\n")
	p := filepath.Join(root, "sys/class/dmi/id/product_uuid")
	require.NoError(t, os.Chmod(p, 0))
	t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
	s := collectLinuxFS(root, fakePortable(nil, "web-01"))
	assert.Empty(t, s.DMIUUID)
	assert.Contains(t, s.notes, note{SourceDMIUUID, "permission denied"})
	h := resolve(s, "", nil, "linux", "amd64")
	assert.Equal(t, SourceHostname, h.IDSource)
}

// TestLinuxHardwareNICs (T-L3): a wired NIC with a device link counts even
// with a locally administered address; docker0 and veth (no device link) never
// count; lo has an all-zero address.
//
// REVERT-PROOF: requiring a global address for wired NICs (countsMAC returning
// `global` for every OS) drops eth0.
func TestLinuxHardwareNICs(t *testing.T) {
	root := t.TempDir()
	nic(t, root, "eth0", "52:54:00:12:34:56", true, false)
	nic(t, root, "ens18", "BC:24:11:AA:BB:CC", true, false)
	nic(t, root, "docker0", "02:42:ac:11:00:01", false, false)
	nic(t, root, "veth1a2b", "be:ef:00:00:00:01", false, false)
	nic(t, root, "lo", "00:00:00:00:00:00", false, false)
	s := collectLinuxFS(root, fakePortable(nil, "web-01"))
	assert.ElementsMatch(t, []string{"52:54:00:12:34:56", "bc:24:11:aa:bb:cc"}, s.MACs)
}

// TestLinuxContainerMarkers (T-L4): each marker alone sets container; none
// clears it; cgroup v2's "0::/" alone does not.
//
// REVERT-PROOF: dropping the run/.containerenv check fails that row;
// treating every cgroup line as a container path fails the "cgroup v2" row.
func TestLinuxContainerMarkers(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, root string)
		env   map[string]string
		want  bool
	}{
		{"none", func(*testing.T, string) {}, nil, false},
		{".dockerenv", func(t *testing.T, r string) { writeFile(t, r, ".dockerenv", "") }, nil, true},
		{"run/.containerenv", func(t *testing.T, r string) { writeFile(t, r, "run/.containerenv", "") }, nil, true},
		{"container env", func(*testing.T, string) {}, map[string]string{"container": "podman"}, true},
		{"KUBERNETES_SERVICE_HOST", func(*testing.T, string) {}, map[string]string{"KUBERNETES_SERVICE_HOST": "10.0.0.1"}, true},
		{"pid 1 environ", func(t *testing.T, r string) {
			writeFile(t, r, "proc/1/environ", "PATH=/bin\x00container=lxc\x00")
		}, nil, true},
		{"pid 1 environ without it", func(t *testing.T, r string) {
			writeFile(t, r, "proc/1/environ", "PATH=/bin\x00HOME=/\x00")
		}, nil, false},
		{"cgroup v1 docker", func(t *testing.T, r string) {
			writeFile(t, r, "proc/1/cgroup", "12:cpu,cpuacct:/docker/0123abcd\n1:name=systemd:/docker/0123abcd\n")
		}, nil, true},
		{"cgroup v1 kubepods", func(t *testing.T, r string) {
			writeFile(t, r, "proc/1/cgroup", "4:memory:/kubepods/burstable/pod1\n")
		}, nil, true},
		{"cgroup v1 host", func(t *testing.T, r string) {
			writeFile(t, r, "proc/1/cgroup", "12:cpu,cpuacct:/\n1:name=systemd:/init.scope\n")
		}, nil, false},
		{"cgroup v2", func(t *testing.T, r string) { writeFile(t, r, "proc/1/cgroup", "0::/\n") }, nil, false},
		{"cgroup v2 path", func(t *testing.T, r string) {
			writeFile(t, r, "proc/1/cgroup", "0::/system.slice/containerd.service\n")
		}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			tt.setup(t, root)
			s := collectLinuxFS(root, fakePortable(tt.env, "web-01"))
			assert.Equal(t, tt.want, s.Container)
		})
	}
}

// TestLinuxContainerSkipsDMI (T-L5): in a container, a readable product_uuid
// (a rootful container reads the HOST's) is never the id.
//
// REVERT-PROOF: removing the container condition on the DMI read gives
// id-source dmi-uuid.
func TestLinuxContainerSkipsDMI(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".dockerenv", "")
	writeFile(t, root, "sys/class/dmi/id/product_uuid", testDMIUUID+"\n")
	s := collectLinuxFS(root, fakePortable(nil, "0c7647189f09"))
	assert.True(t, s.Container)
	assert.Empty(t, s.DMIUUID)
	h := resolve(s, "", nil, "linux", "amd64")
	assert.Equal(t, SourceHostname, h.IDSource)
	assert.Equal(t, "0c7647189f09", h.ID)
}

// TestLinuxWirelessNeedsGlobalMAC (T-L6): a wireless NIC with a locally
// administered (randomised) address does not count; with a global one it does.
//
// REVERT-PROOF: ignoring the wireless marker (wireless always false) makes the
// LAA wlan0 count.
func TestLinuxWirelessNeedsGlobalMAC(t *testing.T) {
	root := t.TempDir()
	nic(t, root, "wlan0", "da:a1:19:00:00:01", true, true)
	s := collectLinuxFS(root, fakePortable(nil, "laptop"))
	assert.Empty(t, s.MACs)

	root = t.TempDir()
	nic(t, root, "wlan0", "00:1a:2b:3c:4d:5e", true, true)
	s = collectLinuxFS(root, fakePortable(nil, "laptop"))
	assert.Equal(t, []string{"00:1a:2b:3c:4d:5e"}, s.MACs)

	root = t.TempDir()
	nic(t, root, "wlp2s0", "da:a1:19:00:00:01", true, false)
	mkdir(t, root, "sys/class/net/wlp2s0/phy80211")
	s = collectLinuxFS(root, fakePortable(nil, "laptop"))
	assert.Empty(t, s.MACs, "phy80211 marks wireless too")
}

// TestLinuxReadsAreCapped: a machine-id file far over the cap is read only to
// the cap, and is then not a machine-id.
func TestLinuxReadsAreCapped(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "etc/machine-id", testMachineID+strings.Repeat("\n", 2*readCap))
	text, reason := readCapped(root, "etc/machine-id")
	assert.Empty(t, reason)
	assert.Len(t, text, readCap)
}
