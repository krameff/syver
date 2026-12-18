package repotest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// fakeCurl records each URL install.sh asks for and writes a stub to the -o
// target: the SHA256SUMS file is copied from $FAKE_SUMS (from
// $FAKE_SUMS_LATER on any request after the first, when that is set), a
// .rsa.sig from $FAKE_RSA_SIG, a URL ending /dsyver or /dgoss gets fakeDsyver
// or fakeDgoss (or the file $FAKE_DSYVER or $FAKE_DGOSS names, to serve a
// tampered one), and anything else gets fakeBinary, so the script's
// `--version` call succeeds offline. Each wrapper has a body of its own, so a
// script that checked a wrapper against another file's line would fail. With -w it prints
// $FAKE_LATEST, the URL the latest-release redirect would have landed on.
// Each call's --proto and --proto-redir values go to $FAKE_CURL_LOG.proto.
//
// A URL ending in $FAKE_CURL_BLOCK makes it touch $FAKE_CURL_BLOCKED and
// sleep, so a test can signal install.sh while it waits on that download.
// It execs sleep rather than forking it: a signal sent to the process group
// while sleep is being forked can miss the new process on macOS, and that
// sleep then holds the test's output pipe open for 60 seconds after
// install.sh has exited, which reads as install.sh not exiting. With exec
// there is no new process to miss.
//
// A URL ending in $FAKE_CURL_404 behaves like a real 404: with -f (or --fail)
// curl writes nothing and exits 22, and without it curl saves the server's
// error page and exits 0, which is how a mistyped version used to install an
// HTML page as the binary. A .rsa.sig with no $FAKE_RSA_SIG is a 404 too.
const fakeCurl = `#!/bin/sh
out=""
url=""
wfmt=""
proto=""
redir=""
fail=0
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift ;;
    -w) wfmt="$2"; shift ;;
    --proto) proto="$2"; shift ;;
    --proto-redir) redir="$2"; shift ;;
    --fail) fail=1 ;;
    --*) ;;
    -*f*) fail=1 ;;
    http*) url="$1" ;;
  esac
  shift
done
echo "$url" >> "$FAKE_CURL_LOG"
echo "proto=$proto redir=$redir $url" >> "$FAKE_CURL_LOG.proto"
if [ -n "$FAKE_CURL_BLOCK" ]; then
  case "$url" in
    *"$FAKE_CURL_BLOCK") : > "$FAKE_CURL_BLOCKED"; exec sleep 60 ;;
  esac
fi
notfound() {
  [ "$fail" = 1 ] && exit 22
  [ -n "$out" ] && echo '<html>Not Found</html>' > "$out"
  exit 0
}
if [ -n "$FAKE_CURL_404" ]; then
  case "$url" in
    *"$FAKE_CURL_404") notfound ;;
  esac
fi
case "$url" in
  *.rsa.sig) [ -n "$FAKE_RSA_SIG" ] || notfound ;;
esac
if [ -n "$out" ]; then
  case "$url" in
    *_SHA256SUMS)
      if [ -n "$FAKE_SUMS_LATER" ] && [ -e "$FAKE_SUMS.served" ]; then
        cat "$FAKE_SUMS_LATER" > "$out"
      else
        cat "$FAKE_SUMS" > "$out"
      fi
      : > "$FAKE_SUMS.served" ;;
    *.rsa.sig) cat "$FAKE_RSA_SIG" > "$out" ;;
    */dsyver)
      if [ -n "$FAKE_DSYVER" ]; then cat "$FAKE_DSYVER" > "$out"
      else printf '%s\n' '#!/bin/sh' '# fake dsyver' > "$out"; fi ;;
    */dgoss)
      if [ -n "$FAKE_DGOSS" ]; then cat "$FAKE_DGOSS" > "$out"
      else printf '%s\n' '#!/bin/sh' '# fake dgoss' > "$out"; fi ;;
    *) printf '%s\n' '#!/bin/sh' 'echo "syver version $FAKE_BINARY_VERSION"' > "$out" ;;
  esac
fi
[ -n "$wfmt" ] && printf '%s' "${FAKE_LATEST:-$url}"
exit 0
`

// fakeBinary is what fakeCurl writes for a binary download. It reports the
// version in $FAKE_BINARY_VERSION, which runScript sets to the one being
// installed unless a test sets it, so its bytes, and so its checksum, never
// change.
const fakeBinary = "#!/bin/sh\necho \"syver version $FAKE_BINARY_VERSION\"\n"

// fakeDsyver and fakeDgoss are what fakeCurl serves for the two wrappers.
const (
	fakeDsyver = "#!/bin/sh\n# fake dsyver\n"
	fakeDgoss  = "#!/bin/sh\n# fake dgoss\n"
)

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// sumsLine is one SHA256SUMS entry in the format goreleaser writes.
func sumsLine(content, name string) string {
	return sha256Hex(content) + "  " + name + "\n"
}

// releaseSums is the SHA256SUMS of a release from v0.23.0, which lists the
// binary asset and both wrappers as fakeCurl serves them, sorted by name as
// goreleaser writes it.
func releaseSums(asset string) string {
	files := map[string]string{asset: fakeBinary, "dsyver": fakeDsyver, "dgoss": fakeDgoss}
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(files)) {
		b.WriteString(sumsLine(files[name], name))
	}
	return b.String()
}

