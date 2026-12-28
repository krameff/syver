//go:build !darwin

package system

// portsSupported reports that GetPorts can read the socket table
// (port_conns_windows.go, port_conns_other.go). See port_darwin.go.
func portsSupported() error { return nil }
