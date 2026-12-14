package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fatih/color"
	"github.com/krameff/syver/outputs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

// TestMain re-executes this test binary as syver itself, so a test can check
// the exit status of the real main(). SYVER_TEST_EXEC selects the mode:
//
//	main           run main() with the arguments the parent passed; it exits.
//	signal-helper  install notifyContext, print "ready", print "cancelled"
//	               when the context ends, then wait to be killed.
func TestMain(m *testing.M) {
	switch os.Getenv("SYVER_TEST_EXEC") {
	case "main":
		main()
		os.Exit(99) // main always exits; reaching here is a failure
	case "signal-helper":
		signalHelper()
	}
	os.Exit(m.Run())
}

func signalHelper() {
	ctx, _ := notifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	fmt.Println("ready")
	<-ctx.Done()
	fmt.Println("cancelled")
	time.Sleep(time.Minute)
	os.Exit(3)
}

// helperCommand is this test binary re-executed in a SYVER_TEST_EXEC mode,
// opted in to the macOS/Windows alpha gate.
func helperCommand(t *testing.T, mode string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "SYVER_TEST_EXEC="+mode, "SYVER_USE_ALPHA=1")
	return cmd
}

// runMain runs main() in a child process and returns its output and exit
// status.
func runMain(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	return runMainStdin(t, nil, args...)
}

// runMainStdin is runMain with stdin connected to the child. A non-file
// reader reaches the child through a pipe, which is what `-g -` reads in real
// use; nil gives it no stdin, as runMain always has.
func runMainStdin(t *testing.T, stdin io.Reader, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := helperCommand(t, "main", args...)
	cmd.Stdin = stdin
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	require.NoError(t, cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		var ee *exec.ExitError
		if err != nil && !errors.As(err, &ee) {
			t.Fatalf("running %q: %v", args, err)
		}
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		t.Fatalf("%q did not exit within 60s; stdout:\n%s\nstderr:\n%s", args, o.String(), e.String())
	}
	return o.String(), e.String(), cmd.ProcessState.ExitCode()
}

// keepColor restores fatih/color's global switch, which validate's Action
// sets from --color/--no-color.
func keepColor(t *testing.T) {
	t.Helper()
	prev := color.NoColor
	t.Cleanup(func() { color.NoColor = prev })
}

// runCLI runs the real command tree as main does, minus the exit: the
// command's Writer and ErrWriter are buffers, and stderr also gets what
// report owes. Runtime-failure log lines go through the standard logger, not
// here; TestMainExitCodes and TestReportRuntimeFailureMatchesLogFatal cover
// them.
func runCLI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	return runCLIContext(t, context.Background(), args...)
}

func runCLIContext(t *testing.T, ctx context.Context, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	keepColor(t)
	app := newRunnableApp(t)
	var o, e bytes.Buffer
	app.Writer, app.ErrWriter = &o, &e
	err := app.Run(ctx, append([]string{"syver"}, args...))
	report(err, &e)
	return o.String(), e.String(), exitCode(err)
}

// interruptedContext is a context already ended by sig, as notifyContext
// leaves it.
func interruptedContext(t *testing.T, sig os.Signal) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(interrupted{sig: sig})
	return ctx
}

// specFile writes a spec into a temporary directory and returns its path.
func specFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "syver.yaml")
	require.NoError(t, os.WriteFile(p, []byte(body), 0o600))
	return p
}

// passingSpec checks that its own file exists: it passes on every platform
// and runs nothing.
func passingSpec(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "syver.yaml")
	require.NoError(t, os.WriteFile(p, []byte("file:\n  "+filepath.ToSlash(p)+":\n    exists: true\n"), 0o600))
	return p
}

// failingSpec checks for a file that does not exist.
func failingSpec(t *testing.T) string {
	t.Helper()
	missing := filepath.ToSlash(filepath.Join(t.TempDir(), "absent"))
	return specFile(t, "file:\n  "+missing+":\n    exists: true\n")
}

// --- exit mapping -------------------------------------------------------------

// TestExitCode: what main exits with for each kind of error Run can return.
//
// REVERT-PROOF: drop the 3 -> 2 rule in exitCode and the cli.Exit("x", 3) row
// reads 3.
func TestExitCode(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, 0},
		{"runtime failure", runtimeFailure(errors.New("x")), 1},
		{"exitWith(78)", exitWith(78), 78},
		{"usage failure", usageFailure(errors.New("x")), 2},
		{"urfave's No help topic", cli.Exit("x", 3), 2},
		{"foreign exit 1", cli.Exit("x", 1), 1},
		{"plain error", errors.New("x"), 2},
	} {
		assert.Equal(t, tc.want, exitCode(tc.err), tc.name)
	}
}

