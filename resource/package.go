package resource

import (
	"context"
	"fmt"

	"github.com/krameff/syver/matchers"
	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

type Package struct {
	DiscoveryMeta `yaml:",inline" json:",inline"`
	Title         string  `json:"title,omitempty" yaml:"title,omitempty"`
	Meta          meta    `json:"meta,omitempty" yaml:"meta,omitempty"`
	id            string  `json:"-" yaml:"-"`
	Name          string  `json:"name,omitempty" yaml:"name,omitempty"`
	Installed     matcher `json:"installed" yaml:"installed"`
	Versions      matcher `json:"versions,omitempty" yaml:"versions,omitempty"`
	Skip          bool    `json:"skip,omitempty" yaml:"skip,omitempty"`
}

const (
	PackageResourceKey  = "package"
	PackageResourceName = "Package"

	// homebrewSince is the first release with the Homebrew backend. An older
	// release ignores --package brew and detects a package manager instead,
	// so `syver add package` on a Mac raises the file's syver-version: to it.
	homebrewSince = "0.24.0"
)

func init() {
	Register(Descriptor{
		Key:          PackageResourceKey,
		Name:         PackageResourceName,
		New:          func() Resource { return &Package{} },
		InValidation: true,
		InDiscovery:  true,
		AppendSys: func(sys *system.System, key string, config util.Config) (Resource, error) {
			r := &Package{}
			if _, err := r.fromSystem(sys, key, config); err != nil {
				return nil, err
			}
			return r, nil
		},
		AutoAdd: &AutoAddSpec{Order: 3},
		SinceFor: func(sys *system.System) string {
			if sys.PackageManager() == "brew" {
				return homebrewSince
			}
			return ""
		},
	})
}

func (p *Package) ID() string {
	if p.Name != "" && p.Name != p.id {
		return fmt.Sprintf("%s: %s", p.id, p.Name)
	}
	return p.id
}
func (p *Package) SetID(id string)  { p.id = id }
func (p *Package) SetSkip()         { p.Skip = true }
func (p *Package) TypeKey() string  { return PackageResourceKey }
func (p *Package) TypeName() string { return PackageResourceName }
func (p *Package) GetTitle() string { return p.Title }
func (p *Package) GetMeta() meta    { return p.Meta }
func (p *Package) GetName() string {
	if p.Name != "" {
		return p.Name
	}
	return p.id
}

func (p *Package) Validate(ctx context.Context, sys *system.System) []TestResult {
	ctx = ctxOrBackground(ctx)
	skip := p.Skip
	sysPkg := sys.NewPackage(ctx, p.GetName(), sys, util.Config{})

	var results []TestResult
	results = append(results, ValidateValue(p, "installed", p.Installed, sysPkg.Installed, skip))
	if shouldSkip(results) {
		skip = true
	}
	if isSetWarnEmpty(p.Versions, fmt.Sprintf("%s: package.versions", p.ID()), p.Skip) {
		expected, actual := p.Versions, sysPkg.Versions
		if !skip && hasVersionConstraint(p.Versions) {
			bound, err := bindVersionConstraints(ctx, sys, p.GetName(), p.Versions)
			if err != nil {
				actual = func() ([]string, error) { return nil, err }
			}
			expected = bound
		}
		results = append(results, ValidateValue(p, "version", expected, actual, skip))
	}
	return results
}

// versionConstraintKey is the matcher that orders package versions. It is
// valid only in a package: check's versions:, where bindVersionConstraints
// replaces it with a matcher bound to the host's package manager; anywhere
// else matcherToGomegaMatcher reports it.
const versionConstraintKey = "version-constraint"

// hasVersionConstraint reports whether a versions: matcher tree uses
// version-constraint at any depth.
func hasVersionConstraint(tree any) bool {
	switch t := tree.(type) {
	case map[string]any:
		for k, v := range t {
			if k == versionConstraintKey || hasVersionConstraint(v) {
				return true
			}
		}
	case []any:
		for _, v := range t {
			if hasVersionConstraint(v) {
				return true
			}
		}
	}
	return false
}

// bindVersionConstraints returns a copy of a versions: matcher tree with each
// {version-constraint: "<string>"} replaced by a matcher that orders the
// package's installed versions with this host's package manager, under ctx.
// The tree itself is never modified: one Package is validated again on every
// retry and every serve sweep, each time with that run's System. Any other use
// of the key (a non-string value, or beside another key) is left for
// matcherToGomegaMatcher to report.
//
// The error is the System's when it has no package manager to order with, or
// the first constraint in the tree that does not parse or names a version
// this package manager does not accept. Either fails the whole check, so an
// invalid constraint cannot hide in a branch that is never evaluated.
func bindVersionConstraints(ctx context.Context, sys *system.System, pkgName string, tree any) (any, error) {
	scheme, err := sys.PackageVersionScheme()
	if err != nil {
		return nil, err
	}
	ord := system.NewConstraintOrdering(ctx, scheme, pkgName)
	var firstErr error
	var bind func(any) any
	bind = func(node any) any {
		switch t := node.(type) {
		case map[string]any:
			if raw, ok := t[versionConstraintKey].(string); ok && len(t) == 1 {
				m := matchers.BeVersionConstraint(raw, ord)
				if e, ok := m.(interface{ Err() error }); ok && e.Err() != nil && firstErr == nil {
					firstErr = e.Err()
				}
				return m
			}
			out := make(map[string]any, len(t))
			for k, v := range t {
				out[k] = bind(v)
			}
			return out
		case []any:
			out := make([]any, len(t))
			for i, v := range t {
				out[i] = bind(v)
			}
			return out
		}
		return node
	}
	bound := bind(tree)
	if firstErr != nil {
		return nil, firstErr
	}
	return bound, nil
}

func NewPackage(sysPackage system.Package, config util.Config) (*Package, error) {
	name := sysPackage.Name()
	// Propagate, do not swallow. A non-nil error here means the run did not
	// happen: the system layer folds a non-zero exit and a missing binary into
	// (false, nil) on purpose, and returns an error only when the helper was
	// cancelled or exceeded its bound. package_rpm.go and its three siblings each
	// say so in a comment -- reporting that as "not installed" is "a confident
	// wrong answer rather than an unknown one".
	//
	// Discarding it here threw that distinction away one layer above where it was
	// made, and wrote `installed: false` into the generated gossfile: an
	// assertion the user never made, on a host syver had learned nothing about.
	// NewService (service.go) has always propagated; this matches it.
	installed, err := sysPackage.Installed()
	if err != nil {
		return nil, err
	}
	p := &Package{
		id:        name,
		Installed: installed,
	}
	if !contains(config.IgnoreList, "versions") {
		if versions, err := sysPackage.Versions(); err == nil && len(versions) > 0 {
			p.Versions = versions
		}
	}
	return p, nil
}

// fromSystem builds a fresh Package from live system state, populating the
// receiver in place. It is the one piece of AppendSysResource/
// AppendSysResourceIfExists that genny used to text-substitute per type and
// that ResourceMap's shared generic implementation (resource_map.go) cannot
// derive on its own -- Go generics have no way to pick "NewPackage" off
// *system.System from a type parameter alone.
func (p *Package) fromSystem(sys *system.System, key string, config util.Config) (system.Package, error) {
	ctx := context.Background()
	sysRes := sys.NewPackage(ctx, key, sys, config)
	n, err := NewPackage(sysRes, config)
	if err != nil {
		return sysRes, err
	}
	*p = *n
	return sysRes, nil
}
