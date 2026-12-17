package syver

import (
	"path/filepath"
	"testing"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

// TestRunValidationDropsEmptyGroups: a resource whose only attribute is an
// empty list checks nothing and returns no results. runValidation must not pass
// its empty group on, under either scheduler, and a resource that depends on it
// still runs: a check that asserts nothing has not failed.
//
// REVERT-PROOF: return the schedulers' channels from runValidation without
// dropEmptyGroups and both rows report one empty group.
func TestRunValidationDropsEmptyGroups(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	for _, tc := range []struct {
		name string
		spec string
	}{
		{"parallel scheduler", "file:\n  " + dir + ":\n    exists: true\n" +
			"service:\n  sshd:\n    runlevels: []\n"},
		{"dependency scheduler", "file:\n  " + dir + ":\n    exists: true\n    depends-on: [\"service:sshd\"]\n" +
			"service:\n  sshd:\n    runlevels: []\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := util.NewConfig(util.WithSpecFile(writeSpec(t, tc.spec)), util.WithNoColor())
			if err != nil {
				t.Fatalf("config: %v", err)
			}
			syverConfig, err := loadSyverConfigWithDiscover(t.Context(), cfg)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			out, err := runValidation(t.Context(), system.New(""), *syverConfig, nil, 1)
			if err != nil {
				t.Fatalf("runValidation: %v", err)
			}
			var groups, empty int
			var results []resource.TestResult
			for group := range out {
				groups++
				if len(group) == 0 {
					empty++
				}
				results = append(results, group...)
			}
			if empty != 0 {
				t.Errorf("%d of %d groups were empty, want none", empty, groups)
			}
			if len(results) != 1 {
				t.Fatalf("%d results, want 1 (the file check): %+v", len(results), results)
			}
			if r := results[0]; r.ResourceType != "File" || r.Result != resource.SUCCESS {
				t.Errorf("got %s %s result %d, want the file check passing", r.ResourceType, r.ResourceId, r.Result)
			}
		})
	}
}
