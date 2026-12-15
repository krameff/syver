package resource

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/krameff/syver/internal/vercmporacle"
	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// versionSystem is a System whose package backend reports pkgs (name to
// installed versions; absent means not installed) and whose versions are
// ordered by scheme, or not at all when schemeErr is set.
func versionSystem(pkgs map[string][]string, scheme system.PackageVersionScheme, schemeErr error) *system.System {
	return &system.System{
		NewPackage: func(_ context.Context, name string, _ *system.System, _ util.Config) system.Package {
			v, ok := pkgs[name]
			return &fakeSysPackage{name: name, installed: ok, versions: v}
		},
		NewPackageVersionScheme: func() (system.PackageVersionScheme, error) { return scheme, schemeErr },
	}
}

func oracleScheme(t *testing.T, manager string) system.PackageVersionScheme {
	t.Helper()
	s, err := vercmporacle.Load(manager)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// deepCopy copies a decoded YAML tree, so a test can tell whether Validate
// changed the original.
func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range t {
			out[k] = deepCopy(e)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = deepCopy(e)
		}
		return out
	}
	return v
}

func vc(s string) map[string]any { return map[string]any{"version-constraint": s} }

// versionResult validates p and returns its versions result.
func versionResult(t *testing.T, p *Package, sys *system.System) TestResult {
	t.Helper()
	results := p.Validate(t.Context(), sys)
	if len(results) != 2 {
		t.Fatalf("got %d results, want installed and version: %+v", len(results), results)
	}
	return results[1]
}

// T-A8: a version-constraint is bound wherever it is in the versions: tree,
// the bound tree is a copy, and errors in it fail the check.
//
// REVERT-PROOF: binding only a top-level {version-constraint: ...} leaves the
// nested rows to matcherToGomegaMatcher, which fails them with the "valid
// only under package: versions" error.
func TestPackageVersionConstraintBinding(t *testing.T) {
	t.Parallel()
	rows := []struct {
		name     string
		versions any
		want     int
		wantErr  string
	}{
		{"top level", vc(">= 5.1"), SUCCESS, ""},
		{"top level, failing", vc(">= 6"), FAIL, ""},
		{"not", map[string]any{"not": vc("< 5.1")}, SUCCESS, ""},
		{"and", map[string]any{"and": []any{vc(">= 5.1"), vc("< 6")}}, SUCCESS, ""},
		{"or", map[string]any{"or": []any{vc("< 5.1"), vc(">= 5.1")}}, SUCCESS, ""},
		{"contain-element", map[string]any{"contain-element": vc(">= 5.1")}, SUCCESS, ""},
		{"two levels deep", map[string]any{"not": map[string]any{"and": []any{vc("< 5.1")}}}, SUCCESS, ""},
		{"invalid constraint under not", map[string]any{"not": vc("5.1")}, FAIL, `"5.1" has no operator`},
		{"invalid operand under or", map[string]any{"or": []any{vc(">= 5.1"), vc(">= 1-2-3")}}, FAIL, `"1-2-3" is not a valid rpm version`},
		{"beside another key is left for the matcher to report", map[string]any{"version-constraint": ">= 1", "not": vc("< 1")}, FAIL, "only one matcher is allowed"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			sys := versionSystem(map[string][]string{"bash": {"5.1.8-9.el9"}}, oracleScheme(t, "rpm"), nil)
			p := &Package{id: "bash", Installed: true, Versions: r.versions}
			before := deepCopy(r.versions)
			res := versionResult(t, p, sys)
			if res.Result != r.want {
				t.Fatalf("result %d, want %d: %+v (err %v)", res.Result, r.want, res.MatcherResult, res.Err)
			}
			if r.wantErr != "" && (res.Err == nil || !strings.Contains(res.Err.Error(), r.wantErr)) {
				t.Fatalf("err %v, want it to contain %q", res.Err, r.wantErr)
			}
			if r.wantErr == "" && res.Err != nil {
				t.Fatalf("err %v", res.Err)
			}
			if !reflect.DeepEqual(p.Versions, before) {
				t.Errorf("Validate changed p.Versions: %#v", p.Versions)
			}
		})
	}

	// contain-element: one installed version that satisfies the constraint is
	// enough, even when another cannot be ordered at all (here a version no
	// oracle row covers). gomega stops at the first match.
	t.Run("contain-element with one uncomparable version", func(t *testing.T) {
		t.Parallel()
		sys := versionSystem(map[string][]string{"kernel-core": {"5.1.8-9.el9", "zz-unknown"}}, oracleScheme(t, "rpm"), nil)
		p := &Package{id: "kernel-core", Installed: true, Versions: map[string]any{"contain-element": vc(">= 5.1")}}
		if res := versionResult(t, p, sys); res.Result != SUCCESS {
			t.Fatalf("result %d, err %v; want a pass", res.Result, res.Err)
		}
		p = &Package{id: "kernel-core", Installed: true, Versions: vc(">= 5.1")}
		if res := versionResult(t, p, sys); res.Result != FAIL || res.Err == nil {
			t.Fatalf("all-of with an uncomparable version: result %d, err %v; want a failure with an error", res.Result, res.Err)
		}
	})

	// A package that fails installed: skips versions without binding, so no
	// ordering is needed.
	t.Run("not installed skips without binding", func(t *testing.T) {
		t.Parallel()
		sys := versionSystem(nil, nil, fmt.Errorf("must not be asked"))
		p := &Package{id: "bash", Installed: true, Versions: vc(">= 5.1")}
		if res := versionResult(t, p, sys); res.Result != SKIP {
			t.Fatalf("result %d, err %v; want a skip", res.Result, res.Err)
		}
	})
}

