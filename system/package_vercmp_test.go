package system

import (
	"math/big"
	"strings"
	"testing"
)

// T-0.1: the rpm EVR split, done in Go so that rpm is only ever asked to
// compare a version with a version and a release with a release.
//
// REVERT-PROOF: splitting the release at the FIRST '-' instead of the last
// fails the "two dashes" row; dropping the epoch branch fails every row with
// a ':'.
func TestRPMSplitEVR(t *testing.T) {
	long := "1" + strings.Repeat("0", 299) // 300 digits, far past uint64
	tests := []struct {
		name string
		in   string
		want rpmEVR
	}{
		{"epoch, version, release", "1:3.5.9-1.el9_9", rpmEVR{epoch: "1", version: "3.5.9", release: "1.el9_9", hasEpoch: true, hasRelease: true}},
		{"version and release", "5.1.8-9.el9", rpmEVR{version: "5.1.8", release: "9.el9", hasRelease: true}},
		{"version only", "1.0", rpmEVR{version: "1.0"}},
		{"zero epoch", "0:1.0", rpmEVR{epoch: "0", version: "1.0", hasEpoch: true}},
		{"300-digit epoch", long + ":1.0-1", rpmEVR{epoch: long, version: "1.0", release: "1", hasEpoch: true, hasRelease: true}},
		{"two dashes: release after the last", "1.0-rc1-2", rpmEVR{version: "1.0-rc1", release: "2", hasRelease: true}},
		{"colon after a non-digit is not an epoch", "a:1.0", rpmEVR{version: "a:1.0"}},
		{"empty release", "1.0-", rpmEVR{version: "1.0", hasRelease: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := splitRPMEVR(tt.in); got != tt.want {
				t.Errorf("splitRPMEVR(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
		})
	}
}

// Epochs are compared in Go as digit strings, never parsed into an integer,
// so a long epoch cannot overflow into the wrong answer.
//
// REVERT-PROOF: comparing the strings lexically without trimming zeros fails
// "leading zeros" and "length before value"; strconv.ParseUint fails the two
// 300-digit rows (it errors past 20 digits).
func TestCompareDigitStrings(t *testing.T) {
	long := strings.Repeat("9", 300)
	tests := []struct {
		name string
		a, b string
		want int
	}{
		{"absent equals zero", "", "0", 0},
		{"leading zeros", "007", "7", 0},
		{"all zeros", "000", "", 0},
		{"length before value", "10", "9", 1},
		{"same length", "2", "3", -1},
		{"300 digits vs 1", long, "1", 1},
		{"300 digits vs 300 digits", long, long[:299] + "8", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := compareDigitStrings(tt.a, tt.b); got != tt.want {
				t.Errorf("compareDigitStrings(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
			if got := compareDigitStrings(tt.b, tt.a); got != -tt.want {
				t.Errorf("compareDigitStrings(%q, %q) = %d, want %d", tt.b, tt.a, got, -tt.want)
			}
		})
	}
}

// rpm's answer is exactly the requested number of integers, one space apart,
// each -1, 0 or 1, with the one newline rpm --eval adds. Anything else is an
// error that carries (a bounded prefix of) the output.
//
// REVERT-PROOF: reading the output with strconv.Atoi on TrimSpace (the
// shipped reader) accepts "-11" as negative and fails the "concatenated" row.
func TestParseRPMVercmp(t *testing.T) {
	big5k := strings.Repeat("1 ", 2560) + "\n"
	tests := []struct {
		name    string
		out     string
		n       int
		want    []int
		wantErr bool
	}{
		{"pair", "-1 1\n", 2, []int{-1, 1}, false},
		{"pair of zeros", "0 0\n", 2, []int{0, 0}, false},
		{"single", "1\n", 1, []int{1}, false},
		{"concatenated, two prints", "-11\n", 2, nil, true},
		{"concatenated, read as one", "-11\n", 1, nil, true},
		{"one where two are asked", "1\n", 2, nil, true},
		{"three", "-1 1 0\n", 2, nil, true},
		{"not numbers", "x y\n", 2, nil, true},
		{"out of range", "2\n", 1, nil, true},
		{"no newline", "1", 1, nil, true},
		{"two newlines", "1\n\n", 1, nil, true},
		{"two spaces", "-1  1\n", 2, nil, true},
		{"empty", "", 1, nil, true},
		{"5 KiB", big5k, 2, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseRPMVercmp(tt.out, tt.n)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseRPMVercmp(%q, %d) = %v; want an error", tt.out, tt.n, got)
				}
				if len(err.Error()) > 300 {
					t.Errorf("error is %d bytes; the output in it must be bounded", len(err.Error()))
				}
				return
			}
			if err != nil || len(got) != len(tt.want) {
				t.Fatalf("parseRPMVercmp(%q, %d) = %v, %v; want %v", tt.out, tt.n, got, err, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("parseRPMVercmp(%q, %d) = %v; want %v", tt.out, tt.n, got, tt.want)
				}
			}
		})
	}
}