// TestInterruptCode: 128 + the signal number, only for a context ended by
// notifyContext's interrupted cause.
//
// REVERT-PROOF: return 1 instead of 128+n and the first two rows fail; drop
// the errors.As check (treat any cancel as an interrupt) and the third does.
func TestInterruptCode(t *testing.T) {
	code, ok := interruptCode(interruptedContext(t, syscall.SIGINT))
	assert.True(t, ok)
	assert.Equal(t, 130, code)

	code, ok = interruptCode(interruptedContext(t, syscall.SIGTERM))
	assert.True(t, ok)
	assert.Equal(t, 143, code)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, ok = interruptCode(ctx)
	assert.False(t, ok, "a plain cancel is not an interrupt")

	_, ok = interruptCode(context.Background())
	assert.False(t, ok)

	assert.Equal(t, "interrupt signal received", interrupted{sig: os.Interrupt}.Error(),
		"same text as signal.NotifyContext's cause")
}

// TestReportRuntimeFailureMatchesLogFatal: a runtime failure prints exactly
// what log.Fatal(err) printed when main used it (the render .err goldens and
// every serve/add/autoadd message depend on that), and nothing through
// report's writer.
//
// REVERT-PROOF: make logRuntimeFailure log "Error: " + err, or print through
// report, and the bytes differ.
func TestReportRuntimeFailureMatchesLogFatal(t *testing.T) {
	var buf bytes.Buffer
	prevFlags, prevPrefix, prevOut := log.Flags(), log.Prefix(), log.Writer()
	t.Cleanup(func() { log.SetFlags(prevFlags); log.SetPrefix(prevPrefix); log.SetOutput(prevOut) })
	log.SetOutput(&buf)
	log.SetFlags(0)
	log.SetPrefix("PFX ")

	inner := errors.New("file error: open x.yaml: no such file or directory")
	var reported bytes.Buffer
	code := finish(runtimeFailure(inner), &reported)
	got := buf.String()

	buf.Reset()
	// What log.Fatal(inner) wrote before exiting.
	require.NoError(t, log.Output(2, fmt.Sprint(inner)))
	assert.Equal(t, buf.String(), got)
	assert.Equal(t, "PFX file error: open x.yaml: no such file or directory\n", got)
	assert.Empty(t, reported.String(), "report must print nothing for a runtime failure")
	assert.Equal(t, 1, code)
}

// TestActionsAreWrapped: an Action that returns a plain error exits 1 (a
// runtime failure), not 2 (which a plain error reaching main means).
//
// REVERT-PROOF: skip the Action wrap in wrapActions and the code is 2.
func TestActionsAreWrapped(t *testing.T) {
	app := prepareApp(&cli.Command{
		Name: "syver",
		Commands: []*cli.Command{{
			Name:   "boom",
			Action: func(context.Context, *cli.Command) error { return errors.New("boom") },
		}},
	})
	var o, e bytes.Buffer
	app.Writer, app.ErrWriter = &o, &e
	err := app.Run(context.Background(), []string{"syver", "boom"})
	assert.Equal(t, 1, exitCode(err))
	assert.EqualError(t, err, "boom")
}

// --- through newApp().Run -----------------------------------------------------

// TestLoadFailureStreamPerFormat: a spec that cannot be read exits 78 (3 under
// nagios) with one "Error: file error" line: on stdout for the formats that
// keep errors there (outputs.ErrorsToStdout), on stderr for every other, and
// the other stream empty. Lines on stderr are never coloured; --no-color
// removes the colour from stdout too, and --color shows the check can see it.
//
// REVERT-PROOF: write the error to stdout unconditionally (errOut =
// cfg.OutputWriter) and every stderr format fails.
func TestLoadFailureStreamPerFormat(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.yaml")
	for _, format := range outputs.Outputers() {
		for _, colour := range []string{"", "--no-color", "--color"} {
			t.Run(format+colour, func(t *testing.T) {
				args := []string{"-g", missing, "validate", "-f", format}
				if colour != "" {
					args = append(args, colour)
				}
				stdout, stderr, code := runCLI(t, args...)
				want := 78
				if format == "nagios" {
					want = 3
				}
				assert.Equal(t, want, code)
				on, off := stderr, stdout
				if outputs.ErrorsToStdout(format) {
					on, off = stdout, stderr
				}
				assert.Equal(t, 1, strings.Count(on, "Error: file error"), "stdout %q stderr %q", stdout, stderr)
				assert.Empty(t, off)
				assert.NotContains(t, stderr, "\x1b[", "stderr is never coloured")
				switch {
				case colour == "--no-color":
					assert.NotContains(t, stdout, "\x1b[")
				case colour == "--color" && outputs.ErrorsToStdout(format):
					assert.Contains(t, stdout, "\x1b[31mError: file error", "--color colours an error on stdout")
				}
			})
		}
	}
}

