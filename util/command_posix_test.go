//go:build !windows

package util

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Command.MaxOutput: output up to the cap is kept whole, past it the command
// fails with ErrOutputLimit, and the output past the cap is drained rather
// than refused, so the child writes all of it and exits 0.
//
// REVERT-PROOF: returning a short write from cappedBuffer.Write closes the
// pipe early; head then fails writing and the drained rows see its non-zero
// status.
func TestCommandMaxOutput(t *testing.T) {
	t.Parallel()
	for _, r := range []struct {
		name   string
		n      int
		stderr bool
		over   bool
	}{
		{"stdout at the cap", 4096, false, false},
		{"stdout over", 4097, false, true},
		{"stderr over", 5000, true, true},
		{"far over", 1 << 20, false, true},
	} {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			redirect := ""
			if r.stderr {
				redirect = " >&2"
			}
			status := filepath.Join(t.TempDir(), "status")
			script := fmt.Sprintf("head -c %d /dev/zero%s; echo $? > '%s'", r.n, redirect, status)
			cmd := NewCommandContext(t.Context(), "/bin/sh", "-c", script)
			cmd.MaxOutput = 4096
			err := cmd.Run()
			if r.over != errors.Is(err, ErrOutputLimit) {
				t.Fatalf("Run = %v; want over=%v", err, r.over)
			}
			if got := cmd.Stdout.Len() + cmd.Stderr.Len(); got != min(r.n, 4096) {
				t.Errorf("kept %d bytes, want %d", got, min(r.n, 4096))
			}
			b, err := os.ReadFile(status)
			if err != nil || strings.TrimSpace(string(b)) != "0" {
				t.Errorf("the child could not write all its output: head exited %q (%v)", strings.TrimSpace(string(b)), err)
			}
		})
	}
}
