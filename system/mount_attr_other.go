//go:build !windows && !darwin

package system

// mountAttributeSupported reports that every mount attribute has a meaning
// here. See ErrMountAttributeUnsupported in mount.go.
func mountAttributeSupported(string) error { return nil }
