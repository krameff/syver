package resource

import (
	"context"
	"sync"
	"testing"

	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// ctxRecorder keeps every context a system constructor was given.
type ctxRecorder struct {
	mu   sync.Mutex
	ctxs []context.Context
}

func (r *ctxRecorder) record(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ctxs = append(r.ctxs, ctx)
}

func (r *ctxRecorder) seen() []context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]context.Context(nil), r.ctxs...)
}

// newRecordingSystem is newConformanceSystem with every constructor recording
// the context it receives. A fresh one per Validate: System caches the package
// inventory, so a shared one would answer the second call without asking.
func newRecordingSystem(rec *ctxRecorder) *system.System {
	sys := newConformanceSystem()
	newPackage, newFile, newAddr, newPort := sys.NewPackage, sys.NewFile, sys.NewAddr, sys.NewPort
	newService, newUser, newGroup, newCommand := sys.NewService, sys.NewUser, sys.NewGroup, sys.NewCommand
	newDNS, newProcess, newSyverfile, newKernelParam := sys.NewDNS, sys.NewProcess, sys.NewSyverfile, sys.NewKernelParam
	newMount, newInterface, newHTTP, newRegistry := sys.NewMount, sys.NewInterface, sys.NewHTTP, sys.NewRegistry
	newInventory := sys.NewPackageInventory

	sys.NewPackage = func(ctx context.Context, k string, s *system.System, c util.Config) system.Package {
		rec.record(ctx)
		return newPackage(ctx, k, s, c)
	}
	sys.NewFile = func(ctx context.Context, k string, s *system.System, c util.Config) system.File {
		rec.record(ctx)
		return newFile(ctx, k, s, c)
	}
	sys.NewAddr = func(ctx context.Context, k string, s *system.System, c util.Config) system.Addr {
		rec.record(ctx)
		return newAddr(ctx, k, s, c)
	}
	sys.NewPort = func(ctx context.Context, k string, s *system.System, c util.Config) system.Port {
		rec.record(ctx)
		return newPort(ctx, k, s, c)
	}
	sys.NewService = func(ctx context.Context, k string, s *system.System, c util.Config) system.Service {
		rec.record(ctx)
		return newService(ctx, k, s, c)
	}
	sys.NewUser = func(ctx context.Context, k string, s *system.System, c util.Config) system.User {
		rec.record(ctx)
		return newUser(ctx, k, s, c)
	}
	sys.NewGroup = func(ctx context.Context, k string, s *system.System, c util.Config) system.Group {
		rec.record(ctx)
		return newGroup(ctx, k, s, c)
	}
	sys.NewCommand = func(ctx context.Context, k string, s *system.System, c util.Config) system.Command {
		rec.record(ctx)
		return newCommand(ctx, k, s, c)
	}
	sys.NewDNS = func(ctx context.Context, k string, s *system.System, c util.Config) system.DNS {
		rec.record(ctx)
		return newDNS(ctx, k, s, c)
	}
	sys.NewProcess = func(ctx context.Context, k string, s *system.System, c util.Config) system.Process {
		rec.record(ctx)
		return newProcess(ctx, k, s, c)
	}
	sys.NewSyverfile = func(ctx context.Context, k string, s *system.System, c util.Config) system.Syverfile {
		rec.record(ctx)
		return newSyverfile(ctx, k, s, c)
	}
	sys.NewKernelParam = func(ctx context.Context, k string, s *system.System, c util.Config) system.KernelParam {
		rec.record(ctx)
		return newKernelParam(ctx, k, s, c)
	}
	sys.NewMount = func(ctx context.Context, k string, s *system.System, c util.Config) system.Mount {
		rec.record(ctx)
		return newMount(ctx, k, s, c)
	}
	sys.NewInterface = func(ctx context.Context, k string, s *system.System, c util.Config) system.Interface {
		rec.record(ctx)
		return newInterface(ctx, k, s, c)
	}
	sys.NewHTTP = func(ctx context.Context, k string, s *system.System, c util.Config) system.HTTP {
		rec.record(ctx)
		return newHTTP(ctx, k, s, c)
	}
	sys.NewRegistry = func(ctx context.Context, k string, s *system.System, c util.Config) system.Registry {
		rec.record(ctx)
		return newRegistry(ctx, k, s, c)
	}
	sys.NewPackageInventory = func(ctx context.Context) (system.PackageInventory, error) {
		rec.record(ctx)
		return newInventory(ctx)
	}
	return sys
}

// prepareForContext gives the types whose Validate stops before reaching the
// system on a zero-value entry the smallest entry that does reach it.
var prepareForContext = map[string]func(Resource){
	// The key must name a package manager and installed is required; the fake
	// inventory is rpm.
	PkgBaselineResourceKey: func(r Resource) {
		b := r.(*PkgBaseline)
		b.SetID("rpm")
		b.Installed = map[string]any{"consist-of": []any{}}
	},
}

// neverReachesSystem lists the types whose Validate never calls a system
// constructor: gossfile's Validate is always empty, and matching compares
// values it already holds.
var neverReachesSystem = map[string]bool{
	SyverFileResourceKey: true,
	MatchingResourceKey:  true,
}

// Every type's Validate hands the caller's context to the system constructor,
// so cancelling a run reaches whatever the check is doing, and tolerates a nil
// context. Driven by Descriptors(), so a new type is covered without being
// listed. Before, only command: had a cancellation test and a nil-context test.
func TestEveryResourceValidatePassesContext(t *testing.T) {
	for key, d := range Descriptors() {
		t.Run(key, func(t *testing.T) {
			newEntry := func() Resource {
				r := d.New()
				r.SetID("context-conformance-" + key)
				if prep, ok := prepareForContext[key]; ok {
					prep(r)
				}
				return r
			}

			t.Run("cancelled", func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				rec := &ctxRecorder{}
				newEntry().Validate(ctx, newRecordingSystem(rec))
				seen := rec.seen()
				if neverReachesSystem[key] {
					if len(seen) != 0 {
						t.Fatalf("%s reached a system constructor %d times; remove it from neverReachesSystem", key, len(seen))
					}
					return
				}
				if len(seen) == 0 {
					t.Fatal("Validate reached no system constructor; wrap the new one in newRecordingSystem")
				}
				for i, got := range seen {
					if got == nil || got.Err() == nil {
						t.Fatalf("constructor call %d got a context that is not cancelled (%v); Validate is not passing the caller's context", i, got)
					}
				}
			})

			t.Run("nil", func(t *testing.T) {
				rec := &ctxRecorder{}
				func() {
					defer func() {
						if p := recover(); p != nil {
							t.Fatalf("Validate(nil, ...) panicked: %v", p)
						}
					}()
					newEntry().Validate(nil, newRecordingSystem(rec)) //nolint:staticcheck // nil ctx is the point
				}()
				for i, got := range rec.seen() {
					if got == nil {
						t.Fatalf("constructor call %d got a nil context; Validate must substitute context.Background()", i)
					}
				}
			})
		})
	}
}