// writeTemp writes content to a new file and returns its path.
func writeTemp(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// wrapperTableRe matches install.sh's pre_sums_wrappers assignment; group 1
// is its body, one "tag dsyver-sha256 dgoss-sha256" row per line.
var wrapperTableRe = regexp.MustCompile(`(?m)^pre_sums_wrappers='([^']*)'$`)

// wrapperTable returns the rows of the pre_sums_wrappers table in script, the
// text of install.sh, and fails unless there is exactly one table.
func wrapperTable(t *testing.T, script string) [][]string {
	t.Helper()
	m := wrapperTableRe.FindAllStringSubmatch(strings.ReplaceAll(script, "\r\n", "\n"), -1)
	if len(m) != 1 {
		t.Fatalf("install.sh must assign pre_sums_wrappers='...' exactly once, found %d", len(m))
	}
	var rows [][]string
	for line := range strings.Lines(m[0][1]) {
		rows = append(rows, strings.Fields(line))
	}
	return rows
}

// fakeTable is a wrapper table giving each tag the hashes of fakeDsyver and
// fakeDgoss, so an install of that tag gets past the wrapper check.
func fakeTable(tags ...string) map[string][2]string {
	rows := map[string][2]string{}
	for _, tag := range tags {
		rows[tag] = [2]string{sha256Hex(fakeDsyver), sha256Hex(fakeDgoss)}
	}
	return rows
}

// wrapperTableScript writes a copy of script (install.sh, or a copy such as
// pinnedScript writes) whose pre_sums_wrappers table holds only rows, tag ->
// dsyver and dgoss SHA-256, and returns its path. It fails unless the copy's
// table really is rows.
func wrapperTableScript(t *testing.T, script string, rows map[string][2]string) string {
	t.Helper()
	b, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	wrapperTable(t, s)
	var body []string
	for _, tag := range slices.Sorted(maps.Keys(rows)) {
		body = append(body, tag+" "+rows[tag][0]+" "+rows[tag][1])
	}
	loc := wrapperTableRe.FindStringIndex(s)
	s = s[:loc[0]] + "pre_sums_wrappers='" + strings.Join(body, "\n") + "'" + s[loc[1]:]
	got := wrapperTable(t, s)
	if len(got) != len(rows) {
		t.Fatalf("the copy of install.sh has %d table rows, want %d", len(got), len(rows))
	}
	for _, row := range got {
		if want, ok := rows[row[0]]; !ok || len(row) != 3 || row[1] != want[0] || row[2] != want[1] {
			t.Fatalf("the copy of install.sh has table row %q, not one of %v", row, rows)
		}
	}
	p := filepath.Join(t.TempDir(), "install.sh")
	if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

type installRun struct {
	out    string
	err    error
	urls   []string
	dst    string
	gpgTmp string   // TMPDIR for a runGPGInstall run, where install.sh makes its gpg home
	protos []string // each curl call's --proto and --proto-redir, then its URL
}

// noGPGTools are the commands install.sh and fakeCurl run, besides shell
// builtins and the fakes, on a host without gpg.
var noGPGTools = []string{"mktemp", "rm", "awk", "chmod", "mv", "cat", "sleep"}

// linkTools symlinks each named command from the test's PATH into bin, so
// that bin can be the whole PATH.
func linkTools(t *testing.T, bin string, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Fatalf("%s is not available: %v", tool, err)
		}
		if err := os.Symlink(p, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
}

// runInstall runs install.sh with a fake uname and curl, against a SHA256SUMS
// holding sums, on a PATH holding only the fakes and the tools the script
// needs, and no gpg. When bin is non-empty the fakes go there and that
// directory is the whole PATH, so the caller chooses every tool. Each extra
// entry is appended to the environment, overriding the defaults set here.
func runInstall(t *testing.T, osName, machine, sums, bin string, extra ...string) installRun {
	t.Helper()
	return runInstallScript(t, "install.sh", osName, machine, sums, bin, extra...)
}

// runInstallScript is runInstall for script, a copy of install.sh such as
// wrapperTableScript writes.
func runInstallScript(t *testing.T, script, osName, machine, sums, bin string, extra ...string) installRun {
	t.Helper()
	path := bin
	if bin == "" {
		bin = t.TempDir()
		linkTools(t, bin, noGPGTools...)
		sum := "sha256sum"
		if _, err := exec.LookPath(sum); err != nil {
			sum = "shasum"
		}
		linkTools(t, bin, sum)
		path = bin
	}
	return runScript(t, script, osName, machine, sums, bin, path, extra...)
}

// runGPGInstall runs script, a copy of install.sh, on Linux x86_64 with the
// fakes ahead of the test's own PATH, so the host's gpg is found. TMPDIR is a
// directory of the test's own, which is where install.sh makes its gpg home.
// It comes from os.MkdirTemp rather than t.TempDir to keep it short: gpg
// keeps its agent's socket there when /run/user does not exist (macOS, root
// in a container), and a socket path is limited to about 100 bytes.
func runGPGInstall(t *testing.T, script, sums string, extra ...string) installRun {
	t.Helper()
	gpgTmp, err := os.MkdirTemp("", "sg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(gpgTmp) })
	bin := t.TempDir()
	r := runScript(t, script, "Linux", "x86_64", sums, bin, bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		append([]string{"TMPDIR=" + gpgTmp}, extra...)...)
	r.gpgTmp = gpgTmp
	return r
}

// runScript runs script with the fakes written into bin and PATH set to path.
func runScript(t *testing.T, script, osName, machine, sums, bin, path string, extra ...string) installRun {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	script, err = filepath.Abs(script)
	if err != nil {
		t.Fatal(err)
	}
	writeExec := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeExec("curl", fakeCurl)
	writeExec("uname", "#!/bin/sh\ncase \"$1\" in -s) echo '"+osName+"' ;; *) echo '"+machine+"' ;; esac\n")

	work := t.TempDir()
	log := filepath.Join(work, "curl.log")
	sumsFile := filepath.Join(work, "sums")
	if err := os.WriteFile(sumsFile, []byte(sums), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	// The invoking user's home and gpg home are directories of the test's
	// own, so nothing here can touch the real ~/.gnupg, and checkUntouched
	// can show install.sh never writes to them.
	user := t.TempDir()

	cmd := exec.Command(sh, script)
	cmd.Env = append(os.Environ(),
		"PATH="+path,
		"HOME="+user,
		"GNUPGHOME="+filepath.Join(user, "gnupg"),
		"FAKE_CURL_LOG="+log,
		"FAKE_SUMS="+sumsFile,
		"FAKE_SUMS_LATER=",
		"FAKE_CURL_404=",
		"FAKE_CURL_BLOCK=",
		"FAKE_RSA_SIG=",
		"FAKE_DSYVER=",
		"FAKE_DGOSS=",
		"FAKE_LATEST=",
		"SYVER_SKIP_CHECKSUM=",
		"SYVER_VER=v9.9.9", "GOSS_VER=",
		"SYVER_DST="+dst, "GOSS_DST=")
	cmd.Env = append(cmd.Env, extra...)
	cmd.Env = append(cmd.Env, "FAKE_BINARY_VERSION="+fakeVersion(cmd.Env))
	out, runErr := cmd.CombinedOutput()
	checkUntouched(t, user)

	r := installRun{out: string(out), err: runErr, dst: dst}
	if b, err := os.ReadFile(log); err == nil {
		for line := range strings.Lines(string(b)) {
			r.urls = append(r.urls, strings.TrimSpace(line))
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(log + ".proto"); err == nil {
		for line := range strings.Lines(string(b)) {
			r.protos = append(r.protos, strings.TrimSpace(line))
		}
	}
	return r
}

// envValue returns the last value env gives key, as exec uses it.
func envValue(env []string, key string) (string, bool) {
	v, ok := "", false
	for _, e := range env {
		if k, val, found := strings.Cut(e, "="); found && k == key {
			v, ok = val, true
		}
	}
	return v, ok
}

// fakeVersion is the version fakeBinary reports: $FAKE_BINARY_VERSION when
// the test set one, otherwise the one install.sh will ask for, from
// SYVER_VER or the latest-release redirect, without its leading v.
func fakeVersion(env []string) string {
	if v, ok := envValue(env, "FAKE_BINARY_VERSION"); ok {
		return v
	}
	ver, _ := envValue(env, "SYVER_VER")
	if ver == "" {
		latest, _ := envValue(env, "FAKE_LATEST")
		ver = latest[strings.LastIndex(latest, "/")+1:]
	}
	return strings.TrimPrefix(ver, "v")
}

// checkUntouched fails the test if install.sh wrote anything into the user
// home directory runScript gave it: no ~/.gnupg, and nothing in GNUPGHOME.
func checkUntouched(t *testing.T, user string) {
	t.Helper()
	if got := dstEntries(t, user); len(got) != 0 {
		t.Errorf("install.sh wrote into the user's home directory: %q", got)
	}
}

// dstEntries lists what install.sh left in its destination directory.
func dstEntries(t *testing.T, dst string) []string {
	t.Helper()
	entries, err := os.ReadDir(dst)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// TestInstallScriptArch runs install.sh against a fake uname and curl and
// checks each OS and machine name downloads a binary the release actually
// publishes (goreleaser's syver-<os>-<arch>), and that combinations with no
// published binary (32-bit machines, darwin on s390x, an OS with no build) are
// refused rather than sent to a URL that 404s.
//
// REVERT-PROOF: restoring the old `aarch32|arm) arch="arm"` or
// `i?86) arch="386"` mapping fails the "arm" or "i686" case, and the old
// hard-coded `syver-linux-$arch` URL fails both Darwin cases.
func TestInstallScriptArch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}

	tests := []struct {
		os    string // uname -s
		uname string // uname -m
		asset string // empty: no binary is published, so the script must refuse it
		err   string // the refusal expected when asset is empty
	}{
		{"Linux", "x86_64", "syver-linux-amd64", ""},
		{"Linux", "aarch64", "syver-linux-arm64", ""},
		{"Linux", "arm64", "syver-linux-arm64", ""},
		{"Linux", "s390x", "syver-linux-s390x", ""},
		{"Linux", "ppc64le", "syver-linux-ppc64le", ""},
		{"Linux", "ppc64", "", "unsupported architecture"},
		{"Linux", "armv7l", "", "unsupported architecture"},
		{"Linux", "arm", "", "unsupported architecture"},
		{"Linux", "i686", "", "unsupported architecture"},
		{"Linux", "mips", "", "unsupported architecture"},
		{"Darwin", "arm64", "syver-darwin-arm64", ""},
		{"Darwin", "x86_64", "syver-darwin-amd64", ""},
		{"Darwin", "s390x", "", "unsupported architecture"},
		{"FreeBSD", "x86_64", "", "unsupported OS"},
		{"MINGW64_NT-10.0", "x86_64", "", "unsupported OS"},
	}
	for _, tc := range tests {
		t.Run(tc.os+"/"+tc.uname, func(t *testing.T) {
			r := runInstall(t, tc.os, tc.uname, releaseSums(tc.asset), "")

			if tc.asset == "" {
				if r.err == nil || !strings.Contains(r.out, tc.err) {
					t.Fatalf("want an %q error, got err=%v\n%s", tc.err, r.err, r.out)
				}
				return
			}
			if r.err != nil {
				t.Fatalf("install.sh failed: %v\n%s", r.err, r.out)
			}
			// Pick the binary download out of the release requests; the
			// SHA256SUMS fetch is checked in TestInstallScriptChecksum and
			// the wrappers in TestInstallScriptWrappersFromRelease.
			var got []string
			for _, u := range r.urls {
				if strings.Contains(u, "/releases/download/") && !strings.HasSuffix(u, "_SHA256SUMS") &&
					!strings.HasSuffix(u, "/dsyver") && !strings.HasSuffix(u, "/dgoss") {
					got = append(got, u)
				}
			}
			want := "https://github.com/krameff/syver/releases/download/v9.9.9/" + tc.asset
			if len(got) != 1 || got[0] != want {
				t.Fatalf("binary downloads = %q, want exactly %q", got, want)
			}
		})
	}
}

// TestInstallScriptChecksum covers how install.sh fetches and verifies the
// binary: it is checked against the release's SHA256SUMS before it is
// installed, and any failed download or failed check leaves nothing at the
// destination, neither a broken file nor the private temporary directory, and
// leaves a previously installed binary untouched. Wrapper checks are in
// TestInstallScriptWrapperChecksum.
//
// REVERT-PROOF: the pre-fix install.sh (curl without -f, written straight to
// the destination, no checksum) fails every case except "skip checksum" and
// "unwritable destination". Dropping -f from download() alone fails "binary
// 404" and "wrapper 404". Making the comparison always pass fails "checksum
// mismatch" and "failed upgrade keeps the old binary". Downloading straight
// to $INSTALL_LOC fails "checksum mismatch", "binary not listed", "SHA256SUMS
// 404" and "failed upgrade keeps the old binary". Moving the binary's mv back
// above the wrapper downloads fails "wrapper 404".
func TestInstallScriptChecksum(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}
	const asset = "syver-linux-amd64"
	good := releaseSums(asset) + sumsLine("other", "syver-windows-amd64.exe")
	sumsURL := "https://github.com/krameff/syver/releases/download/v9.9.9/syver_9.9.9_SHA256SUMS"

	tests := []struct {
		name     string
		sums     string
		env      []string
		existing bool   // a syver binary is already installed
		missing  bool   // SYVER_DST does not exist
		wantErr  string // empty: the install must succeed
		want     []string
	}{
		{name: "verified", sums: good, want: []string{"dgoss", "dsyver", "syver"}},
		{name: "binary 404", sums: good, env: []string{"FAKE_CURL_404=/" + asset}, wantErr: "Download failed"},
		{name: "checksum mismatch", sums: sumsLine("tampered", asset), wantErr: "Checksum mismatch"},
		{
			// The asset's name only appears inside other entries, so a match
			// on anything looser than the whole name would pass.
			name: "binary not listed", sums: sumsLine(fakeBinary, "x"+asset) + sumsLine(fakeBinary, asset+".sbom.json"),
			wantErr: "is not listed",
		},
		{name: "SHA256SUMS 404", sums: good, env: []string{"FAKE_CURL_404=_SHA256SUMS"}, wantErr: "SYVER_SKIP_CHECKSUM=1"},
		{
			name: "skip checksum", sums: good, env: []string{"FAKE_CURL_404=_SHA256SUMS", "SYVER_SKIP_CHECKSUM=1"},
			want: []string{"dgoss", "dsyver", "syver"},
		},
		{
			name: "failed upgrade keeps the old binary", sums: sumsLine("tampered", asset), existing: true,
			wantErr: "Checksum mismatch", want: []string{"syver"},
		},
		{
			// The wrapper is fetched after the binary is verified and before
			// anything is moved, so its failure leaves nothing behind.
			name: "wrapper 404", sums: good, env: []string{"FAKE_CURL_404=/releases/download/v9.9.9/dsyver"},
			wantErr: "Download failed",
		},
		{name: "unwritable destination", sums: good, missing: true, wantErr: "Cannot write to"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := tc.env
			var dst string
			if tc.existing || tc.missing {
				dst = t.TempDir()
				if tc.missing {
					dst = filepath.Join(dst, "missing")
				} else if err := os.WriteFile(filepath.Join(dst, "syver"), []byte("old\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				env = append(slices.Clone(env), "SYVER_DST="+dst)
			}
			r := runInstall(t, "Linux", "x86_64", tc.sums, "", env...)
			if dst == "" {
				dst = r.dst
			}

			if tc.wantErr == "" {
				if r.err != nil {
					t.Fatalf("install.sh failed: %v\n%s", r.err, r.out)
				}
			} else if r.err == nil || !strings.Contains(r.out, tc.wantErr) {
				t.Fatalf("want a %q error, got err=%v\n%s", tc.wantErr, r.err, r.out)
			}
			if tc.missing {
				if _, err := os.Stat(dst); !os.IsNotExist(err) {
					t.Fatalf("install.sh created the missing destination: %v", err)
				}
				return
			}

			if got := dstEntries(t, dst); !slices.Equal(got, tc.want) {
				t.Errorf("destination holds %q, want %q\n%s", got, tc.want, r.out)
			}
			if slices.Contains(tc.want, "syver") {
				b, err := os.ReadFile(filepath.Join(dst, "syver"))
				if err != nil {
					t.Fatal(err)
				}
				want := fakeBinary
				if tc.existing {
					want = "old\n"
				}
				if string(b) != want {
					t.Errorf("installed syver is %q, want %q", b, want)
				}
			}

			// Every case that gets as far as a downloaded binary must fetch
			// SHA256SUMS, unless the check was skipped.
			skipped := slices.Contains(tc.env, "SYVER_SKIP_CHECKSUM=1")
			if fetched := slices.Contains(r.urls, sumsURL); tc.name != "binary 404" && fetched == skipped {
				t.Errorf("SHA256SUMS fetched=%v with SYVER_SKIP_CHECKSUM=1 %v; requests:\n%s",
					fetched, skipped, strings.Join(r.urls, "\n"))
			}
			if tc.name == "verified" && !strings.Contains(r.out, "Verified "+asset) {
				t.Errorf("no verification message\n%s", r.out)
			}
		})
	}
}

// TestInstallScriptShasum runs the verified install with shasum, macOS's tool,
// as the only SHA-256 command on PATH, so the fallback is exercised on Linux.
//
// REVERT-PROOF: removing the shasum branch from sha256() fails this test with
// the "Neither sha256sum nor shasum" error.
func TestInstallScriptShasum(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}
	sha256sum, err := exec.LookPath("sha256sum")
	if err != nil {
		t.Skip("sha256sum not available to back the fake shasum")
	}
	// PATH is only this directory, so link in exactly what the script and
	// fakeCurl run besides shell builtins, and no gpg.
	bin := t.TempDir()
	linkTools(t, bin, noGPGTools...)
	shasum := "#!/bin/sh\n[ \"$1\" = -a ] && [ \"$2\" = 256 ] || exit 2\nshift 2\nexec " + sha256sum + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "shasum"), []byte(shasum), 0o755); err != nil {
		t.Fatal(err)
	}

	r := runInstall(t, "Darwin", "arm64", releaseSums("syver-darwin-arm64"), bin)
	if r.err != nil || !strings.Contains(r.out, "Verified syver-darwin-arm64") {
		t.Fatalf("install.sh did not verify with shasum: err=%v\n%s", r.err, r.out)
	}
}

// The release-signature tests. install.sh checks <sums>.rsa.sig with the
// RSA key embedded in it, and accepts only a signature gpg reports valid
// (VALIDSIG) whose primary key has the pinned fingerprint. The tests run a
// copy of the script with a test key and fingerprint put in place of the real
// ones, as a sed would, and serve signatures made with that key.

// requireGPG skips the test when gpg or gpgconf is not installed, unless
// SYVER_REQUIRE_GPG_TESTS is set: CI sets it on ubuntu-latest, and a test host
// with gpg installed should set it too, so there a missing gpg fails these
// tests instead of skipping them unseen. Only these tests read the variable;
// install.sh never does.
func requireGPG(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}
	for _, tool := range []string{"gpg", "gpgconf"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("SYVER_REQUIRE_GPG_TESTS") != "" {
				t.Fatalf("SYVER_REQUIRE_GPG_TESTS is set but %s is not installed: %v", tool, err)
			}
			t.Skipf("%s is not installed; set SYVER_REQUIRE_GPG_TESTS=1 to fail instead of skipping", tool)
		}
	}
}

