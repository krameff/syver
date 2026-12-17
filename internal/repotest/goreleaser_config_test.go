package repotest

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// goreleaserExtraFile is one entry of a goreleaser extra_files list.
type goreleaserExtraFile struct {
	Glob         string `yaml:"glob"`
	NameTemplate string `yaml:"name_template"`
}

// goreleaserConfig is the part of .goreleaser.yaml that decides which files
// the signed checksum file lists.
type goreleaserConfig struct {
	Checksum struct {
		Disable    bool                  `yaml:"disable"`
		Split      bool                  `yaml:"split"`
		ExtraFiles []goreleaserExtraFile `yaml:"extra_files"`
	} `yaml:"checksum"`
	Release struct {
		ExtraFiles []goreleaserExtraFile `yaml:"extra_files"`
	} `yaml:"release"`
}

// checkWrapperRe matches install.sh's check_wrapper calls; group 1 is the
// wrapper's name, which is also its release asset's name.
var checkWrapperRe = regexp.MustCompile(`(?m)^\s*check_wrapper ([A-Za-z0-9_.-]+) [0-9]+\s*$`)

// TestGoreleaserChecksumCoversPublishedFiles checks that every file the
// release publishes beside the binaries is also listed in its checksum file,
// so the signature on that file covers it: checksum.extra_files and
// release.extra_files must be the same list of globs, no entry may rename the
// file, the checksum file must be neither disabled nor split, and the globs
// must match the wrappers install.sh checks against it. A glob must use only
// what filepath.Glob understands, because goreleaser's own globbing also
// takes ** and {a,b}, and that last check would then be wrong.
//
// REVERT-PROOF: deleting one glob from checksum.extra_files (splitting the
// anchor into two lists and dropping a line from one) fails check 1;
// deleting the dsyver* glob from both fails check 4; adding
// ./extras/**/dsyver fails check 3; creating .goreleaser.yml (or either
// .config/goreleaser file) fails it.
func TestGoreleaserChecksumCoversPublishedFiles(t *testing.T) {
	// goreleaser looks for these before .goreleaser.yaml (cmd/config.go), so
	// any of them would be the config released while this test checked
	// another.
	for _, other := range []string{".config/goreleaser.yml", ".config/goreleaser.yaml", ".goreleaser.yml"} {
		if _, err := os.Stat(filepath.FromSlash(other)); err == nil {
			t.Errorf("%s exists; goreleaser would read it instead of .goreleaser.yaml, which this test checks", other)
		}
	}
	b, err := os.ReadFile(".goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg goreleaserConfig
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		t.Fatalf(".goreleaser.yaml: %v", err)
	}

	// 5. One checksum file, the one install.sh fetches.
	if cfg.Checksum.Disable || cfg.Checksum.Split {
		t.Errorf("checksum.disable is %v and checksum.split is %v; install.sh needs one checksum file",
			cfg.Checksum.Disable, cfg.Checksum.Split)
	}

	// 1. The same globs in both lists.
	globs := func(files []goreleaserExtraFile) []string {
		var g []string
		for _, f := range files {
			g = append(g, f.Glob)
		}
		slices.Sort(g)
		return slices.Compact(g)
	}
	summed, published := globs(cfg.Checksum.ExtraFiles), globs(cfg.Release.ExtraFiles)
	if len(summed) == 0 || len(published) == 0 {
		t.Fatalf("checksum.extra_files has %d globs and release.extra_files %d; want the same list in both",
			len(summed), len(published))
	}
	if !slices.Equal(summed, published) {
		t.Errorf("checksum.extra_files %q and release.extra_files %q differ: a published file outside the checksum file is not covered by its signature",
			summed, published)
	}

	for _, f := range slices.Concat(cfg.Checksum.ExtraFiles, cfg.Release.ExtraFiles) {
		// 2. A renamed file is listed under a name other than the one it is
		// published as.
		if f.NameTemplate != "" {
			t.Errorf("extra file %s sets name_template %q", f.Glob, f.NameTemplate)
		}
		// 3. Only the syntax filepath.Glob shares with goreleaser.
		if strings.Contains(f.Glob, "**") || strings.Contains(f.Glob, "{") {
			t.Errorf("extra file glob %s uses ** or {, which this test cannot expand as goreleaser does", f.Glob)
		}
	}

	// 4. The wrappers install.sh checks are among the files listed.
	script, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	var wrappers []string
	for _, m := range checkWrapperRe.FindAllStringSubmatch(strings.ReplaceAll(string(script), "\r\n", "\n"), -1) {
		wrappers = append(wrappers, m[1])
	}
	slices.Sort(wrappers)
	if want := []string{"dgoss", "dsyver"}; !slices.Equal(wrappers, want) {
		t.Fatalf("install.sh calls check_wrapper for %q, want %q: update this test with it", wrappers, want)
	}
	var matched []string
	for _, g := range summed {
		m, err := filepath.Glob(filepath.FromSlash(g))
		if err != nil {
			t.Fatalf("glob %s: %v", g, err)
		}
		for _, p := range m {
			matched = append(matched, filepath.ToSlash(filepath.Clean(p)))
		}
	}
	for _, w := range wrappers {
		if p := "extras/dsyver/" + w; !slices.Contains(matched, p) {
			t.Errorf("no checksum.extra_files glob matches %s, which install.sh checks against the checksum file; matched %q", p, matched)
		}
	}
}

