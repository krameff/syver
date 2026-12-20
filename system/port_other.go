//go:build !darwin

package system

// portsSupported reports that GetPorts can ask gopsutil for the socket table.
// See port_darwin.go.
func portsSupported() error { return nil }
