// Package vercmporacle is a system.PackageVersionScheme for tests that orders
// versions from the oracle tables in system/testdata/vercmp, which hold the
// package managers' own answers captured in containers (capture.sh there).
// Tests that must run on every OS, Windows included, use it in place of the
// host's tool; the real tools check the same tables in
// TestVersionComparerVectors. Nothing outside tests imports it.
package vercmporacle

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/krameff/syver/system"
)

// Scheme orders versions for one manager from its oracle table, and validates
// operands with the real grammar.
type Scheme struct {
	manager string
	rows    map[[2]string]string
}

// Load reads system/testdata/vercmp/<manager>.tsv from the repository.
func Load(manager string) (*Scheme, error) {
	root, err := repoRoot()
	if err != nil {
		return nil, err
	}
	rows, err := ReadTable(filepath.Join(root, "system", "testdata", "vercmp", manager+".tsv"))
	if err != nil {
		return nil, err
	}
	return &Scheme{manager: manager, rows: rows}, nil
}

// ReadTable reads an ordering table: a, b and result per line, tab-separated,
// "#" lines ignored. result is "-1", "0", "1" or "error".
func ReadTable(path string) (map[[2]string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows := map[[2]string]string{}
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		// A Windows checkout may turn the line endings into CRLF.
		line := strings.TrimSuffix(sc.Text(), "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cells := strings.Split(line, "\t")
		if len(cells) != 3 {
			return nil, fmt.Errorf("%s:%d: want a, b and result, got %q", path, n, line)
		}
		switch cells[2] {
		case "-1", "0", "1", "error":
		default:
			return nil, fmt.Errorf("%s:%d: result %q is not -1, 0, 1 or error", path, n, cells[2])
		}
		rows[[2]string{cells[0], cells[1]}] = cells[2]
	}
	return rows, sc.Err()
}

// Answer looks a pair up in either order: the result, and whether the table
// has it. A reversed row's numeric result is negated.
func (s *Scheme) Answer(a, b string) (string, bool) {
	if r, ok := s.rows[[2]string{a, b}]; ok {
		return r, true
	}
	if r, ok := s.rows[[2]string{b, a}]; ok {
		switch r {
		case "-1":
			return "1", true
		case "1":
			return "-1", true
		}
		return r, true
	}
	return "", false
}

func (s *Scheme) Manager() string { return s.manager }

func (s *Scheme) ValidateOperand(v string) error { return system.ValidateVersionOperand(s.manager, v) }

// Compare answers from the table. Byte-equal versions are equal without a
// row, as with the real tool. A pair the table does not hold is an error, so
// a test can never pass on an ordering nobody measured.
func (s *Scheme) Compare(_ context.Context, a, b string) (int, error) {
	if a == b {
		return 0, nil
	}
	r, ok := s.Answer(a, b)
	if !ok {
		return 0, fmt.Errorf("no oracle answer for %s %q vs %q: add the pair to system/testdata/vercmp/pairs.tsv and run capture.sh", s.manager, a, b)
	}
	switch r {
	case "-1":
		return -1, nil
	case "0":
		return 0, nil
	case "1":
		return 1, nil
	}
	return 0, fmt.Errorf("%s refuses %q vs %q", s.manager, a, b)
}

// repoRoot walks up from the working directory to the directory holding
// go.mod. go test runs each package's tests in its own directory.
func repoRoot() (string, error) {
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
			return "", fmt.Errorf("vercmporacle: no go.mod above the working directory")
		}
		dir = parent
	}
}