// TestNagiosCodes: under nagios, a spec that cannot be read is UNKNOWN (3); a
// --retry-timeout that runs out is CRITICAL (2), matching its single status
// line, with the timeout error after it on stdout; an interrupt is still 130;
// any other error that stops the run is UNKNOWN (3), where json exits 1.
//
// REVERT-PROOF: drop the nagios remap in validateAction and the first two
// rows read 78 and 3; drop only its `code == 1 && err != nil` case and the
// depends-on row reads 1.
func TestNagiosCodes(t *testing.T) {
	stdout, _, code := runCLI(t, "-g", filepath.Join(t.TempDir(), "missing.yaml"), "validate", "-f", "nagios")
	assert.Equal(t, 3, code)
	assert.Contains(t, stdout, "Error: file error")

	// -r 1ms: it runs out after the first or second attempt; either way only
	// one status line may reach stdout.
	stdout, stderr, code := runCLI(t, "-g", failingSpec(t), "validate", "-f", "nagios", "--no-color", "-r", "1ms", "-s", "1ms")
	assert.Equal(t, 2, code, "stdout %q stderr %q", stdout, stderr)
	lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
	require.Len(t, lines, 2, "one status line and the timeout error:\n%s", stdout)
	assert.True(t, strings.HasPrefix(lines[0], "GOSS CRITICAL - "), lines[0])
	assert.True(t, strings.HasPrefix(lines[1], "Error: timeout of 1ms reached"), lines[1])

	_, _, code = runCLIContext(t, interruptedContext(t, os.Interrupt), "-g", failingSpec(t), "validate", "-f", "nagios")
	assert.Equal(t, 130, code)

	// Another error that stops the run, here a depends-on naming no resource:
	// 1 under any other format, UNKNOWN under nagios, with the error on the
	// format's stream.
	dep := specFile(t, "file:\n  "+filepath.ToSlash(filepath.Join(t.TempDir(), "a"))+":\n    exists: true\n    depends-on:\n      - file:nosuchref\n")
	stdout, stderr, code = runCLI(t, "-g", dep, "validate", "--no-color", "-f", "nagios")
	assert.Equal(t, 3, code, "stdout %q stderr %q", stdout, stderr)
	assert.Contains(t, stdout, `Error: depends-on reference "file:nosuchref" not found`)
	stdout, stderr, code = runCLI(t, "-g", dep, "validate", "--no-color", "-f", "json")
	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, `Error: depends-on reference "file:nosuchref" not found`)
}

