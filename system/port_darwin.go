//go:build darwin

package system

// portsSupported reports that Syver cannot read the macOS socket table yet.
// gopsutil's own answer there is "not implemented yet" once per protocol
// query, four times over; one line that names the platform reads better.
// Deleted when macOS support lands.
func portsSupported() error { return ErrPortUnsupported }
