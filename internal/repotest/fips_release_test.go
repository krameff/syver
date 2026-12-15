package repotest

import (
	"bytes"
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/krameff/syver/internal/doctest"
	"go.yaml.in/yaml/v3"
)

// fipsPinFile is the one place the -fips builds' module is pinned.
const fipsPinFile = "ci/lib/fips140.sh"

var (
	fipsPinRe    = regexp.MustCompile(`(?m)^SYVER_GOFIPS140=(\S*)$`)
	fipsMinGoRe  = regexp.MustCompile(`(?m)^SYVER_GOFIPS140_MIN_GO=(\S*)$`)
	moduleVerRe  = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	goReleaseRe  = regexp.MustCompile(`^go1\.[0-9]+(\.[0-9]+)?$`)
	buildFIPSRe  = regexp.MustCompile(`(?m)^\s*build\s+GOFIPS140=(\S+)$`)
	buildDebugRe = regexp.MustCompile(`(?m)^\s*build\s+DefaultGODEBUG=(\S+)$`)
)

// fipsPin reads SYVER_GOFIPS140 and SYVER_GOFIPS140_MIN_GO from the pin file
// without running bash, so it also works on Windows.
func fipsPin(t *testing.T) (module, minGo string) {
	t.Helper()
	b, err := os.ReadFile(fipsPinFile)
	if err != nil {
		t.Fatal(err)
	}
	// A Windows checkout has CRLF line endings, and `$` would stop at the "\r".
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	m, g := fipsPinRe.FindSubmatch(b), fipsMinGoRe.FindSubmatch(b)
	if m == nil || g == nil {
		t.Fatalf("%s sets SYVER_GOFIPS140 %q and SYVER_GOFIPS140_MIN_GO %q; want both, each on a line of its own", fipsPinFile, m, g)
	}
	return string(m[1]), string(g[1])
}

// goreleaserFIPSConfig is the part of .goreleaser.yaml that makes the -fips
// artifacts and keeps them apart from the ordinary ones.
type goreleaserFIPSConfig struct {
	Builds []struct {
		ID      string   `yaml:"id"`
		Env     []string `yaml:"env"`
		Targets []string `yaml:"targets"`
	} `yaml:"builds"`
	Archives []struct {
		ID           string   `yaml:"id"`
		IDs          []string `yaml:"ids"`
		NameTemplate string   `yaml:"name_template"`
	} `yaml:"archives"`
	SBOMs []struct {
		ID        string   `yaml:"id"`
		IDs       []string `yaml:"ids"`
		Artifacts string   `yaml:"artifacts"`
		Documents []string `yaml:"documents"`
	} `yaml:"sboms"`
	Dockers []struct {
		IDs []string `yaml:"ids"`
	} `yaml:"dockers_v2"`
}

