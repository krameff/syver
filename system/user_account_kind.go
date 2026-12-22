package system

import (
	"errors"
	"syscall"
)

// accountLookup resolves an account name to its SID string and SID_NAME_USE,
// as LookupAccountName does on Windows.
type accountLookup func(name string) (sid string, sidType uint32, err error)

// The SIDs of the three service accounts Windows reports as well-known groups
// but os/user accepts as users: LocalSystem, LocalService and NetworkService.
const (
	sidLocalSystem    = "S-1-5-18"
	sidLocalService   = "S-1-5-19"
	sidNetworkService = "S-1-5-20"
)

// isUserSIDType reports whether os/user accepts an account with this SID and
// SID_NAME_USE as a user: a user account, or one of the three service
// accounts, which Windows types as well-known groups. It is the rule os/user's
// Windows lookup applies; isGroupSIDType is the group half. Off Windows it is
// only reached by tests.
func isUserSIDType(sid string, sidType uint32) bool {
	switch sidType {
	case sidTypeUser:
		return true
	case sidTypeWellKnownGroup:
		switch sid {
		case sidLocalSystem, sidLocalService, sidNetworkService:
			return true
		}
	}
	return false
}

// isOtherKindOfAccount reports whether err, returned by os/user when it looked
// name up as one kind of account, means that name belongs to an account of
// another kind: a group looked up as a user, a user looked up as a group, or
// the computer's own name, which resolves to its domain.
//
// On Windows os/user resolves the name first and then refuses a SID of a type
// it does not accept, with an error that wraps nothing ("user: should be user
// account type, not 4"). For a `user:` or `group:` check that name does not
// exist as the kind asked for, so it reads as absent, as a name that does not
// resolve at all does (ERROR_NONE_MAPPED, user_lookup_windows.go).
//
// The error's text is never read: Windows localises account names and the
// wording belongs to os/user. Instead the name is resolved again and its type
// compared with accepts, the rule os/user applied. A type that os/user accepts
// means the lookup failed at a later step, which is kept as an error. An
// error from the operating system (a syscall.Errno, which is what an
// unreachable domain controller gives) is never resolved again, so a slow
// failure is not paid for twice.
func isOtherKindOfAccount(name string, err error, lookup accountLookup, accepts func(sid string, sidType uint32) bool) bool {
	if err == nil {
		return false
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return false
	}
	sid, sidType, lerr := lookup(name)
	if lerr != nil {
		return false
	}
	return !accepts(sid, sidType)
}

// acceptsGroup adapts isGroupSIDType to isOtherKindOfAccount's accepts.
func acceptsGroup(_ string, sidType uint32) bool {
	return isGroupSIDType(sidType)
}
