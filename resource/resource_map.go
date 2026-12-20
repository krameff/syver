package resource

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"strings"

	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// ResourceMap is the generic replacement for the 16 near-identical
// genny-generated per-type maps (AddrMap, FileMap, PortMap, ...) that used
// to live in resource_list.go.
//
// T is the concrete resource struct (e.g. Port). ST is the concrete
// system-side value produced while building one (e.g. system.Port) --
// carried as its own type parameter, not collapsed to `any`, specifically
// so AppendSysResourceIfExists can keep its original per-type return
// signature (some callers, e.g. add.go's process auto-add fan-out, use it).
// PT is *T, constrained to satisfy Resource, ResourceRead, SetID and
// fromSystem, which is what lets AppendSysResource/AppendSysResourceIfExists
// be written once instead of once per type.
//
// fromSystem is unexported and type-specific (one ~8-line method per type,
// in that type's own file) -- it is the one piece genny used to
// text-substitute (sys.NewPort / resource.NewPort) that Go generics cannot
// derive generically, since it has no way to pick "NewPort" off *system.System
// from the type parameter T alone.
type ResourceMap[T any, ST any, PT interface {
	*T
	Resource
	ResourceRead
	SetID(string)
	fromSystem(sys *system.System, key string, config util.Config) (ST, error)
}] map[string]*T

// AppendSysResource builds a fresh T from live system state and stores it,
// preserving Title/Meta from any existing entry under the same ID -- same
// contract as the old generated method. Every "{{" it records is escaped for
// enc (escapeAddedResource). Only tests call it: `syver add` stores through
// UpsertLive and `syver autoadd` through AppendSysResourceIfExists.
func (r ResourceMap[T, ST, PT]) AppendSysResource(sr string, sys *system.System, config util.Config, enc AddEncoding) (PT, error) {
	var t T
	res := PT(&t)
	if _, err := res.fromSystem(sys, sr, config); err != nil {
		return nil, err
	}
	// Escape before the ID is read: the key of an entry an earlier add wrote
	// is in escaped form (add reads the file raw), so the lookup below must
	// use the escaped key to find it. And before the merge: what is copied
	// from the old entry is the author's own text and must not be escaped.
	escapeAddedResource(res, enc)
	id := res.ID()
	if old, ok := r[id]; ok {
		copyTitleMeta(res, PT(old))
		readdOver(res, PT(old), enc)
	}
	r[id] = res
	return res, nil
}

// isExpectedAbsence reports whether an Exists() error means "the lookup ran and
// found nothing" rather than "the lookup could not run".
//
// This is FEAT-010's Trap 1 distinction, applied where AppendSysResourceIfExists
// needs it. Without it, warning on every Exists() error would fire on the most
// ordinary outcome there is: `syver autoadd` walking a path that simply is not a
// separate mount, or a service name that is not registered. Those are answers,
// not failures, and resource/mount.go already excludes ErrMountpointNotFound for
// exactly this reason.
//
// Anything NOT listed here is treated as a real failure and reported. That is the
// safe default: a new sentinel that should be quiet produces one noisy warning,
// whereas a new sentinel wrongly listed here would silently hide a broken lookup,
// which is the defect this whole path exists to remove.
func isExpectedAbsence(err error) bool {
	return errors.Is(err, system.ErrMountpointNotFound) ||
		errors.Is(err, system.ErrServiceNotFound) ||
		// `syver autoadd foo:bar` tries the name as every type, and "foo" is
		// not a port network. That says the name is not a port, nothing more.
		errors.Is(err, system.ErrUnknownPortNetwork)
}

// isPlatformUnsupported reports whether err says this platform cannot read the
// resource type at all, for any name: port and service on macOS until Syver
// reads the socket table and launchd. autoadd skips the type for the name and
// says why, rather than stopping the whole run. When those readers land, their
// sentinels leave this list.
func isPlatformUnsupported(err error) bool {
	return errors.Is(err, system.ErrPortUnsupported) ||
		errors.Is(err, system.ErrServiceUnsupported)
}

