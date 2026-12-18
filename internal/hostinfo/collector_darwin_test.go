//go:build darwin

package hostinfo

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/internal/doctest"
)

var hex32 = regexp.MustCompile(`^[0-9a-f]{32}$`)

// TestDarwinCollectorLive (T-D2): on a real Mac (CI's macos-latest), the id
// comes from the platform UUID through /usr/sbin/ioreg, there is no
// container, and the documented command gives the platform UUID the id is
// derived from. It logs which interfaces counted and which did not, by name.
// No identifier is printed.
//
// REVERT-PROOF: pointing ioregPath at a path that does not exist makes
// id-source fall to hostname.
func TestDarwinCollectorLive(t *testing.T) {
	if _, err := os.Stat(ioregPath); err != nil {
		t.Fatalf("%s: %v", ioregPath, err)
	}
	quietLog(t)
	s := newCollector().collect(context.Background())
	h := resolve(s, "", nil, runtime.GOOS, runtime.GOARCH)
	assert.Equal(t, SourcePlatformUUID, h.IDSource)
	assert.Regexp(t, hex32, h.ID)
	assert.False(t, h.Container)
	assert.Contains(t, h.FingerprintSignals, "machine-id")
	assert.Len(t, h.Fingerprint, 64)

	_, counted, skipped := darwinMACs(defaultPortable())
	t.Logf("interfaces counted: %v; skipped: %v; fingerprint-signals %v", counted, skipped, h.FingerprintSignals)

	// The documented shell command that prints the platform UUID the id is
	// derived from, as a reader copies it.
	out, err := exec.Command("sh", "-c", doctest.Block(t, "docs/host-identity.md", "src-macos")).Output()
	require.NoError(t, err)
	uuid := strings.TrimSpace(string(out))
	assert.Equal(t, 36, len(uuid), "the documented command prints a UUID")
	assert.True(t, appSpecificID(uuid) == h.ID, "the recipe on the documented platform UUID gives host.id")
}