// requireTool returns the path of a command a gpg test needs besides gpg,
// skipping like requireGPG when it is missing, or failing when
// SYVER_REQUIRE_GPG_TESTS is set.
func requireTool(t *testing.T, tool string) string {
	t.Helper()
	p, err := exec.LookPath(tool)
	if err != nil {
		if os.Getenv("SYVER_REQUIRE_GPG_TESTS") != "" {
			t.Fatalf("SYVER_REQUIRE_GPG_TESTS is set but %s is not installed: %v", tool, err)
		}
		t.Skipf("%s is not installed; set SYVER_REQUIRE_GPG_TESTS=1 to fail instead of skipping", tool)
	}
	return p
}

// gpgCommand is exec.Command for a gpg tool run by a test, with HOME and
// GNUPGHOME pointed at home, so it can never touch the invoking user's
// ~/.gnupg even if an argument list loses its --homedir.
func gpgCommand(home, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "HOME="+home, "GNUPGHOME="+home)
	return cmd
}

// gpgHome makes an empty gpg home directory. At cleanup it stops the agent
// gpg starts for it and removes the agent's socket directory, which gpg keeps
// outside the home directory when /run/user exists. Like runGPGInstall's, the
// directory comes from os.MkdirTemp rather than t.TempDir: without /run/user
// (macOS, root in a container) the agent's socket is in the home directory,
// and t.TempDir's path, which carries the test's name, pushes it past the
// socket path limit, so the agent cannot start.
func gpgHome(t *testing.T) string {
	t.Helper()
	home, err := os.MkdirTemp("", "sk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	// Registered after the removal, so it runs first and stops the agent
	// before its directory goes.
	t.Cleanup(func() {
		_ = gpgCommand(home, "gpgconf", "--homedir", home, "--kill", "all").Run()
		_ = gpgCommand(home, "gpgconf", "--homedir", home, "--remove-socketdir").Run()
	})
	return home
}

// gpgRun runs gpg on home with no passphrase prompts and returns its stdout.
func gpgRun(t *testing.T, home string, args ...string) []byte {
	t.Helper()
	base := []string{"--homedir", home, "--batch", "--no-tty", "--pinentry-mode", "loopback", "--passphrase", ""}
	cmd := gpgCommand(home, "gpg", append(base, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("gpg %q: %v\n%s", args, err, stderr.String())
	}
	return out
}

// newKeyring generates n signing keys in a new gpg home directory and returns
// the directory and the keys' primary fingerprints, in order.
func newKeyring(t *testing.T, n int) (string, []string) {
	t.Helper()
	home := gpgHome(t)
	var fprs []string
	for i := range n {
		uid := fmt.Sprintf("Syver test key %d <key%d@example.invalid>", i, i)
		gpgRun(t, home, "--quick-gen-key", uid, "rsa2048", "sign", "never")
		fprs = append(fprs, primaryFingerprints(t, gpgRun(t, home, "--with-colons", "--list-keys", uid))[0])
	}
	return home, fprs
}

// primaryFingerprints reads the primary-key fingerprints out of gpg's
// --with-colons listing: the fpr record that follows each pub record.
func primaryFingerprints(t *testing.T, colons []byte) []string {
	t.Helper()
	var fprs []string
	afterPub := false
	for line := range strings.Lines(string(colons)) {
		f := strings.Split(strings.TrimRight(line, "\r\n"), ":")
		switch {
		case f[0] == "pub":
			afterPub = true
		case f[0] == "fpr" && afterPub && len(f) > 9:
			fprs = append(fprs, f[9])
			afterPub = false
		}
	}
	if len(fprs) == 0 {
		t.Fatalf("no primary key in gpg's listing:\n%s", colons)
	}
	return fprs
}

// exportKeys returns the armored public keys for fprs, as one block.
func exportKeys(t *testing.T, home string, fprs ...string) string {
	t.Helper()
	return string(gpgRun(t, home, append([]string{"--armor", "--export"}, fprs...)...))
}

// signFile writes content to a file and returns the path of a detached
// signature over it, made with the key fpr.
func signFile(t *testing.T, home, fpr, content string) string {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	if err := os.WriteFile(data, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	sig := filepath.Join(dir, "data.rsa.sig")
	gpgRun(t, home, "--local-user", fpr, "--detach-sign", "--output", sig, data)
	return sig
}

const (
	pgpBegin = "-----BEGIN PGP PUBLIC KEY BLOCK-----"
	pgpEnd   = "-----END PGP PUBLIC KEY BLOCK-----"
)

var pinnedFprRe = regexp.MustCompile(`(?m)^release_key_fpr='([0-9A-F]{40})'$`)

// embeddedKey returns install.sh's embedded key block and pinned
// fingerprint, and fails the test unless there is exactly one of each.
func embeddedKey(t *testing.T, script string) (block, fpr string) {
	t.Helper()
	if strings.Count(script, pgpBegin) != 1 || strings.Count(script, pgpEnd) != 1 {
		t.Fatalf("install.sh must embed exactly one public key block")
	}
	start := strings.Index(script, pgpBegin)
	end := strings.Index(script, pgpEnd) + len(pgpEnd)
	m := pinnedFprRe.FindAllStringSubmatch(script, -1)
	if len(m) != 1 {
		t.Fatalf("install.sh must pin exactly one release_key_fpr='<40 hex digits>', found %d", len(m))
	}
	return script[start:end], m[0][1]
}

// pinnedScript writes a copy of install.sh whose embedded key block is
// replaced by keyBlock and whose pinned fingerprint is replaced by fpr, and
// returns its path.
func pinnedScript(t *testing.T, keyBlock, fpr string) string {
	t.Helper()
	b, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	block, pinned := embeddedKey(t, s)
	s = strings.Replace(s, block, strings.TrimSpace(keyBlock), 1)
	s = strings.Replace(s, "release_key_fpr='"+pinned+"'", "release_key_fpr='"+fpr+"'", 1)
	if gotBlock, gotFpr := embeddedKey(t, s); gotBlock != strings.TrimSpace(keyBlock) || gotFpr != fpr {
		t.Fatalf("the copy of install.sh still holds the release key")
	}
	p := filepath.Join(t.TempDir(), "install.sh")
	if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// sigTestAsset is the binary the signature tests install, as Linux x86_64.
const sigTestAsset = "syver-linux-amd64"

func sigURL(ver string) string {
	return "https://github.com/krameff/syver/releases/download/" + ver + "/syver_" + strings.TrimPrefix(ver, "v") + "_SHA256SUMS.rsa.sig"
}

// warnings returns the WARNING lines in an install's output.
func warnings(out string) []string {
	var w []string
	for line := range strings.Lines(out) {
		if strings.Contains(line, "WARNING") {
			w = append(w, strings.TrimSpace(line))
		}
	}
	return w
}

const warnBanner = "**********************************************************************"

// checkWarned checks that an install printed exactly one warning, containing
// each of want, both where it happened and again in the summary that must
// end the output.
func checkWarned(t *testing.T, out string, want ...string) {
	t.Helper()
	var msgs []string
	for _, w := range warnings(out) {
		if w != "WARNING: this install was not fully verified:" {
			msgs = append(msgs, w)
		}
	}
	if len(msgs) != 2 || msgs[0] != msgs[1] {
		t.Errorf("want one warning, printed and then repeated in the summary, got %q\n%s", msgs, out)
		return
	}
	for _, s := range want {
		if !strings.Contains(msgs[0], s) {
			t.Errorf("warning %q does not say %q", msgs[0], s)
		}
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	n := len(lines)
	if n < 4 || lines[n-1] != warnBanner || lines[n-2] != msgs[1] ||
		lines[n-3] != "WARNING: this install was not fully verified:" || lines[n-4] != warnBanner {
		t.Errorf("the output does not end with the warning summary:\n%s", out)
	}
}

// TestInstallScriptEmbedsTheReleaseKey checks that the key embedded in
// install.sh is krameff-syver-key-rsa.asc byte for byte, and that the pinned
// fingerprint is that key's primary fingerprint as gpg reads it, so a key
// rotation cannot leave the script checking against the old key.
//
// REVERT-PROOF: changing one character of the embedded block, or of the
// pinned fingerprint, fails it.
func TestInstallScriptEmbedsTheReleaseKey(t *testing.T) {
	requireGPG(t)
	script, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	key, err := os.ReadFile("krameff-syver-key-rsa.asc")
	if err != nil {
		t.Fatal(err)
	}
	block, fpr := embeddedKey(t, string(script))
	if block != strings.TrimSpace(string(key)) {
		t.Errorf("install.sh's embedded key is not krameff-syver-key-rsa.asc")
	}
	got := primaryFingerprints(t, gpgRun(t, gpgHome(t), "--show-keys", "--with-colons", "krameff-syver-key-rsa.asc"))
	if len(got) != 1 || got[0] != fpr {
		t.Errorf("install.sh pins %s; krameff-syver-key-rsa.asc's primary key is %q", fpr, got)
	}
}

// TestInstallScriptSignatureVerified installs from a release whose
// SHA256SUMS, listing the binary and both wrappers, is signed by the pinned
// key.
//
// REVERT-PROOF: reading another VALIDSIG field than the primary key's
// fingerprint ($12) fails it with the "not the Syver release key" error.
func TestInstallScriptSignatureVerified(t *testing.T) {
	requireGPG(t)
	home, fprs := newKeyring(t, 1)
	script := pinnedScript(t, exportKeys(t, home, fprs[0]), fprs[0])
	sums := releaseSums(sigTestAsset)

	r := runGPGInstall(t, script, sums, "FAKE_RSA_SIG="+signFile(t, home, fprs[0], sums))
	if r.err != nil {
		t.Fatalf("install.sh failed: %v\n%s", r.err, r.out)
	}
	if !strings.Contains(r.out, "Verified syver_9.9.9_SHA256SUMS signature") {
		t.Errorf("no signature verification message\n%s", r.out)
	}
	if w := warnings(r.out); len(w) != 0 {
		t.Errorf("unexpected warnings %q\n%s", w, r.out)
	}
	if n := countURL(r.urls, sigURL("v9.9.9")); n != 1 {
		t.Errorf("the signature was fetched %d times, want once; requests:\n%s", n, strings.Join(r.urls, "\n"))
	}
	for _, w := range []string{"dsyver", "dgoss"} {
		if !strings.Contains(r.out, "Verified "+w+" against syver_9.9.9_SHA256SUMS") {
			t.Errorf("%s was not verified against the signed SHA256SUMS\n%s", w, r.out)
		}
	}
	if got := dstEntries(t, r.dst); !slices.Equal(got, []string{"dgoss", "dsyver", "syver"}) {
		t.Errorf("destination holds %q\n%s", got, r.out)
	}
}

// countURL counts the requests for url.
func countURL(urls []string, url string) int {
	n := 0
	for _, u := range urls {
		if u == url {
			n++
		}
	}
	return n
}

// TestInstallScriptBadSignatureFails serves a SHA256SUMS changed after it was
// signed. The binary's own line is untouched, so the checksum still matches
// and only the signature can stop the install.
//
// REVERT-PROOF: removing the verify_signature call installs the binary and
// fails it.
func TestInstallScriptBadSignatureFails(t *testing.T) {
	requireGPG(t)
	home, fprs := newKeyring(t, 1)
	script := pinnedScript(t, exportKeys(t, home, fprs[0]), fprs[0])
	sums := sumsLine(fakeBinary, sigTestAsset)
	sig := signFile(t, home, fprs[0], sums)
	tampered := sums + sumsLine("planted", "syver-darwin-arm64")

	r := runGPGInstall(t, script, tampered, "FAKE_RSA_SIG="+sig)
	if r.err == nil || !strings.Contains(r.out, "signature on syver_9.9.9_SHA256SUMS does not verify") {
		t.Fatalf("want a bad-signature error, got err=%v\n%s", r.err, r.out)
	}
	if got := dstEntries(t, r.dst); len(got) != 0 {
		t.Errorf("a failed install left %q behind\n%s", got, r.out)
	}
}

// TestInstallScriptNonPinnedSignerFails embeds two keys and pins the first.
// A signature by the second verifies in gpg's eyes, because that key was
// imported, so only the pinned VALIDSIG fingerprint can refuse it.
//
// REVERT-PROOF: checking that the pinned key was imported (gpg --list-keys)
// instead of reading VALIDSIG fails the "other key" row.
func TestInstallScriptNonPinnedSignerFails(t *testing.T) {
	requireGPG(t)
	home, fprs := newKeyring(t, 2)
	script := pinnedScript(t, exportKeys(t, home, fprs...), fprs[0])
	// The "pinned key" row gets past the signature, so the wrappers are
	// listed too.
	sums := releaseSums(sigTestAsset)

	t.Run("pinned key", func(t *testing.T) {
		r := runGPGInstall(t, script, sums, "FAKE_RSA_SIG="+signFile(t, home, fprs[0], sums))
		if r.err != nil || !strings.Contains(r.out, "Verified syver_9.9.9_SHA256SUMS signature") {
			t.Fatalf("a signature by the pinned key was refused: err=%v\n%s", r.err, r.out)
		}
	})
	t.Run("other key", func(t *testing.T) {
		r := runGPGInstall(t, script, sums, "FAKE_RSA_SIG="+signFile(t, home, fprs[1], sums))
		if r.err == nil || !strings.Contains(r.out, "is signed by "+fprs[1]+", not the Syver release key "+fprs[0]) {
			t.Fatalf("want a wrong-signer error naming %s, got err=%v\n%s", fprs[1], r.err, r.out)
		}
		if got := dstEntries(t, r.dst); len(got) != 0 {
			t.Errorf("a failed install left %q behind\n%s", got, r.out)
		}
	})
}

// missingSigError is how install.sh refuses a release with no .rsa.sig.
const missingSigError = "an older one installs without a signature only when SYVER_VER names it"

// TestInstallScriptMissingRSASigFailsFrom020 pins releases, with the
// signature gone, that are not among the releases from before signing.
// Deleting the signature must not turn the check off, and nor may a new tag
// numbered below v0.20.0, so each is refused.
//
// REVERT-PROOF: making pre_signing_release always succeed fails every row;
// going back to a numeric gate (any tag below v0.20.0) fails the v0.19.99 and
// v0.9.99 rows.
func TestInstallScriptMissingRSASigFailsFrom020(t *testing.T) {
	requireGPG(t)
	for _, ver := range []string{"v0.20.0", "v0.22.0", "v0.20.0-rc.1", "v1.0.0", "v9.9.9", "vnext", "v0.19.99", "v0.9.99", "v0.16.1-rc.1"} {
		t.Run(ver, func(t *testing.T) {
			r := runGPGInstall(t, "install.sh", sumsLine(fakeBinary, sigTestAsset), "SYVER_VER="+ver)
			if r.err == nil || !strings.Contains(r.out, missingSigError) {
				t.Fatalf("want a missing-signature error, got err=%v\n%s", r.err, r.out)
			}
			if !slices.Contains(r.urls, sigURL(ver)) {
				t.Errorf("the signature was never asked for; requests:\n%s", strings.Join(r.urls, "\n"))
			}
			if got := dstEntries(t, r.dst); len(got) != 0 {
				t.Errorf("a failed install left %q behind\n%s", got, r.out)
			}
		})
	}
}

// TestInstallScriptMissingRSASigWarnsBefore020 pins releases published
// before .rsa.sig existed (the first, a middle one and the last): they
// install, with one warning. They are in install.sh's wrapper table, whose
// real hashes the fake wrappers do not match, so the script run has the fake
// wrappers' hashes in its table for these tags.
//
// REVERT-PROOF: making pre_signing_release always fail fails every row.
func TestInstallScriptMissingRSASigWarnsBefore020(t *testing.T) {
	requireGPG(t)
	tags := []string{"v0.7.0", "v0.9.4", "v0.16.1"}
	script := wrapperTableScript(t, "install.sh", fakeTable(tags...))
	for _, ver := range tags {
		t.Run(ver, func(t *testing.T) {
			r := runGPGInstall(t, script, sumsLine(fakeBinary, sigTestAsset), "SYVER_VER="+ver)
			if r.err != nil {
				t.Fatalf("install.sh failed: %v\n%s", r.err, r.out)
			}
			checkWarned(t, r.out, "before v0.20.0", "no signature")
		})
	}
}

// TestInstallScriptLatestUnsignedFails installs without a pinned version,
// with "latest" pointing at a release that has no signature. Whoever can
// publish a release could otherwise mark an unsigned one latest under an old
// number, or swap the assets of a real old one, and skip the check. Only a
// version the user names may be unsigned.
//
// REVERT-PROOF: dropping the `[ "$pinned" = 1 ]` condition fails the
// v0.16.1 row; going back to a numeric gate fails both.
func TestInstallScriptLatestUnsignedFails(t *testing.T) {
	requireGPG(t)
	for _, ver := range []string{"v0.19.99", "v0.16.1"} {
		t.Run(ver, func(t *testing.T) {
			r := runGPGInstall(t, "install.sh", sumsLine(fakeBinary, sigTestAsset),
				"SYVER_VER=", "FAKE_LATEST=https://github.com/krameff/syver/releases/tag/"+ver)
			if r.err == nil || !strings.Contains(r.out, missingSigError) {
				t.Fatalf("want a missing-signature error, got err=%v\n%s", r.err, r.out)
			}
			if !slices.Contains(r.urls, sigURL(ver)) {
				t.Errorf("latest did not resolve to %s; requests:\n%s", ver, strings.Join(r.urls, "\n"))
			}
			if got := dstEntries(t, r.dst); len(got) != 0 {
				t.Errorf("a failed install left %q behind\n%s", got, r.out)
			}
		})
	}
}

// TestInstallScriptVersionMismatchFails serves a binary that reports another
// version than the one asked for, as an older genuine release served under a
// newer tag would: its signed SUMS names no version, so only the binary can
// tell. Nothing is installed, wrappers included. Both versions are past the
// wrapper table, so the wrappers are checked against the SUMS and pass.
//
// REVERT-PROOF: removing the version comparison fails both rows.
func TestInstallScriptVersionMismatchFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}
	check := func(t *testing.T, r installRun) {
		t.Helper()
		if r.err == nil || !strings.Contains(r.out, `reports "syver version 0.23.0", not "syver version 0.24.0"`) {
			t.Fatalf("want a version mismatch error, got err=%v\n%s", r.err, r.out)
		}
		if got := dstEntries(t, r.dst); len(got) != 0 {
			t.Errorf("a failed install left %q behind\n%s", got, r.out)
		}
	}
	t.Run("no gpg", func(t *testing.T) {
		check(t, runInstall(t, "Linux", "x86_64", releaseSums(sigTestAsset), "",
			"SYVER_VER=v0.24.0", "FAKE_BINARY_VERSION=0.23.0"))
	})
	t.Run("signed", func(t *testing.T) {
		requireGPG(t)
		home, fprs := newKeyring(t, 1)
		script := pinnedScript(t, exportKeys(t, home, fprs[0]), fprs[0])
		sums := releaseSums(sigTestAsset)
		r := runGPGInstall(t, script, sums, "SYVER_VER=v0.24.0", "FAKE_BINARY_VERSION=0.23.0",
			"FAKE_RSA_SIG="+signFile(t, home, fprs[0], sums))
		if !strings.Contains(r.out, "Verified syver_0.24.0_SHA256SUMS signature") {
			t.Errorf("the signature was not verified first\n%s", r.out)
		}
		check(t, r)
	})
}

// TestInstallScriptChecksumUsesTheSignedSums checks that the binary is
// compared against the very SHA256SUMS whose signature was checked: the file
// is fetched once, and a different file served on any later request is
// never used. Each row serves a signed file and an unsigned one that lists
// the binary, in one order or the other.
//
// The "wrappers" row does the same for dsyver and dgoss: the signed file lists
// the binary served and other wrappers, and the unsigned one served on any
// later request lists the wrappers served.
//
// REVERT-PROOF: fetching SHA256SUMS again for the signature check, after the
// checksum, fails the "forged first" row: the install succeeds and the file
// is fetched twice. The "signed first" row covers the mirror image, a fresh
// fetch for the checksum after the signature check. Fetching it again for the
// wrapper checks fails the "wrappers" row the same way.
func TestInstallScriptChecksumUsesTheSignedSums(t *testing.T) {
	requireGPG(t)
	home, fprs := newKeyring(t, 1)
	script := pinnedScript(t, exportKeys(t, home, fprs[0]), fprs[0])
	signed := sumsLine("the genuine binary", sigTestAsset) // does not list the binary served
	forged := sumsLine(fakeBinary, sigTestAsset)           // lists it, but is not signed
	sig := signFile(t, home, fprs[0], signed)
	dir := t.TempDir()
	forgedFile := filepath.Join(dir, "forged")
	signedFile := filepath.Join(dir, "signed")
	if err := os.WriteFile(forgedFile, []byte(forged), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(signedFile, []byte(signed), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		first string // SHA256SUMS on the first request
		later string // the file served on any request after it
	}{
		{"signed first", signed, forgedFile},
		{"forged first", forged, signedFile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runGPGInstall(t, script, tc.first, "FAKE_RSA_SIG="+sig, "FAKE_SUMS_LATER="+tc.later)
			if r.err == nil {
				t.Fatalf("installed a binary the signed SHA256SUMS does not list:\n%s", r.out)
			}
			if got := dstEntries(t, r.dst); len(got) != 0 {
				t.Errorf("a failed install left %q behind\n%s", got, r.out)
			}
			n := 0
			for _, u := range r.urls {
				if strings.HasSuffix(u, "_SHA256SUMS") {
					n++
				}
			}
			if n != 1 {
				t.Errorf("SHA256SUMS fetched %d times, want once", n)
			}
		})
	}
	t.Run("wrappers", func(t *testing.T) {
		signed := sumsLine(fakeBinary, sigTestAsset) + sumsLine("the genuine dsyver", "dsyver") +
			sumsLine("the genuine dgoss", "dgoss")
		r := runGPGInstall(t, script, signed, "FAKE_RSA_SIG="+signFile(t, home, fprs[0], signed),
			"FAKE_SUMS_LATER="+writeTemp(t, releaseSums(sigTestAsset)))
		if r.err == nil || !strings.Contains(r.out, "Checksum mismatch for dsyver") {
			t.Fatalf("want a dsyver checksum mismatch, got err=%v\n%s", r.err, r.out)
		}
		if got := dstEntries(t, r.dst); len(got) != 0 {
			t.Errorf("a failed install left %q behind\n%s", got, r.out)
		}
		sums := "https://github.com/krameff/syver/releases/download/v9.9.9/syver_9.9.9_SHA256SUMS"
		if n, m := countURL(r.urls, sums), countURL(r.urls, sigURL("v9.9.9")); n != 1 || m != 1 {
			t.Errorf("SHA256SUMS fetched %d times and its signature %d, want once each", n, m)
		}
	})
}

// TestInstallScriptCurlHTTPSOnly checks that every download install.sh makes,
// the latest-release lookup included, is restricted to HTTPS, redirects too.
//
// REVERT-PROOF: dropping --proto (or --proto-redir) from download() fails
// it with the binary's URL.
func TestInstallScriptCurlHTTPSOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}
	r := runInstall(t, "Linux", "x86_64", releaseSums(sigTestAsset), "",
		"SYVER_VER=", "FAKE_LATEST=https://github.com/krameff/syver/releases/tag/v9.8.7")
	if r.err != nil {
		t.Fatalf("install.sh failed: %v\n%s", r.err, r.out)
	}
	if len(r.protos) < 5 {
		t.Fatalf("want at least 5 curl calls (latest, binary, SHA256SUMS, two wrappers), got %q", r.protos)
	}
	for _, p := range r.protos {
		if !strings.HasPrefix(p, "proto==https redir==https ") {
			t.Errorf("curl call not restricted to HTTPS: %s", p)
		}
	}
	for _, w := range []string{"dsyver", "dgoss"} {
		want := "proto==https redir==https https://github.com/krameff/syver/releases/download/v9.8.7/" + w
		if !slices.Contains(r.protos, want) {
			t.Errorf("no HTTPS-only request for %s; calls:\n%s", w, strings.Join(r.protos, "\n"))
		}
	}
}

// TestInstallScriptLeavesNoAgent checks that importing the key does not
// leave a gpg-agent (or keyboxd, or scdaemon) running for the temporary gpg
// home once install.sh exits, whether it succeeded or failed, and that no
// socket directory is left under /run/user.
//
// REVERT-PROOF: removing `--remove-socketdir` from cleanup() fails both rows
// with the leftover directory. Removing `gpgconf --kill all` fails both with
// the agent's command line in an alpine:3 container as root (no /run/user).
// On a host with /run/user it does not: there gpg-agent shuts itself down
// once its socket directory or home directory is removed, so only the kill
// line's absence on such hosts goes unseen.
func TestInstallScriptLeavesNoAgent(t *testing.T) {
	requireGPG(t)
	pgrep := requireTool(t, "pgrep")
	home, fprs := newKeyring(t, 1)
	script := pinnedScript(t, exportKeys(t, home, fprs[0]), fprs[0])
	sums := releaseSums(sigTestAsset)
	sig := signFile(t, home, fprs[0], sums)

	// gpg puts an agent's sockets in /run/user/<uid>/gnupg/d.<hash> when
	// that exists, and in the home directory otherwise.
	sockets := ""
	if out, err := gpgCommand(home, "gpgconf", "--homedir", home, "--list-dirs", "socketdir").Output(); err == nil {
		if dir := strings.TrimSpace(string(out)); dir != home {
			sockets = filepath.Dir(dir)
		}
	}
	listSockets := func() []string {
		entries, _ := os.ReadDir(sockets)
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names
	}

	for _, tc := range []struct {
		name string
		sums string
		ok   bool
	}{
		{"verified", sums, true},
		{"bad signature", sums + sumsLine("planted", "syver-darwin-arm64"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var before []string
			if sockets != "" {
				before = listSockets()
			}
			r := runGPGInstall(t, script, tc.sums, "FAKE_RSA_SIG="+sig)
			if (r.err == nil) != tc.ok {
				t.Fatalf("install err=%v, want success=%v\n%s", r.err, tc.ok, r.out)
			}
			// Anything left running for this install names its gpg home
			// directory, which install.sh made inside r.gpgTmp.
			out, _ := exec.Command(pgrep, "-af", r.gpgTmp).Output()
			if procs := strings.TrimSpace(string(out)); procs != "" {
				_ = exec.Command("pkill", "-f", r.gpgTmp).Run()
				t.Errorf("install.sh left processes running:\n%s", procs)
			}
			if got := dstEntries(t, r.gpgTmp); len(got) != 0 {
				t.Errorf("install.sh left its gpg home directory: %q", got)
			}
			if got := dstEntries(t, r.dst); slices.ContainsFunc(got, func(n string) bool { return strings.HasPrefix(n, ".syver-install.") }) {
				t.Errorf("install.sh left its temporary directory: %q", got)
			}
			if sockets != "" {
				if after := listSockets(); !slices.Equal(before, after) {
					t.Errorf("socket directories in %s changed from %q to %q", sockets, before, after)
				}
			}
		})
	}
}

// TestInstallScriptLongDestination installs into a SYVER_DST whose path is
// long enough that a gpg-agent socket inside it would pass the ~100-byte
// limit on socket paths. gpg 2.4 starts an agent even to import a public
// key, and fails the import when it cannot, so a key ring kept inside
// SYVER_DST failed the install there. It only tells the two apart on a host
// where gpg keeps sockets in the home directory, that is without
// /run/user/<uid>: macOS, and root in a container.
//
// REVERT-PROOF (alpine:3 container, as root): making the gpg home directory
// $TMP_DIR/gnupg fails it with "gpg could not import the Syver release key".
func TestInstallScriptLongDestination(t *testing.T) {
	requireGPG(t)
	home, fprs := newKeyring(t, 1)
	script := pinnedScript(t, exportKeys(t, home, fprs[0]), fprs[0])
	sums := releaseSums(sigTestAsset)
	dst := filepath.Join(t.TempDir(), strings.Repeat("d", 90))
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	r := runGPGInstall(t, script, sums, "FAKE_RSA_SIG="+signFile(t, home, fprs[0], sums), "SYVER_DST="+dst)
	if r.err != nil || !strings.Contains(r.out, "Verified syver_9.9.9_SHA256SUMS signature") {
		t.Fatalf("install into a long SYVER_DST failed: err=%v\n%s", r.err, r.out)
	}
	if got := dstEntries(t, dst); !slices.Equal(got, []string{"dgoss", "dsyver", "syver"}) {
		t.Errorf("destination holds %q\n%s", got, r.out)
	}
}

// TestInstallScriptNoGPGWarns installs on a PATH without gpg: the install
// goes ahead, the binary's and the wrappers' checksums are still verified,
// and one warning says the signature was not checked. A wrapper that does
// not match still stops the install.
//
// REVERT-PROOF: making the no-gpg branch exit 1 fails "verified"; so does
// dropping the warning summary at the end of install.sh. Skipping the wrapper
// checks when gpg is absent fails "dsyver mismatch".
func TestInstallScriptNoGPGWarns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}
	t.Run("verified", func(t *testing.T) {
		r := runInstall(t, "Linux", "x86_64", releaseSums(sigTestAsset), "")
		if r.err != nil {
			t.Fatalf("install.sh failed without gpg: %v\n%s", r.err, r.out)
		}
		for _, name := range []string{sigTestAsset, "dsyver", "dgoss"} {
			if !strings.Contains(r.out, "Verified "+name+" against syver_9.9.9_SHA256SUMS") {
				t.Errorf("the checksum of %s was not verified\n%s", name, r.out)
			}
		}
		checkWarned(t, r.out, "gpg is not installed", "signature", "the checksums were verified")
		if slices.Contains(r.urls, sigURL("v9.9.9")) {
			t.Errorf("fetched a signature it cannot check")
		}
		if got := dstEntries(t, r.dst); !slices.Equal(got, []string{"dgoss", "dsyver", "syver"}) {
			t.Errorf("destination holds %q\n%s", got, r.out)
		}
	})
	t.Run("dsyver mismatch", func(t *testing.T) {
		sums := sumsLine(fakeBinary, sigTestAsset) + sumsLine("tampered", "dsyver") + sumsLine(fakeDgoss, "dgoss")
		r := runInstall(t, "Linux", "x86_64", sums, "")
		if r.err == nil || !strings.Contains(r.out, "Checksum mismatch for dsyver") {
			t.Fatalf("want a dsyver checksum mismatch, got err=%v\n%s", r.err, r.out)
		}
		if got := dstEntries(t, r.dst); len(got) != 0 {
			t.Errorf("a failed install left %q behind\n%s", got, r.out)
		}
	})
}

