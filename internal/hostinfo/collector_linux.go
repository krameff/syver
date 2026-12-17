//go:build linux

package hostinfo

import "context"

// linuxCollector reads the real root. Everything it does is in linuxfs.go,
// untagged, so it is tested on every OS against a fake root.
type linuxCollector struct{}

func newCollector() collector { return linuxCollector{} }

func (linuxCollector) collect(context.Context) Signals {
	return collectLinuxFS("/", defaultPortable())
}
