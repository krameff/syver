//go:build darwin

package hostinfo

import (
	"bytes"
	"context"
	"os/exec"
	"time"
)

// darwinCollector reads the platform UUID from ioreg and counts the en*
// interfaces with a globally administered address. Everything but running
// ioreg is in darwinrules.go, untagged, so it is tested on every OS.
type darwinCollector struct{}

func newCollector() collector { return darwinCollector{} }

// ioregPath is run by absolute path, never through PATH.
const ioregPath = "/usr/sbin/ioreg"

// ioregOutputCap bounds the output kept from the one subprocess discovery
// runs; ioregTimeout (darwinrules.go) bounds its time.
const ioregOutputCap = 1 << 20

func (darwinCollector) collect(ctx context.Context) Signals {
	return collectDarwin(ctx, runIoreg, ioregTimeout, defaultPortable())
}

// runIoreg runs `/usr/sbin/ioreg -rd1 -c IOPlatformExpertDevice` under ctx
// with an empty environment, keeping at most 1 MiB of its output, stderr
// discarded.
func runIoreg(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, ioregPath, "-rd1", "-c", "IOPlatformExpertDevice")
	cmd.Env = []string{}
	out := &cappedBuffer{max: ioregOutputCap}
	cmd.Stdout = out
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return out.String(), nil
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