// TestInstallScriptSkipChecksumSkipsSignature: SYVER_SKIP_CHECKSUM=1 skips
// the signature check as well as the checksums, the wrappers' included, even
// with gpg installed, and one warning names all three files.
//
// REVERT-PROOF: calling verify_signature outside the SYVER_SKIP_CHECKSUM
// branch fails it with the missing-signature error. The old warning, which
// named only the binary ("its checksum or its signature"), fails it.
func TestInstallScriptSkipChecksumSkipsSignature(t *testing.T) {
	requireGPG(t)
	r := runGPGInstall(t, "install.sh", "", "SYVER_SKIP_CHECKSUM=1")
	if r.err != nil {
		t.Fatalf("install.sh failed: %v\n%s", r.err, r.out)
	}
	checkWarned(t, r.out, "SYVER_SKIP_CHECKSUM=1", sigTestAsset+", dsyver and dgoss", "checksums or the signature")
	for _, u := range r.urls {
		if strings.HasSuffix(u, "_SHA256SUMS") || strings.HasSuffix(u, ".rsa.sig") {
			t.Errorf("fetched %s with SYVER_SKIP_CHECKSUM=1", u)
		}
	}
	if got := dstEntries(t, r.dst); !slices.Equal(got, []string{"dgoss", "dsyver", "syver"}) {
		t.Errorf("destination holds %q\n%s", got, r.out)
	}
}

