package syver

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// unreadablePort is a system.Port whose every read returns err, as DefPort
// does on a host whose socket table Syver cannot read.
type unreadablePort struct {
	name string
	err  error
}

func (p unreadablePort) Port() string             { return p.name }
func (p unreadablePort) Exists() (bool, error)    { return false, p.err }
func (p unreadablePort) Listening() (bool, error) { return false, p.err }
func (p unreadablePort) IP() ([]string, error)    { return nil, p.err }
func (p unreadablePort) PID() ([]int, error)      { return nil, p.err }

// otherServiceMethods names the embedded interface so its field does not
// collide with the Service method.
type otherServiceMethods = system.Service

// erroringService is a system.Service whose first reads return err. Only the
// methods resource.NewService reaches before it fails are implemented; the
// embedded nil interface panics if anything else is called.
type erroringService struct {
	otherServiceMethods
	label string
	err   error
}

func (s erroringService) Service() string        { return s.label }
func (s erroringService) Exists() (bool, error)  { return false, s.err }
func (s erroringService) Enabled() (bool, error) { return false, s.err }
func (s erroringService) Running() (bool, error) { return false, s.err }

// platformSystem is this host with no package manager, and with port and
// service replaced by backends that fail with portErr and serviceErr.
func platformSystem(portErr, serviceErr error) *system.System {
	sys := noPackageManagerSystem("")
	sys.NewPort = func(_ context.Context, name string, _ *system.System, _ util.Config) system.Port {
		return unreadablePort{name: name, err: portErr}
	}
	sys.NewService = func(_ context.Context, name string, _ *system.System, _ util.Config) system.Service {
		return erroringService{label: name, err: serviceErr}
	}
	return sys
}

func skippingLines(logged, name, about string) int {
	n := 0
	for _, line := range strings.Split(logged, "\n") {
		if strings.Contains(line, `[WARN] autoadd: skipping "`+name+`"`) && strings.Contains(line, about) {
			n++
		}
	}
	return n
}

// autoadd tries a name as every type. A type the platform cannot read for any
// name (port and service on macOS) is skipped for that name with one warning, and a type
// that answers "the name is not one of these" from its constructor
// (ErrServiceNotFound from Enabled() on Windows) is skipped quietly. Either
// way the run goes on and writes what it found. Before, both errors stopped
// autoadd for every name.
//
// REVERT-PROOF: remove the isExpectedAbsence case from the constructor-error
// branch of AppendSysResourceIfExists and the ErrServiceNotFound runs fail
// with "service not found", writing nothing; remove the isPlatformUnsupported
// case and the ErrServiceUnsupported run fails with that error.
func TestAutoAddSkipsTypesThePlatformCannotRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses the root account, which Windows does not have")
	}
	prev := outStoreFormat
	outStoreFormat = YAML
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { outStoreFormat = prev; log.SetOutput(os.Stderr) })
	cfg, err := util.NewConfig()
	require.NoError(t, err)

	cases := []struct {
		name         string
		serviceErr   error
		serviceWarns int
	}{
		{"service not found", system.ErrServiceNotFound, 0},
		{"service unsupported", system.ErrServiceUnsupported, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logged.Reset()
			syverConfig := *NewSyverConfig()
			found, err := autoAddResource(filepath.Join(t.TempDir(), "syver.yaml"), syverConfig, "root", cfg,
				platformSystem(system.ErrPortUnsupported, tc.serviceErr))
			require.NoError(t, err)
			assert.True(t, found)
			assert.Contains(t, syverConfig.Users, "root")
			if runtime.GOOS == "linux" {
				assert.Contains(t, syverConfig.Groups, "root")
			}
			assert.Empty(t, syverConfig.Services)
			assert.Equal(t, 1, skippingLines(logged.String(), "root", system.ErrPortUnsupported.Error()), logged.String())
			assert.Equal(t, tc.serviceWarns, skippingLines(logged.String(), "root", "service"), logged.String())
		})
	}

	// A name nothing matches ends in autoadd's own error, not the service's.
	t.Run("no match", func(t *testing.T) {
		spec := filepath.Join(t.TempDir(), "syver.yaml")
		err := autoAddResources(spec, []string{"syvernosuchthing9"}, cfg, func(string) *system.System {
			return platformSystem(system.ErrPortUnsupported, system.ErrServiceNotFound)
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), `autoadd found no resource matching "syvernosuchthing9"`)
		assert.NotContains(t, err.Error(), system.ErrServiceNotFound.Error())
		assert.NoFileExists(t, spec)
	})
}

// When the socket table cannot be read, `syver autoadd <process>` adds the
// process, warns once that its ports were left out, and does not fail. Before,
// it stopped and wrote nothing, which on macOS and Windows was every time.
// Linux only: the process name is read from /proc/self/comm, as
// TestAutoAddProcessWritesMappedPortUnderBothKeys does.
//
// REVERT-PROOF: restore `return found, err` on the listPorts error and the
// call fails with the injected error, writing nothing.
func TestAutoAddProcessWithoutPorts(t *testing.T) {
	skipAutoAddOffLinux(t)
	prev, prevList := outStoreFormat, listPorts
	outStoreFormat = YAML
	injected := errors.New("syver test: socket table unreadable")
	listPorts = func() (map[string][]gnet.ConnectionStat, error) { return nil, injected }
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { outStoreFormat, listPorts = prev, prevList; log.SetOutput(os.Stderr) })

	comm, err := os.ReadFile("/proc/self/comm")
	require.NoError(t, err)
	name := strings.TrimSpace(string(comm))
	cfg, err := util.NewConfig()
	require.NoError(t, err)
	syverConfig := *NewSyverConfig()

	found, err := autoAddResource(filepath.Join(t.TempDir(), "syver.yaml"), syverConfig, name, cfg, noPackageManagerSystem(""))
	require.NoError(t, err)
	assert.True(t, found)
	assert.Contains(t, syverConfig.Processes, name)
	want := `[WARN] autoadd: adding "` + name + `" without its listening ports: ` + injected.Error()
	assert.Equal(t, 1, strings.Count(logged.String(), want), logged.String())
}
