//go:build !darwin

package system

import "github.com/shirou/gopsutil/v4/process"

// platformProcessName is gopsutil's name for the process. See
// process_name_darwin.go for macOS.
func platformProcessName(p *process.Process) (string, error) {
	return p.Name()
}