// TestInstallScriptWrappersFromRelease checks that dsyver and dgoss come from
// the same release as the binary, whether the version was pinned, resolved
// from the latest release, or is one of the releases whose wrappers are
// checked against install.sh's table, and never from the source tree on
// raw.githubusercontent.com.
//
// REVERT-PROOF: restoring either raw.githubusercontent.com URL fails every
// row.
func TestInstallScriptWrappersFromRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}
	table := wrapperTableScript(t, "install.sh", fakeTable("v0.22.0"))
	for _, tc := range []struct {
		name   string
		script string
		sums   string
		env    []string
		tag    string
	}{
		{"pinned", "install.sh", releaseSums(sigTestAsset), nil, "v9.9.9"},
		{
			"latest", "install.sh", releaseSums(sigTestAsset),
			[]string{"SYVER_VER=", "FAKE_LATEST=https://github.com/krameff/syver/releases/tag/v9.8.7"}, "v9.8.7",
		},
		{"pinned table tag", table, sumsLine(fakeBinary, sigTestAsset), []string{"SYVER_VER=v0.22.0"}, "v0.22.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runInstallScript(t, tc.script, "Linux", "x86_64", tc.sums, "", tc.env...)
			if r.err != nil {
				t.Fatalf("install.sh failed: %v\n%s", r.err, r.out)
			}
			var wrappers []string
			for _, u := range r.urls {
				if strings.Contains(u, "raw.githubusercontent.com") {
					t.Errorf("requested %s", u)
				}
				if strings.HasSuffix(u, "/dsyver") || strings.HasSuffix(u, "/dgoss") {
					wrappers = append(wrappers, u)
				}
			}
			release := "https://github.com/krameff/syver/releases/download/" + tc.tag + "/"
			if want := []string{release + "dsyver", release + "dgoss"}; !slices.Equal(wrappers, want) {
				t.Errorf("wrapper downloads = %q, want %q", wrappers, want)
			}
			if !slices.Contains(r.urls, release+sigTestAsset) {
				t.Errorf("the binary did not come from %s; requests:\n%s", tc.tag, strings.Join(r.urls, "\n"))
			}
		})
	}
}

