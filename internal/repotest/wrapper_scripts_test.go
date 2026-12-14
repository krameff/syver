package repotest

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// fakeRuntime stands in for docker, nerdctl or podman. It records every
// invocation, one per line, and answers just enough for the wrapper to walk
// its happy path. FAKE_ROOTLESS=1 makes `info` report a rootless daemon the
// way both docker and nerdctl do, through SecurityOptions.
const fakeRuntime = `#!/bin/bash
echo "$*" >> "$FAKE_RUNTIME_LOG"
case "$1" in
  info)
    if [ "$FAKE_ROOTLESS" = 1 ]; then
      echo '["name=seccomp,profile=builtin","name=rootless"]'
    else
      echo '["name=seccomp,profile=builtin"]'
    fi ;;
  run|create) echo fakecontainerid0 ;;
  inspect) echo true ;;
esac
exit 0
`

// TestWrapperContainerRuntimes drives the dsyver and dgoss wrappers against a
// fake runtime on PATH, so the runtime allowlist and the rootless nerdctl guard
// are exercised without a container engine.
//
// REVERT-PROOF: dropping nerdctl from the allowlist fails the nerdctl cases;
// removing the rootless guard fails "nerdctl rootless cp", because the wrapper
// then goes on to `create`.
func TestWrapperContainerRuntimes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the wrappers are bash scripts driving a local container runtime")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}

	tests := []struct {
		name      string
		runtime   string
		strategy  string
		rootless  bool
		wantOK    bool
		wantErr   string
		wantCalls []string
		denyCalls []string
	}{
		{
			name: "unknown runtime", runtime: "bogus", strategy: "mount",
			wantErr: "Runtime must be one of docker, nerdctl or podman",
		},
		{
			name: "nerdctl mount", runtime: "nerdctl", strategy: "mount", wantOK: true,
			wantCalls: []string{"run -d -v", "exec fakecontainerid0"},
		},
		{
			name: "nerdctl rootful cp", runtime: "nerdctl", strategy: "cp", wantOK: true,
			wantCalls: []string{"create", "cp ", "start fakecontainerid0"},
		},
		{
			name: "nerdctl rootless cp", runtime: "nerdctl", strategy: "cp", rootless: true,
			wantErr:   "not supported with rootless nerdctl",
			denyCalls: []string{"create", "cp "},
		},
		{
			// Rootless docker copies into a created container without trouble,
			// so the guard must not reach beyond nerdctl.
			name: "docker rootless cp", runtime: "docker", strategy: "cp", rootless: true, wantOK: true,
			wantCalls: []string{"create", "cp ", "start fakecontainerid0"},
			denyCalls: []string{"info"},
		},
		{
			name: "podman mount", runtime: "podman", strategy: "mount", wantOK: true,
			wantCalls: []string{"run -d -v", "exec fakecontainerid0"},
		},
	}

	for _, script := range []string{"dsyver", "dgoss"} {
		scriptPath, err := filepath.Abs(filepath.Join("extras", "dsyver", script))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range tests {
			t.Run(script+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				binDir := filepath.Join(dir, "bin")
				specDir := filepath.Join(dir, "spec")
				for _, d := range []string{binDir, specDir} {
					if err := os.Mkdir(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if tc.runtime != "bogus" {
					if err := os.WriteFile(filepath.Join(binDir, tc.runtime), []byte(fakeRuntime), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(specDir, "goss.yaml"), []byte("file: {}\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				// Stands in for the syver binary: the wrapper only copies it.
				fakeSyver := filepath.Join(dir, "syver")
				if err := os.WriteFile(fakeSyver, []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				callLog := filepath.Join(dir, "calls.log")
				rootless := "0"
				if tc.rootless {
					rootless = "1"
				}

				cmd := exec.Command(bash, scriptPath, "run", "example/image")
				cmd.Env = append(os.Environ(),
					"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
					"CONTAINER_RUNTIME="+tc.runtime,
					"GOSS_FILES_STRATEGY="+tc.strategy,
					"GOSS_FILES_PATH="+specDir,
					"GOSS_PATH="+fakeSyver,
					"GOSS_SLEEP=0",
					"DGOSS_TEMP_DIR="+dir,
					"FAKE_RUNTIME_LOG="+callLog,
					"FAKE_ROOTLESS="+rootless,
				)
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				runErr := cmd.Run()

				callBytes := readCallLog(t, callLog)
				calls := string(callBytes)
				detail := "stderr:\n" + stderr.String() + "\nruntime calls:\n" + calls

				if tc.wantOK && runErr != nil {
					t.Fatalf("wrapper failed: %v\n%s", runErr, detail)
				}
				if !tc.wantOK {
					if runErr == nil {
						t.Fatalf("wrapper succeeded, want failure\n%s", detail)
					}
					if !strings.Contains(stderr.String(), tc.wantErr) {
						t.Fatalf("stderr does not contain %q\n%s", tc.wantErr, detail)
					}
				}
				for _, c := range tc.wantCalls {
					if !containsLinePrefix(calls, c) {
						t.Errorf("runtime was never called with %q\n%s", c, detail)
					}
				}
				for _, c := range tc.denyCalls {
					if containsLinePrefix(calls, c) {
						t.Errorf("runtime was called with %q and should not have been\n%s", c, detail)
					}
				}
			})
		}
	}
}

func containsLinePrefix(s, prefix string) bool {
	for line := range strings.SplitSeq(s, "\n") {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

// readCallLog returns what a fake runtime recorded. A missing log means the
// runtime was never called, which some cases expect, so it reads as empty;
// any other read error fails the test rather than passing as an empty log.
func readCallLog(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return b
}

// TestWrapperAdditionalCopyPath proves dsyver and dgoss treat
// SYVER_ADDITIONAL_COPY_PATH as a colon-separated list: every directory is
// staged and made readable (chmod -R 755), not only the first.
//
// REVERT-PROOF: restoring the quoted `for dir in "$(echo ... | sed 's/:/ /g')"`
// loop in either script fails all three of its cases: the loop runs once, so
// only the first directory is chmodded and a path with a space is split apart.
func TestWrapperAdditionalCopyPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the wrappers are bash scripts driving a local container runtime")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}

	tests := []struct {
		name string
		dirs []string // directories to create, each holding one private file
		list string   // the variable's value, with each {i} replaced by dirs[i]
	}{
		{name: "two entries", dirs: []string{"extra-a", "extra-b"}, list: "{0}:{1}"},
		{name: "path with a space", dirs: []string{"extra-a", "extra b"}, list: "{0}:{1}"},
		{name: "empty entries are skipped", dirs: []string{"extra-a", "extra-b"}, list: "{0}::{1}:"},
	}

	for _, script := range []string{"dsyver", "dgoss"} {
		scriptPath, err := filepath.Abs(filepath.Join("extras", "dsyver", script))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range tests {
			t.Run(script+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				binDir := filepath.Join(dir, "bin")
				specDir := filepath.Join(dir, "spec")
				stage := filepath.Join(dir, "stage")
				for _, d := range []string{binDir, specDir, stage} {
					if err := os.Mkdir(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(binDir, "podman"), []byte(stagingRuntime), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(specDir, "goss.yaml"), []byte("file: {}\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				fakeSyver := filepath.Join(dir, "syver")
				if err := os.WriteFile(fakeSyver, []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				list := tc.list
				for i, d := range tc.dirs {
					p := filepath.Join(dir, d)
					if err := os.Mkdir(p, 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(p, "f.sh"), []byte("#!/bin/sh\n"), 0o600); err != nil {
						t.Fatal(err)
					}
					list = strings.ReplaceAll(list, "{"+strconv.Itoa(i)+"}", p)
				}
				callLog := filepath.Join(dir, "calls.log")

				cmd := exec.Command(bash, scriptPath, "run", "example/image")
				cmd.Env = append(os.Environ(),
					"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
					"CONTAINER_RUNTIME=podman",
					"GOSS_FILES_STRATEGY=mount",
					"GOSS_FILES_PATH="+specDir,
					"GOSS_PATH="+fakeSyver,
					"GOSS_SLEEP=0",
					"DGOSS_TEMP_DIR="+dir,
					"SYVER_ADDITIONAL_COPY_PATH="+list,
					"FAKE_RUNTIME_LOG="+callLog,
					"FAKE_STAGE="+stage,
				)
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				runErr := cmd.Run()
				detail := "stderr:\n" + stderr.String() + "\nruntime calls:\n" + string(readCallLog(t, callLog))
				if runErr != nil {
					t.Fatalf("wrapper failed: %v\n%s", runErr, detail)
				}

				// Each file was created 0600, so an execute bit on the staged
				// copy is the chmod -R 755 having reached that directory.
				for _, d := range tc.dirs {
					fi, err := os.Stat(filepath.Join(stage, d, "f.sh"))
					if err != nil {
						t.Errorf("%s was not staged: %v\n%s", d, err, detail)
						continue
					}
					if fi.Mode().Perm()&0o100 == 0 {
						t.Errorf("%s/f.sh staged with mode %v, want chmod 755 applied\n%s", d, fi.Mode().Perm(), detail)
					}
				}
			})
		}
	}
}

// TestKsyverUsage proves ksyver and kgoss print their usage with the script's
// own name, and still print the rest of the text literally. The text is a
// quoted heredoc, so a $(basename $0) inside it was printed as written.
//
// REVERT-PROOF: moving the Usage line back inside the heredoc fails every
// case of both scripts; restoring the bare `kgoss_cmd=$1;
// shift` fails "no arguments", which then exits 1 with no usage at all.
func TestKsyverUsage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("ksyver is a bash script")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	for _, script := range []string{"ksyver", "kgoss"} {
		scriptPath, err := filepath.Abs(filepath.Join("extras", "ksyver", script))
		if err != nil {
			t.Fatal(err)
		}
		for name, args := range map[string][]string{"bogus command": {"bogus"}, "no arguments": nil} {
			t.Run(script+"/"+name, func(t *testing.T) {
				dir := t.TempDir()
				fake := filepath.Join(dir, "fake")
				if err := os.WriteFile(fake, []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(bash, append([]string{scriptPath}, args...)...)
				cmd.Env = append(os.Environ(), "GOSS_PATH="+fake, "GOSS_KUBECTL_BIN="+fake)
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				err := cmd.Run()

				exitErr, ok := err.(*exec.ExitError)
				if !ok || exitErr.ExitCode() != 2 {
					t.Errorf("want exit status 2 from usage, got %v", err)
				}
				out := stderr.String()
				if want := "Usage: " + script + " [command] [options]\n"; !strings.Contains(out, want) {
					t.Errorf("usage does not contain %q\n%s", want, out)
				}
				if want := `GOSS_KUBECTL_BIN="$(which kubectl)"`; !strings.Contains(out, want) {
					t.Errorf("usage no longer prints %q literally\n%s", want, out)
				}
			})
		}
	}
}

// TestWrapperSyverTempDir proves SYVER_TEMP_DIR steers where each wrapper builds
// its working directory. That is otherwise invisible: the directory is removed
// on exit, and the only place it surfaces is the bind mount handed to the
// container runtime.
//
// It needs a test of its own because DGOSS_TEMP_DIR is the one variable the
// pairing loop cannot fold. Its legacy name carries the SCRIPT prefix rather
// than the product one, and GOSS_TEMP_DIR has never existed, so the loop would
// look for a name nothing sets. Both wrappers handle it separately and both are
// covered here: dgoss already folds the other nine SYVER_* names, so omitting
// this one would have been inconsistent inside dgoss itself, not merely against
// dsyver.
//
// REVERT-PROOF: delete the SYVER_TEMP_DIR block from either script and that
// script's "syver only" and "syver wins over dgoss" cases fail, because the
// wrapper falls back to /tmp and the mount no longer sits under the test's
// directory. "empty syver" keeps passing, which is the point of having it.
func TestWrapperSyverTempDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the wrappers are bash scripts driving a local container runtime")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}

	tests := []struct {
		name string
		// syver is the subdirectory SYVER_TEMP_DIR points at, or "" for unset.
		syver string
		// exportEmptySyver exports SYVER_TEMP_DIR with an empty value, which
		// must be treated as unset rather than shadowing DGOSS_TEMP_DIR.
		exportEmptySyver bool
		// dgoss is the subdirectory DGOSS_TEMP_DIR points at, or "" for unset.
		dgoss string
		// want is the subdirectory the bind mount must sit under.
		want string
	}{
		{name: "syver only", syver: "a", want: "a"},
		{name: "syver wins over dgoss", syver: "a", dgoss: "b", want: "a"},
		{name: "empty syver cannot shadow dgoss", exportEmptySyver: true, dgoss: "b", want: "b"},
	}

	for _, script := range []string{"dsyver", "dgoss"} {
		scriptPath, err := filepath.Abs(filepath.Join("extras", "dsyver", script))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range tests {
			t.Run(script+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				binDir := filepath.Join(dir, "bin")
				specDir := filepath.Join(dir, "spec")
				for _, d := range []string{binDir, specDir, filepath.Join(dir, "a"), filepath.Join(dir, "b")} {
					if err := os.Mkdir(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(binDir, "podman"), []byte(fakeRuntime), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(specDir, "goss.yaml"), []byte("file: {}\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				// Stands in for the syver binary: the wrapper only copies it.
				fakeSyver := filepath.Join(dir, "syver")
				if err := os.WriteFile(fakeSyver, []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				callLog := filepath.Join(dir, "calls.log")

				cmd := exec.Command(bash, scriptPath, "run", "example/image")
				cmd.Env = append(os.Environ(),
					"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
					"CONTAINER_RUNTIME=podman",
					"GOSS_FILES_STRATEGY=mount",
					"GOSS_FILES_PATH="+specDir,
					"GOSS_PATH="+fakeSyver,
					"GOSS_SLEEP=0",
					"FAKE_RUNTIME_LOG="+callLog,
					"FAKE_ROOTLESS=0",
				)
				// Each variable is set only when the case asks for it, so
				// "unset" is genuinely unset rather than an empty string.
				if tc.syver != "" {
					cmd.Env = append(cmd.Env, "SYVER_TEMP_DIR="+filepath.Join(dir, tc.syver))
				}
				if tc.exportEmptySyver {
					cmd.Env = append(cmd.Env, "SYVER_TEMP_DIR=")
				}
				if tc.dgoss != "" {
					cmd.Env = append(cmd.Env, "DGOSS_TEMP_DIR="+filepath.Join(dir, tc.dgoss))
				}

				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				if err := cmd.Run(); err != nil {
					t.Fatalf("wrapper failed: %v\nstderr:\n%s", err, stderr.String())
				}

				callBytes := readCallLog(t, callLog)
				calls := string(callBytes)
				mount := ""
				for line := range strings.SplitSeq(calls, "\n") {
					if strings.HasPrefix(line, "run -d -v ") {
						mount = line
						break
					}
				}
				if mount == "" {
					t.Fatalf("the runtime was never asked to mount anything\ncalls:\n%s", calls)
				}
				wantPrefix := filepath.Join(dir, tc.want) + string(os.PathSeparator) + "tmp."
				if !strings.Contains(mount, wantPrefix) {
					t.Errorf("mount does not sit under %s\n  mount: %s\n  calls:\n%s", wantPrefix, mount, calls)
				}
			})
		}
	}
}

// stagingRuntime stands in for docker, podman or kubectl and snapshots whatever
// the wrapper hands the container: the source of a `-v SRC:...` bind mount, or
// the local source of a `cp SRC/. ...`. The staging directory itself is removed
// when the wrapper exits, so this copy is the only way to see what it staged.
const stagingRuntime = `#!/bin/bash
echo "$*" >> "$FAKE_RUNTIME_LOG"
prev=
for a in "$@"; do
  if [ "$prev" = "-v" ]; then cp -r "${a%%:*}/." "$FAKE_STAGE/"; fi
  prev=$a
done
if [ "$1" = cp ] && [ "${2%/.}" != "$2" ]; then cp -r "$2" "$FAKE_STAGE/"; fi
case "$1" in
  run|create) echo fakecontainerid0 ;;
  inspect) echo true ;;
esac
exit 0
`

// TestWrapperSpecDiscovery proves every wrapper, the syver-named ones and the
// goss-named shims alike, finds a spec under the same names the binary does:
// syver.yaml, syver.yml, goss.yaml, goss.yml, in that order, and the same for
// the wait file. `syver add` writes syver.yaml by default, so a wrapper that
// only looks for goss.yaml stages no spec at all for a project made with the
// current CLI, and the run then fails inside the container.
//
// REVERT-PROOF: restoring the goss.yaml-only copy in any script fails that
// script's "syver.yaml only", "syver.yaml wins" and "syver_wait.yaml" cases.
func TestWrapperSpecDiscovery(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the wrappers are bash scripts driving a local container runtime")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}

	type wrapper struct {
		dir, script, runtime string
		args                 []string
		// fileKeepsName is true where an explicit GOSS_FILE is staged under its
		// own basename rather than as goss.yaml.
		fileKeepsName bool
		// noGossFile marks the Kubernetes pair, which has never read GOSS_FILE.
		noGossFile bool
	}
	wrappers := []wrapper{
		{dir: "dsyver", script: "dsyver", runtime: "podman", args: []string{"run", "example/image"}},
		{dir: "dsyver", script: "dgoss", runtime: "podman", args: []string{"run", "example/image"}},
		{dir: "dcsyver", script: "dcsyver", runtime: "docker", args: []string{"run", "svc"}, fileKeepsName: true},
		{dir: "dcsyver", script: "dcgoss", runtime: "docker", args: []string{"run", "svc"}, fileKeepsName: true},
		{dir: "ksyver", script: "ksyver", runtime: "kubectl", args: []string{"run", "-i", "example/image"}, noGossFile: true},
		{dir: "ksyver", script: "kgoss", runtime: "kubectl", args: []string{"run", "-i", "example/image"}, noGossFile: true},
	}

	tests := []struct {
		name     string
		files    []string // spec files to create, each containing its own name
		gossFile string   // GOSS_FILE, or "" for unset
		want     string   // which file's content must be staged as the spec
		wantWait string   // which file's content must be staged as the wait file
	}{
		{name: "syver.yaml only", files: []string{"syver.yaml"}, want: "syver.yaml"},
		{name: "syver.yml only", files: []string{"syver.yml"}, want: "syver.yml"},
		{name: "goss.yml only", files: []string{"goss.yml"}, want: "goss.yml"},
		{name: "syver.yaml wins over goss.yaml", files: []string{"goss.yaml", "syver.yaml"}, want: "syver.yaml"},
		{name: "explicit GOSS_FILE wins", files: []string{"syver.yaml", "custom.yaml"}, gossFile: "custom.yaml", want: "custom.yaml"},
		{
			name: "syver_wait.yaml is staged and waited on", files: []string{"goss.yaml", "syver_wait.yaml"},
			want: "goss.yaml", wantWait: "syver_wait.yaml",
		},
	}

	for _, w := range wrappers {
		scriptPath, err := filepath.Abs(filepath.Join("extras", w.dir, w.script))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range tests {
			t.Run(w.script+"/"+tc.name, func(t *testing.T) {
				if tc.gossFile != "" && w.noGossFile {
					t.Skip("this wrapper does not read GOSS_FILE")
				}
				dir := t.TempDir()
				binDir := filepath.Join(dir, "bin")
				specDir := filepath.Join(dir, "spec")
				stage := filepath.Join(dir, "stage")
				for _, d := range []string{binDir, specDir, stage} {
					if err := os.Mkdir(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				fake := filepath.Join(binDir, w.runtime)
				if err := os.WriteFile(fake, []byte(stagingRuntime), 0o755); err != nil {
					t.Fatal(err)
				}
				for _, f := range tc.files {
					if err := os.WriteFile(filepath.Join(specDir, f), []byte(f+"\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				// The compose wrappers refuse to start without a compose file.
				if err := os.WriteFile(filepath.Join(specDir, "compose.yaml"), []byte("services: {}\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				fakeSyver := filepath.Join(dir, "syver")
				if err := os.WriteFile(fakeSyver, []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				callLog := filepath.Join(dir, "calls.log")

				cmd := exec.Command(bash, append([]string{scriptPath}, w.args...)...)
				cmd.Dir = specDir
				cmd.Env = append(os.Environ(),
					"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
					"CONTAINER_RUNTIME="+w.runtime,
					"COMPOSE_BIN=docker compose",
					"GOSS_KUBECTL_BIN="+fake,
					"GOSS_FILES_PATH="+specDir,
					"GOSS_PATH="+fakeSyver,
					"GOSS_SLEEP=0",
					"DGOSS_TEMP_DIR="+dir,
					"FAKE_RUNTIME_LOG="+callLog,
					"FAKE_STAGE="+stage,
				)
				if tc.gossFile != "" {
					cmd.Env = append(cmd.Env, "GOSS_FILE="+tc.gossFile)
				}
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				runErr := cmd.Run()
				callBytes := readCallLog(t, callLog)
				detail := "stderr:\n" + stderr.String() + "\nruntime calls:\n" + string(callBytes)
				if runErr != nil {
					t.Fatalf("wrapper failed: %v\n%s", runErr, detail)
				}

				staged := "goss.yaml"
				if tc.gossFile != "" && w.fileKeepsName {
					staged = tc.gossFile
				}
				got, err := os.ReadFile(filepath.Join(stage, staged))
				if err != nil {
					t.Fatalf("no spec staged as %s: %v\n%s", staged, err, detail)
				}
				if strings.TrimSpace(string(got)) != tc.want {
					t.Errorf("staged spec is %q, want the content of %s\n%s", got, tc.want, detail)
				}

				waited := strings.Contains(string(callBytes), "goss_wait.yaml")
				if tc.wantWait == "" {
					if waited {
						t.Errorf("waited on a wait file that does not exist\n%s", detail)
					}
					return
				}
				got, err = os.ReadFile(filepath.Join(stage, "goss_wait.yaml"))
				if err != nil {
					t.Fatalf("no wait file staged: %v\n%s", err, detail)
				}
				if strings.TrimSpace(string(got)) != tc.wantWait {
					t.Errorf("staged wait file is %q, want the content of %s\n%s", got, tc.wantWait, detail)
				}
				if !waited {
					t.Errorf("the wait file was staged but never run\n%s", detail)
				}
			})
		}
	}
}

// fakeSbx stands in for the sbx CLI. It records every invocation, answers the
// wrapper's `mktemp -d` with a fixed directory, snapshots whatever `sbx cp`
// copies in, and exits FAKE_VALIDATE_RC from the main validate run so a failing
// check can be simulated.
const fakeSbx = `#!/bin/bash
echo "$*" >> "$FAKE_RUNTIME_LOG"
case "$1" in
  exec)
    cmd="${@: -1}"
    case "$cmd" in
      "mktemp -d") echo /tmp/fake.remote ;;
      */goss.yaml\ *) exit "${FAKE_VALIDATE_RC:-0}" ;;
    esac ;;
  cp) cp -r "$2/." "$FAKE_STAGE/" ;;
esac
exit 0
`

// TestSbxsyver drives sbxsyver against a fake sbx on PATH: what it stages, how
// it builds the sbx exec calls, that the exit status is syver's, and that it
// cleans up inside the sandbox even when a check fails.
//
// REVERT-PROOF: dropping the `rm -rf` from cleanup() fails "failing check" and
// "passing run"; moving "${exec_flags[@]}" after the sandbox name fails "exec
// flags"; removing the uname guard fails "non-Linux host"; staging goss.yaml
// before syver.yaml fails "passing run".
func TestSbxsyver(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sbxsyver is a bash script driving the sbx CLI")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	scriptPath, err := filepath.Abs(filepath.Join("extras", "sbxsyver", "sbxsyver"))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		args       []string
		files      []string // spec files to create, each containing its own name
		vars       bool     // set SYVER_VARS=vars.yaml and create it
		uname      string   // "" leaves the real uname alone
		noPath     bool     // leave SYVER_PATH unset
		validateRC string
		wantRC     int
		wantErr    string
		wantSpec   string   // which file's content must be staged as goss.yaml
		wantCalls  []string // line prefixes that must appear in the sbx call log
	}{
		{
			name: "passing run", args: []string{"run", "box"},
			files: []string{"goss.yaml", "syver.yaml"}, vars: true, wantSpec: "syver.yaml",
			wantCalls: []string{
				"exec box sh -c mktemp -d",
				"cp ",
				"exec box sh -c /tmp/fake.remote/syver/syver -g /tmp/fake.remote/syver/goss.yaml --vars='/tmp/fake.remote/syver/vars.yaml' validate",
				"exec box rm -rf /tmp/fake.remote",
			},
		},
		{
			name: "exec flags", args: []string{"run", "box", "-u", "root"},
			files: []string{"syver.yaml"}, wantSpec: "syver.yaml",
			wantCalls: []string{"exec -u root box sh -c /tmp/fake.remote/syver/syver"},
		},
		{
			name: "failing check", args: []string{"run", "box"}, files: []string{"syver.yaml"},
			validateRC: "1", wantRC: 1,
			wantCalls: []string{"exec box rm -rf /tmp/fake.remote"},
		},
		{
			name: "no spec", args: []string{"run", "box"},
			wantRC: 1, wantErr: "no spec found",
		},
		{
			name: "no sandbox", args: []string{"run"}, files: []string{"syver.yaml"},
			wantRC: 1, wantErr: "USAGE",
		},
		{
			name: "non-Linux host", args: []string{"run", "box"}, files: []string{"syver.yaml"},
			uname: "Darwin", noPath: true, wantRC: 1, wantErr: "linux syver binary",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			binDir := filepath.Join(dir, "bin")
			specDir := filepath.Join(dir, "spec")
			stage := filepath.Join(dir, "stage")
			for _, d := range []string{binDir, specDir, stage} {
				if err := os.Mkdir(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(binDir, "sbx"), []byte(fakeSbx), 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.uname != "" {
				if err := os.WriteFile(filepath.Join(binDir, "uname"), []byte("#!/bin/sh\necho "+tc.uname+"\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for _, f := range tc.files {
				if err := os.WriteFile(filepath.Join(specDir, f), []byte(f+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			fakeSyver := filepath.Join(dir, "syver")
			if err := os.WriteFile(fakeSyver, []byte("#!/bin/sh\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			callLog := filepath.Join(dir, "calls.log")

			cmd := exec.Command(bash, append([]string{scriptPath}, tc.args...)...)
			cmd.Env = append(os.Environ(),
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"SYVER_FILES_PATH="+specDir,
				"SYVER_TEMP_DIR="+dir,
				"FAKE_RUNTIME_LOG="+callLog,
				"FAKE_STAGE="+stage,
				"FAKE_VALIDATE_RC="+tc.validateRC,
			)
			if !tc.noPath {
				cmd.Env = append(cmd.Env, "SYVER_PATH="+fakeSyver)
			}
			if tc.vars {
				if err := os.WriteFile(filepath.Join(specDir, "vars.yaml"), []byte("vars.yaml\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				cmd.Env = append(cmd.Env, "SYVER_VARS=vars.yaml")
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			runErr := cmd.Run()

			callBytes := readCallLog(t, callLog)
			calls := string(callBytes)
			detail := "stderr:\n" + stderr.String() + "\nsbx calls:\n" + calls

			rc := 0
			if exitErr, ok := runErr.(*exec.ExitError); ok {
				rc = exitErr.ExitCode()
			} else if runErr != nil {
				t.Fatalf("could not run the wrapper: %v", runErr)
			}
			if rc != tc.wantRC {
				t.Fatalf("exit status %d, want %d\n%s", rc, tc.wantRC, detail)
			}
			if tc.wantErr != "" && !strings.Contains(stderr.String(), tc.wantErr) {
				t.Fatalf("stderr does not contain %q\n%s", tc.wantErr, detail)
			}
			for _, c := range tc.wantCalls {
				if !containsLinePrefix(calls, c) {
					t.Errorf("sbx was never called with %q\n%s", c, detail)
				}
			}
			if tc.wantSpec != "" {
				got, err := os.ReadFile(filepath.Join(stage, "goss.yaml"))
				if err != nil {
					t.Fatalf("no spec was staged: %v\n%s", err, detail)
				}
				if string(got) != tc.wantSpec+"\n" {
					t.Errorf("staged spec is %q, want the content of %s\n%s", got, tc.wantSpec, detail)
				}
			}
			if tc.vars {
				if _, err := os.Stat(filepath.Join(stage, "vars.yaml")); err != nil {
					t.Errorf("vars file was not staged\n%s", detail)
				}
			}
		})
	}
}

// editRuntime stands in for docker, podman or kubectl with a fake container
// filesystem, FAKE_CTR. Staging (a `-v SRC:...` mount or a `cp SRC/. ...`)
// copies into it, the interactive `exec -it` shell runs FAKE_EDIT inside it to
// play the user's `syver add`, `test -e` answers from it, and `cp CTR:PATH DST`
// copies out of it.
const editRuntime = `#!/bin/bash
echo "$*" >> "$FAKE_RUNTIME_LOG"
prev=
for a in "$@"; do
  if [ "$prev" = "-v" ]; then cp -r "${a%%:*}/." "$FAKE_CTR/"; fi
  prev=$a
done
last="${@: -1}"
case "$1" in
  run|create) echo fakecontainerid0 ;;
  inspect) echo true ;;
  cp)
    if [ "${2%/.}" != "$2" ]; then cp -r "$2" "$FAKE_CTR/"
    elif [ "${2#*:}" != "$2" ]; then cp "$FAKE_CTR/$(basename "${2#*:}")" "$3"
    fi ;;
  exec)
    case " $* " in
      *" -it "*) (cd "$FAKE_CTR" && eval "$FAKE_EDIT") ;;
      *) case "$last" in
           "test -e "*) test -e "$FAKE_CTR/$(basename "${last#test -e }")"; exit $? ;;
         esac ;;
    esac ;;
esac
exit 0
`

// TestWrapperEditCopyBack proves every wrapper's `edit` puts the spec it hands
// out back where it came from. Each stages the spec into the container as
// goss.yaml, so `syver add` writes to goss.yaml, and the wrappers used to copy
// that to the host as goss.yaml: a syver.yaml never received the edits and
// still won on the next run. On an empty project `syver add` writes syver.yaml,
// which was never copied out at all. The run must also exit 0: dcsyver and
// ksyver ended `edit` on `[[ -n "${GOSS_VARS}" ]] && ...`, so without
// GOSS_VARS they exited 1 after copying back.
//
// REVERT-PROOF: restoring the goss.yaml-only copy-back in any script fails its
// "syver.yaml", "new project" and "syver_wait.yaml" cases. Dropping the
// `|| true` after the GOSS_VARS copy-back fails every dcsyver and ksyver case,
// including "goss.yaml", the one that copied back correctly before the fix.
func TestWrapperEditCopyBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the wrappers are bash scripts driving a local container runtime")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}

	wrappers := []struct {
		dir, script, runtime string
		args                 []string
		noGossFile           bool // the Kubernetes pair has never read GOSS_FILE
	}{
		{dir: "dsyver", script: "dsyver", runtime: "podman", args: []string{"edit", "example/image"}},
		{dir: "dsyver", script: "dgoss", runtime: "podman", args: []string{"edit", "example/image"}},
		{dir: "dcsyver", script: "dcsyver", runtime: "docker", args: []string{"edit", "svc"}},
		{dir: "dcsyver", script: "dcgoss", runtime: "docker", args: []string{"edit", "svc"}},
		{dir: "ksyver", script: "ksyver", runtime: "kubectl", args: []string{"edit", "-i", "example/image"}, noGossFile: true},
		{dir: "ksyver", script: "kgoss", runtime: "kubectl", args: []string{"edit", "-i", "example/image"}, noGossFile: true},
	}

	// edit writes "edited" into the first file that exists, the way `syver add`
	// writes to the spec it resolved, or creates syver.yaml when there is none.
	const addToSpec = `for f in custom.yaml syver.yaml syver.yml goss.yaml goss.yml; do
  [ -e "$f" ] && { echo edited > "$f"; exit 0; }
done
echo edited > syver.yaml`

	tests := []struct {
		name     string
		files    []string // host files before, each containing its own name
		gossFile string
		edit     string
		want     map[string]string // every spec-like host file after, and its content
	}{
		{
			name: "syver.yaml", files: []string{"syver.yaml"}, edit: addToSpec,
			want: map[string]string{"syver.yaml": "edited"},
		},
		{
			name: "goss.yaml", files: []string{"goss.yaml"}, edit: addToSpec,
			want: map[string]string{"goss.yaml": "edited"},
		},
		{
			name: "new project", edit: addToSpec,
			want: map[string]string{"syver.yaml": "edited"},
		},
		{
			name: "syver_wait.yaml", files: []string{"syver.yaml", "syver_wait.yaml"},
			edit: "echo edited-wait > goss_wait.yaml",
			want: map[string]string{"syver.yaml": "syver.yaml", "syver_wait.yaml": "edited-wait"},
		},
		{
			name: "explicit GOSS_FILE", files: []string{"syver.yaml", "custom.yaml"}, gossFile: "custom.yaml",
			edit: addToSpec,
			want: map[string]string{"syver.yaml": "syver.yaml", "custom.yaml": "edited"},
		},
	}

	for _, w := range wrappers {
		scriptPath, err := filepath.Abs(filepath.Join("extras", w.dir, w.script))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range tests {
			t.Run(w.script+"/"+tc.name, func(t *testing.T) {
				if tc.gossFile != "" && w.noGossFile {
					t.Skip("this wrapper does not read GOSS_FILE")
				}
				dir := t.TempDir()
				binDir := filepath.Join(dir, "bin")
				specDir := filepath.Join(dir, "spec")
				ctr := filepath.Join(dir, "ctr")
				for _, d := range []string{binDir, specDir, ctr} {
					if err := os.Mkdir(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				fake := filepath.Join(binDir, w.runtime)
				if err := os.WriteFile(fake, []byte(editRuntime), 0o755); err != nil {
					t.Fatal(err)
				}
				for _, f := range tc.files {
					if err := os.WriteFile(filepath.Join(specDir, f), []byte(f+"\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				// The compose wrappers refuse to start without a compose file.
				if err := os.WriteFile(filepath.Join(specDir, "compose.yaml"), []byte("services: {}\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				fakeSyver := filepath.Join(dir, "syver")
				if err := os.WriteFile(fakeSyver, []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				callLog := filepath.Join(dir, "calls.log")

				cmd := exec.Command(bash, append([]string{scriptPath}, w.args...)...)
				cmd.Dir = specDir
				cmd.Env = append(os.Environ(),
					"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
					"CONTAINER_RUNTIME="+w.runtime,
					"COMPOSE_BIN=docker compose",
					"GOSS_KUBECTL_BIN="+fake,
					"GOSS_FILES_PATH="+specDir,
					"GOSS_PATH="+fakeSyver,
					"DGOSS_TEMP_DIR="+dir,
					"FAKE_RUNTIME_LOG="+callLog,
					"FAKE_CTR="+ctr,
					"FAKE_EDIT="+tc.edit,
				)
				if tc.gossFile != "" {
					cmd.Env = append(cmd.Env, "GOSS_FILE="+tc.gossFile)
				}
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				runErr := cmd.Run()
				callBytes := readCallLog(t, callLog)
				detail := "stderr:\n" + stderr.String() + "\nruntime calls:\n" + string(callBytes)
				if runErr != nil {
					t.Fatalf("wrapper failed: %v\n%s", runErr, detail)
				}

				got := map[string]string{}
				entries, err := os.ReadDir(specDir)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range entries {
					if e.Name() == "compose.yaml" {
						continue
					}
					b, err := os.ReadFile(filepath.Join(specDir, e.Name()))
					if err != nil {
						t.Fatal(err)
					}
					got[e.Name()] = strings.TrimSpace(string(b))
				}
				if !maps.Equal(got, tc.want) {
					t.Errorf("host files after edit = %v, want %v\n%s", got, tc.want, detail)
				}
			})
		}
	}
}

// composeRuntime stands in for docker under the compose wrappers. It records
// every invocation and exits FAKE_VALIDATE_RC from the test run, so a failing
// spec can be simulated. The pattern matches the main spec's validate line,
// with or without --vars, and never the goss_wait.yaml one. `inspect` answers
// "true" for every format, which the wrappers read as "no stale container"
// before starting and "running" after.
const composeRuntime = `#!/bin/bash
echo "$*" >> "$FAKE_RUNTIME_LOG"
case "$1" in
  inspect) echo true ;;
  exec) case "${@: -1}" in */goss.yaml\ *validate*) exit "${FAKE_VALIDATE_RC:-0}" ;; esac ;;
esac
exit 0
`

// wrapperEnv is os.Environ() without the GOSS_*, SYVER_* and DEBUG variables,
// which the wrappers read, plus extra. A developer's own SYVER_OPTS would
// otherwise change the command lines a test expects.
func wrapperEnv(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "GOSS_") || strings.HasPrefix(name, "SYVER_") || name == "DEBUG" {
			continue
		}
		env = append(env, kv)
	}
	return append(env, extra...)
}

// TestComposeWrapperValidatesSpecFileDirectly pins the exec lines dcsyver and
// dcgoss run in the container: validate on the staged spec file, as dsyver
// does. They used to pipe `render` output into `validate -g -`, which
// rendered the spec twice, so an escaped literal brace pair written by
// `syver add`, or template text from a var or readFile, ran on the second
// pass.
//
// REVERT-PROOF: restoring the render pipe on any one of the four exec lines in
// either script fails that script's case for that line; dropping --vars from a
// vars line fails the vars case.
func TestComposeWrapperValidatesSpecFileDirectly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the wrappers are bash scripts driving a local container runtime")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}

	for _, p := range []struct{ script, bin, dir string }{
		{"dcsyver", "/syver/syver", "/syver/"},
		{"dcgoss", "/goss/goss", "/goss/"},
	} {
		scriptPath, err := filepath.Abs(filepath.Join("extras", "dcsyver", p.script))
		if err != nil {
			t.Fatal(err)
		}
		for _, vars := range []string{"", "vars.yaml"} {
			name := p.script + "/no vars"
			varsFlag := ""
			if vars != "" {
				name = p.script + "/GOSS_VARS"
				varsFlag = " --vars='" + p.dir + vars + "'"
			}
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				binDir := filepath.Join(dir, "bin")
				specDir := filepath.Join(dir, "spec")
				for _, d := range []string{binDir, specDir} {
					if err := os.Mkdir(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(binDir, "docker"), []byte(composeRuntime), 0o755); err != nil {
					t.Fatal(err)
				}
				files := []string{"goss.yaml", "goss_wait.yaml", "compose.yaml"}
				if vars != "" {
					files = append(files, vars)
				}
				for _, f := range files {
					if err := os.WriteFile(filepath.Join(specDir, f), []byte("{}\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				fakeSyver := filepath.Join(dir, "syver")
				if err := os.WriteFile(fakeSyver, []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				callLog := filepath.Join(dir, "calls.log")

				extra := []string{
					"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
					"CONTAINER_RUNTIME=docker",
					"COMPOSE_BIN=docker compose",
					"GOSS_FILES_PATH=" + specDir,
					"GOSS_PATH=" + fakeSyver,
					"GOSS_SLEEP=0",
					"FAKE_RUNTIME_LOG=" + callLog,
				}
				if vars != "" {
					extra = append(extra, "GOSS_VARS="+vars)
				}
				cmd := exec.Command(bash, scriptPath, "run", "svc")
				cmd.Dir = specDir
				cmd.Env = wrapperEnv(extra...)
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				runErr := cmd.Run()
				calls := string(readCallLog(t, callLog))
				detail := "stderr:\n" + stderr.String() + "\nruntime calls:\n" + calls
				if runErr != nil {
					t.Fatalf("wrapper failed: %v\n%s", runErr, detail)
				}

				want := []string{
					"exec svc sh -c " + p.bin + " -g " + p.dir + "goss_wait.yaml" + varsFlag + " validate -r 30s -s 1s > /dev/null",
					"exec svc sh -c " + p.bin + " -g " + p.dir + "goss.yaml" + varsFlag + " validate --color --format documentation",
				}
				var got []string
				for line := range strings.SplitSeq(calls, "\n") {
					if strings.HasPrefix(line, "exec ") && strings.Contains(line, "validate") {
						got = append(got, line)
					}
				}
				if !slices.Equal(got, want) {
					t.Errorf("exec lines running validate:\n got  %q\n want %q\n%s", got, want, detail)
				}
			})
		}
	}
}

// TestNoWrapperRendersOrReadsSpecFromStdin: no tracked script under extras/
// renders a spec or reads one from stdin, outside comments. A wrapper that
// pipes `render` output into `validate -g -` renders the spec twice, so an
// escaped literal brace pair runs as a template. This is the only exec-line
// guard dsyver, ksyver and sbxsyver have, so it bans the word `render` and
// every stdin spec form rather than one pipe shape.
//
// REVERT-PROOF: restoring any one render pipe in dcsyver or dcgoss fails it,
// as do `render 2>/dev/null |`, `render > f && ... -g f validate` and `-g -`
// alone.
func TestNoWrapperRendersOrReadsSpecFromStdin(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	// Tracked files only, so an untracked backup or a stale .sha256 sidecar
	// cannot fail it.
	out, err := exec.Command(git, "ls-files", "-z", "extras").Output()
	if err != nil {
		t.Skipf("git ls-files extras: %v (not a git checkout?)", err)
	}
	seen := map[string]bool{
		"dsyver": false, "dgoss": false, "dcsyver": false, "dcgoss": false,
		"ksyver": false, "kgoss": false, "sbxsyver": false,
	}
	banned := []*regexp.Regexp{
		regexp.MustCompile(`\brender\b`),
		regexp.MustCompile(`(^|[\s'"])(-g|--gossfile|--syverfile)(\s+|=)-($|[\s'";|])`),
		regexp.MustCompile(`/dev/stdin`),
	}
	for name := range strings.SplitSeq(strings.TrimRight(string(out), "\x00"), "\x00") {
		if name == "" || strings.HasSuffix(name, ".md") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := seen[filepath.Base(name)]; ok {
			seen[filepath.Base(name)] = true
		}
		for i, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			for _, re := range banned {
				if re.MatchString(line) {
					t.Errorf("%s:%d matches %s: %s", name, i+1, re, strings.TrimSpace(line))
				}
			}
		}
	}
	for script, ok := range seen {
		if !ok {
			t.Errorf("extras/.../%s was not among the tracked files read", script)
		}
	}
}

// TestComposeWrapperRemovesServiceContainer proves dcsyver and dcgoss remove
// the service container on exit. They start it with `compose run`, a one-off
// container that `compose stop` does not stop, so a cleanup that only ran
// `compose stop` left it running after every run, passing or failing. The
// early exit for a missing compose file must touch no container at all: with
// COMPOSE_BIN set in the environment, a guard on COMPOSE_BIN being populated
// let cleanup reach the runtime before the wrapper had started anything.
//
// REVERT-PROOF: dropping the `rm -f "$service"` from cleanup() in either script
// fails its "passing run" and "failing run" cases; guarding cleanup on
// COMPOSE_BIN instead of service_started fails "no compose file".
func TestComposeWrapperRemovesServiceContainer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the wrappers are bash scripts driving a local container runtime")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}

	tests := []struct {
		name          string
		validateRC    string
		noComposeFile bool
		wantOK        bool
	}{
		{name: "passing run", validateRC: "0", wantOK: true},
		{name: "failing run", validateRC: "1"},
		{name: "no compose file", validateRC: "0", noComposeFile: true},
	}

	for _, script := range []string{"dcsyver", "dcgoss"} {
		scriptPath, err := filepath.Abs(filepath.Join("extras", "dcsyver", script))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range tests {
			t.Run(script+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				binDir := filepath.Join(dir, "bin")
				specDir := filepath.Join(dir, "spec")
				for _, d := range []string{binDir, specDir} {
					if err := os.Mkdir(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(binDir, "docker"), []byte(composeRuntime), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(specDir, "goss.yaml"), []byte("file: {}\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if !tc.noComposeFile {
					if err := os.WriteFile(filepath.Join(specDir, "compose.yaml"), []byte("services: {}\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				fakeSyver := filepath.Join(dir, "syver")
				if err := os.WriteFile(fakeSyver, []byte("#!/bin/sh\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				callLog := filepath.Join(dir, "calls.log")

				cmd := exec.Command(bash, scriptPath, "run", "svc")
				cmd.Dir = specDir
				cmd.Env = append(os.Environ(),
					"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
					"CONTAINER_RUNTIME=docker",
					"COMPOSE_BIN=docker compose",
					"GOSS_FILES_PATH="+specDir,
					"GOSS_PATH="+fakeSyver,
					"GOSS_SLEEP=0",
					"FAKE_RUNTIME_LOG="+callLog,
					"FAKE_VALIDATE_RC="+tc.validateRC,
				)
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				runErr := cmd.Run()
				calls := string(readCallLog(t, callLog))
				detail := "stderr:\n" + stderr.String() + "\nruntime calls:\n" + calls

				if tc.wantOK && runErr != nil {
					t.Fatalf("wrapper failed: %v\n%s", runErr, detail)
				}
				if !tc.wantOK && runErr == nil {
					t.Fatalf("wrapper succeeded, want failure\n%s", detail)
				}

				if tc.noComposeFile {
					if calls != "" {
						t.Errorf("runtime was called before the compose file check\n%s", detail)
					}
					return
				}
				// The removal must come after the service was started, so it is
				// the cleanup doing it and not the stale-container check.
				started, removed := false, false
				for line := range strings.SplitSeq(calls, "\n") {
					switch {
					case strings.HasPrefix(line, "compose run "):
						started = true
					case started && line == "rm -f svc":
						removed = true
					}
				}
				if !started {
					t.Fatalf("the service was never started\n%s", detail)
				}
				if !removed {
					t.Errorf("the service container was not removed after the run\n%s", detail)
				}
				if !containsLinePrefix(calls, "compose stop") {
					t.Errorf("compose stop no longer runs, so depends_on services stay up\n%s", detail)
				}
			})
		}
	}
}

// gossShimNotice is the compatibility notice each goss-named script prints. The
// parity test removes it, after checking it names the script's syver twin.
var gossShimNotice = regexp.MustCompile(`(?s)\n[ \t]*# The compatibility notice:.*?is maintained for compatibility but gets no new features; use (\w+)"\n\n`)

// gossShimNames maps a syver script onto its goss-named shim. The identity
// pairs protect text the two scripts share, repository paths and the syver
// filenames they both probe, from the mappings after them. strings.Replacer
// takes the match that starts earliest, so each protected string wins over
// the mapping it contains.
var gossShimNames = strings.NewReplacer(
	"cmd/syver/", "cmd/syver/",
	"syver.go", "syver.go",
	"extras/dsyver/dsyver", "extras/dsyver/dsyver",
	"extras/dcsyver/dcsyver", "extras/dcsyver/dcsyver",
	"extras/ksyver/ksyver", "extras/ksyver/ksyver",
	"${HOME}/syver", "${HOME}/syver",
	"${HOME}/bin/syver", "${HOME}/bin/syver",
	"`syver add` now defaults", "`syver add` now defaults",
	"./syver.yaml", "./syver.yaml",
	// The intended differences: script names, the in-container directory
	// and binary, and the command named in prompts and comments.
	"dcsyver", "dcgoss",
	"dsyver", "dgoss",
	"ksyver", "kgoss",
	"/syver", "/goss",
	"syver add", "goss add",
	"Copy in syver", "Copy in goss",
	"executes syver", "executes goss",
)

// TestGossShimParity holds dgoss, dcgoss and kgoss to their syver twins. The
// shims are maintained copies, and they have drifted before: dgoss looked only
// for goss.yaml long after dsyver learned syver.yaml. Each pair must be
// identical once the intended differences are mapped and the shim's
// compatibility notice is removed, so a fix applied to one script and not the
// other fails here. The syver filenames are deliberately not mapped, which is
// what catches a shim that stops probing them.
//
// REVERT-PROOF: dropping syver.yaml from the probe list in any one shim, or
// deleting its compatibility notice, fails that pair.
func TestGossShimParity(t *testing.T) {
	for _, p := range []struct{ dir, syver, goss string }{
		{"dsyver", "dsyver", "dgoss"},
		{"dcsyver", "dcsyver", "dcgoss"},
		{"ksyver", "ksyver", "kgoss"},
	} {
		t.Run(p.goss, func(t *testing.T) {
			read := func(name string) string {
				t.Helper()
				b, err := os.ReadFile(filepath.Join("extras", p.dir, name))
				if err != nil {
					t.Fatal(err)
				}
				// A Windows checkout converts the scripts to CRLF, and the
				// notice pattern and line split both expect LF. Without this
				// the test finds no notice on Windows and fails.
				return strings.ReplaceAll(string(b), "\r\n", "\n")
			}
			shim := read(p.goss)
			m := gossShimNotice.FindAllStringSubmatchIndex(shim, -1)
			if len(m) != 1 {
				t.Fatalf("%s has %d compatibility notices, want 1", p.goss, len(m))
			}
			if named := shim[m[0][2]:m[0][3]]; named != p.syver {
				t.Errorf("%s's notice points at %s, want %s", p.goss, named, p.syver)
			}
			shim = shim[:m[0][0]] + "\n" + shim[m[0][1]:]

			want := strings.Split(gossShimNames.Replace(read(p.syver)), "\n")
			got := strings.Split(shim, "\n")
			for i := range max(len(want), len(got)) {
				var w, g string
				if i < len(want) {
					w = want[i]
				}
				if i < len(got) {
					g = got[i]
				}
				if w != g {
					t.Fatalf("%s drifts from %s at line %d of the normalised scripts:\n  %s: %q\n  %s: %q",
						p.goss, p.syver, i+1, p.syver, w, p.goss, g)
				}
			}
		})
	}
}
