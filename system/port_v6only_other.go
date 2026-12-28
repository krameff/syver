//go:build !linux

package system

// wildcardV6Only has no reader outside Linux: every socket on [::] is
// v6onlyUnknown, so addDualStack adds none. On Windows GetPorts does not call
// it: the IPv4 table already holds them (port_conns_windows.go).
func wildcardV6Only(_ uint8) (map[uint32]v6onlyState, error) {
	return nil, nil
}
