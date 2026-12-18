//go:build !linux && !windows && !darwin

package hostinfo

import "context"

// otherCollector serves every OS without a collector of its own: the host
// name is the only signal, so the id is the host name.
type otherCollector struct{}

func newCollector() collector { return otherCollector{} }

func (otherCollector) collect(context.Context) Signals {
	var s Signals
	s.skip("machine-id", "not supported on this OS")
	s.skip("mac", "not supported on this OS")
	s.hostnameSignal(defaultPortable())
	return s
}
