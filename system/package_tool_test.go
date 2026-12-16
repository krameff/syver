package system

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// writeTool writes an executable file called name in dir and returns its path.
func writeTool(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// WriteFile's mode is filtered by the umask; set it exactly.
	if err := os.Chmod(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// T-A5, the rows that hold on every OS: the first directory holding the tool
// wins, a missing tool is an error wrapping exec.ErrNotFound, something that
// is not a regular file is refused rather than skipped, a symlink to a good
// file is accepted, and a relative directory is never searched.
func TestResolveTool(t *testing.T) {
	t.Parallel()
	first, second, empty := t.TempDir(), t.TempDir(), t.TempDir()
	want := writeTool(t, first, "rpm")
	writeTool(t, second, "rpm")
	writeTool(t, second, "dpkg")

	t.Run("first candidate wins", func(t *testing.T) {
		got, err := resolveTool([]string{empty, first, second}, "rpm")
		if err != nil || got != want {
			t.Fatalf("resolveTool = %q, %v; want %q", got, err, want)
		}
	})
	t.Run("later directory when earlier ones lack it", func(t *testing.T) {
		got, err := resolveTool([]string{first, second}, "dpkg")
		if err != nil || got != filepath.Join(second, "dpkg") {
			t.Fatalf("resolveTool = %q, %v", got, err)
		}
	})
	t.Run("missing is an error", func(t *testing.T) {
		got, err := resolveTool([]string{empty, first}, "vercmp")
		if !errors.Is(err, exec.ErrNotFound) {
			t.Fatalf("resolveTool = %q, %v; want exec.ErrNotFound", got, err)
		}
	})
	t.Run("a directory is refused, not skipped", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "apk"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTool(t, second, "apk")
		got, err := resolveTool([]string{dir, second}, "apk")
		if !errors.Is(err, errToolRefused) {
			t.Fatalf("resolveTool = %q, %v; want a refusal naming the directory", got, err)
		}
	})
	t.Run("a symlink to a good file is accepted", func(t *testing.T) {
		dir := t.TempDir()
		link := filepath.Join(dir, "rpm")
		if err := os.Symlink(want, link); err != nil {
			t.Skipf("cannot create a symlink here: %v", err)
		}
		got, err := resolveTool([]string{dir}, "rpm")
		if err != nil || got != link {
			t.Fatalf("resolveTool = %q, %v; want the link's own path %q", got, err, link)
		}
	})
	t.Run("a relative directory is ignored", func(t *testing.T) {
		rel, err := filepath.Rel(mustGetwd(t), first)
		if err != nil {
			t.Skipf("no relative path to the temp dir: %v", err)
		}
		got, err := resolveTool([]string{rel}, "rpm")
		if !errors.Is(err, exec.ErrNotFound) {
			t.Fatalf("resolveTool(%q) = %q, %v; want not found", rel, got, err)
		}
	})
}

func mustGetwd(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return wd
}
