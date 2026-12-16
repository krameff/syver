package system

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/krameff/syver/util"
)

// toolDirList is the only place the package version comparer looks for the
// host tool it runs: a colon-separated list of absolute directories, searched
// in order. PATH is never consulted, so whoever sets Syver's environment
// cannot put a different rpm, dpkg, apk or vercmp in front of the real one.
// Every image the comparer is tested in has its tool in one of these.
//
// A var, not a const, so tests can point it at a directory of shims. Only
// tests in this package write it, and only from tests that are not parallel.
// A System looks its tools up once (see toolScheme), so a test that changes
// this needs a fresh System or comparer.
var toolDirList = "/usr/bin:/bin:/usr/sbin:/sbin"

// comparerEnv is the whole environment a comparer tool runs with. LC_ALL=C
// keeps its output in one language; PATH is fixed for anything the tool
// itself runs. There is no HOME, so rpm reads no user macro files.
var comparerEnv = []string{"LC_ALL=C", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"}

// comparerMaxOutput is how much of a comparer tool's stdout and stderr, each,
// Syver reads. A comparison prints a few bytes; anything past this is an
// error, not an answer.
const comparerMaxOutput = 4 << 10

// errToolRefused is wrapped when a tool exists but is not one Syver will run.
var errToolRefused = errors.New("refused")

// toolDirs splits toolDirList. It splits on ':' on every OS: the list names
// POSIX directories, and a Windows host has none of them.
func toolDirs() []string {
	return strings.Split(toolDirList, ":")
}

// resolveTool returns the path of the first file called name in dirs that
// exists. That file, after symlinks are resolved, must be a regular file, and
// on POSIX hosts executable and writable by its owner only: a tool that
// anyone else can replace is an error naming it, never skipped in favour of
// the next directory. A relative entry in dirs is ignored. A name that is
// nowhere is a *toolNotFoundError, which wraps exec.ErrNotFound.
//
// The path returned is the one in dirs, not the symlink's target, so the tool
// runs with the argv[0] it expects (some tools are links to a multi-call
// binary that dispatches on its name).
func resolveTool(dirs []string, name string) (string, error) {
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		candidate := filepath.Join(dir, name)
		real, err := filepath.EvalSymlinks(candidate)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("%s: %w", candidate, err)
		}
		fi, err := os.Lstat(real)
		if err != nil {
			return "", fmt.Errorf("%s: %w", candidate, err)
		}
		if err := checkToolMode(fi.Mode()); err != nil {
			return "", fmt.Errorf("%s (%s): %w", candidate, real, err)
		}
		return candidate, nil
	}
	return "", &toolNotFoundError{name: name, dirs: strings.Join(dirs, ":")}
}

// toolNotFoundError is a tool in none of the directories searched. It wraps
// exec.ErrNotFound without repeating its text, which speaks of $PATH.
type toolNotFoundError struct {
	name, dirs string
}

func (e *toolNotFoundError) Error() string { return e.name + " not found in " + e.dirs }

func (e *toolNotFoundError) Unwrap() error { return exec.ErrNotFound }

// checkToolMode accepts a regular file that, on POSIX, someone may execute
// and only its owner may write. Windows has no such mode bits (Go reports
// 0666 for any writable file there), so only the file type is checked.
func checkToolMode(m fs.FileMode) error {
	if !m.IsRegular() {
		return fmt.Errorf("%w: not a regular file (%s)", errToolRefused, m.Type())
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	if m.Perm()&0o022 != 0 {
		return fmt.Errorf("%w: group or world writable (%s)", errToolRefused, m.Perm())
	}
	if m.Perm()&0o111 == 0 {
		return fmt.Errorf("%w: not executable (%s)", errToolRefused, m.Perm())
	}
	return nil
}

// runComparerTool runs a comparer tool, found by resolveTool, with
// comparerEnv and comparerMaxOutput, under runHelperCommand's deadline and
// WaitDelay. Like runHelperCommand, the error it returns is the context's
// only; the command's own failure, including output over the cap, is in
// cmd.Err.
func runComparerTool(ctx context.Context, tool string, arg ...string) (*util.Command, error) {
	return runHelperCommandWith(ctx, func(c *util.Command) {
		c.Cmd.Env = comparerEnv
		c.MaxOutput = comparerMaxOutput
	}, tool, arg...)
}

// runComparerChecked is runComparerTool with every failure an error, as
// runInventoryCommand does for the inventory: a cancelled or expired
// context, a tool that did not start, output over the cap, and a non-zero
// exit, the last with its stderr.
func runComparerChecked(ctx context.Context, tool string, arg ...string) (*util.Command, error) {
	cmd, ctxErr := runComparerTool(ctx, tool, arg...)
	if ctxErr != nil {
		return cmd, fmt.Errorf("%s: %w", tool, ctxErr)
	}
	if cmd.Err != nil {
		var exitErr *exec.ExitError
		if errors.As(cmd.Err, &exitErr) {
			if msg := strings.TrimSpace(cmd.Stderr.String()); msg != "" {
				return cmd, fmt.Errorf("%s exited %d: %s", tool, cmd.Status, msg)
			}
			return cmd, fmt.Errorf("%s exited %d", tool, cmd.Status)
		}
		if errors.Is(cmd.Err, util.ErrOutputLimit) {
			return cmd, cmd.Err // already names the tool
		}
		return cmd, fmt.Errorf("%s: %w", tool, cmd.Err)
	}
	return cmd, nil
}
