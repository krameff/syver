//go:build darwin

package system

// kernelParamUnsupported is kernel-param's answer on macOS, which has no
// /proc/sys. The sentinel's own text points Windows users at registry:, so
// macOS gets its own wording that still matches it. This file becomes the
// sysctl reader when macOS support lands.
func kernelParamUnsupported() error {
	return unsupportedErr("kernel-param: not supported on macOS yet; Syver does not read sysctl", ErrKernelParamUnsupported)
}