// TestInstallScriptWrapperChecksum covers how install.sh checks dsyver and
// dgoss against the release's SHA256SUMS, for a release that is not in its
// table: each must be listed under its own whole name with its own hash, or
// nothing is installed and an existing install is left as it was.
//
// REVERT-PROOF: deleting the dgoss check fails the dgoss rows; looking up
// the wrong name fails "lines swapped"; any mv above the checks fails
// "existing install"; a table lookup matching a tag that starts with
// SYVER_VER (index($1, t) == 1) fails "v0.2" and "v0.22", and one matching a
// SYVER_VER that starts with a tag (index(t, $1) == 1) fails "v0.22.0-rc.1".
func TestInstallScriptWrapperChecksum(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}
	bin := sumsLine(fakeBinary, sigTestAsset)
	dsyver, dgoss := sumsLine(fakeDsyver, "dsyver"), sumsLine(fakeDgoss, "dgoss")
	type row struct {
		name     string
		sums     string
		env      []string
		existing bool // syver, dsyver and dgoss are already installed
		wantErr  string
	}
	rows := []row{
		{name: "dsyver mismatch", sums: bin + sumsLine("tampered", "dsyver") + dgoss, wantErr: "Checksum mismatch for dsyver"},
		{name: "dgoss mismatch", sums: bin + dsyver + sumsLine("tampered", "dgoss"), wantErr: "Checksum mismatch for dgoss"},
		{
			// Each line holds the other wrapper's hash, so a check that read
			// the wrong line would pass.
			name: "lines swapped", sums: bin + sumsLine(fakeDgoss, "dsyver") + sumsLine(fakeDsyver, "dgoss"),
			wantErr: "Checksum mismatch for dsyver",
		},
		{name: "dsyver not listed", sums: bin + dgoss, wantErr: "dsyver is not listed in syver_9.9.9_SHA256SUMS"},
		{name: "dgoss not listed", sums: bin + dsyver, wantErr: "dgoss is not listed in syver_9.9.9_SHA256SUMS"},
		{
			// The name only appears inside other entries, so a match on
			// anything looser than the whole name would pass.
			name:    "dsyver only inside another entry",
			sums:    bin + sumsLine(fakeDsyver, "xdsyver") + sumsLine(fakeDsyver, "dsyver.sha256") + dgoss,
			wantErr: "dsyver is not listed in",
		},
		{
			name: "existing install, dgoss mismatch", sums: bin + dsyver + sumsLine("tampered", "dgoss"),
			existing: true, wantErr: "Checksum mismatch for dgoss",
		},
	}
	// None of these is in the table, and their SHA256SUMS lists only the
	// binary, as a release from before v0.23.0 does. v0.22.0-rc.1 has a table
	// tag as a prefix, and v0.2 and v0.22 are prefixes of one, so a lookup
	// matching less than the whole tag either way would find a row.
	for _, ver := range []string{"v0.23.0", "v0.22.1", "v0.22.0-rc.1", "v0.2", "v0.22", "vnext"} {
		rows = append(rows, row{
			name: "unlisted " + ver, sums: bin, env: []string{"SYVER_VER=" + ver},
			wantErr: "dsyver is not listed in syver_" + strings.TrimPrefix(ver, "v") + "_SHA256SUMS, so " + ver + " is not installed",
		})
	}
	old := map[string]string{"syver": "old syver\n", "dsyver": "old dsyver\n", "dgoss": "old dgoss\n"}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			env := tc.env
			var dst string
			if tc.existing {
				dst = t.TempDir()
				for name, body := range old {
					if err := os.WriteFile(filepath.Join(dst, name), []byte(body), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				env = append(slices.Clone(env), "SYVER_DST="+dst)
			}
			r := runInstall(t, "Linux", "x86_64", tc.sums, "", env...)
			if dst == "" {
				dst = r.dst
			}
			if r.err == nil || !strings.Contains(r.out, tc.wantErr) {
				t.Fatalf("want a %q error, got err=%v\n%s", tc.wantErr, r.err, r.out)
			}
			got := dstEntries(t, dst)
			if !tc.existing {
				if len(got) != 0 {
					t.Errorf("a failed install left %q behind\n%s", got, r.out)
				}
				return
			}
			if !slices.Equal(got, []string{"dgoss", "dsyver", "syver"}) {
				t.Errorf("destination holds %q\n%s", got, r.out)
			}
			for name, body := range old {
				if b, err := os.ReadFile(filepath.Join(dst, name)); err != nil || string(b) != body {
					t.Errorf("the installed %s is %q (%v), want it untouched: %q", name, b, err, body)
				}
			}
		})
	}
}