// workflowSteps returns every step of every job in a workflow file.
func workflowSteps(t *testing.T, file string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			Steps []map[string]any `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	var steps []map[string]any
	for _, j := range wf.Jobs {
		steps = append(steps, j.Steps...)
	}
	return steps
}

// TestFIPSReleaseContract (T7): the files that make the -fips release
// artifacts agree with each other. These are string checks on configuration
// on purpose: the files ARE the contract, and goreleaser and GitHub Actions
// read them as written.
//
// REVERT-PROOF: removing `--id binaries` from docker-syver.yaml fails the
// docker-syver check; dropping `ids:` from the -fips archive fails the archive
// check; scoping an sbom to a build id (binaries-fips) instead of its archive
// fails the sbom check; taking SYVER_GOFIPS140 out of release.yaml's
// goreleaser env fails the release check.
func TestFIPSReleaseContract(t *testing.T) {
	module, minGo := fipsPin(t)
	if !moduleVerRe.MatchString(module) {
		t.Errorf("SYVER_GOFIPS140 is %q; want an explicit module version vX.Y.Z, never an alias", module)
	}
	if !goReleaseRe.MatchString(minGo) {
		t.Errorf("SYVER_GOFIPS140_MIN_GO is %q; want a Go release such as go1.27.5", minGo)
	}

	b, err := os.ReadFile(".goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg goreleaserFIPSConfig
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		t.Fatalf(".goreleaser.yaml: %v", err)
	}
	var fipsBuild bool
	for _, bld := range cfg.Builds {
		hasEnv := slices.Contains(bld.Env, "GOFIPS140={{ .Env.SYVER_GOFIPS140 }}")
		switch bld.ID {
		case "binaries":
			if slices.ContainsFunc(bld.Env, func(e string) bool { return strings.HasPrefix(e, "GOFIPS140") }) {
				t.Errorf("build binaries sets GOFIPS140; the ordinary binaries must not link a frozen module")
			}
		case "binaries-fips":
			fipsBuild = true
			if !hasEnv {
				t.Errorf("build binaries-fips env is %q; want GOFIPS140={{ .Env.SYVER_GOFIPS140 }}", bld.Env)
			}
			if len(bld.Targets) == 0 {
				t.Errorf("build binaries-fips has no targets: it would build every platform")
			}
		}
	}
	if !fipsBuild {
		t.Errorf(".goreleaser.yaml has no build with id binaries-fips")
	}
	// Both builds make a binary called syver, so every archive and SBOM entry
	// must be scoped to one build, and the -fips ones must say -fips.
	for _, a := range cfg.Archives {
		switch {
		case slices.Equal(a.IDs, []string{"binaries"}):
			if strings.Contains(a.NameTemplate, "fips") {
				t.Errorf("archive %s for the ordinary binaries is named %q", a.ID, a.NameTemplate)
			}
		case slices.Equal(a.IDs, []string{"binaries-fips"}):
			if !strings.HasSuffix(strings.TrimSpace(a.NameTemplate), "-fips") {
				t.Errorf("archive %s for binaries-fips is named %q; want a name ending -fips", a.ID, a.NameTemplate)
			}
		default:
			t.Errorf("archive %s has ids %q; want exactly [binaries] or [binaries-fips]", a.ID, a.IDs)
		}
	}
	// An SBOM entry's ids are ARCHIVE ids: the SBOM stage catalogs the
	// published binaries, which carry their archive's id. A build id matches
	// nothing, and goreleaser then writes no SBOM and still succeeds.
	archiveBuild := map[string][]string{}
	for _, a := range cfg.Archives {
		archiveBuild[a.ID] = a.IDs
	}
	for _, s := range cfg.SBOMs {
		doc := strings.TrimSpace(strings.Join(s.Documents, " "))
		if len(s.IDs) != 1 {
			t.Errorf("sbom %s has ids %q; want exactly one archive id", s.ID, s.IDs)
			continue
		}
		builds, ok := archiveBuild[s.IDs[0]]
		switch {
		case !ok:
			t.Errorf("sbom %s has ids %q, which is no archive id (archives: %v): it would catalog nothing", s.ID, s.IDs, archiveBuild)
		case slices.Equal(builds, []string{"binaries"}):
			if strings.Contains(doc, "fips") {
				t.Errorf("sbom %s for the ordinary binaries is named %q", s.ID, doc)
			}
		case slices.Equal(builds, []string{"binaries-fips"}):
			if !strings.HasSuffix(doc, "-fips.spdx.json") {
				t.Errorf("sbom %s for binaries-fips is named %q; want a name ending -fips.spdx.json", s.ID, doc)
			}
		}
	}
	if len(cfg.SBOMs) != 2 {
		t.Errorf(".goreleaser.yaml has %d sbom entries; want one for each archive", len(cfg.SBOMs))
	}
	for _, d := range cfg.Dockers {
		if !slices.Equal(d.IDs, []string{"binaries"}) {
			t.Errorf("dockers_v2 ids are %q; want [binaries]: the image carries the ordinary binary", d.IDs)
		}
	}

	// release.yaml: one step reads the pin file, and goreleaser gets its value.
	var reads, passes bool
	for _, s := range workflowSteps(t, releaseWorkflow) {
		if run, _ := s["run"].(string); s["id"] == "fips140" && strings.Contains(run, ". ci/lib/fips140.sh") &&
			strings.Contains(run, "fips140_go_at_least") {
			reads = true
		}
		if uses, _ := s["uses"].(string); strings.HasPrefix(uses, "goreleaser/goreleaser-action@") {
			env, _ := s["env"].(map[string]any)
			if v, _ := env["SYVER_GOFIPS140"].(string); strings.Contains(v, "steps.fips140.outputs.") {
				passes = true
			}
		}
	}
	if !reads {
		t.Errorf("%s has no step with id fips140 that sources ci/lib/fips140.sh and checks the toolchain floor", releaseWorkflow)
	}
	if !passes {
		t.Errorf("%s does not pass SYVER_GOFIPS140 from steps.fips140 to the goreleaser step", releaseWorkflow)
	}

	// docker-syver.yaml builds the ordinary binaries only.
	var dockerArgs []string
	for _, s := range workflowSteps(t, ".github/workflows/docker-syver.yaml") {
		if uses, _ := s["uses"].(string); strings.HasPrefix(uses, "goreleaser/goreleaser-action@") {
			with, _ := s["with"].(map[string]any)
			a, _ := with["args"].(string)
			dockerArgs = append(dockerArgs, a)
		}
	}
	if len(dockerArgs) != 1 {
		t.Fatalf("docker-syver.yaml has %d goreleaser steps; want 1", len(dockerArgs))
	}
	if f := strings.Fields(dockerArgs[0]); !slices.Contains(f, "build") || !containsSeq(f, "--id", "binaries") {
		t.Errorf("docker-syver.yaml runs goreleaser %q; want `build ... --id binaries`, so it needs no SYVER_GOFIPS140", dockerArgs[0])
	}
}

// containsSeq reports whether a and then b appear next to each other in s.
func containsSeq(s []string, a, b string) bool {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == a && s[i+1] == b {
			return true
		}
	}
	return false
}

// fakeGo writes a `go` that answers `go env GOVERSION` with ver and fails any
// other command, saying so, and returns a PATH with it first.
func fakeGo(t *testing.T, ver string) string {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n" +
		"if [ \"$1 $2\" = \"env GOVERSION\" ]; then echo '" + ver + "'; exit 0; fi\n" +
		"echo \"fake go was asked to run: $*\" >&2\nexit 3\n"
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir + string(os.PathListSeparator) + os.Getenv("PATH")
}

// TestFIPSReleaseBuild (T8): the pinned module still builds. It runs in PR CI
// through `make test` and FAILS, never skips, when the toolchain has dropped
// the module or is older than the pin's floor, so a toolchain bump that
// breaks the -fips release goes red on its own pull request. It skips only
// without bash, and on Windows, where ci/release-build.sh does not run.
//
// REVERT-PROOF (each performed once): drop the -fips branch from
// ci/release-build.sh ("pinned module" fails: no GOFIPS140 in the build);
// set SYVER_GOFIPS140=v9.9.9 ("pinned module" fails: the build errors);
// set SYVER_GOFIPS140_MIN_GO above the toolchain ("toolchain floor" fails);
// delete the floor check from ci/release-build.sh ("refuses below the floor"
// fails).
func TestFIPSReleaseBuild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("ci/release-build.sh is a bash script; the Windows release is built by goreleaser on Linux")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	module, minGo := fipsPin(t)
	script, err := filepath.Abs("ci/release-build.sh")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("toolchain floor", func(t *testing.T) {
		out, err := exec.Command("go", "env", "GOVERSION").Output()
		if err != nil {
			t.Fatalf("go env GOVERSION: %v", err)
		}
		gover := strings.TrimSpace(string(out))
		if version.Compare(gover, minGo) < 0 {
			t.Errorf("this toolchain is %s, below SYVER_GOFIPS140_MIN_GO %s: it links an earlier iteration of %s, not the one the release is pinned to", gover, minGo, module)
		}
	})

	t.Run("pinned module", func(t *testing.T) {
		dir := t.TempDir()
		cmd := exec.Command(bash, script, "-p", "linux-amd64-fips", "-v", "0.0.0-test", "-o", dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ci/release-build.sh -p linux-amd64-fips: %v\n%s", err, out)
		}
		bin := filepath.Join(dir, "syver-linux-amd64-fips")
		out, err := exec.Command("go", "version", "-m", bin).CombinedOutput()
		if err != nil {
			t.Fatalf("go version -m %s: %v\n%s", bin, err, out)
		}
		m := buildFIPSRe.FindSubmatch(out)
		if m == nil {
			t.Fatalf("%s has no GOFIPS140 build setting; go version -m:\n%s", bin, out)
		}
		if id := string(m[1]); id != module && !strings.HasPrefix(id, module+"-") {
			t.Errorf("%s was built with GOFIPS140=%s; want the pinned %s", bin, id, module)
		}
		if d := buildDebugRe.FindSubmatch(out); d == nil || !slices.Contains(strings.Split(string(d[1]), ","), "fips140=on") {
			t.Errorf("%s does not start in FIPS 140-3 mode (no fips140=on in DefaultGODEBUG); go version -m:\n%s", bin, out)
		}
		if _, err := os.Stat(bin + ".sha256"); err != nil {
			t.Errorf("no checksum beside the binary: %v", err)
		}
	})

	// Q13: below the floor the script refuses, with the message the docs
	// quote, before it builds anything. A fake go reports the version; the
	// expected answer for each comes from go/version, an oracle independent
	// of the script's own comparison.
	t.Run("refuses below the floor", func(t *testing.T) {
		doc := doctest.Block(t, "docs/fips.md", "fips-floor-error")
		docVer := regexp.MustCompile(`refusing a -fips build with (\S+):`).FindStringSubmatch(doc)
		if docVer == nil {
			t.Fatalf("the fips-floor-error example %q does not name the refused Go version", doc)
		}
		versions := []string{docVer[1], minGo, "go1.26.12", "go1.27", "go1.27.4", "go1.27.5", "go1.27.10", "go1.28rc1", "go1.28", "go1.30.1", "devel go1.28-abcdef0123"}
		slices.Sort(versions)
		versions = slices.Compact(versions)
		for _, ver := range versions {
			t.Run(ver, func(t *testing.T) {
				dir := t.TempDir()
				cmd := exec.Command(bash, script, "-p", "linux-amd64-fips", "-v", "0.0.0-test", "-o", dir)
				cmd.Env = append(os.Environ(), "PATH="+fakeGo(t, ver))
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				err := cmd.Run()
				refused := strings.Contains(stderr.String(), "refusing a -fips build")
				built := strings.Contains(stderr.String(), "fake go was asked to run: build")
				if wantRefused := version.Compare(ver, minGo) < 0; refused != wantRefused || built == wantRefused {
					t.Fatalf("Go %s against floor %s: refused %v, build attempted %v; want refused %v\nstderr: %s",
						ver, minGo, refused, built, wantRefused, stderr.String())
				}
				if err == nil {
					t.Fatalf("Go %s: ci/release-build.sh exited 0 with a fake go that cannot build", ver)
				}
				if ver == docVer[1] {
					if got := strings.TrimSpace(stderr.String()); got != strings.TrimSpace(doc) {
						t.Errorf("the refusal is\n%s\nthe docs (fips-floor-error) say\n%s", got, doc)
					}
				}
				if refused {
					if _, err := os.Stat(filepath.Join(dir, "syver-linux-amd64-fips")); err == nil {
						t.Errorf("Go %s: a binary was written despite the refusal", ver)
					}
				}
			})
		}
	})
}

// TestFIPSDocModuleMatchesPin: the docs and the CHANGELOG name the module the
// release is pinned to. Every "Go Cryptographic Module vX.Y.Z", "module=vX"
// and "module-id=vX..." in README.md, docs/ and the newest CHANGELOG section
// is the pin; every CMVP certificate number they give is the same one; the
// guide names the oldest Go that builds it.
//
// REVERT-PROOF: changing SYVER_GOFIPS140 in ci/lib/fips140.sh to v1.0.0 fails
// the module checks; changing one certificate number in docs/fips.md fails
// the certificate check.
func TestFIPSDocModuleMatchesPin(t *testing.T) {
	module, minGo := fipsPin(t)
	pages := map[string]string{}
	read := func(p string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.FromSlash(p))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), "\r\n", "\n")
	}
	pages["README.md"] = read("README.md")
	docs, err := filepath.Glob("docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range docs {
		pages[filepath.ToSlash(p)] = read(p)
	}
	changelog := read("CHANGELOG.md")
	sections := regexp.MustCompile(`(?m)^## `).FindAllStringIndex(changelog, 2)
	if len(sections) == 0 {
		t.Fatal("CHANGELOG.md has no release section")
	}
	top := changelog[sections[0][0]:]
	if len(sections) > 1 {
		top = changelog[sections[0][0]:sections[1][0]]
	}
	pages["CHANGELOG.md (newest section)"] = top

	// Prose wraps, so any run of whitespace separates the words.
	moduleRe := regexp.MustCompile(`Go\s+Cryptographic\s+Module\s+(v[0-9]+\.[0-9]+\.[0-9]+)`)
	lineRe := regexp.MustCompile(`module=(v[0-9][^\s` + "`" + `]*)`)
	idRe := regexp.MustCompile(`module-id=(v[0-9][^\s` + "`" + `]*)`)
	certRe := regexp.MustCompile(`CMVP\s+certificate\s+#([0-9]+)`)
	certs := map[string][]string{}
	for p, text := range pages {
		for _, m := range moduleRe.FindAllStringSubmatch(text, -1) {
			if m[1] != module {
				t.Errorf("%s names the Go Cryptographic Module %s; the pin is %s", p, m[1], module)
			}
		}
		for _, m := range lineRe.FindAllStringSubmatch(text, -1) {
			if m[1] != module {
				t.Errorf("%s shows module=%s; the pin is %s", p, m[1], module)
			}
		}
		for _, m := range idRe.FindAllStringSubmatch(text, -1) {
			if m[1] != module && !strings.HasPrefix(m[1], module+"-") {
				t.Errorf("%s shows module-id=%s; the pin is %s", p, m[1], module)
			}
		}
		for _, m := range certRe.FindAllStringSubmatch(text, -1) {
			certs[m[1]] = append(certs[m[1]], p)
		}
	}
	if len(certs) != 1 {
		t.Errorf("the docs give %d different CMVP certificate numbers: %v", len(certs), certs)
	}
	if n := len(moduleRe.FindAllString(top, -1)); n != 1 {
		t.Errorf("the newest CHANGELOG section names the module %d times; want once", n)
	}
	guide := pages["docs/fips.md"]
	if !moduleRe.MatchString(guide) || !certRe.MatchString(guide) {
		t.Errorf("docs/fips.md does not name the module and its CMVP certificate")
	}
	if !strings.Contains(guide, minGo) {
		t.Errorf("docs/fips.md does not name %s, the oldest Go that builds the pinned module", minGo)
	}
}
