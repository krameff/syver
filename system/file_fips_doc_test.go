package system

import (
	"testing"

	"github.com/krameff/syver/internal/doctest"
)

// TestFIPSDocMd5Error: docs/fips.md quotes the md5 message a file check gives
// in FIPS 140-only mode, as the fips-md5-error example; it must be the error
// syver returns.
//
// REVERT-PROOF: changing one word of errMd5FIPSOnly fails this test.
func TestFIPSDocMd5Error(t *testing.T) {
	if got, want := doctest.Block(t, "docs/fips.md", "fips-md5-error"), errMd5FIPSOnly.Error(); got != want {
		t.Errorf("docs/fips.md fips-md5-error is\n%s\nsyver's error is\n%s", got, want)
	}
}
