package repotest

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// releaseWorkflow is the workflow that signs and publishes a release.
const releaseWorkflow = ".github/workflows/release.yaml"

var (
	goreleaserVersionRe = regexp.MustCompile(`^v2\.[0-9]+\.[0-9]+$`)
	binfmtImageRe       = regexp.MustCompile(`^docker\.io/tonistiigi/binfmt:qemu-v[0-9.]+@sha256:[0-9a-f]{64}$`)
	buildkitImageRe     = regexp.MustCompile(`^moby/buildkit:v[0-9.]+@sha256:[0-9a-f]{64}$`)
	// signingSecretRe matches every way a job can read the signing secrets:
	// by name, by index, or all of them at once. GitHub's expressions ignore
	// case in context names, property names and function names, and allow
	// whitespace around operators and arguments, so this does too.
	// secrets.* is the object filter, which yields every secret's value.
	signingSecretRe = regexp.MustCompile(`(?i)secrets\s*(\.\s*(gpg_|mldsa_|\*)|\[)|tojson\s*\(\s*secrets\s*\)`)
	// ed25519SecretRe matches the Ed25519 key's secrets, which nothing reads
	// from 0.24.0.
	ed25519SecretRe = regexp.MustCompile(`(?i)secrets\s*\.\s*gpg_(private_key|passphrase)\b`)
	// signerBuildRe matches building the ML-DSA signer from this tree.
	signerBuildRe = regexp.MustCompile(`(?m)\bgo build\b[^\n]*\s\./internal/cmd/mldsasign(\s|$)`)
	// signerFetchRe matches fetching or running the signer some other way.
	signerFetchRe = regexp.MustCompile(`\bgo (install|run)\b|mldsasign\S*@`)
	// statusFunctionRe matches the status functions that let a job run when
	// a job it needs did not succeed.
	statusFunctionRe = regexp.MustCompile(`(?i)\b(always|failure|cancelled)\s*\(`)
)

// workflowJob is one job of a workflow file.
type workflowJob struct {
	file string // slash-separated path from the repository root
	id   string
	node *yaml.Node // the job's mapping
}

// workflowStep is one step of a job.
type workflowStep struct {
	job   *workflowJob
	index int
	name  string // the step's name:, or its uses: when it has none
	uses  string
	with  *yaml.Node // nil when the step has no with:
	node  *yaml.Node // the step's mapping
}

// run returns the step's run: script, or "".
func (s workflowStep) run() string {
	v, _ := scalarValue(mapValue(s.node, "run"))
	return v
}

// env returns the step's env.<key>, and whether it is set.
func (s workflowStep) env(key string) (string, bool) {
	return scalarValue(mapValue(mapValue(s.node, "env"), key))
}

func (s workflowStep) String() string {
	return fmt.Sprintf("%s job %s step %d (%s)", s.job.file, s.job.id, s.index+1, s.name)
}

// maxAliasDepth bounds how many aliases resolve follows, so an alias cycle
// cannot loop forever.
const maxAliasDepth = 32

// resolve follows a YAML alias (*name) to the node its anchor (&name) marks.
// GitHub accepts anchors and aliases in workflows, so a value can be written
// once and reused in another job.
func resolve(n *yaml.Node) *yaml.Node {
	for i := 0; n != nil && n.Kind == yaml.AliasNode; i++ {
		if i == maxAliasDepth {
			return nil
		}
		n = n.Alias
	}
	return n
}

// mapValue returns the value under key in a mapping node, or nil, following
// aliases. A key not set directly is looked up in the mappings a merge key
// (<<: *name) brings in, in order, as YAML defines.
func mapValue(n *yaml.Node, key string) *yaml.Node {
	return mapValueDepth(n, key, 0)
}

func mapValueDepth(n *yaml.Node, key string, depth int) *yaml.Node {
	n = resolve(n)
	if n == nil || n.Kind != yaml.MappingNode || depth > maxAliasDepth {
		return nil
	}
	var merges []*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := resolve(n.Content[i])
		if k == nil {
			continue
		}
		if k.Value == key {
			return resolve(n.Content[i+1])
		}
		if k.Tag == "!!merge" {
			merges = append(merges, resolve(n.Content[i+1]))
		}
	}
	for _, m := range merges {
		sources := []*yaml.Node{m}
		if m != nil && m.Kind == yaml.SequenceNode {
			sources = m.Content
		}
		for _, src := range sources {
			if v := mapValueDepth(src, key, depth+1); v != nil {
				return v
			}
		}
	}
	return nil
}

