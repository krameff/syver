//go:build windows

package resource

import (
	"testing"

	"golang.org/x/sys/windows"
)

// absentMountpoint is a drive letter the session does not have, read from
// GetLogicalDrives as the mount lookup reads GetLogicalDriveStrings.
func absentMountpoint(t *testing.T) string {
	t.Helper()
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		t.Fatalf("GetLogicalDrives: %v", err)
	}
	for i := 25; i >= 0; i-- {
		if mask&(1<<uint(i)) == 0 {
			return string(rune('A'+i)) + ":"
		}
	}
	t.Skip("every drive letter is in use")
	return ""
}

// realMountpoint is the drive Windows is installed on.
func realMountpoint(t *testing.T) string {
	t.Helper()
	dir, err := windows.GetWindowsDirectory()
	if err != nil {
		t.Fatalf("GetWindowsDirectory: %v", err)
	}
	return dir[:2]
}