// goreleaserSign is one entry of .goreleaser.yaml's signs:.
type goreleaserSign struct {
	ID        string   `yaml:"id"`
	Cmd       string   `yaml:"cmd"`
	Signature string   `yaml:"signature"`
	Args      []string `yaml:"args"`
	Artifacts string   `yaml:"artifacts"`
	Stdin     string   `yaml:"stdin"`
}

// TestGoreleaserSigns (T8): the checksum file and the SBOMs are each signed
// exactly twice: once by gpg into `${artifact}.rsa.sig`, and once by
// mldsasign into `${artifact}.mldsa.sig`, with the ML-DSA key on stdin. No
// entry writes the `.sig` the Ed25519 key wrote up to 0.23.0, or reads that
// key's fingerprint or passphrase, and the release no longer attaches
// krameff-syver-key.asc.
//
// REVERT-PROOF: restoring the gpg entry (`${artifact}.sig`) fails; dropping
// mldsa-sbom fails; `cmd: go` on mldsa fails; adding
// ./krameff-syver-key.asc back to published_extra_files fails.
func TestGoreleaserSigns(t *testing.T) {
	var cfg struct {
		Signs []goreleaserSign `yaml:"signs"`
	}
	if err := yaml.Unmarshal([]byte(readText(t, ".goreleaser.yaml")), &cfg); err != nil {
		t.Fatalf(".goreleaser.yaml: %v", err)
	}
	ids := map[string]bool{}
	for _, s := range cfg.Signs {
		if ids[s.ID] {
			t.Errorf("signs: id %q is used twice", s.ID)
		}
		ids[s.ID] = true
		if s.Signature == "${artifact}.sig" {
			t.Errorf("signs %s writes ${artifact}.sig; releases from 0.24.0 have no .sig", s.ID)
		}
		all := strings.Join(append([]string{s.Cmd, s.Signature, s.Stdin}, s.Args...), "\n")
		for _, v := range []string{"GPG_FINGERPRINT", "GPG_PASSPHRASE"} {
			if regexp.MustCompile(`\.Env\.` + v + `\b`).MatchString(all) {
				t.Errorf("signs %s reads %s, the Ed25519 key's", s.ID, v)
			}
		}
	}
	for _, artifacts := range []string{"checksum", "sbom"} {
		var rsa, ml []goreleaserSign
		for _, s := range cfg.Signs {
			if s.Artifacts != artifacts {
				continue
			}
			switch s.Signature {
			case "${artifact}.rsa.sig":
				rsa = append(rsa, s)
			case "${artifact}.mldsa.sig":
				ml = append(ml, s)
			}
		}
		if len(rsa) != 1 || rsa[0].Cmd != "gpg" {
			t.Errorf("artifacts %s: want exactly one entry writing ${artifact}.rsa.sig with cmd gpg, found %+v", artifacts, rsa)
		}
		if len(ml) != 1 {
			t.Errorf("artifacts %s: want exactly one entry writing ${artifact}.mldsa.sig, found %d", artifacts, len(ml))
			continue
		}
		s := ml[0]
		if s.Cmd != "mldsasign" {
			t.Errorf("signs %s: cmd is %q, want mldsasign", s.ID, s.Cmd)
		}
		if want := []string{"sign", "-o", "${signature}", "${artifact}"}; !slices.Equal(s.Args, want) {
			t.Errorf("signs %s: args are %q, want %q", s.ID, s.Args, want)
		}
		if want := "{{ .Env.MLDSA_PRIVATE_KEY }}"; s.Stdin != want {
			t.Errorf("signs %s: stdin is %q, want %q", s.ID, s.Stdin, want)
		}
	}

	pub := readGoreleaserConfig(t)
	if slices.Contains(expandGlobs(t, slices.Concat(pub.Checksum.ExtraFiles, pub.Release.ExtraFiles)), "krameff-syver-key.asc") {
		t.Error("an extra_files glob matches krameff-syver-key.asc; releases from 0.24.0 do not attach it")
	}
}

// readText reads a file from the repository root, with "\r\n" read as "\n".
func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func readGoreleaserConfig(t *testing.T) goreleaserConfig {
	t.Helper()
	var cfg goreleaserConfig
	if err := yaml.Unmarshal([]byte(readText(t, ".goreleaser.yaml")), &cfg); err != nil {
		t.Fatalf(".goreleaser.yaml: %v", err)
	}
	return cfg
}

// expandGlobs returns the files the extra_files globs match, as
// slash-separated paths from the repository root.
func expandGlobs(t *testing.T, files []goreleaserExtraFile) []string {
	t.Helper()
	var matched []string
	for _, f := range files {
		m, err := filepath.Glob(filepath.FromSlash(f.Glob))
		if err != nil {
			t.Fatalf("glob %s: %v", f.Glob, err)
		}
		for _, p := range m {
			matched = append(matched, filepath.ToSlash(filepath.Clean(p)))
		}
	}
	return matched
}
