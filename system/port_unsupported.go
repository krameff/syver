package system

import "errors"

// ErrPortUnsupported is what every port: check, `syver add port` and the
// autoadd port lookup report on macOS, where Syver does not read the socket
// table yet (port_darwin.go). Its own text is the message. It is declared here,
// untagged, because autoadd's classifier (resource/resource_map.go) names it on
// every platform; this file and port_darwin.go's guard go when macOS support
// lands.
var ErrPortUnsupported = errors.New("port: not supported on macOS yet; Syver does not read the socket table")
