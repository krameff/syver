package repotest

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/krameff/syver/internal/doctest"
)

// fipsPolicyKey is the Windows FIPS policy key docs/windows.md checks, as the
// registry resource and as PowerShell write it.
const (
	fipsPolicyKey   = `HKLM\SYSTEM\CurrentControlSet\Control\Lsa\FipsAlgorithmPolicy`
	fipsPolicyKeyPS = `HKLM:\SYSTEM\CurrentControlSet\Control\Lsa\FipsAlgorithmPolicy`
	// docTestKey stands in for the policy key where the test must set the
	// value itself: changing the machine's FIPS policy is not a test's to do.
	docTestKey   = `HKCU\Software\SyverFIPSDocTest`
	docTestKeyPS = `HKCU:\Software\SyverFIPSDocTest`
)

// TestDocsFIPSWindowsExamples runs docs/windows.md's FIPS 140-3 examples in
// PowerShell, as a reader would, against an ordinary and a -fips binary built
// from this tree into a temporary directory under their release names, with
// a checksum file written for them as a release lists them.
//
//   - fips-win-mode: with the ordinary binary on PATH as syver, line 3 of
//     --version is the one the block's comment gives, and GODEBUG is unset
//     afterwards.
//   - fips-win-verify: prints True for the -fips binary, not True when it is
//     saved under another name, and False once a byte is appended to it.
//   - fips-win-registry: the spec's result equals what Get-ItemProperty reads
//     for the policy (pass when Enabled is 1); and, on a stand-in key under
//     HKCU, a REG_DWORD 1 passes and a 0 fails, so `value: "1"` matches a
//     DWORD.
//
// Windows only; make test runs it on winvm (host-gate.sh --windows) and on
// windows-latest in CI.
//
// REVERT-PROOF: changing the documented line 3 in fips-win-mode's comment,
// or `-eq` to `-ne` in fips-win-verify, or `value: "1"` to `value: "0x1"` in
// fips-win-registry, fails the matching subtest.
func TestDocsFIPSWindowsExamples(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("runs docs/windows.md's PowerShell examples; Windows only")
	}
	ps, err := exec.LookPath("powershell")
	if err != nil {
		t.Skip("powershell not available")
	}
	module, _ := fipsPin(t)
	verify := doctest.Block(t, "docs/windows.md", "fips-win-verify")
	m := regexp.MustCompile(`(?m)^\$v = "([^"]+)"`).FindStringSubmatch(verify)
	if m == nil {
		t.Fatalf("fips-win-verify does not set $v:\n%s", verify)
	}
	ver := m[1]

	dir := t.TempDir()
	plain := filepath.Join(dir, "syver-windows-amd64.exe")
	fips := filepath.Join(dir, "syver-windows-amd64-fips.exe")
	build := func(out string, env ...string) {
		t.Helper()
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w -X github.com/krameff/syver/util.Version="+ver, "-o", out, "./cmd/syver")
		cmd.Env = append(os.Environ(), append([]string{"CGO_ENABLED=0", "GOFIPS140=off"}, env...)...)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s: %v\n%s", out, err, b)
		}
	}
	build(plain)
	build(fips, "GOFIPS140="+module)
	var sums strings.Builder
	for _, f := range []string{plain, fips} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(b)
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(h[:]), filepath.Base(f))
	}
	if err := os.WriteFile(filepath.Join(dir, "syver_"+ver+"_SHA256SUMS"), []byte(sums.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, plain, filepath.Join(bin, "syver.exe"))

	// runPS executes a PowerShell script in dir, with the ordinary binary
	// first on PATH as syver and no GODEBUG inherited, and returns its output;
	// run also fails the test if PowerShell exits non-zero.
	var runPS func(t *testing.T, script string) (string, error)
	run := func(t *testing.T, script string) string {
		t.Helper()
		out, err := runPS(t, script)
		if err != nil {
			t.Fatalf("powershell: %v\n%s", err, out)
		}
		return out
	}
	runPS = func(t *testing.T, script string) (string, error) {
		t.Helper()
		f := filepath.Join(t.TempDir(), "example.ps1")
		if err := os.WriteFile(f, []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", f)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "GODEBUG=")
		out, err := cmd.CombinedOutput()
		return strings.ReplaceAll(string(out), "\r\n", "\n"), err
	}

	t.Run("fips-win-mode", func(t *testing.T) {
		block := doctest.Block(t, "docs/windows.md", "fips-win-mode")
		want := regexp.MustCompile(`#\s*third line:\s*(.+)$`)
		var line3 string
		for _, l := range strings.Split(block, "\n") {
			if m := want.FindStringSubmatch(l); m != nil {
				line3 = strings.TrimSpace(m[1])
			}
		}
		if line3 == "" {
			t.Fatalf("fips-win-mode gives no `# third line: ...` comment:\n%s", block)
		}
		out := run(t, block+"\n"+`Write-Output "GODEBUG after: [$env:GODEBUG]"`+"\n")
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) < 4 || strings.TrimSpace(lines[2]) != line3 {
			t.Errorf("fips-win-mode printed\n%s\nwant line 3 %q", out, line3)
		}
		if !strings.Contains(out, "GODEBUG after: []") {
			t.Errorf("GODEBUG is still set after the example:\n%s", out)
		}
	})

	t.Run("fips-win-verify", func(t *testing.T) {
		if got := strings.TrimSpace(run(t, verify)); got != "True" {
			t.Errorf("fips-win-verify printed %q for the binary the checksum file lists; want True", got)
		}
		// Saved under another name: anything but True, an error included.
		renamed := filepath.Join(dir, "syver-fips.exe")
		if err := os.Rename(fips, renamed); err != nil {
			t.Fatal(err)
		}
		out, _ := runPS(t, verify)
		if err := os.Rename(renamed, fips); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "True") {
			t.Errorf("fips-win-verify printed True with the binary saved under another name:\n%s", out)
		}
		f, err := os.OpenFile(fips, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.Write([]byte{0})
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(run(t, verify)); got != "False" {
			t.Errorf("fips-win-verify printed %q for a changed binary; want False", got)
		}
	})

	t.Run("fips-win-registry", func(t *testing.T) {
		spec := doctest.Block(t, "docs/windows.md", "fips-win-registry")
		if !strings.Contains(spec, fipsPolicyKey+`\Enabled`) {
			t.Fatalf("fips-win-registry does not check %s\\Enabled:\n%s", fipsPolicyKey, spec)
		}
		validate := func(t *testing.T, spec string) int {
			t.Helper()
			f := filepath.Join(t.TempDir(), "syver.yaml")
			if err := os.WriteFile(f, []byte(spec), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(plain, "--use-alpha=1", "-g", f, "validate")
			cmd.Env = append(os.Environ(), "GODEBUG=")
			out, err := cmd.CombinedOutput()
			var ee *exec.ExitError
			switch {
			case err == nil:
				return 0
			case errors.As(err, &ee):
				t.Logf("validate rc %d:\n%s", ee.ExitCode(), out)
				return ee.ExitCode()
			default:
				t.Fatalf("validate: %v\n%s", err, out)
				return -1
			}
		}

		// The documented spec on this machine, against PowerShell's reading.
		enabled := strings.TrimSpace(run(t, `$p = Get-ItemProperty -Path '`+fipsPolicyKeyPS+`' -Name Enabled -ErrorAction SilentlyContinue; if ($p) { $p.Enabled } else { "absent" }`))
		want := 1
		if enabled == "1" {
			want = 0
		}
		if rc := validate(t, spec); rc != want {
			t.Errorf("Get-ItemProperty reads Enabled=%s; the documented spec exited %d, want %d", enabled, rc, want)
		}

		// A REG_DWORD 1 and 0 on a stand-in key.
		t.Cleanup(func() { run(t, `Remove-Item -Path '`+docTestKeyPS+`' -Recurse -ErrorAction SilentlyContinue`) })
		stand := strings.ReplaceAll(spec, fipsPolicyKey, docTestKey)
		for _, tc := range []struct {
			dword, want int
		}{{1, 0}, {0, 1}} {
			run(t, fmt.Sprintf(`New-Item -Path '%s' -Force | Out-Null; New-ItemProperty -Path '%s' -Name Enabled -PropertyType DWord -Value %d -Force | Out-Null`, docTestKeyPS, docTestKeyPS, tc.dword))
			if rc := validate(t, stand); rc != tc.want {
				t.Errorf("REG_DWORD Enabled=%d: the spec exited %d, want %d", tc.dword, rc, tc.want)
			}
		}
	})
}

// copyFile copies src to dst, failing the test on error.
func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, b, 0o755); err != nil {
		t.Fatal(err)
	}
}
