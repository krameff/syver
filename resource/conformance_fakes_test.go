package resource

import (
	"context"
	"io"
	"strings"

	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// This file is the FEAT-007 T-2 "shared system.System fake": one place that
// wires a fully-populated *system.System, instead of hand-rolling
// per-field structs. It's used by the conformance suite (conformance_test.go),
// which drives generically off Descriptors() and so needs every New<Type>
// field wired at once, not just one at a time.
//
// The existing single-field pattern in port_test.go/process_test.go
// (newFakePort, newFakeProcess) stays as-is deliberately: those tests need
// per-scenario configurable return values (a specific PID list, a specific
// error) to exercise specific Validate() branches, which a shared minimal
// fake set isn't the right tool for. This file's fakes return fixed values
// -- good enough for "does every registered type's Validate() run without
// error and respect Skip", which is all the conformance suite needs -- or,
// through newTaintedSystem, one payload string for every text result, which
// is what the add-escaping tests (template_escape_test.go) need.

// taint is the one field every fake below carries. Empty, a fake returns its
// fixed value. Set (newTaintedSystem), every string, []string, map and
// io.Reader result is the payload instead, the identity methods (Command(),
// Path(), Key(), Name(), ...) included, because a resource's ID comes from
// the system object, not from the key it was asked for; an attribute that
// returns an "unsupported" error untainted returns the payload with no error.
type taint string

func (t taint) str(def string) string {
	if t != "" {
		return string(t)
	}
	return def
}

func (t taint) strs(def []string) []string {
	if t != "" {
		return []string{string(t)}
	}
	return def
}

func (t taint) reader(def string) io.Reader { return strings.NewReader(t.str(def)) }

// strErr is a string attribute the untainted fake cannot report.
func (t taint) strErr(unsupported error) (string, error) {
	if t != "" {
		return string(t), nil
	}
	return "", unsupported
}

type conformanceAddr struct{ taint }

func (f conformanceAddr) Address() string          { return f.str("addr-fake") }
func (f conformanceAddr) Exists() (bool, error)    { return true, nil }
func (f conformanceAddr) Reachable() (bool, error) { return true, nil }

type conformanceInterface struct{ taint }

func (f conformanceInterface) Name() string             { return f.str("interface-fake") }
func (f conformanceInterface) Exists() (bool, error)    { return true, nil }
func (f conformanceInterface) Addrs() ([]string, error) { return f.strs([]string{"127.0.0.1"}), nil }
func (f conformanceInterface) MTU() (int, error)        { return 1500, nil }

type conformanceService struct{ taint }

func (f conformanceService) Service() string              { return f.str("service-fake") }
func (f conformanceService) Exists() (bool, error)        { return true, nil }
func (f conformanceService) Enabled() (bool, error)       { return true, nil }
func (f conformanceService) Running() (bool, error)       { return true, nil }
func (f conformanceService) RunLevels() ([]string, error) { return f.strs([]string{}), nil }

// FEAT-019. Answered as a non-systemd host would, so generated_empty_test.go also
// proves a generator does not emit `masked:` for a host that cannot report it.
func (f conformanceService) Masked() (bool, error) { return false, system.ErrServiceMaskedUnsupported }

// FEAT-014's Windows-only attributes. This fake answers them as an unsupported
// platform would, which is what keeps generated_empty_test.go honest: a generator
// that emitted `dependencies: []` for a host that cannot report them would be
// caught rather than shipped.
func (f conformanceService) StartType() (string, error) {
	return f.strErr(system.ErrServiceWindowsAttrUnsupported)
}
func (f conformanceService) DelayedStart() (bool, error) {
	return false, system.ErrServiceWindowsAttrUnsupported
}
func (f conformanceService) RunAs() (string, error) {
	return f.strErr(system.ErrServiceWindowsAttrUnsupported)
}
func (f conformanceService) Dependencies() ([]string, error) {
	if f.taint != "" {
		return f.strs(nil), nil
	}
	return nil, system.ErrServiceWindowsAttrUnsupported
}
func (f conformanceService) DisplayName() (string, error) {
	return f.strErr(system.ErrServiceWindowsAttrUnsupported)
}
func (f conformanceService) Pid() (int, error) { return 0, system.ErrServiceWindowsAttrUnsupported }

type conformanceCommand struct{ taint }

func (f conformanceCommand) Command() string          { return f.str("command-fake") }
func (f conformanceCommand) Exists() (bool, error)    { return true, nil }
func (f conformanceCommand) ExitStatus() (int, error) { return 0, nil }
func (f conformanceCommand) Stdout() (io.Reader, error) {
	return f.reader(""), nil
}
func (f conformanceCommand) Stderr() (io.Reader, error) {
	return f.reader(""), nil
}

type conformanceGroup struct{ taint }

func (f conformanceGroup) Groupname() string     { return f.str("group-fake") }
func (f conformanceGroup) Exists() (bool, error) { return true, nil }
func (f conformanceGroup) GID() (int, error)     { return 0, nil }

type conformanceHTTP struct{ taint }

func (f conformanceHTTP) HTTP() string         { return f.str("http-fake") }
func (f conformanceHTTP) Status() (int, error) { return 200, nil }
func (f conformanceHTTP) Headers() (io.Reader, error) {
	return f.reader(""), nil
}
func (f conformanceHTTP) Body() (io.Reader, error) {
	return f.reader(""), nil
}
func (f conformanceHTTP) Exists() (bool, error)     { return true, nil }
func (f conformanceHTTP) SetAllowInsecure(bool)     {}
func (f conformanceHTTP) SetNoFollowRedirects(bool) {}
func (f conformanceHTTP) Close() error              { return nil }

type conformanceKernelParam struct{ taint }

func (f conformanceKernelParam) Key() string            { return f.str("kernel-param-fake") }
func (f conformanceKernelParam) Exists() (bool, error)  { return true, nil }
func (f conformanceKernelParam) Value() (string, error) { return f.str("1"), nil }

type conformanceFile struct{ taint }

func (f conformanceFile) Path() string          { return f.str("file-fake") }
func (f conformanceFile) Exists() (bool, error) { return true, nil }
func (f conformanceFile) Contents() (io.Reader, error) {
	return f.reader(""), nil
}
func (f conformanceFile) Mode() (string, error)     { return f.str("0644"), nil }
func (f conformanceFile) Size() (int, error)        { return 0, nil }
func (f conformanceFile) Filetype() (string, error) { return f.str("file"), nil }
func (f conformanceFile) Owner() (string, error)    { return f.str("root"), nil }
func (f conformanceFile) Uid() (int, error)         { return 0, nil }
func (f conformanceFile) Group() (string, error)    { return f.str("root"), nil }
func (f conformanceFile) Gid() (int, error)         { return 0, nil }
func (f conformanceFile) LinkedTo() (string, error) { return f.str(""), nil }
func (f conformanceFile) Md5() (string, error)      { return f.str(""), nil }
func (f conformanceFile) Sha256() (string, error)   { return f.str(""), nil }
func (f conformanceFile) Sha512() (string, error)   { return f.str(""), nil }
func (f conformanceFile) Acl() ([]string, error)    { return f.strs(nil), nil }
func (f conformanceFile) AclSid() ([]string, error) { return f.strs(nil), nil }

type conformanceMount struct{ taint }

func (f conformanceMount) MountPoint() string          { return f.str("mount-fake") }
func (f conformanceMount) Exists() (bool, error)       { return true, nil }
func (f conformanceMount) Opts() ([]string, error)     { return f.strs([]string{}), nil }
func (f conformanceMount) VfsOpts() ([]string, error)  { return f.strs([]string{}), nil }
func (f conformanceMount) Source() (string, error)     { return f.str(""), nil }
func (f conformanceMount) Filesystem() (string, error) { return f.str(""), nil }
func (f conformanceMount) Usage() (int, error)         { return 0, nil }

type conformanceProcess struct{ taint }

func (f conformanceProcess) Executable() string        { return f.str("process-fake") }
func (f conformanceProcess) Exists() (bool, error)     { return true, nil }
func (f conformanceProcess) Running() (bool, error)    { return true, nil }
func (f conformanceProcess) Pids() ([]int, error)      { return []int{1}, nil }
func (f conformanceProcess) Status() ([]string, error) { return f.strs([]string{}), nil }
func (f conformanceProcess) User() ([]string, error)   { return f.strs([]string{}), nil }

type conformancePackage struct{ taint }

func (f conformancePackage) Name() string                { return f.str("package-fake") }
func (f conformancePackage) Exists() (bool, error)       { return true, nil }
func (f conformancePackage) Installed() (bool, error)    { return true, nil }
func (f conformancePackage) Versions() ([]string, error) { return f.strs([]string{}), nil }

type conformanceRegistry struct{ taint }

func (f conformanceRegistry) Key() string            { return f.str("registry-fake") }
func (f conformanceRegistry) Exists() (bool, error)  { return true, nil }
func (f conformanceRegistry) Value() (string, error) { return f.str(""), nil }
func (f conformanceRegistry) Type() (string, error)  { return f.str(""), nil }
func (f conformanceRegistry) SetView(string) error   { return nil }

type conformancePort struct{ taint }

func (f conformancePort) Port() string             { return f.str("port-fake") }
func (f conformancePort) Exists() (bool, error)    { return true, nil }
func (f conformancePort) Listening() (bool, error) { return true, nil }
func (f conformancePort) IP() ([]string, error)    { return f.strs([]string{}), nil }
func (f conformancePort) PID() ([]int, error)      { return []int{}, nil }

type conformanceSyverfile struct{ taint }

func (f conformanceSyverfile) Path() string          { return f.str("syverfile-fake") }
func (f conformanceSyverfile) Exists() (bool, error) { return true, nil }

type conformanceUser struct{ taint }

func (f conformanceUser) Username() string          { return f.str("user-fake") }
func (f conformanceUser) Exists() (bool, error)     { return true, nil }
func (f conformanceUser) UID() (int, error)         { return 0, nil }
func (f conformanceUser) GID() (int, error)         { return 0, nil }
func (f conformanceUser) Groups() ([]string, error) { return f.strs([]string{}), nil }
func (f conformanceUser) Home() (string, error)     { return f.str("/home/fake"), nil }
func (f conformanceUser) Shell() (string, error)    { return f.str("/bin/bash"), nil }

type conformanceDNS struct{ taint }

func (f conformanceDNS) Host() string              { return f.str("dns-fake") }
func (f conformanceDNS) Addrs() ([]string, error)  { return f.strs([]string{}), nil }
func (f conformanceDNS) Resolvable() (bool, error) { return true, nil }
func (f conformanceDNS) Exists() (bool, error)     { return true, nil }
func (f conformanceDNS) Server() string            { return f.str("") }
func (f conformanceDNS) Qtype() string             { return f.str("") }

type conformanceInventory struct{ taint }

func (f conformanceInventory) Manager() string { return f.str("rpm") }
func (f conformanceInventory) Packages() (map[string][]string, error) {
	if f.taint != "" {
		return map[string][]string{string(f.taint): {string(f.taint)}}, nil
	}
	return map[string][]string{"package-fake": {"1.0-1"}}, nil
}

// newConformanceSystem builds a *system.System with every New<Type> field
// wired to one of the fakes above, ignoring the key/config arguments
// entirely -- good enough for "run Validate() and check Skip is honoured",
// which is all the conformance suite (T-1) needs from it.
func newConformanceSystem() *system.System { return newFakeSystem("") }

// newTaintedSystem is newConformanceSystem with every text result, the
// identity methods included, replaced by payload (see taint).
func newTaintedSystem(payload string) *system.System { return newFakeSystem(taint(payload)) }

func newFakeSystem(t taint) *system.System {
	return &system.System{
		NewPackage: func(context.Context, string, *system.System, util.Config) system.Package {
			return conformancePackage{t}
		},
		NewFile: func(context.Context, string, *system.System, util.Config) system.File { return conformanceFile{t} },
		NewAddr: func(context.Context, string, *system.System, util.Config) system.Addr { return conformanceAddr{t} },
		NewPort: func(context.Context, string, *system.System, util.Config) system.Port { return conformancePort{t} },
		NewService: func(context.Context, string, *system.System, util.Config) system.Service {
			return conformanceService{t}
		},
		NewUser:  func(context.Context, string, *system.System, util.Config) system.User { return conformanceUser{t} },
		NewGroup: func(context.Context, string, *system.System, util.Config) system.Group { return conformanceGroup{t} },
		NewCommand: func(context.Context, string, *system.System, util.Config) system.Command {
			return conformanceCommand{t}
		},
		NewDNS: func(context.Context, string, *system.System, util.Config) system.DNS { return conformanceDNS{t} },
		NewProcess: func(context.Context, string, *system.System, util.Config) system.Process {
			return conformanceProcess{t}
		},
		NewSyverfile: func(context.Context, string, *system.System, util.Config) system.Syverfile {
			return conformanceSyverfile{t}
		},
		NewKernelParam: func(context.Context, string, *system.System, util.Config) system.KernelParam {
			return conformanceKernelParam{t}
		},
		NewMount: func(context.Context, string, *system.System, util.Config) system.Mount { return conformanceMount{t} },
		NewInterface: func(context.Context, string, *system.System, util.Config) system.Interface {
			return conformanceInterface{t}
		},
		NewHTTP: func(context.Context, string, *system.System, util.Config) system.HTTP { return conformanceHTTP{t} },
		NewRegistry: func(context.Context, string, *system.System, util.Config) system.Registry {
			return conformanceRegistry{t}
		},
		NewPackageInventory: func(context.Context) (system.PackageInventory, error) {
			return conformanceInventory{t}, nil
		},
	}
}