// scalarValue returns a scalar node's text, following an alias.
func scalarValue(n *yaml.Node) (string, bool) {
	n = resolve(n)
	if n == nil || n.Kind != yaml.ScalarNode {
		return "", false
	}
	return n.Value, true
}

// withInput returns a step's with.<key> as text, and whether it is set.
func (s workflowStep) withInput(key string) (string, bool) {
	return scalarValue(mapValue(s.with, key))
}

// nodeText joins every key and value under n, following aliases, so a
// pattern can be searched for anywhere in a job. Comments are not included:
// they cannot read a secret.
func nodeText(n *yaml.Node) string {
	var b strings.Builder
	seen := map[*yaml.Node]bool{}
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n = resolve(n); n == nil || seen[n] {
			return
		}
		seen[n] = true
		if n.Kind == yaml.ScalarNode {
			b.WriteString(n.Value)
			b.WriteByte('\n')
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

// jobEnvironment returns the environment a job deploys to, written either as
// a name or as a mapping with name:, and whether the job sets environment: at
// all.
func jobEnvironment(job *yaml.Node) (string, bool) {
	env := mapValue(job, "environment")
	if env == nil {
		return "", false
	}
	if v, ok := scalarValue(env); ok {
		return v, true
	}
	v, _ := scalarValue(mapValue(env, "name"))
	return v, true
}

// jobNeeds returns a job's needs:, written either as one name or a list.
func jobNeeds(job *yaml.Node) []string {
	n := mapValue(job, "needs")
	if v, ok := scalarValue(n); ok {
		return []string{v}
	}
	var out []string
	if n != nil && n.Kind == yaml.SequenceNode {
		for _, c := range n.Content {
			if v, ok := scalarValue(c); ok {
				out = append(out, v)
			}
		}
	}
	return out
}

// loadWorkflows parses every workflow file. A file that does not parse, or
// has no jobs, is reported and skipped.
func loadWorkflows(t *testing.T) ([]*workflowJob, []workflowStep) {
	t.Helper()
	var files []string
	for _, pattern := range []string{"*.yaml", "*.yml"} {
		m, err := filepath.Glob(filepath.Join(filepath.FromSlash(".github/workflows"), pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	slices.Sort(files)
	if len(files) == 0 {
		t.Fatal("no workflow files under .github/workflows")
	}

	var jobs []*workflowJob
	var steps []workflowStep
	for _, f := range files {
		file := filepath.ToSlash(f)
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(strings.ReplaceAll(string(b), "\r\n", "\n")), &doc); err != nil {
			t.Errorf("%s does not parse: %v", file, err)
			continue
		}
		if len(doc.Content) == 0 {
			t.Errorf("%s is empty", file)
			continue
		}
		jobsNode := mapValue(doc.Content[0], "jobs")
		if jobsNode == nil || jobsNode.Kind != yaml.MappingNode {
			t.Errorf("%s has no jobs: mapping", file)
			continue
		}
		for i := 0; i+1 < len(jobsNode.Content); i += 2 {
			job := &workflowJob{file: file, id: jobsNode.Content[i].Value, node: resolve(jobsNode.Content[i+1])}
			jobs = append(jobs, job)
			stepsNode := mapValue(job.node, "steps")
			if stepsNode == nil {
				continue
			}
			for j, st := range stepsNode.Content {
				st = resolve(st)
				uses, _ := scalarValue(mapValue(st, "uses"))
				name, ok := scalarValue(mapValue(st, "name"))
				if !ok {
					name = uses
				}
				steps = append(steps, workflowStep{job: job, index: j, name: name, uses: uses, with: mapValue(st, "with"), node: st})
			}
		}
	}
	return jobs, steps
}

// isReleaseEnvironment reports whether an environment name is `release`.
// GitHub's environment names are not case sensitive.
func isReleaseEnvironment(env string) bool {
	return strings.EqualFold(strings.TrimSpace(env), "release")
}

// driverOptImages returns every `image` value in a setup-buildx-action
// driver-opts input. The action passes each line as one --driver-opt, and
// buildx reads each of those as a CSV record of key=value fields into one
// map, so an image= field anywhere in any line counts, and the last one
// wins.
func driverOptImages(opts string) ([]string, error) {
	var images []string
	for _, line := range strings.Split(opts, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		fields, err := csv.NewReader(strings.NewReader(line)).Read()
		if err != nil {
			return nil, fmt.Errorf("driver-opts line %q is not CSV as buildx reads it: %v", line, err)
		}
		for _, f := range fields {
			if k, v, ok := strings.Cut(f, "="); ok && strings.EqualFold(strings.TrimSpace(k), "image") {
				images = append(images, v)
			}
		}
	}
	return images, nil
}

// stepsUsing returns the steps that run the given action, at any version.
// action is lower case; GitHub matches owner and repository names in uses:
// without regard to case.
func stepsUsing(steps []workflowStep, action string) []workflowStep {
	var out []workflowStep
	for _, s := range steps {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s.uses)), action+"@") {
			out = append(out, s)
		}
	}
	return out
}

// checkPinned checks that each step sets a value valid() accepts, that all of
// them set the same value, that there are at least min such steps, and that
// at least one is in release.yaml. what names the pin in failure messages.
func checkPinned(t *testing.T, what string, steps []workflowStep, min int, value func(workflowStep) (string, error)) {
	t.Helper()
	byValue := map[string][]string{}
	inRelease := false
	for _, s := range steps {
		if s.job.file == releaseWorkflow {
			inRelease = true
		}
		v, err := value(s)
		if err != nil {
			t.Errorf("%s: %s %v", s, what, err)
			continue
		}
		byValue[v] = append(byValue[v], s.String())
	}
	if len(steps) < min {
		t.Errorf("found %d steps setting the %s, want at least %d", len(steps), what, min)
	}
	if !inRelease {
		t.Errorf("no step in %s sets the %s", releaseWorkflow, what)
	}
	if len(byValue) > 1 {
		var lines []string
		for v, where := range byValue {
			lines = append(lines, fmt.Sprintf("  %s: %s", v, strings.Join(where, "; ")))
		}
		slices.Sort(lines)
		t.Errorf("the %s differs between steps; bump every occurrence together:\n%s", what, strings.Join(lines, "\n"))
	}
}

// TestWorkflowToolPins checks the release signing job and the tools that run
// beside it. The signing keys are secrets of the `release` environment, so
// only a job that references that environment can read them: the test checks
// that every job reading a signing secret references it, and that the only
// such job is release.yaml's build, which runs after the gate. goreleaser,
// the QEMU emulator image and the BuildKit image run in that job while the
// keys are loaded, and nothing bumps them automatically (Dependabot updates
// `uses:` lines, not `with:` inputs), so each is pinned to an exact version
// or digest, the same value everywhere it is used.
//
// Not checked: a run: step, or a uses: docker://... step, that pulls or runs
// an image itself; driver-opts on setup-buildx-action's append: nodes; a
// duplicate YAML key (the test reads the first, which may not be the one
// GitHub uses); a workflow-level env: that reads a secret; the jobs of a
// reusable workflow in another repository, which are not in this tree to
// scan; and what the gate's own steps do (for example continue-on-error on
// one of them): check 5 checks only that build needs gate and that gate stays
// outside the environment.
//
// REVERT-PROOF: version: "~> v2" in either goreleaser step fails 1; v2.20.4
// in one file only fails 1 (equality); removing image: from any QEMU step
// fails 2; a different digest on one golangci.yaml QEMU step fails 2; a
// second QEMU step written uses: Docker/setup-qemu-action with no image:
// fails 2; cache-image: true in release.yaml fails 3; removing environment:
// release from build fails 4; adding PASS: ${{ secrets.GPG_PASSPHRASE }},
// ${{ secrets.gpg_passphrase }}, ${{ Secrets.GPG_PASSPHRASE }},
// ALL: ${{ toJSON(secrets) }}, ${{ toJson(secrets) }} or
// ${{ toJSON( secrets ) }}, ${{ toJSON(secrets.*) }} or
// ${{ join(secrets.*, ',') }} to a docker-syver.yaml step's env fails 4, and so does X: ${{ secrets.MLDSA_PRIVATE_KEY }}; a
// second release.yaml job that reuses build's environment and the goreleaser
// step's env through YAML aliases (environment: *rel, env: *keys), or build
// itself through a merge key, fails 4;
// environment: Release or environment: ${{ 'release' }} on another job fails
// 4; environment: release on gate fails 4 and 5; if: always() on build fails
// 5; removing driver-opts from release.yaml's buildx step fails 6, and so
// does a second driver-opts line network=host,image=moby/buildkit:latest or
// "image=moby/buildkit:buildx-stable-1". Moving the ML-DSA key check after
// the goreleaser step fails 7, and so do building the signer with
// `go install github.com/krameff/syver/internal/cmd/mldsasign@latest`,
// misspelling the goreleaser step's secret as secrets.MLDSA_PRIVATE_KEYS and
// deleting the step that verifies the published ML-DSA signatures; leaving the
// Ed25519 key's import in place fails 8, and so does removing the gate's
// ./ci/mldsa-interop.sh step.
func TestWorkflowToolPins(t *testing.T) {
	jobs, steps := loadWorkflows(t)

	// 1. goreleaser is an exact v2 release, the same everywhere.
	checkPinned(t, "goreleaser version", stepsUsing(steps, "goreleaser/goreleaser-action"), 2,
		func(s workflowStep) (string, error) {
			if f, ok := s.withInput("version-file"); ok {
				return "", fmt.Errorf("is read from version-file %q; set with.version to an exact release instead", f)
			}
			v, ok := s.withInput("version")
			if !ok {
				return "", fmt.Errorf("is not set; the action then installs the newest v2")
			}
			if !goreleaserVersionRe.MatchString(v) {
				return "", fmt.Errorf("is %q; want an exact release matching %s", v, goreleaserVersionRe)
			}
			return v, nil
		})

	// 2. The QEMU emulator image is pinned by digest, the same everywhere.
	qemu := stepsUsing(steps, "docker/setup-qemu-action")
	checkPinned(t, "QEMU (binfmt) image", qemu, 1,
		func(s workflowStep) (string, error) {
			v, ok := s.withInput("image")
			if !ok {
				return "", fmt.Errorf("is not set; the action then runs the moving binfmt:latest")
			}
			if !binfmtImageRe.MatchString(v) {
				return "", fmt.Errorf("is %q; want a tag pinned by digest matching %s", v, binfmtImageRe)
			}
			return v, nil
		})

	// 3. The signing job never loads the emulator image from the cache.
	for _, s := range qemu {
		if s.job.file != releaseWorkflow {
			continue
		}
		if v, ok := s.withInput("cache-image"); !ok || v != "false" {
			t.Errorf("%s: cache-image is %q (set: %v); want false, so the signing job always pulls the pinned image", s, v, ok)
		}
	}

	// 4. Only release.yaml's build job can read the signing secrets.
	var build, gate *workflowJob
	for _, job := range jobs {
		env, _ := jobEnvironment(job.node)
		if strings.Contains(env, "${{") {
			t.Errorf("%s job %s sets environment to the expression %q; name the environment literally, so it can be checked",
				job.file, job.id, env)
		}
		if signingSecretRe.MatchString(nodeText(job.node)) && !isReleaseEnvironment(env) {
			t.Errorf("%s job %s reads a signing secret but does not reference the release environment (environment %q)",
				job.file, job.id, env)
		}
		if isReleaseEnvironment(env) && (job.file != releaseWorkflow || job.id != "build") {
			t.Errorf("%s job %s references the release environment; only %s job build may", job.file, job.id, releaseWorkflow)
		}
		if job.file == releaseWorkflow {
			switch job.id {
			case "build":
				build = job
			case "gate":
				gate = job
			}
		}
	}
	if build == nil || gate == nil {
		t.Fatalf("%s: want jobs gate and build, found gate %v and build %v", releaseWorkflow, gate != nil, build != nil)
	}
	if env, _ := jobEnvironment(build.node); !isReleaseEnvironment(env) {
		t.Errorf("%s job build: environment is %q, want release", releaseWorkflow, env)
	}

	// 5. The gate runs outside the environment, and before build.
	if env, ok := jobEnvironment(gate.node); ok {
		t.Errorf("%s job gate sets environment %q; it must stay outside, so approval is asked for only after it passes", releaseWorkflow, env)
	}
	if !slices.Contains(jobNeeds(build.node), "gate") {
		t.Errorf("%s job build needs %q; want it to need gate", releaseWorkflow, jobNeeds(build.node))
	}
	if cond, _ := scalarValue(mapValue(build.node, "if")); statusFunctionRe.MatchString(cond) {
		t.Errorf("%s job build has if: %q; a status function lets it run when gate did not succeed", releaseWorkflow, cond)
	}

	// 6. The BuildKit image is pinned by digest, the same everywhere.
	checkPinned(t, "BuildKit image", stepsUsing(steps, "docker/setup-buildx-action"), 1,
		func(s workflowStep) (string, error) {
			opts, ok := s.withInput("driver-opts")
			if !ok {
				return "", fmt.Errorf("is not set in driver-opts; buildx then starts the moving moby/buildkit:buildx-stable-1")
			}
			images, err := driverOptImages(opts)
			if err != nil {
				return "", err
			}
			if len(images) != 1 {
				return "", fmt.Errorf("is set by %d image fields in driver-opts (%q), want exactly one", len(images), images)
			}
			if !buildkitImageRe.MatchString(images[0]) {
				return "", fmt.Errorf("is %q; want a tag pinned by digest matching %s", images[0], buildkitImageRe)
			}
			return images[0], nil
		})

	// 7. The ML-DSA signer is built from this tree, and the key is checked,
	// before goreleaser signs with it; the signatures are checked after.
	var buildSteps []workflowStep
	for _, s := range steps {
		if s.job == build {
			buildSteps = append(buildSteps, s)
		}
	}
	gor, signer, guard, postSign := -1, -1, -1, -1
	for _, s := range buildSteps {
		r := s.run()
		switch {
		case strings.HasPrefix(strings.ToLower(strings.TrimSpace(s.uses)), "goreleaser/goreleaser-action@"):
			if gor < 0 {
				gor = s.index
			}
		case signerBuildRe.MatchString(r):
			if signer < 0 {
				signer = s.index
			}
		case strings.Contains(r, "mldsasign check krameff-syver-key-mldsa.pem"):
			if guard < 0 {
				guard = s.index
			}
		}
	}
	for _, s := range buildSteps {
		r := s.run()
		if gor >= 0 && s.index > gor && strings.Contains(r, ".mldsa.sig") && strings.Contains(r, "openssl pkeyutl -verify") &&
			strings.Contains(r, "krameff-syver-key-mldsa.pem") {
			postSign = s.index
		}
	}
	switch {
	case gor < 0:
		t.Errorf("%s job build: no goreleaser step", releaseWorkflow)
	case signer < 0 || signer > gor:
		t.Errorf("%s job build: no step builds ./internal/cmd/mldsasign with go build before the goreleaser step (signer step %d, goreleaser step %d)",
			releaseWorkflow, signer+1, gor+1)
	case guard < 0 || guard > gor || guard < signer:
		t.Errorf("%s job build: no step runs `mldsasign check krameff-syver-key-mldsa.pem` after the signer is built and before the goreleaser step (check step %d, signer step %d, goreleaser step %d)",
			releaseWorkflow, guard+1, signer+1, gor+1)
	case postSign < 0:
		t.Errorf("%s job build: no step after goreleaser verifies the .mldsa.sig files with openssl pkeyutl -verify and krameff-syver-key-mldsa.pem", releaseWorkflow)
	}
	const keyExpr = "${{ secrets.MLDSA_PRIVATE_KEY }}"
	for _, i := range []int{guard, gor} {
		if i < 0 {
			continue
		}
		s := buildSteps[i]
		if v, ok := s.env("MLDSA_PRIVATE_KEY"); !ok || v != keyExpr {
			t.Errorf("%s: env.MLDSA_PRIVATE_KEY is %q (set: %v), want %q", s, v, ok, keyExpr)
		}
	}
	for _, s := range steps {
		if r := s.run(); strings.Contains(r, "mldsasign") && signerFetchRe.MatchString(r) {
			t.Errorf("%s: fetches or runs mldsasign with go install, go run or an @version; build it from this tree with go build", s)
		}
	}

	// 8. Nothing reads the Ed25519 key's secrets, and the gate checks the
	// ML-DSA signatures with OpenSSL.
	for _, job := range jobs {
		if ed25519SecretRe.MatchString(nodeText(job.node)) {
			t.Errorf("%s job %s reads secrets.GPG_PRIVATE_KEY or secrets.GPG_PASSPHRASE; releases are no longer signed with the Ed25519 key",
				job.file, job.id)
		}
	}
	interop := false
	for _, s := range steps {
		if s.job == gate && strings.Contains(s.run(), "./ci/mldsa-interop.sh") {
			interop = true
		}
	}
	if !interop {
		t.Errorf("%s job gate does not run ./ci/mldsa-interop.sh", releaseWorkflow)
	}
}
