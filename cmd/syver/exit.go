package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/urfave/cli/v3"
)

// Every Action returns an error carrying its exit code, and main is the only
// place that exits. That keeps every exit path reachable from a test through
// newApp().Run, which an os.Exit in an Action would end along with the whole
// test binary.

// exitKind says what main still owes the user for an exitError.
type exitKind int

const (
	// kindRuntime: main logs the error with the standard logger, exactly as
	// log.Fatal used to, and exits 1.
	kindRuntime exitKind = iota
	// kindSilent: the Action already wrote what it needed; main prints
	// nothing.
	kindSilent
	// kindUsage: the usage handler already printed the error and the --help
	// pointer; main prints nothing.
	kindUsage
)

// exitError is the error type every Syver Action returns. It is a
// cli.ExitCoder, so urfave hands it to the root ExitErrHandler, which does
// nothing, and Run returns it to main.
type exitError struct {
	code int
	kind exitKind
	err  error
}

func (e *exitError) Error() string {
	if e.err != nil {
		return e.err.Error()
	}
	return fmt.Sprintf("exit status %d", e.code)
}

func (e *exitError) Unwrap() error { return e.err }

// ExitCode makes exitError a cli.ExitCoder.
func (e *exitError) ExitCode() int { return e.code }

// runtimeFailure is an error from serve, render, add, autoadd or validate's
// own plumbing: exit 1, one log line.
func runtimeFailure(err error) error {
	return &exitError{code: 1, kind: kindRuntime, err: err}
}

// exitWith exits with code and prints nothing more.
func exitWith(code int) error {
	return &exitError{code: code, kind: kindSilent}
}

// usageFailure is a usage error the usage handler has already printed: exit 2.
func usageFailure(err error) error {
	return &exitError{code: 2, kind: kindUsage, err: err}
}

// exitCode is the process exit status for the error app.Run returned.
//
//   - nil: 0.
//   - one of ours: its code.
//   - a foreign cli.ExitCoder: its code, except 3, which is 2. urfave uses 3
//     only for "No help topic" (an unknown command or help topic), and 3
//     means a --retry-timeout that ran out.
//   - any other error: 2. Every Action is wrapped (wrapActions), so a plain
//     error reaching main can only come from the framework: a flag or
//     environment value that failed to parse or validate.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ours *exitError
	if errors.As(err, &ours) {
		return ours.code
	}
	var ec cli.ExitCoder
	if errors.As(err, &ec) {
		if ec.ExitCode() == 3 {
			return 2
		}
		return ec.ExitCode()
	}
	return 2
}

// rootUsageHint is the pointer printed for a usage error that urfave reports
// with no command attached: a bad environment value, an unknown command.
const rootUsageHint = "Run 'syver --help' for usage."

// report writes the usage-class lines main owes for err: for a plain error,
// "Incorrect Usage: <err>" and the --help pointer; for a foreign
// cli.ExitCoder, its message and the same pointer. It writes nothing for our
// own errors: a usage failure was printed by the usage handler, a silent exit
// by its Action, and a runtime failure goes through the standard logger in
// main (logRuntimeFailure), not through stderr.
func report(err error, stderr io.Writer) {
	if err == nil {
		return
	}
	var ours *exitError
	if errors.As(err, &ours) {
		return
	}
	var ec cli.ExitCoder
	if errors.As(err, &ec) {
		if msg := err.Error(); msg != "" {
			fmt.Fprintln(stderr, msg)
		}
		fmt.Fprintln(stderr, rootUsageHint)
		return
	}
	fmt.Fprintf(stderr, "Incorrect Usage: %v\n", err)
	fmt.Fprintln(stderr, rootUsageHint)
}

// logRuntimeFailure logs a runtime failure through the standard logger: the
// same bytes log.Fatal(err) printed when main used it, so every serve, render,
// add and autoadd error message is unchanged. setLogLevel points the logger at
// stderr on every run, so the logger, not report's writer, is the only way to
// keep the format (RFC3339 once setLogLevel has run, Go's default before).
func logRuntimeFailure(err error) {
	var ours *exitError
	if errors.As(err, &ours) && ours.kind == kindRuntime {
		log.Print(ours.err)
	}
}

