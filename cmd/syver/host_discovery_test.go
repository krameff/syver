package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/outputs"
)

// TestMainDiscoversHostOnlyForTheHostBlock: the real binary, on this host,
// runs host discovery exactly once for each format that writes the host block,
// and never for one that does not, nor with -o exclude_host. Discovery logs
// its summary line at DEBUG every time it runs, and the fallback WARN for an
// OS identifier that could not be read comes from the same place, so a run
// with no summary line cannot log that WARN either. Each "never" run is also
// made at the default log level and must print no WARN at all.
//
// The discovery format is left out: it returns before the host is considered.
//
// REVERT-PROOF: making hostAndRun (internal/syver/validate.go) call
// discoverHost before its WritesHostBlock check fails every row: the "never"
// rows discover once, the others twice.
func TestMainDiscoversHostOnlyForTheHostBlock(t *testing.T) {
	clearHostEnv(t)
	const spec = "matching:\n  host-ok:\n    content: a\n    matches: a\n"
	const summary = "[DEBUG] host identity: id-source "
	type row struct {
		args []string
		want int // discoveries
	}
	var rows []row
	writes := 0
	for _, format := range outputs.Outputers() {
		switch {
		case format == "discovery":
		case outputs.WritesHostBlock(format):
			writes++
			rows = append(rows, row{[]string{"-f", format}, 1}, row{[]string{"-f", format, "-o", "exclude_host"}, 0})
		default:
			rows = append(rows, row{[]string{"-f", format}, 0})
		}
	}
	// The registry must still have formats of both kinds, or the test checks
	// nothing on one side.
	require.Equal(t, 3, writes, "json, structured and junit write the host block")
	require.GreaterOrEqual(t, len(rows)-writes, 4)

	for _, r := range rows {
		t.Run(strings.Join(r.args, " "), func(t *testing.T) {
			t.Parallel()
			_, stderr, code := runMainStdin(t, strings.NewReader(spec), append([]string{"-L", "DEBUG", "-g", "-", "validate"}, r.args...)...)
			require.Equal(t, 0, code, "stderr:\n%s", stderr)
			assert.Equal(t, r.want, strings.Count(stderr, summary), "host discoveries, stderr:\n%s", stderr)
			if r.want == 0 {
				assert.NotContains(t, stderr, "host identity:")
				_, stderr, code = runMainStdin(t, strings.NewReader(spec), append([]string{"-g", "-", "validate"}, r.args...)...)
				require.Equal(t, 0, code, "stderr:\n%s", stderr)
				assert.NotContains(t, stderr, "[WARN]")
			}
		})
	}
}
