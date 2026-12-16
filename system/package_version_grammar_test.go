package system

import (
	"strings"
	"testing"
)

// readVerdicts reads testdata/vercmp/<manager>-valid.tsv: a version, then
// one "valid" or "invalid" per image, captured with the tool's own validator
// (capture.sh; the images and tool versions are in the file's header).
func readVerdicts(t *testing.T, manager string) [][]string {
	t.Helper()
	var rows [][]string
	for _, line := range strings.Split(readVercmpTestdata(t, manager+"-valid.tsv"), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rows = append(rows, strings.Split(line, "\t"))
	}
	if len(rows) == 0 {
		t.Fatalf("%s-valid.tsv has no rows", manager)
	}
	return rows
}

// T-A3, dpkg: the operand grammar agrees with dpkg --validate-version, as
// captured on dpkg 1.22.22 (debian:13) and 1.21.1 (syver_jammy), on every
// row. Both versions gave the same verdict on every row.
//
// REVERT-PROOF: dropping the epoch upper bound accepts 2147483648:1.0;
// allowing '_' in the revision accepts 1.0-1_1.
func TestOperandGrammarDpkg(t *testing.T) {
	t.Parallel()
	for _, row := range readVerdicts(t, "dpkg") {
		v, verdicts := row[0], row[1:]
		for _, vd := range verdicts[1:] {
			if vd != verdicts[0] {
				t.Fatalf("%q: the dpkg versions disagree (%v); decide the row by hand", v, verdicts)
			}
		}
		err := ValidateVersionOperand("dpkg", v)
		if (err == nil) != (verdicts[0] == "valid") {
			t.Errorf("dpkg %q: grammar says %v, dpkg says %s", v, err, verdicts[0])
		}
	}
}

// apkOnlyOneValid lists the versions exactly one apk-tools release accepts,
// and whether the grammar accepts them. apk-tools 3's ~<hex> commit suffix is
// accepted. apk-tools 2.14.4's validator also accepts malformed versions that
// apk-tools 3 refuses; the grammar refuses those, which no real package
// version needs.
var apkOnlyOneValid = map[string]bool{
	"1.0~abc123-r0":      true, // apk 3 only: commit suffix
	"1.0~abc123":         true,
	"1.0_p1~deadbeef-r2": true,
	"1.0a~abc":           true,
	"1.0~abc-r0":         true,
	"1.0-r":              false, // apk 2 only: -r without digits
	".1":                 false, // apk 2 only: no leading digit
	"1.":                 false, // apk 2 only: trailing dot
	"1..0":               false, // apk 2 only: empty component
	"1.0-r0-r1":          false, // apk 2 only: two releases
}

// T-A3, apk: an operand valid on both apk-tools 2.14.4 and 3.0.8 is
// accepted, one invalid on both is refused, and one valid on only one of them
// is decided by apkOnlyOneValid. So 1.0~rc1 is refused and the stacked
// suffixes accepted.
//
// REVERT-PROOF: refusing the ~<hex> suffix fails the apk 3 rows
// (1.0~abc123-r0, 1.0_p1~deadbeef-r2); allowing any character after '~'
// accepts 1.0~rc1 and 1.0~xyz.
func TestOperandGrammarApk(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, row := range readVerdicts(t, "apk") {
		v, apk3, apk2 := row[0], row[1], row[2]
		want := apk3 == "valid"
		if apk3 != apk2 {
			w, ok := apkOnlyOneValid[v]
			if !ok {
				t.Errorf("apk %q: apk 3 says %s, apk 2 says %s; add it to apkOnlyOneValid", v, apk3, apk2)
				continue
			}
			want = w
			seen[v] = true
		}
		err := ValidateVersionOperand("apk", v)
		if (err == nil) != want {
			t.Errorf("apk %q: grammar says %v, want valid=%v (apk 3 %s, apk 2 %s)", v, err, want, apk3, apk2)
		}
	}
	for v := range apkOnlyOneValid {
		if !seen[v] {
			t.Errorf("apkOnlyOneValid lists %q, which the captured verdicts do not have as split", v)
		}
	}
}
