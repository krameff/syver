package system

import (
	"fmt"
	"os/exec"
	"path"
	"strings"
)

// toolDirList is the only place the package version comparer looks for the
// host tool it runs: a colon-separated list of absolute directories, searched
// in order. PATH is never consulted, so whoever sets Syver's environment
// cannot put a different rpm, dpkg, apk or vercmp in front of the real one.
// Every image the comparer is tested in has its tool in one of these.
//
// A var, not a const, so tests can point it at a directory of shims. Only
// tests in this package write it, and only from tests that are not parallel.
var toolDirList = "/usr/bin:/bin:/usr/sbin:/sbin"

// findTool returns the absolute path of the first executable called name in
// toolDirList. An entry that is not an absolute path is skipped. The error
// wraps exec.ErrNotFound, as a PATH lookup's would.
func findTool(name string) (string, error) {
	for _, dir := range strings.Split(toolDirList, ":") {
		if !path.IsAbs(dir) {
			continue
		}
		// A name containing a slash is tried as it stands: LookPath does not
		// search PATH for it, it only checks that it is an executable file.
		if p, err := exec.LookPath(path.Join(dir, name)); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s: not found in %s: %w", name, toolDirList, exec.ErrNotFound)
}