// AppendSysResourceIfExists is AppendSysResource, but only stores the result
// if the underlying system resource actually exists -- used by `syver
// autoadd`. The bool return reports whether it existed (and was therefore
// stored). Every "{{" it records is escaped for enc (escapeAddedResource).
func (r ResourceMap[T, ST, PT]) AppendSysResourceIfExists(sr string, sys *system.System, enc AddEncoding) (PT, ST, bool, error) {
	var t T
	res := PT(&t)
	sysRes, err := res.fromSystem(sys, sr, util.Config{})
	if err != nil {
		// `syver autoadd foo` tries the name as every type. On a host with no
		// package manager the package lookup cannot run for any name, so the
		// name is not a package here, as "foo" is not a port network; the other
		// types are still tried. `syver add package` and package: checks keep
		// the error, because they asked about a package. A name the package
		// backend refuses outright (Homebrew's names cannot hold a "/", and
		// autoadd tries paths too) is not a package either.
		if errors.Is(err, system.ErrNullPackage) || errors.Is(err, system.ErrInvalidPackageName) {
			return nil, sysRes, false, nil
		}
		// A Homebrew alias, or a name installed both as a formula and as a
		// cask, names a package Syver will not guess at. Skip it and say why,
		// as for an unreadable resource below, so the rest of the run is kept.
		var alias *system.BrewAliasError
		var ambiguous *system.BrewAmbiguousError
		if errors.As(err, &alias) || errors.As(err, &ambiguous) {
			log.Printf("[WARN] autoadd: skipping %q: %v", sr, err)
			return nil, sysRes, false, nil
		}
		// The constructor's first read can already say the name is not a
		// resource of this type: on Windows, NewService asks Enabled() first,
		// which returns ErrServiceNotFound for a name that is not a service.
		// That is the same answer Exists() gives below, and is skipped as
		// quietly; before, it stopped autoadd for every name that was not also
		// a service.
		if isExpectedAbsence(err) {
			return nil, sysRes, false, nil
		}
		// A type this platform cannot read for any name: skip it for this
		// name, and say why, as for an unreadable resource below.
		if isPlatformUnsupported(err) {
			log.Printf("[WARN] autoadd: skipping %q: %v", sr, err)
			return nil, sysRes, false, nil
		}
		// Every other error still aborts.
		return nil, sysRes, false, err
	}
	// FEAT-010 SW-10 Trap 2, RESOLVED in FEAT-013 (FEAT-011 W2-8): skip the
	// entry, and say so.
	//
	// This was the one Exists()-error-discard site left unfixed by the
	// otherwise-identical sweep applied to resource/registry.go, group.go,
	// interface.go, mount.go and user.go. Those five propagate. This one does
	// not, and the difference is deliberate: this generic fan-out backs
	// `syver autoadd` for all seven auto-addable types, so propagating would
	// abort the whole run because one resource happened to be unreadable.
	// Discovering nine resources and failing on the tenth is a worse outcome
	// than discovering nine and reporting why the tenth was left out.
	//
	// The original deferral said the right shape was "keep going, surface a
	// warning" but that no warning channel existed here. That is no longer
	// true: `log.Printf("[WARN] ...")` is the established convention, used by
	// store.go, syver_config.go and cmd/syver. So the entry is skipped AND the
	// reason is reported, which is the part that was missing. An unreadable
	// resource is now visible in the output rather than being indistinguishable
	// from one that genuinely does not exist.
	exists := false
	if er, ok := any(sysRes).(system.Resource); ok {
		var err error
		exists, err = er.Exists()
		if err != nil {
			exists = false
			if !isExpectedAbsence(err) {
				log.Printf("[WARN] autoadd: skipping %q: %v", sr, err)
			}
		}
	}
	if !exists {
		return res, sysRes, false, nil
	}
	// Escape before the ID is read and before the merge, as in
	// AppendSysResource. sysRes is the system's own value and is not
	// touched, so a caller reading it (the process-to-port fan-out reads its
	// PIDs) sees the host as it is.
	escapeAddedResource(res, enc)
	id := res.ID()
	if old, ok := r[id]; ok {
		copyTitleMeta(res, PT(old))
	}
	r[id] = res
	return res, sysRes, true, nil
}

