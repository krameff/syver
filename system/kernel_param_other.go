//go:build !darwin

package system

// kernelParamUnsupported is kernel-param's answer on a host with no /proc/sys:
// Windows, or a locked-down Linux container. See kernel_param_darwin.go for
// macOS.
func kernelParamUnsupported() error { return ErrKernelParamUnsupported }