// The rpm comparer writes version strings into a Lua string literal,
// "%s", inside rpm's %{lua:} macro. That is only safe while no accepted
// version can contain a byte that ends the literal ("), escapes inside it
// (\), ends the line (\n, \r), or starts an rpm macro (%, {, }). This proves
// it for versionArgShape by exhaustion over every single byte in every
// position class (first, middle, last); the pattern is one character class
// of ASCII only, so no multi-byte sequence can match either. The EVR split
// only ever cuts an accepted string into substrings, so its pieces inherit
// the guarantee.
//
// REVERT-PROOF: adding \\ or " to versionArgShape's class fails this test.
func TestVersionArgShapeKeepsLuaStringClosed(t *testing.T) {
	const forbidden = "\"\\\n\r%{}"
	for b := 0; b < 256; b++ {
		c := string([]byte{byte(b)})
		for _, v := range []string{c + "1", "1" + c + "0", "1" + c} {
			if versionArgShape.MatchString(v) && strings.ContainsAny(c, forbidden) {
				t.Errorf("versionArgShape accepts %q, which can break out of the rpm Lua string", v)
			}
		}
	}
	for _, v := range []string{
		`1.0"); os.exit(1) --`,
		`1.0\"`,
		"1.0\n",
		`1.0%{lua:os.exit(1)}`,
		`1.0]]`,
		"1.0\x00",
		"1.0é",
	} {
		if versionArgShape.MatchString(v) {
			t.Errorf("versionArgShape accepts %q", v)
		}
	}
}

// FuzzRPMSplitEVR: the split never panics, its pieces put back together are
// the input, the epoch is digits, and the release holds no '-'.
func FuzzRPMSplitEVR(f *testing.F) {
	for _, s := range []string{"1:3.5.9-1.el9_9", "5.1.8-9.el9", "1.0", "0:1.0", "1.0-rc1-2", ":", "-", "1:", "1:-", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		e := splitRPMEVR(s)
		var b strings.Builder
		if e.hasEpoch {
			b.WriteString(e.epoch + ":")
		}
		b.WriteString(e.version)
		if e.hasRelease {
			b.WriteString("-" + e.release)
		}
		if b.String() != s {
			t.Fatalf("splitRPMEVR(%q) = %+v, which rebuilds as %q", s, e, b.String())
		}
		if strings.Trim(e.epoch, "0123456789") != "" {
			t.Fatalf("splitRPMEVR(%q): epoch %q is not digits", s, e.epoch)
		}
		if strings.Contains(e.release, "-") {
			t.Fatalf("splitRPMEVR(%q): release %q holds a '-'", s, e.release)
		}
		if (!e.hasEpoch && e.epoch != "") || (!e.hasRelease && e.release != "") {
			t.Fatalf("splitRPMEVR(%q) = %+v: a piece without its flag", s, e)
		}
	})
}

// FuzzCompareDigitStrings checks the digit-string order against math/big, an
// independent oracle, on inputs of any length.
func FuzzCompareDigitStrings(f *testing.F) {
	f.Add("0", "")
	f.Add("10", "9")
	f.Add("007", "7")
	f.Add(strings.Repeat("9", 40), "1")
	f.Fuzz(func(t *testing.T, a, b string) {
		a = keepDigits(a)
		b = keepDigits(b)
		want := bigOf(a).Cmp(bigOf(b))
		if got := compareDigitStrings(a, b); got != want {
			t.Fatalf("compareDigitStrings(%q, %q) = %d, math/big says %d", a, b, got, want)
		}
	})
}

func keepDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

func bigOf(s string) *big.Int {
	if s == "" {
		return new(big.Int)
	}
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		panic("not digits: " + s)
	}
	return n
}