// TestUsageErrors: every usage error exits 2 with the error once on stderr, a
// pointer to the right --help, nothing on stdout, and no help text.
//
// REVERT-PROOF: remove the walk (help returns to stdout and the code is 1);
// remove the 3 -> 2 rule (the unknown-command rows read 3); remove the
// --format or --log-level Validator (its row exits 1, after loading); make the
// log-level comparison case-sensitive (the "-L debug" row exits 2).
func TestUsageErrors(t *testing.T) {
	spec := passingSpec(t)
	const root = "Run 'syver --help' for usage."
	for _, tc := range []struct {
		name  string
		env   string
		args  []string
		error string
		hint  string
	}{
		{"root unknown flag", "", []string{"--bogus"}, "Incorrect Usage: flag provided but not defined: -bogus", root},
		{"validate unknown flag", "", []string{"-g", spec, "validate", "--bogus"}, "Incorrect Usage: flag provided but not defined: -bogus", "Run 'syver validate --help' for usage."},
		{"max-concurrent 0", "", []string{"-g", spec, "validate", "--max-concurrent", "0"}, "Incorrect Usage: invalid value \"0\" for flag -max-concurrent", "Run 'syver validate --help' for usage."},
		{"vars-inline bad", "", []string{"-g", spec, "validate", "--vars-inline", "{bad"}, "Incorrect Usage: invalid value \"{bad\" for flag -vars-inline", "Run 'syver validate --help' for usage."},
		{"env max-concurrent 0", "SYVER_MAX_CONCURRENT", []string{"-g", spec, "validate"}, "Incorrect Usage: could not parse \"0\" as int value from environment variable \"SYVER_MAX_CONCURRENT\"", root},
		{"unknown command", "", []string{"nosuchcmd"}, "No help topic for 'nosuchcmd'", root},
		{"unknown add type", "", []string{"add", "nosuchtype"}, "No help topic for 'nosuchtype'", root},
		{"bad log level", "", []string{"-L", "bogus", "-g", spec, "validate"}, "Incorrect Usage: invalid value \"bogus\" for flag -L: unsupported log level", root},
		{"validate bad format", "", []string{"-g", spec, "validate", "-f", "bogus"}, "Incorrect Usage: invalid value \"bogus\" for flag -f: bad output format", "Run 'syver validate --help' for usage."},
		{"serve bad format", "", []string{"-g", spec, "serve", "-f", "bogus"}, "Incorrect Usage: invalid value \"bogus\" for flag -f: bad output format", "Run 'syver serve --help' for usage."},
		{"serve refuses discovery", "", []string{"-g", spec, "serve", "-f", "discovery"}, "Incorrect Usage: invalid value \"discovery\" for flag -f: bad output format", "Run 'syver serve --help' for usage."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv(tc.env, "0")
			}
			stdout, stderr, code := runCLI(t, tc.args...)
			assert.Equal(t, 2, code, "stderr %q", stderr)
			assert.Empty(t, stdout)
			first, _, _ := strings.Cut(tc.error, ":")
			assert.Equal(t, 1, strings.Count(stderr, first), "the error exactly once:\n%s", stderr)
			assert.Contains(t, stderr, tc.error)
			assert.Contains(t, stderr, "\n"+tc.hint+"\n")
			assert.NotContains(t, stdout+stderr, "NAME:", "no help text")
		})
	}

	for _, level := range []string{"debug", "Debug", "DEBUG"} {
		t.Run("-L "+level+" is accepted", func(t *testing.T) {
			_, stderr, code := runCLI(t, "-L", level, "-g", spec, "validate")
			assert.Equal(t, 0, code, stderr)
		})
	}
}

// TestUnknownCommandHasNoSuffix: an unknown command names itself and nothing
// else. urfave's Suggest appends a bare, thresholdless guess that includes
// hidden commands ("'comp'. completion"), so it stays off.
//
// REVERT-PROOF: set Suggest: true on the root and add commands and every row
// gains a ". <name>" suffix.
func TestUnknownCommandHasNoSuffix(t *testing.T) {
	for _, args := range [][]string{{"valdate"}, {"nosuchcmd"}, {"add", "nosuchtype"}, {"comp"}} {
		_, stderr, code := runCLI(t, args...)
		assert.Equal(t, 2, code)
		first, _, _ := strings.Cut(stderr, "\n")
		assert.Equal(t, fmt.Sprintf("No help topic for '%s'", args[len(args)-1]), first)
	}
}

// TestBadLogLevelEnvBlocksHelp: a bad SYVER_LOGLEVEL is a usage error for
// every command, help included, as a bad SYVER_VARS_INLINE already was;
// --version is answered before the environment is checked.
//
// REVERT-PROOF: drop the --log-level Validator and help exits 0.
func TestBadLogLevelEnvBlocksHelp(t *testing.T) {
	t.Setenv("SYVER_LOGLEVEL", "bogus")
	stdout, stderr, code := runCLI(t, "help")
	assert.Equal(t, 2, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, `environment variable "SYVER_LOGLEVEL"`)

	_, _, code = runCLI(t, "--version")
	assert.Equal(t, 0, code)
}