// finish prints what main owes for err and returns the exit status.
func finish(err error, stderr io.Writer) int {
	report(err, stderr)
	logRuntimeFailure(err)
	return exitCode(err)
}

// usageError is every command's OnUsageError: one line naming the error, one
// pointing at the command's --help, no help text, exit 2.
func usageError(_ context.Context, cmd *cli.Command, err error, _ bool) error {
	w := cmd.Root().ErrWriter
	fmt.Fprintf(w, "Incorrect Usage: %v\n", err)
	fmt.Fprintf(w, "Run '%s --help' for usage.\n", cmd.FullName())
	return usageFailure(err)
}

// prepareApp makes app return every error from Run instead of exiting: a root
// ExitErrHandler that does nothing (urfave's default prints an exit-coded
// error to the package-global cli.ErrWriter and calls os.Exit itself), and
// wrapActions over the whole tree.
func prepareApp(app *cli.Command) *cli.Command {
	app.ExitErrHandler = func(context.Context, *cli.Command, error) {}
	wrapActions(app)
	return app
}

// wrapActions sets the usage handler on cmd and every command under it (urfave
// does not pass OnUsageError down to subcommands), and wraps every Action so
// that an error that is not already an exit-coded one becomes a runtime
// failure. Commands with no Action get urfave's help action at Run time and
// are left alone.
func wrapActions(cmd *cli.Command) {
	cmd.OnUsageError = usageError
	if cmd.Action != nil {
		cmd.Action = wrapAction(cmd.Action)
	}
	for _, sub := range cmd.Commands {
		wrapActions(sub)
	}
}

func wrapAction(action cli.ActionFunc) cli.ActionFunc {
	return func(ctx context.Context, c *cli.Command) error {
		err := action(ctx, c)
		if err == nil {
			return nil
		}
		var ec cli.ExitCoder
		if errors.As(err, &ec) {
			return err
		}
		return runtimeFailure(err)
	}
}

// interrupted is the cancellation cause notifyContext records, so the signal
// can be read back with context.Cause. Error() matches the text Go's own
// signal.NotifyContext uses.
type interrupted struct {
	sig os.Signal
}

func (i interrupted) Error() string { return i.sig.String() + " signal received" }

// notifyContext is signal.NotifyContext with two differences. It cancels with
// an interrupted cause naming the signal, which NotifyContext's unexported
// cause does not allow. And it stops listening as soon as the first signal
// arrives.
//
// Listening suppresses the default "signal terminates the process" behaviour.
// That is the point for the first signal: the context reaches every exec, so
// Ctrl-C stops in-flight commands and the run winds down in order. It must not
// be permanent, or any code path that does not watch ctx would become
// unkillable by anything short of SIGKILL. With the default restored after the
// first signal, a second one terminates the process, so an impatient Ctrl-C or
// a supervisor's escalation still works. One exception the process cannot
// change: a signal that was ignored when the process started (SIGINT for a
// background job of a non-interactive shell, or under nohup) stays ignored, so
// there a second SIGINT does nothing; SIGTERM is not affected.
func notifyContext(parent context.Context, sigs ...os.Signal) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, sigs...)
	var once sync.Once
	stopListening := func() { once.Do(func() { signal.Stop(ch) }) }
	go func() {
		select {
		case sig := <-ch:
			stopListening()
			cancel(interrupted{sig: sig})
		case <-ctx.Done():
			stopListening()
		}
	}()
	return ctx, func() {
		stopListening()
		cancel(nil)
	}
}

// interruptCode returns 128 + the signal number when ctx was ended by a
// signal notifyContext caught: 130 for SIGINT (Ctrl-C, and Ctrl-Break on
// Windows) and 143 for SIGTERM, on every platform.
func interruptCode(ctx context.Context) (int, bool) {
	var in interrupted
	if !errors.As(context.Cause(ctx), &in) {
		return 0, false
	}
	// Only os.Interrupt and syscall.SIGTERM are caught, and both are a
	// syscall.Signal on Unix and Windows.
	s, ok := in.sig.(syscall.Signal)
	if !ok {
		return 0, false
	}
	return 128 + int(s), true
}
