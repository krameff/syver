//go:build !windows

package system

import "os/user"

// lookupAbsenceIsPlatformSpecific is the non-Windows half of the pair. On Unix,
// os/user returns UnknownUserError / UnknownGroupError for an account that does
// not exist, which the shared classifiers already handle, so there is nothing
// platform-specific to add here. See user_lookup_windows.go for why Windows
// needs its own answer.
func lookupAbsenceIsPlatformSpecific(err error) bool {
	return false
}

// lookupUserAccount and lookupGroupAccount are os/user's Lookup and
// LookupGroup. Only Windows has an account that is the other kind to report
// as absent; see user_lookup_windows.go.
func lookupUserAccount(name string) (*user.User, error) { return user.Lookup(name) }

func lookupGroupAccount(name string) (*user.Group, error) { return user.LookupGroup(name) }