// T-A9: version-constraint anywhere but a package: check's versions: is a
// syntax error, never a pass, including under not:.
//
// REVERT-PROOF: deleting the "version-constraint" case from
// matcherToGomegaMatcher turns every row into "unknown matcher".
func TestVersionConstraintOutsidePackage(t *testing.T) {
	t.Parallel()
	const want = "syntax error: version-constraint orders package versions and is valid only under package: versions"
	for name, expected := range map[string]any{
		"plain":           vc(">= 8.0"),
		"under not":       map[string]any{"not": vc(">= 8.0")},
		"in a list":       []any{vc(">= 8.0")},
		"contain-element": map[string]any{"contain-element": vc(">= 8.0")},
	} {
		t.Run("matching "+name, func(t *testing.T) {
			t.Parallel()
			m := &Matching{id: "curl version", Content: "8.5.0", Matches: expected}
			res := m.Validate(t.Context(), &system.System{})
			if len(res) != 1 || res[0].Result != FAIL || res[0].Err == nil || res[0].Err.Error() != want {
				t.Fatalf("got %+v; want one failed result with %q", res, want)
			}
		})
	}
	t.Run("command stdout", func(t *testing.T) {
		t.Parallel()
		stdout := func() (io.Reader, error) { return strings.NewReader("8.5.0\n"), nil }
		res := ValidateValue(&Command{id: "curl --version"}, "stdout", vc(">= 8.0"), stdout, false)
		if res.Result != FAIL || res.Err == nil || res.Err.Error() != want {
			t.Fatalf("got %+v; want a failure with %q", res, want)
		}
	})
	t.Run("not a string", func(t *testing.T) {
		t.Parallel()
		_, err := matcherToGomegaMatcher(map[string]any{"version-constraint": []any{">= 8.5.0"}})
		wantErr := invalidArgSyntaxError("version-constraint", "string", []any{">= 8.5.0"})
		if err == nil || err.Error() != wantErr.Error() {
			t.Fatalf("got %v, want %v", err, wantErr)
		}
	})
	t.Run("not a string under package versions", func(t *testing.T) {
		t.Parallel()
		sys := versionSystem(map[string][]string{"bash": {"5.1.8-9.el9"}}, oracleScheme(t, "rpm"), nil)
		p := &Package{id: "bash", Installed: true, Versions: map[string]any{"version-constraint": 8}}
		res := versionResult(t, p, sys)
		if res.Result != FAIL || res.Err == nil || !strings.Contains(res.Err.Error(), "invalid 'version-constraint' argument. Expected string value") {
			t.Fatalf("got %+v", res)
		}
	})
}