func (ret *ResourceMap[T, ST, PT]) UnmarshalJSON(data []byte) error {
	unmarshal := func(i interface{}) error {
		return json.Unmarshal(data, i)
	}
	var zero T
	whitelist, err := util.WhitelistAttrs(zero, util.JSON)
	if err != nil {
		return err
	}
	return ret.decode(unmarshal, zero, whitelist)
}

func (ret *ResourceMap[T, ST, PT]) UnmarshalYAML(unmarshal func(v interface{}) error) error {
	var zero T
	whitelist, err := util.WhitelistAttrs(zero, util.YAML)
	if err != nil {
		return err
	}
	return ret.decode(unmarshal, zero, whitelist)
}

func (ret *ResourceMap[T, ST, PT]) decode(unmarshal func(v interface{}) error, zero T, whitelist map[string]bool) error {
	if err := util.ValidateSections(unmarshal, zero, whitelist); err != nil {
		return err
	}

	var tmp map[string]*T
	if err := unmarshal(&tmp); err != nil {
		return err
	}

	typ := reflect.TypeOf(zero)
	typs := strings.Split(typ.String(), ".")[1]
	for id, res := range tmp {
		if res == nil {
			return fmt.Errorf("could not parse resource %s:%s", typs, id)
		}
		PT(res).SetID(id)
	}

	*ret = tmp
	return nil
}

// copyTitleMeta preserves the Title/Meta of an existing resource onto its
// replacement when `syver add`/`autoadd` re-adds an already-present ID --
// same behaviour as the old generated `res.Title = old_res.Title; res.Meta =
// old_res.Meta`, expressed via reflection since Go generics give no way to
// name a struct field from a type parameter alone. Every one of the 17
// resource types declares exported `Title string` and `Meta meta` fields
// (verified directly, not assumed), so this is safe across the whole set.
func copyTitleMeta(dst, src any) {
	dv := reflect.ValueOf(dst)
	sv := reflect.ValueOf(src)
	if dv.Kind() == reflect.Pointer {
		dv = dv.Elem()
	}
	if sv.Kind() == reflect.Pointer {
		sv = sv.Elem()
	}
	if f := dv.FieldByName("Title"); f.IsValid() && f.CanSet() {
		if sf := sv.FieldByName("Title"); sf.IsValid() {
			f.Set(sf)
		}
	}
	if f := dv.FieldByName("Meta"); f.IsValid() && f.CanSet() {
		if sf := sv.FieldByName("Meta"); sf.IsValid() {
			f.Set(sf)
		}
	}
}

// readder is implemented by a type that keeps more than Title and Meta from
// the entry it replaces when `syver add` runs over an existing ID.
//
// readd runs after res was escaped (escapeAddedResource), and what it copies
// from old is the author's text, which it must not escape. A readd that
// rebuilds a field from the host must pass the rebuilt value through esc,
// which escapes it for the spec's format, or the field is written unescaped.
type readder interface {
	readd(old any, esc func(any) any)
}

// readdOver lets res carry over what it keeps from old, after copyTitleMeta.
func readdOver(res, old any, enc AddEncoding) {
	if r, ok := res.(readder); ok {
		r.readd(old, func(v any) any { return escapeAny(v, enc) })
	}
}

