//go:build !windows

package resource

import "testing"

// absentMountpoint is a path that is in no mount table.
func absentMountpoint(t *testing.T) string {
	t.Helper()
	return "/syver-no-such-mountpoint-ffffffff"
}

// realMountpoint is a path that is always mounted.
func realMountpoint(t *testing.T) string {
	t.Helper()
	return "/"
}