// T-A10, the resource half: a passing result's expected is the tree as
// written (the bound matcher marshals back to it, and a trace prints it as
// "version-constraint: <constraint>"); a failing result's expected is the
// constraint, with a message naming the package manager.
//
// REVERT-PROOF: removing BeVersionConstraintMatcher.String makes the %+v
// row print the struct.
func TestVersionConstraintOutput(t *testing.T) {
	t.Parallel()
	sys := versionSystem(map[string][]string{"curl": {"8.5.0-r0"}}, oracleScheme(t, "apk"), nil)

	pass := versionResult(t, &Package{id: "curl", Installed: true, Versions: vc(">= 8.5.0")}, sys)
	if pass.Result != SUCCESS {
		t.Fatalf("result %d, err %v", pass.Result, pass.Err)
	}
	b, err := json.Marshal(pass.MatcherResult.Expected)
	var back map[string]string
	if err != nil || json.Unmarshal(b, &back) != nil || back["version-constraint"] != ">= 8.5.0" || len(back) != 1 {
		t.Errorf("passing expected marshals as %s, %v", b, err)
	}
	if got := fmt.Sprintf("%+v", pass.MatcherResult.Expected); got != "version-constraint: >= 8.5.0" {
		t.Errorf("a trace prints the passing expected as %q", got)
	}

	fail := versionResult(t, &Package{id: "curl", Installed: true, Versions: vc("> 8.5.0")}, sys)
	if fail.Result != FAIL || fail.Err != nil {
		t.Fatalf("result %d, err %v", fail.Result, fail.Err)
	}
	if fail.MatcherResult.Expected != "> 8.5.0" || fail.MatcherResult.Message != "to satisfy version constraint (ordered by apk)" {
		t.Errorf("failing result = %+v", fail.MatcherResult)
	}
	neg := versionResult(t, &Package{id: "curl", Installed: true, Versions: map[string]any{"not": vc(">= 8.5.0")}}, sys)
	if neg.Result != FAIL || neg.MatcherResult.Message != "not to satisfy version constraint (ordered by apk)" {
		t.Errorf("negated failing result = %+v", neg.MatcherResult)
	}
}

// T-A11: with no package manager, a version-constraint fails, with or
// without not:. On Linux that is a package reported installed with no
// ordering; on Windows (NullPackage) installed itself fails and versions is
// skipped. Neither passes.
//
// REVERT-PROOF: falling back to an rpm ordering when there is no manager
// (returning newToolScheme("rpm") for "") turns the linux rows into a
// tool-not-found error on hosts without rpm and a pass on hosts with it.
func TestVersionConstraintNoManager(t *testing.T) {
	t.Parallel()
	for name, versions := range map[string]any{
		"plain":     vc(">= 1"),
		"under not": map[string]any{"not": vc("< 1")},
	} {
		t.Run("linux "+name, func(t *testing.T) {
			t.Parallel()
			sys := versionSystem(map[string][]string{"bash": {"5.1.8-9.el9"}}, nil, system.ErrNoPackageManager)
			res := versionResult(t, &Package{id: "bash", Installed: true, Versions: versions}, sys)
			if res.Result != FAIL || res.Err == nil || res.Err.Error() != system.ErrNoPackageManager.Error() {
				t.Fatalf("got %+v; want a failure with %q", res, system.ErrNoPackageManager)
			}
		})
		t.Run("windows "+name, func(t *testing.T) {
			t.Parallel()
			sys := &system.System{NewPackage: system.NewNullPackage, NewPackageVersionScheme: func() (system.PackageVersionScheme, error) {
				return nil, system.ErrNoPackageManager
			}}
			results := (&Package{id: "bash", Installed: true, Versions: versions}).Validate(t.Context(), sys)
			if len(results) != 2 || results[0].Result != FAIL || results[0].Err == nil ||
				results[0].Err.Error() != system.ErrNullPackage.Error() || results[1].Result != SKIP {
				t.Fatalf("got %+v; want installed failing with ErrNullPackage and versions skipped", results)
			}
		})
	}
}

// A value of the wrong type is printed as itself in the error, so a number
// given where a constraint string belongs reads as that number.
//
// REVERT-PROOF: formatting the value with %q prints "%!q(float64=5.1)" and
// "'\x05'" instead.
func TestInvalidArgumentPrintsTheValue(t *testing.T) {
	t.Parallel()
	for _, r := range []struct {
		matcher string
		value   any
		want    string
	}{
		{"version-constraint", 5.1, "syntax error: invalid 'version-constraint' argument. Expected string value, but received: float64: 5.1"},
		{"version-constraint", 8, "syntax error: invalid 'version-constraint' argument. Expected string value, but received: int: 8"},
		{"semver-constraint", 5, "syntax error: invalid 'semver-constraint' argument. Expected string value, but received: int: 5"},
	} {
		_, err := matcherToGomegaMatcher(map[string]any{r.matcher: r.value})
		if err == nil || err.Error() != r.want {
			t.Errorf("%s: %v: got %v, want %s", r.matcher, r.value, err, r.want)
		}
	}
}
