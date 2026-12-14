//go:build linux || freebsd || netbsd || openbsd || dragonfly || solaris

package syver

import (
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/krameff/syver/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// `syver add user` on an account only the directory knows writes what the
// directory says, not `exists: false`. Fake getent and id stand in for the
// directory.
func TestAddUserDirectoryOnly(t *testing.T) {
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	dir := t.TempDir()
	getent := "#!/bin/sh\n" +
		"case \"$*\" in\n" +
		"\"passwd syvernssadd\") printf '%s\\n' 'syvernssadd:x:5201:5202:Directory:/home/syvernssadd:/bin/zsh'; exit 0;;\n" +
		"\"group 5202\") printf '%s\\n' 'syvernssaddgrp:x:5202:'; exit 0;;\n" +
		"esac\nexit 2\n"
	id := "#!/bin/sh\n" +
		"case \"$*\" in\n" +
		"\"-G syvernssadd\") printf '%s\\n' '5202'; exit 0;;\n" +
		"esac\nexit 1\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "getent"), []byte(getent), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "id"), []byte(id), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	spec := filepath.Join(t.TempDir(), "goss.yaml")
	cfg, err := util.NewConfig()
	require.NoError(t, err)
	require.NoError(t, AddResources(spec, "User", []string{"syvernssadd"}, cfg))

	written, err := os.ReadFile(spec)
	require.NoError(t, err)
	got := string(written)
	for _, want := range []string{
		"exists: true",
		"uid: 5201",
		"gid: 5202",
		"- syvernssaddgrp",
		"home: /home/syvernssadd",
		"shell: /bin/zsh",
	} {
		assert.Contains(t, got, want)
	}
}
