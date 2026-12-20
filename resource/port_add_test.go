package resource

import (
	"context"
	"errors"
	"testing"

	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
	"gotest.tools/v3/assert"
)

// listeningFakePort is a system.Port whose Listening and IP answer separately.
type listeningFakePort struct {
	name         string
	listening    bool
	listeningErr error
	ip           []string
	ipErr        error
}

func (f listeningFakePort) Port() string             { return f.name }
func (f listeningFakePort) Exists() (bool, error)    { return f.Listening() }
func (f listeningFakePort) Listening() (bool, error) { return f.listening, f.listeningErr }
func (f listeningFakePort) IP() ([]string, error)    { return f.ip, f.ipErr }
func (f listeningFakePort) PID() ([]int, error)      { return nil, nil }
func fakePortSystem(p listeningFakePort) *system.System {
	return &system.System{NewPort: func(context.Context, string, *system.System, util.Config) system.Port { return p }}
}

// `syver add port` refuses every Listening() error, not only an unknown
// network: a socket table it could not read must not become `listening: false`
// in the file. NewPort itself still discards the error, which is what lets
// autoadd carry on.
//
// REVERT-PROOF: restore the closure's errors.Is(err, system.ErrUnknownPortNetwork)
// test, and the plain-error case returns a resource with listening false.
func TestAddPortRefusesListeningError(t *testing.T) {
	desc, ok := DescriptorByKey(PortResourceKey)
	assert.Assert(t, ok)

	for _, lerr := range []error{
		errors.New("not implemented yet"),
		system.ErrUnknownPortNetwork,
	} {
		res, err := desc.AppendSys(fakePortSystem(listeningFakePort{name: "tcp:22", listeningErr: lerr}), "tcp:22", util.Config{})
		assert.Assert(t, errors.Is(err, lerr), "AppendSys error = %v, want %v", err, lerr)
		assert.Assert(t, res == nil, "AppendSys returned a resource %#v with a Listening error", res)
	}

	res, err := desc.AppendSys(fakePortSystem(listeningFakePort{name: "tcp:22", listening: true, ipErr: errors.New("no ip")}), "tcp:22", util.Config{})
	assert.NilError(t, err)
	p, ok := res.(*Port)
	assert.Assert(t, ok, "AppendSys returned %T", res)
	assert.Equal(t, p.Listening, matcher(true))
	assert.Assert(t, p.IP == nil, "ip = %v; want it omitted when IP() errors", p.IP)

	// The autoadd contract: NewPort keeps going.
	n, err := NewPort(listeningFakePort{name: "tcp:22", listeningErr: errors.New("not implemented yet")}, util.Config{})
	assert.NilError(t, err)
	assert.Equal(t, n.Listening, matcher(false))
}
