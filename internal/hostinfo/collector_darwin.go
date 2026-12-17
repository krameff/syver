//go:build darwin

package hostinfo

import (
	"bytes"
	"context"
	"os/exec"
	"time"
)

// darwinCollector reads the platform UUID from ioreg and counts the en*
// interfaces with a globally administered address. macOS has no container
// of its own: a Linux container on a Mac reports as Linux.
type darwinCollector struct{}

func newCollector() collector { return darwinCollector{} }

// ioregPath is run by absolute path, never through PATH.
const ioregPath = "/usr/sbin/ioreg"

// ioregTimeout and ioregOutputCap bound the one subprocess discovery runs.
const (
	ioregTimeout   = 2 * time.Second
	ioregOutputCap = 1 << 20
)

func (darwinCollector) collect(ctx context.Context) Signals {
	p := defaultPortable()
	var s Signals
	if u, err := readPlatformUUID(ctx); err == nil {
		s.MachineID, s.MachineIDSource = u, SourcePlatformUUID
	} else {
		s.skip(SourcePlatformUUID, "unreadable")
	}
	s.MACs, _, _ = darwinMACs(p)
	if len(s.MACs) == 0 {
		s.skip("mac", "no counted network interface")
	}
	s.hostnameSignal(p)
	return s
}

// readPlatformUUID runs `/usr/sbin/ioreg -rd1 -c IOPlatformExpertDevice`
// with an empty environment, a 2 second timeout and at most 1 MiB of output
// kept, stderr discarded, and parses IOPlatformUUID from it.
func readPlatformUUID(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, ioregTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, ioregPath, "-rd1", "-c", "IOPlatformExpertDevice")
	cmd.Env = []string{}
	out := &cappedBuffer{max: ioregOutputCap}
	cmd.Stdout = out
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return parseIOPlatformUUID(out.String())
}

// cappedBuffer keeps the first max bytes written and discards the rest, so a
// runaway subprocess cannot grow memory and is never blocked on a full pipe.
type cappedBuffer struct {
	bytes.Buffer
	max int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := c.max - c.Len(); room > 0 {
		if len(p) > room {
			c.Buffer.Write(p[:room])
		} else {
			c.Buffer.Write(p)
		}
	}
	return len(p), nil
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
