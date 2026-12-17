package syver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/internal/doctest"
	"github.com/krameff/syver/util"
)

// writeDocSpec writes a documented spec to a new directory as syver.yaml.
func writeDocSpec(t *testing.T, body string) string {
	t.Helper()
	spec := filepath.Join(t.TempDir(), "syver.yaml")
	require.NoError(t, os.WriteFile(spec, []byte(body+"\n"), 0o600))
	return spec
}

// TestDocHostnameExamples (T-T4): the hostname template examples in the docs
// do what the docs say. On docs/host-identity.md, spec-hostname renders, on a
// host named web-01.example.com, to the spec-hostname-rendered block, and on a
// host named bad_host- fails with the error-hostname text. On
// docs/gossfile.md, gossfile-hostname renders the name as a string even when
// it reads as a number (the reason the docs quote it), and fails with an
// invalid one.
//
// REVERT-PROOF: removing the quotes around {{ hostname }} in the
// gossfile-hostname example makes the host named 123 decode as the integer
// 123, and the content assertion fails.
func TestDocHostnameExamples(t *testing.T) {
	quietLogs(t)
	prevFormat, prevFilter := outStoreFormat, currentTemplateFilter
	t.Cleanup(func() { outStoreFormat, currentTemplateFilter = prevFormat, prevFilter })

	t.Run("spec-hostname", func(t *testing.T) {
		spec := writeDocSpec(t, doctest.Block(t, "docs/host-identity.md", "spec-hostname"))

		useHostname(t, func() (string, error) { return "web-01.example.com", nil })
		c, err := util.NewConfig(util.WithSpecFile(spec))
		require.NoError(t, err)
		out, err := RenderJSON(t.Context(), c)
		require.NoError(t, err)
		want := doctest.Block(t, "docs/host-identity.md", "spec-hostname-rendered")
		assert.Equal(t, want, strings.TrimRight(out, "\n"))

		useHostname(t, func() (string, error) { return "bad_host-", nil })
		_, err = getSyverConfig(nil, "", spec, nil)
		require.Error(t, err)
		wantErr := strings.TrimPrefix(doctest.Block(t, "docs/host-identity.md", "error-hostname"), "Error: ")
		assert.Equal(t, wantErr, err.Error())
	})

	t.Run("gossfile-hostname", func(t *testing.T) {
		spec := writeDocSpec(t, doctest.Block(t, "docs/gossfile.md", "gossfile-hostname"))
		for _, name := range []string{"web-01.example.com", "123", "true"} {
			useHostname(t, func() (string, error) { return name, nil })
			cfg, err := getSyverConfig(nil, "", spec, nil)
			require.NoError(t, err, name)
			require.Len(t, cfg.Matchings, 1, name)
			for _, m := range cfg.Matchings {
				assert.Equal(t, name, m.Content, "the rendered host name %q is not the string itself", name)
			}
		}

		useHostname(t, func() (string, error) { return "bad_host-", nil })
		_, err := getSyverConfig(nil, "", spec, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `error calling hostname: hostname: the system host name "bad_host-" is not a valid host name`)
	})
}
