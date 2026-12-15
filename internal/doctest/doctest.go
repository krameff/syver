// Package doctest reads documented examples out of the docs, so a test can
// check its expected value against the text a reader copies rather than
// against a copy of it.
//
// An example is marked with an HTML comment on the line before it:
//
//	<!-- example: NAME -->
//
// followed by a fenced code block, or by a Markdown table. Markdown renderers
// do not show the comment. Names prefixed "e2e:" are run by a script under
// ci/ (ci/lib/doc-example.sh reads them the same way); every other name is
// checked by a Go test, and TestDocExamplesAreOwned keeps the two lists and
// the docs in step.
package doctest

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// markerRe matches an example marker line, whatever its indentation; group 1
// is the name.
var markerRe = regexp.MustCompile(`^\s*<!-- example: (\S+) -->\s*$`)

// Block returns the example marked NAME in the file at path, a slash-separated
// path from the repository root (for example "docs/fips.md"). For a fenced
// block it is the lines between the fences; for a table, its lines. Either
// way the indentation of the block's first line is removed from every line,
// "\r\n" becomes "\n" (a Windows checkout converts line endings), and there is
// no trailing newline. The test fails if the file cannot be read, or the
// marker is missing, repeated, or not followed by a block or table.
func Block(t testing.TB, path, name string) string {
	t.Helper()
	root, err := RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("doctest: %v", err)
	}
	block, err := Extract(string(b), name)
	if err != nil {
		t.Fatalf("doctest: %s: %v", path, err)
	}
	return block
}

// Extract is Block's parser, on the text of a file.
func Extract(text, name string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	at := -1
	for i, l := range lines {
		if m := markerRe.FindStringSubmatch(l); m != nil && m[1] == name {
			if at >= 0 {
				return "", fmt.Errorf("example %q is marked twice, on lines %d and %d", name, at+1, i+1)
			}
			at = i
		}
	}
	if at < 0 {
		return "", fmt.Errorf("no <!-- example: %s --> marker", name)
	}
	if at+1 >= len(lines) {
		return "", fmt.Errorf("example %q: the marker is the last line", name)
	}
	first := lines[at+1]
	body := strings.TrimLeft(first, " \t")
	indent := first[:len(first)-len(body)]
	var out []string
	switch {
	case strings.HasPrefix(body, "```") || strings.HasPrefix(body, "~~~"):
		fence := body[:3]
		closed := false
		for _, l := range lines[at+2:] {
			if strings.HasPrefix(strings.TrimLeft(l, " \t"), fence) && strings.Trim(strings.TrimSpace(l), fence[:1]) == "" {
				closed = true
				break
			}
			out = append(out, strings.TrimPrefix(l, indent))
		}
		if !closed {
			return "", fmt.Errorf("example %q: the fenced block on line %d is not closed", name, at+2)
		}
	case strings.HasPrefix(body, "|"):
		for _, l := range lines[at+1:] {
			if !strings.HasPrefix(strings.TrimLeft(l, " \t"), "|") {
				break
			}
			out = append(out, strings.TrimPrefix(l, indent))
		}
	default:
		return "", fmt.Errorf("example %q: line %d is neither a code fence nor a table row", name, at+2)
	}
	return strings.Join(out, "\n"), nil
}

// Markers lists the example names marked in a file's text, in order.
func Markers(text string) []string {
	var names []string
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if m := markerRe.FindStringSubmatch(l); m != nil {
			names = append(names, m[1])
		}
	}
	return names
}

// TableRows splits a Markdown table, as Block returns it, into its cells:
// the header row first, the separator row dropped, each cell trimmed.
func TableRows(table string) [][]string {
	var rows [][]string
	for _, l := range strings.Split(table, "\n") {
		l = strings.TrimSpace(l)
		l = strings.TrimPrefix(strings.TrimSuffix(l, "|"), "|")
		cells := strings.Split(l, "|")
		sep := true
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
			if strings.Trim(cells[i], ":-") != "" {
				sep = false
			}
		}
		if !sep {
			rows = append(rows, cells)
		}
	}
	return rows
}

// RepoRoot walks up from the working directory to the directory holding
// go.mod. go test runs each package's tests in its own directory.
func RepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("doctest: no go.mod above the working directory")
		}
		dir = parent
	}
}