// TestInstallScriptWrapperTable covers the releases before v0.23.0, whose
// SHA256SUMS does not list the wrappers: their dsyver and dgoss are checked
// against install.sh's table, whatever the SHA256SUMS says, and the binary is
// still checked against the SHA256SUMS. The script run has the fake wrappers'
// hashes in its table for v0.16.1 and v0.22.0.
//
// REVERT-PROOF: a "SHA256SUMS first, table if absent" lookup fails "table
// wins"; deleting the table lookup fails the success rows ("dsyver is not
// listed"); wrapping the binary check in the table branch fails "tampered
// binary".
func TestInstallScriptWrapperTable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}
	script := wrapperTableScript(t, "install.sh", fakeTable("v0.16.1", "v0.22.0"))
	bin := sumsLine(fakeBinary, sigTestAsset)
	pinned := []string{"SYVER_VER=v0.22.0"}
	latest := []string{"SYVER_VER=", "FAKE_LATEST=https://github.com/krameff/syver/releases/tag/v0.22.0"}
	tampered := writeTemp(t, "#!/bin/sh\n# planted\n")

	for _, tc := range []struct {
		name    string
		sums    string
		env     []string
		wantErr string // empty: installs, with only the gpg warning
	}{
		{name: "pinned", sums: bin, env: pinned},
		{name: "latest", sums: bin, env: latest},
		{name: "pinned, dsyver tampered", sums: bin, env: append(slices.Clone(pinned), "FAKE_DSYVER="+tampered), wantErr: "Checksum mismatch for dsyver"},
		{name: "latest, dgoss tampered", sums: bin, env: append(slices.Clone(latest), "FAKE_DGOSS="+tampered), wantErr: "Checksum mismatch for dgoss"},
		{
			// The SHA256SUMS lists the planted wrapper; the table still wins.
			name: "table wins", sums: bin + sumsLine("#!/bin/sh\n# planted\n", "dsyver") + sumsLine(fakeDgoss, "dgoss"),
			env: append(slices.Clone(pinned), "FAKE_DSYVER="+tampered), wantErr: "Checksum mismatch for dsyver",
		},
		{name: "tampered binary", sums: sumsLine("tampered", sigTestAsset), env: pinned, wantErr: "Checksum mismatch for " + sigTestAsset},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runInstallScript(t, script, "Linux", "x86_64", tc.sums, "", tc.env...)
			if tc.wantErr != "" {
				if r.err == nil || !strings.Contains(r.out, tc.wantErr) {
					t.Fatalf("want a %q error, got err=%v\n%s", tc.wantErr, r.err, r.out)
				}
				if got := dstEntries(t, r.dst); len(got) != 0 {
					t.Errorf("a failed install left %q behind\n%s", got, r.out)
				}
				return
			}
			if r.err != nil {
				t.Fatalf("install.sh failed: %v\n%s", r.err, r.out)
			}
			for _, w := range []string{"dsyver", "dgoss"} {
				if !strings.Contains(r.out, "Verified "+w+" against the hashes in this script for v0.22.0") {
					t.Errorf("%s was not verified against the table\n%s", w, r.out)
				}
			}
			checkWarned(t, r.out, "gpg is not installed")
			if got := dstEntries(t, r.dst); !slices.Equal(got, []string{"dgoss", "dsyver", "syver"}) {
				t.Errorf("destination holds %q\n%s", got, r.out)
			}
		})
	}
	t.Run("pinned v0.16.1, gpg", func(t *testing.T) {
		requireGPG(t)
		r := runGPGInstall(t, script, bin, "SYVER_VER=v0.16.1")
		if r.err != nil {
			t.Fatalf("install.sh failed: %v\n%s", r.err, r.out)
		}
		if !strings.Contains(r.out, "Verified dsyver against the hashes in this script for v0.16.1") {
			t.Errorf("dsyver was not verified against the table\n%s", r.out)
		}
		checkWarned(t, r.out, "before v0.20.0", "no signature", "the checksums were verified")
		if got := dstEntries(t, r.dst); !slices.Equal(got, []string{"dgoss", "dsyver", "syver"}) {
			t.Errorf("destination holds %q\n%s", got, r.out)
		}
	})
}

