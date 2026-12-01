//go:build !linux && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris

package system

import "context"

// Off Linux and the BSDs there is no directory lookup behind os/user: darwin's
// os/user already asks Directory Services through libc, and Windows' asks the
// domain. See user_directory_nss.go.

func directoryPasswd(context.Context, string) ([]string, error) { return nil, nil }

func directoryGroup(context.Context, string) ([]string, error) { return nil, nil }
