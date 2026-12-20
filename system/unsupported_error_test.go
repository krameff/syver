package system

import (
	"errors"
	"testing"
)

// unsupportedErr's text is exactly the message, and it still matches its
// sentinel, and only that one.
//
// REVERT-PROOF: make Error() return msg+": "+sentinel.Error() and the
// exact-text check fails.
func TestUnsupportedErrorTextAndIs(t *testing.T) {
	sentinel := errors.New("sentinel worded for another platform")
	other := errors.New("another sentinel")
	err := unsupportedErr("thing: not supported here", sentinel)
	if got := err.Error(); got != "thing: not supported here" {
		t.Errorf("Error() = %q, want exactly the message", got)
	}
	if !errors.Is(err, sentinel) {
		t.Error("errors.Is(err, sentinel) = false")
	}
	if errors.Is(err, other) {
		t.Error("errors.Is(err, another sentinel) = true")
	}
}
