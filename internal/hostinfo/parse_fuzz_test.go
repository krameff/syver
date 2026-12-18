package hostinfo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzParseSMBIOS (F-1): the SMBIOS parsers never panic, and a result with no
// error is "" or a canonical lowercase UUID. The T-P1 tables are the seed
// corpus, so plain `go test` runs them on every OS.
//
// Run on go-builder, capped:
//
//	systemd-run --user --scope -p MemoryMax=3G go test -run '^$' -fuzz FuzzParseSMBIOS -fuzztime 120s ./internal/hostinfo/
func FuzzParseSMBIOS(f *testing.F) {
	seeds := [][]byte{
		concat(type0, type1(0x1b, uuidBytes), type127),
		concat(type0, type1(0x17, uuidBytes), type127),
		concat(type0, type1(0x1b, uuidBytes)[:10]),
		concat(type0[:len(type0)-1]),
		{0, 3, 0, 0},
		{1, 0x1b},
		nil,
	}
	for _, s := range seeds {
		f.Add(s, byte(2), byte(6))
		f.Add(s, byte(2), byte(5))
	}
	if buf, err := os.ReadFile(filepath.Join("testdata", "winvm-rsmb.bin")); err == nil {
		f.Add(buf, byte(0), byte(0))
	}
	f.Fuzz(func(t *testing.T, table []byte, major, minor byte) {
		got, err := parseSMBIOSType1UUID(table, major, minor)
		checkUUIDResult(t, got, err)
		if tbl, mj, mn, err := parseRawSMBIOSData(table); err == nil {
			got, err := parseSMBIOSType1UUID(tbl, mj, mn)
			checkUUIDResult(t, got, err)
		}
	})
}

// FuzzParseIOReg (F-2): the ioreg parser never panics, and a result with no
// error is a canonical lowercase UUID.
func FuzzParseIOReg(f *testing.F) {
	f.Add(ioregSample)
	f.Add(strings.ReplaceAll(ioregSample, "\n", "\r\n"))
	f.Add(ioregSample + ioregSample)
	f.Add(`"IOPlatformUUID" = "not-a-uuid"`)
	f.Add("")
	f.Fuzz(func(t *testing.T, out string) {
		got, err := parseIOPlatformUUID(out)
		if err == nil && (got == "" || !isCanonicalUUID(got) || got != strings.ToLower(got)) {
			t.Fatalf("no error, but %q is not a canonical lowercase UUID", got)
		}
	})
}

func checkUUIDResult(t *testing.T, got string, err error) {
	t.Helper()
	if err != nil {
		if got != "" {
			t.Fatalf("error %v with a result %q", err, got)
		}
		return
	}
	if got != "" && (!isCanonicalUUID(got) || got != strings.ToLower(got)) {
		t.Fatalf("no error, but %q is not a canonical lowercase UUID", got)
	}
}