// UpsertLive inserts res into the live map pointed to by field -- field must
// be a pointer to one of the type aliases below (e.g. *PortMap), such as
// what an accessor.Field(c) call in internal/syver's dispatch.go returns.
// It preserves Title/Meta from any existing entry with the same ID, exactly
// like AppendSysResource does for its own map.
//
// This exists because add.go, in internal/syver, cannot call
// AppendSysResource directly (it doesn't know which SyverConfig field a
// dispatched-by-name resource belongs to, and resource cannot import
// internal/syver to find out -- see FEAT-007 G1). It gets a freshly-built
// Resource from Descriptor.AppendSys instead, and needs a generic way to
// store it in whichever live field the accessor table points at.
//
// res must be freshly built from the host: every "{{" it records is escaped
// for enc here (escapeAddedResource), exactly once.
func UpsertLive(field any, res Resource, enc AddEncoding) error {
	rr, ok := res.(ResourceRead)
	if !ok {
		return fmt.Errorf("resource %T does not implement ResourceRead", res)
	}
	fv := reflect.ValueOf(field)
	if fv.Kind() != reflect.Pointer || fv.Elem().Kind() != reflect.Map {
		return fmt.Errorf("UpsertLive: field must be a pointer to a resource map, got %T", field)
	}
	// Escape before the ID is read: the key of an entry an earlier add wrote
	// is in escaped form (add reads the file raw), so the lookup below must
	// use the escaped key to find it. And before the merge: what
	// copyTitleMeta and readdOver copy from the old entry is the author's own
	// text and must not be escaped.
	escapeAddedResource(res, enc)
	mv := fv.Elem()
	keyV := reflect.ValueOf(rr.ID())
	resV := reflect.ValueOf(res)
	if old := mv.MapIndex(keyV); old.IsValid() {
		copyTitleMeta(res, old.Interface())
		readdOver(res, old.Interface(), enc)
	}
	mv.SetMapIndex(keyV, resV)
	return nil
}

// --- Public API preservation: type aliases -----------------------------
//
// These are aliases (`=`), not new defined types, on purpose: an alias
// inherits every method of its target automatically, which is what lets
// AppendSysResource/AppendSysResourceIfExists/UnmarshalJSON/UnmarshalYAML be
// written once above instead of once per type. A `type FileMap
// ResourceMap[...]` (no `=`) would not inherit these methods and would need
// a forwarding wrapper for each one, defeating the point.

type AddrMap = ResourceMap[Addr, system.Addr, *Addr]
type CommandMap = ResourceMap[Command, system.Command, *Command]
type DNSMap = ResourceMap[DNS, system.DNS, *DNS]
type FileMap = ResourceMap[File, system.File, *File]
type SyverfileMap = ResourceMap[Syverfile, system.Syverfile, *Syverfile]
type GroupMap = ResourceMap[Group, system.Group, *Group]
type PackageMap = ResourceMap[Package, system.Package, *Package]
type PortMap = ResourceMap[Port, system.Port, *Port]
type ProcessMap = ResourceMap[Process, system.Process, *Process]
type ServiceMap = ResourceMap[Service, system.Service, *Service]
type UserMap = ResourceMap[User, system.User, *User]
type KernelParamMap = ResourceMap[KernelParam, system.KernelParam, *KernelParam]
type MountMap = ResourceMap[Mount, system.Mount, *Mount]
type InterfaceMap = ResourceMap[Interface, system.Interface, *Interface]
type HTTPMap = ResourceMap[HTTP, system.HTTP, *HTTP]
type RegistryMap = ResourceMap[Registry, system.Registry, *Registry]
type PkgBaselineMap = ResourceMap[PkgBaseline, system.PackageInventory, *PkgBaseline]

// MatchingMap has no system backing (matching validates a literal `content:`
// value, not anything read off the host), so its ST is `any` and its
// fromSystem stub (matching.go) always errors -- matching has no `syver
// add` support (Descriptor.AppendSys is nil for it), so that stub is never
// actually reached.
type MatchingMap = ResourceMap[Matching, any, *Matching]