// preSigningRe matches install.sh's pre_signing_releases assignment.
var preSigningRe = regexp.MustCompile(`(?m)^pre_signing_releases='([^']*)'$`)

// hex64Re is a SHA-256 as the table holds it: 64 lowercase hex digits.
var hex64Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

// TestInstallScriptWrapperTableTags checks the shape of install.sh's wrapper
// table: its tags are exactly the releases before v0.23.0 (the releases from
// before signing, plus v0.20.0, v0.21.0 and v0.22.0), none twice, and every
// hash is 64 lowercase hex digits. It reads install.sh as text, so it runs on
// every OS.
//
// REVERT-PROOF: deleting a row, adding a v0.23.0 row, or upper-casing a digit
// fails it.
func TestInstallScriptWrapperTableTags(t *testing.T) {
	b, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(string(b), "\r\n", "\n")
	m := preSigningRe.FindAllStringSubmatch(script, -1)
	if len(m) != 1 {
		t.Fatalf("install.sh must assign pre_signing_releases='...' exactly once, found %d", len(m))
	}
	want := append(strings.Fields(m[0][1]), "v0.20.0", "v0.21.0", "v0.22.0")
	var tags []string
	for _, row := range wrapperTable(t, script) {
		if len(row) != 3 {
			t.Errorf("table row %q is not: tag dsyver-sha256 dgoss-sha256", row)
			continue
		}
		if slices.Contains(tags, row[0]) {
			t.Errorf("table lists %s twice", row[0])
		}
		tags = append(tags, row[0])
		for _, h := range row[1:] {
			if !hex64Re.MatchString(h) {
				t.Errorf("table row %s: %q is not 64 lowercase hex digits", row[0], h)
			}
		}
	}
	slices.Sort(tags)
	slices.Sort(want)
	if !slices.Equal(tags, want) {
		t.Errorf("table tags = %q, want %q", tags, want)
	}
}

// TestInstallScriptWrapperTableMatchesGit checks each row of install.sh's
// wrapper table against the release tag it names: the tag's
// extras/dsyver/dsyver and extras/dsyver/dgoss must hash to the row's values.
// A CI checkout does not fetch the tags, so it skips, naming them, when any
// is missing; it runs wherever the checkout has the release tags. It
// guards against a mistyped hash when the table is written or edited; the
// release assets and their .sha256 files were checked once, when it was
// generated.
//
// REVERT-PROOF: changing one hex digit of one row fails it.
func TestInstallScriptWrapperTableMatchesGit(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	b, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	rows := wrapperTable(t, string(b))
	var missing []string
	for _, row := range rows {
		if len(row) != 3 {
			t.Fatalf("table row %q is not: tag dsyver-sha256 dgoss-sha256", row)
		}
		if exec.Command(git, "rev-parse", "-q", "--verify", "refs/tags/"+row[0]).Run() != nil {
			missing = append(missing, row[0])
		}
	}
	if len(missing) != 0 {
		t.Skipf("the release tags %q are not in this checkout", missing)
	}
	for _, row := range rows {
		for i, name := range []string{"dsyver", "dgoss"} {
			// cat-file prints the blob's bytes as committed, with no
			// end-of-line conversion, as the release published them.
			out, err := exec.Command(git, "cat-file", "blob", row[0]+":extras/dsyver/"+name).Output()
			if err != nil {
				t.Fatalf("git cat-file %s:extras/dsyver/%s: %v", row[0], name, err)
			}
			if got := sha256Hex(string(out)); got != row[i+1] {
				t.Errorf("%s %s: the table has %s, the tag has %s", row[0], name, row[i+1], got)
			}
		}
	}
}

// TestInstallScriptInstalledMode checks that syver, dsyver and dgoss are
// installed with mode 0755 exactly, whatever the umask install.sh runs
// under: 000 would otherwise leave them world-writable, and 077 unreadable
// to other users.
//
// REVERT-PROOF: deleting the chmod line fails every row; going back to
// `chmod +x` on the binary and `chmod +rx` on the wrappers fails "000"
// (0777) and "077" (0700).
func TestInstallScriptInstalledMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a POSIX shell script")
	}
	script, err := filepath.Abs("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	// By its full path: runInstall's PATH holds only the tools install.sh
	// needs, and no sh.
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	for _, umask := range []string{"000", "022", "077"} {
		t.Run(umask, func(t *testing.T) {
			// runScript runs `sh <script>`; this one sets the umask and runs
			// install.sh in its place, so fakeCurl's downloads get it too.
			wrapper := filepath.Join(t.TempDir(), "umask.sh")
			body := "umask " + umask + "\nexec '" + sh + "' '" + script + "' \"$@\"\n"
			if err := os.WriteFile(wrapper, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			r := runInstallScript(t, wrapper, "Linux", "x86_64", releaseSums(sigTestAsset), "")
			if r.err != nil {
				t.Fatalf("install.sh failed: %v\n%s", r.err, r.out)
			}
			for _, name := range []string{"syver", "dsyver", "dgoss"} {
				fi, err := os.Stat(filepath.Join(r.dst, name))
				if err != nil {
					t.Fatal(err)
				}
				if got := fi.Mode().Perm(); got != 0o755 {
					t.Errorf("umask %s: %s installed with mode %#o, want 0755", umask, name, got)
				}
			}
		})
	}
}