// TestInterruptedValidate: an interrupted validate exits 130 (SIGINT) or 143
// (SIGTERM), keeps the result it printed, and adds one "Error: interrupted"
// line on the format's error stream.
//
// REVERT-PROOF: drop the interruptCode check in validateAction and the code
// is the result's (0 here).
func TestInterruptedValidate(t *testing.T) {
	for _, tc := range []struct {
		format string
		sig    os.Signal
		want   int
		text   string
	}{
		{"json", os.Interrupt, 130, "interrupt signal received"},
		{"rspecish", os.Interrupt, 130, "interrupt signal received"},
		{"json", syscall.SIGTERM, 143, "terminated signal received"},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.format, tc.want), func(t *testing.T) {
			stdout, stderr, code := runCLIContext(t, interruptedContext(t, tc.sig), "-g", passingSpec(t), "validate", "--no-color", "-f", tc.format)
			assert.Equal(t, tc.want, code)
			line := "Error: interrupted (" + tc.text + ")"
			on, off := stderr, stdout
			if outputs.ErrorsToStdout(tc.format) {
				on, off = stdout, stderr
			}
			assert.Equal(t, 1, strings.Count(on, line), "stdout %q stderr %q", stdout, stderr)
			assert.NotContains(t, off, "Error:")
			assert.Contains(t, stdout, "Count: 1, Failed: 0", "the result stays")
		})
	}
}

// TestInterruptedRender: an interrupted render exits 130 and prints no
// rendered spec.
//
// REVERT-PROOF: drop the interruptCode check in renderAction and the code is 0.
func TestInterruptedRender(t *testing.T) {
	stdout, stderr, code := runCLIContext(t, interruptedContext(t, os.Interrupt), "-g", passingSpec(t), "render")
	assert.Equal(t, 130, code)
	assert.Empty(t, stdout)
	assert.Equal(t, "Error: interrupted (interrupt signal received)\n", stderr)
}

// TestServeSignalExitsZero: a signal is how a supervisor stops serve, and the
// graceful shutdown exits 0, not 143.
//
// REVERT-PROOF: apply the interruptCode check to serve's Action and the code
// is 143.
func TestServeSignalExitsZero(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	time.AfterFunc(300*time.Millisecond, func() { cancel(interrupted{sig: syscall.SIGTERM}) })
	_, stderr, code := runCLIContext(t, ctx, "-g", passingSpec(t), "serve", "-l", "127.0.0.1:0")
	assert.Equal(t, 0, code, stderr)
}

// TestRenderWritesToCommandWriter: render writes to the command's Writer, so
// a caller (or a test) that sets it gets the output.
//
// REVERT-PROOF: write with fmt.Print and the Writer stays empty.
func TestRenderWritesToCommandWriter(t *testing.T) {
	stdout, stderr, code := runCLI(t, "-g", passingSpec(t), "render")
	assert.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "exists: true")
}

// TestAlphaGateReturns: the macOS/Windows alpha gate returns exit status 1
// instead of exiting, so the test binary survives it.
//
// REVERT-PROOF: os.Exit(1) in alphaGate ends the package's test run.
func TestAlphaGateReturns(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("the alpha gate exists only on darwin and windows")
	}
	keepColor(t)
	app := newRunnableApp(t)
	t.Setenv("SYVER_USE_ALPHA", "")
	t.Setenv("GOSS_USE_ALPHA", "")
	var o, e bytes.Buffer
	app.Writer, app.ErrWriter = &o, &e
	err := app.Run(context.Background(), []string{"syver", "-g", passingSpec(t), "validate"})
	assert.Equal(t, 1, exitCode(err))
	assert.Empty(t, o.String())
}

// --- subprocess: the exit status of the real main() ----------------------------

