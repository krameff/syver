//go:build darwin

package system

// mountAttributeSupported refuses opts and vfs-opts on macOS. The mount table
// Syver reads there (statfs, through moby/sys/mountinfo) carries no options,
// so both used to read as [], and `not: {contain-element: ro}` passed on the
// read-only system volume. exists, source, filesystem and usage are read and
// unaffected. This file is deleted when macOS support reads the statfs flags.
func mountAttributeSupported(name string) error {
	switch name {
	case "opts", "vfs-opts":
		return unsupportedErr("mount: "+name+" is not supported on macOS yet", ErrMountAttributeUnsupported)
	}
	return nil
}