// tsLine is one log line with either timestamp the standard logger prints:
// RFC3339 once setLogLevel has run, Go's default before it.
var tsLine = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z|\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}) `)

// TestMainExitCodes: main exits with what the error says, and a runtime
// failure is one timestamped log line, as log.Fatal printed it.
//
// REVERT-PROOF: restore `if err != nil { log.Fatal(err) }` in main and the
// missing-spec row exits 1, the usage rows 1.
func TestMainExitCodes(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.yaml")
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"missing spec", []string{"-g", missing, "validate", "-f", "json"}, 78},
		{"unknown flag", []string{"--bogus"}, 2},
		{"unknown command", []string{"nosuchcmd"}, 2},
		{"passing spec", []string{"-g", passingSpec(t), "validate"}, 0},
	} {
		_, stderr, code := runMain(t, tc.args...)
		assert.Equal(t, tc.want, code, "%s: stderr %q", tc.name, stderr)
	}

	stdout, stderr, code := runMain(t, "-g", missing, "render")
	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	lines := strings.Split(strings.TrimRight(stderr, "\r\n"), "\n")
	require.Len(t, lines, 1, "one log line:\n%s", stderr)
	assert.Regexp(t, tsLine, lines[0])
	assert.Contains(t, lines[0], "missing.yaml")
	assert.NotContains(t, stderr, "Incorrect Usage")
}

// discoverySpec has a discovery: check and a main check gated on its register.
// The check itself ignores the context, so an interrupted context is seen only
// through the interrupt rule, not through a cancelled exec.
const discoveryBlockSpec = "discovery:\n  matching:\n    found:\n      register: found\n      content: x\n      matches: x\n" +
	"matching:\n  main:\n    content: a\n    matches: a\n"

// TestInterruptedDiscoveryPrintsNothing: an interrupt while discovery runs
// prints no result, under -f discovery (its registers would read false) and
// for inline or --discover discovery ahead of an ordinary validate (no
// "Count: 0" report): only the interrupt line, and 130 or 143.
//
// REVERT-PROOF: drop the ctx check in validateDiscoveryConfig (the -f
// discovery rows print {"Discovered":...}); drop it in
// loadSyverConfigWithDiscover (the inline and --discover rows print a report).
func TestInterruptedDiscoveryPrintsNothing(t *testing.T) {
	spec := specFile(t, discoveryBlockSpec)
	discoverFile := specFile(t, "discovery:\n  matching:\n    found:\n      register: found\n      content: x\n      matches: x\n")
	main := passingSpec(t)
	for _, tc := range []struct {
		name string
		sig  os.Signal
		want int
		args []string
	}{
		{"-f discovery", os.Interrupt, 130, []string{"-g", spec, "validate", "--no-color", "-f", "discovery"}},
		{"-f discovery SIGTERM", syscall.SIGTERM, 143, []string{"-g", spec, "validate", "--no-color", "-f", "discovery"}},
		{"inline json", os.Interrupt, 130, []string{"-g", spec, "validate", "--no-color", "-f", "json"}},
		{"inline rspecish", os.Interrupt, 130, []string{"-g", spec, "validate", "--no-color"}},
		{"--discover json", syscall.SIGTERM, 143, []string{"-g", main, "validate", "--no-color", "-f", "json", "--discover", discoverFile}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code := runCLIContext(t, interruptedContext(t, tc.sig), tc.args...)
			assert.Equal(t, tc.want, code)
			assert.NotContains(t, stdout+stderr, "Discovered", "no discovery document")
			assert.NotContains(t, stdout+stderr, "Count:", "no report")
			line := "Error: interrupted (" + tc.sig.String() + " signal received)\n"
			if strings.Contains(tc.name, "rspecish") {
				assert.Equal(t, line, stdout)
				assert.Empty(t, stderr)
			} else {
				assert.Empty(t, stdout)
				assert.Equal(t, line, stderr)
			}
		})
	}

	// Not interrupted, the same specs print as before.
	stdout, _, code := runCLI(t, "-g", spec, "validate", "--no-color", "-f", "discovery")
	assert.Equal(t, 0, code)
	assert.Contains(t, stdout, `"Discovered"`)
	stdout, _, code = runCLI(t, "-g", spec, "validate", "--no-color")
	assert.Equal(t, 0, code)
	assert.Contains(t, stdout, "Count: 1, Failed: 0")
}

// TestServeFormatListMatchesValidator: serve --help lists exactly the formats
// serve's --format accepts, so it no longer offers discovery, which serve
// cannot render; validate still lists and accepts it.
//
// REVERT-PROOF: build serve's --format usage from outputs.Outputers() and the
// help lists discovery.
func TestServeFormatListMatchesValidator(t *testing.T) {
	help := func(sub string) string {
		t.Helper()
		stdout, stderr, code := runCLI(t, sub, "--help")
		require.Equal(t, 0, code, stderr)
		m := regexp.MustCompile(`--format string, -f string\s+Format to output in, valid options: \[([^\]]*)\]`).FindStringSubmatch(stdout)
		require.NotNil(t, m, "no --format line in %s --help:\n%s", sub, stdout)
		return m[1]
	}
	listed := strings.Fields(help("serve"))
	assert.NotContains(t, listed, "discovery")
	for _, f := range outputs.Outputers() {
		accepted := validateServeFormat(f) == nil
		assert.Equal(t, accepted, slices.Contains(listed, f), "serve --help and serve's Validator disagree on %q", f)
	}
	assert.Contains(t, strings.Fields(help("validate")), "discovery")
	assert.NoError(t, validateFormat("discovery"))
}
