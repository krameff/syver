package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/krameff/syver/internal/syver"
	"github.com/krameff/syver/outputs"
	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"

	"github.com/fatih/color"
	"github.com/urfave/cli/v3"
)

// specFilenameCandidates is the probe order used by resolveSpecPath when
// the user didn't explicitly pass --syverfile/--gossfile/-g.
var specFilenameCandidates = []string{"syver.yaml", "syver.yml", "goss.yaml", "goss.yml"}

// resolveSpecPath returns the effective config file path for this
// invocation: whatever the user explicitly passed via --syverfile/
// --gossfile/-g, or (if unset) the first of specFilenameCandidates that
// exists in the current directory, or (if none exist) "./syver.yaml" as
// the default target for a brand-new file. Warns if more than one
// candidate exists simultaneously, since that's an ambiguous state the
// user should resolve themselves.
//
// Every one of the ~18 c.String("gossfile") read call sites in this file
// was replaced with resolveSpecPath(c), and it's also the fileName
// argument passed to AddResources/AutoAddResources (the write path,
// add.go:14-42) -- so read and write are structurally guaranteed to
// resolve to the same file, with no separate write-target decision
// needed.
func resolveSpecPath(c *cli.Command) string {
	if c.IsSet("syverfile") {
		return c.String("syverfile")
	}
	var found []string
	for _, candidate := range specFilenameCandidates {
		if _, err := os.Stat(candidate); err == nil {
			found = append(found, candidate)
		}
	}
	if len(found) == 0 {
		return "./syver.yaml"
	}
	if len(found) > 1 {
		log.Printf("[WARN] multiple config files present (%s) — using %q, remove the others to avoid ambiguity", strings.Join(found, ", "), found[0])
	}
	return found[0]
}

// converts a cli context into a goss Config
func newRuntimeConfigFromCLI(c *cli.Command) *util.Config {
	cfg := &util.Config{
		AllowInsecure:     c.Bool("insecure"),
		AnnounceToCLI:     true,
		Cache:             c.Duration("cache"),
		Debug:             c.Bool("debug"),
		LogLevel:          logLevelFromCLI(c),
		Endpoint:          c.String("endpoint"),
		FormatOptions:     c.StringSlice("format-options"),
		IgnoreList:        c.StringSlice("exclude-attr"),
		ListenAddress:     c.String("listen-addr"),
		MaxConcurrent:     c.Int("max-concurrent"),
		NoFollowRedirects: c.Bool("no-follow-redirects"),
		OutputFormat:      c.String("format"),
		PackageManager:    c.String("package"),
		Password:          c.String("password"),
		Proxy:             c.String("proxy"),
		RetryTimeout:      c.Duration("retry-timeout"),
		Server:            c.String("server"),
		Sleep:             c.Duration("sleep"),
		Spec:              resolveSpecPath(c),
		Timeout:           c.Duration("timeout"),
		Username:          c.String("username"),
		VarsFiles:         c.StringSlice("vars"),
		VarsInline:        c.String("vars-inline"),
		DiscoverSpec:      c.String("discover"),
		NoDiscover:        c.Bool("no-discover"),

		// Only validate and serve define these two; elsewhere they read as
		// unset.
		HostID: c.String("host-id"),
		Labels: c.StringSlice("label"),
		// What `syver --version` prints, for the run block.
		AppVersion: appVersion(),

		// Only `syver serve` defines these two; elsewhere they read as unset.
		ServeCertFile: c.String("tls-cert"),
		ServeKeyFile:  c.String("tls-key"),

		// Only `syver add pkg-baseline` defines these three; elsewhere they
		// read as unset.
		PkgBaselineVersions: c.String("versions"),
		PkgBaselineIgnore:   c.StringSlice("ignore"),
		PkgBaselineAllow:    c.StringSlice("allow"),
	}

	if c.Bool("no-color") {
		util.WithNoColor()(cfg)
	}

	if c.Bool("color") {
		util.WithColor()(cfg)
	}

	return cfg
}

// notEmptyTLSFlag refuses an explicitly empty --tls-cert or --tls-key. Without
// it `serve --tls-cert "" --tls-key ""` read as neither flag given and served
// plain HTTP, although the user had asked for HTTPS. urfave/cli runs a
// Validator only for a value that was actually set, and an exported-but-empty
// SYVER_TLS_* is not set (nonEmptyEnvVars), so that still means unset.
func notEmptyTLSFlag(name string) func(string) error {
	return func(v string) error {
		if v == "" {
			return fmt.Errorf("--%s was given an empty value; name a file, or leave both --tls-cert and --tls-key unset to serve plain HTTP", name)
		}
		return nil
	}
}

// hostIDFlag is --host-id, on validate and serve. SYVER_* only: there is no
// GOSS_HOST_ID, as goss has no host block. A bad value, from the flag or the
// variable, is a usage error.
func hostIDFlag() *cli.StringFlag {
	return &cli.StringFlag{
		Name:      "host-id",
		Usage:     "Host id for the host block of json, structured and junit output, instead of the discovered one: 1 to 253 characters from A-Z a-z 0-9 . _ : @ / -",
		Sources:   nonEmptyEnvVars("SYVER_HOST_ID"),
		Validator: syver.ValidateHostID,
	}
}

// labelFlag is --label, on validate and serve. SYVER_* only, as hostIDFlag.
// Values are split on commas, from the flag and from SYVER_LABELS alike, so a
// label value cannot hold one.
func labelFlag() *cli.StringSliceFlag {
	return &cli.StringSliceFlag{
		Name:      "label",
		Usage:     "Label key=value for the host block of json, structured and junit output; repeat it, or separate labels with commas",
		Sources:   nonEmptyEnvVars("SYVER_LABELS"),
		Validator: syver.ValidateLabels,
	}
}

// addSubcommandOrder preserves the exact original CLI listing order for
// `syver add` subcommands. Unrelated to fieldOrder/resourceOrder in the
// internal/syver package (those drive struct iteration and marshalling; this is
// purely a CLI presentation concern), so it gets its own list rather than
// reusing either.
var addSubcommandOrder = []string{
	"package", "file", "addr", "port", "service", "user", "group",
	"command", "dns", "process", "http", "gossfile", "kernel-param",
	"mount", "interface", "registry", "pkg-baseline",
}

// addSubcommandUsage holds the per-type `syver add <type>` help text.
// Not part of resource.Descriptor: it's presentation-only, CLI-specific,
// and every other Descriptor field is meaningful outside cmd/syver too
// (validation, discovery, dispatch) where a help string wouldn't be.
var addSubcommandUsage = map[string]string{
	"package":      "add new package",
	"file":         "add new file",
	"addr":         "add new remote address:port - ex: google.com:80",
	"port":         "add new listening [protocol]:port - ex: 80 or udp:123",
	"service":      "add new service",
	"user":         "add new user",
	"group":        "add new group",
	"command":      "add new command",
	"dns":          "add new dns",
	"process":      "add new process name",
	"http":         "add new http",
	"gossfile":     "add new syver file, it will be imported from this one",
	"kernel-param": "add new kernel param",
	"mount":        "add new mount",
	"interface":    "add new interface",
	"registry":     "add new registry key",
	"pkg-baseline": "add a baseline of every installed package (Linux)",
}

// addSubcommands builds the `syver add` subcommand tree from
// resource.Descriptors() (FEAT-007 task 8) instead of the ~180-line
// hand-written list this used to be -- one *cli.Command per addable type
// (AppendSys != nil; today that's every type except matching).
//
// G4: the gossfile subcommand is named neither its Key ("gossfile") nor
// its Name ("Gossfile") -- it's "syver", aliased to "goss". A naive
// Key/Name-driven generator would rename it and break AC-1's `add`
// goldens, so CLIName/CLIAliases drive Name/Aliases here instead,
// defaulting to Key/nil when unset (every type but gossfile).
func addSubcommands() []*cli.Command {
	var cmds []*cli.Command
	for _, key := range addSubcommandOrder {
		desc, ok := resource.DescriptorByKey(key)
		if !ok || desc.AppendSys == nil {
			continue
		}

		name := desc.CLIName
		if name == "" {
			name = desc.Key
		}
		var flags []cli.Flag
		if desc.CLIFlags != nil {
			flags = desc.CLIFlags()
		}
		resourceName := desc.Name

		cmds = append(cmds, &cli.Command{
			Name:    name,
			Aliases: desc.CLIAliases,
			Usage:   addSubcommandUsage[key],
			Flags:   flags,
			Action: func(ctx context.Context, c *cli.Command) error {
				if err := alphaGate(c); err != nil {
					return err
				}
				return syver.AddResources(resolveSpecPath(c), resourceName, c.Args().Slice(), newRuntimeConfigFromCLI(c))
			},
		})
	}
	return cmds
}

// logLevelFlag builds the log-level flag. The root declares it for every
// subcommand, and serve declares its own copy with different aliases.
func logLevelFlag(aliases ...string) *cli.StringFlag {
	return &cli.StringFlag{
		Name:    "log-level",
		Aliases: aliases,
		Value:   "INFO",
		Usage:   "Log verbosity level",
		Sources: nonEmptyEnvVars("SYVER_LOGLEVEL", "GOSS_LOGLEVEL"),
		// Checked at parse time, so a typo is a usage error before the spec
		// loads. A bad value from the environment is checked before any command
		// runs, help included.
		Validator: syver.ValidateLogLevel,
	}
}

// validateFormat is validate's --format Validator: any format
// outputs.Outputers() lists, discovery included.
func validateFormat(f string) error {
	if !outputs.IsValidFormat(f) {
		return fmt.Errorf("bad output format %q; valid options: %s", f, strings.Join(outputs.Outputers(), ", "))
	}
	return nil
}

// serveFormats are the formats serve can render: every format
// outputs.Outputers() lists that outputs.GetOutputer accepts, which leaves out
// discovery. serve's --format help and its Validator both read this list.
func serveFormats() []string {
	var names []string
	for _, n := range outputs.Outputers() {
		if _, err := outputs.GetOutputer(n); err == nil {
			names = append(names, n)
		}
	}
	return names
}

// validateServeFormat is serve's --format Validator: one of serveFormats().
func validateServeFormat(f string) error {
	if !slices.Contains(serveFormats(), f) {
		return fmt.Errorf("bad output format %q; valid options: %s", f, strings.Join(serveFormats(), ", "))
	}
	return nil
}

// logLevelFromCLI returns the log level set closest to the running command,
// on the command line or through the environment. A plain c.String would
// return serve's own unset copy of the flag, whose default would hide a level
// given before the subcommand, as in `syver -L DEBUG serve`.
func logLevelFromCLI(c *cli.Command) string {
	for _, cmd := range c.Lineage() {
		for _, f := range cmd.Flags {
			if slices.Contains(f.Names(), "log-level") && f.IsSet() {
				return fmt.Sprint(f.Get())
			}
		}
	}
	return c.Root().String("log-level")
}

// packageFlagValidator refuses --package brew on any OS but macOS, the only
// one with a Homebrew backend, as a usage error before anything runs. Any
// other value passes: an unknown one is ignored and the package manager is
// detected, as it always has been.
func packageFlagValidator(goos string) func(string) error {
	return func(v string) error {
		if v == "brew" && goos != "darwin" {
			return system.ErrBrewNotMacOS
		}
		return nil
	}
}

// newApp builds the syver CLI command tree. Split out from main() so
// tests can inspect the command tree (Name, flags, subcommand aliases)
// and run it without exiting the process: Actions return exit-coded errors
// (exit.go) and only main exits.
func newApp() *cli.Command {
	app := &cli.Command{
		EnableShellCompletion: true,
		Version:               appVersion(),
		Name:                  "syver",
		Usage:                 "Quick and Easy server validation",
		Flags: []cli.Flag{
			logLevelFlag("loglevel", "L", "l"),
			&cli.StringFlag{
				Name:    "syverfile",
				Aliases: []string{"gossfile", "g"},
				// Value intentionally omitted -- see resolveSpecPath, which
				// distinguishes "not set" from "set to a real value" via
				// c.IsSet, so the default can be resolved post-parse.
				Usage:   "Syver file to read from / write to",
				Sources: nonEmptyEnvVars("SYVER_FILE", "GOSS_FILE"),
			},
			&cli.StringSliceFlag{
				Name:    "vars",
				Usage:   "json/yaml file containing variables for template. Can be specified multiple times. Later files override overlapping keys.",
				Sources: nonEmptyEnvVars("SYVER_VARS", "GOSS_VARS"),
			},
			&cli.StringFlag{
				Name:    "vars-inline",
				Usage:   "json/yaml string containing variables for template (overwrites vars)",
				Sources: nonEmptyEnvVars("SYVER_VARS_INLINE", "GOSS_VARS_INLINE"),
				// Fail here rather than later while loading vars, so the error
				// names this flag. See syver.ValidateVarsInline for why that
				// matters when a shell has split the argument.
				Validator: syver.ValidateVarsInline,
			},
			&cli.StringFlag{
				Name:      "package",
				Usage:     fmt.Sprintf("Package type to use [%s]", strings.Join(system.PackageManagers(), ", ")),
				Validator: packageFlagValidator(runtime.GOOS),
			},
		},
		Commands: []*cli.Command{
			{
				Name:    "validate",
				Aliases: []string{"v"},
				Usage:   "Validate system",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:      "format",
						Aliases:   []string{"f"},
						Value:     "rspecish",
						Usage:     fmt.Sprintf("Format to output in, valid options: %s", outputs.Outputers()),
						Sources:   nonEmptyEnvVars("SYVER_FMT", "GOSS_FMT"),
						Validator: validateFormat,
					},
					&cli.StringSliceFlag{
						Name:    "format-options",
						Aliases: []string{"o"},
						Usage:   fmt.Sprintf("Extra options passed to the formatter, valid options: %s", outputs.FormatOptions()),
						Sources: nonEmptyEnvVars("SYVER_FMT_OPTIONS", "GOSS_FMT_OPTIONS"),
					},
					&cli.BoolFlag{
						Name:    "color",
						Usage:   "Force color on",
						Sources: nonEmptyEnvVars("SYVER_COLOR", "GOSS_COLOR"),
					},
					&cli.BoolFlag{
						Name:    "no-color",
						Usage:   "Force color off",
						Sources: nonEmptyEnvVars("SYVER_NOCOLOR", "GOSS_NOCOLOR"),
					},
					&cli.DurationFlag{
						Name:    "sleep",
						Aliases: []string{"s"},
						Usage:   "Time to sleep between retries, only active when -r is set",
						Value:   1 * time.Second,
						Sources: nonEmptyEnvVars("SYVER_SLEEP", "GOSS_SLEEP"),
					},
					&cli.DurationFlag{
						Name:    "retry-timeout",
						Aliases: []string{"r"},
						Usage:   "Retry on failure for up to this long after the first attempt starts; the sleep before the last retry is shortened to fit",
						Value:   0,
						Sources: nonEmptyEnvVars("SYVER_RETRY_TIMEOUT", "GOSS_RETRY_TIMEOUT"),
					},
					&cli.IntFlag{
						Name:      "max-concurrent",
						Usage:     "Max number of tests to run concurrently, at least 1",
						Value:     50,
						Sources:   nonEmptyEnvVars("SYVER_MAX_CONCURRENT", "GOSS_MAX_CONCURRENT"),
						Validator: syver.ValidateMaxConcurrent,
					},
					&cli.StringFlag{
						Name:    "discover",
						Usage:   "Syverfile with discovery: tests to run before the main -g gossfile",
						Sources: nonEmptyEnvVars("SYVER_DISCOVER", "GOSS_DISCOVER"),
					},
					hostIDFlag(),
					labelFlag(),
				},
				Action: validateAction,
			},
			{
				Name:    "serve",
				Aliases: []string{"s"},
				Usage:   "Serve a health endpoint",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:      "format",
						Aliases:   []string{"f"},
						Value:     "rspecish",
						Usage:     fmt.Sprintf("Format to output in, valid options: %s", serveFormats()),
						Sources:   nonEmptyEnvVars("SYVER_FMT", "GOSS_FMT"),
						Validator: validateServeFormat,
					},
					&cli.StringSliceFlag{
						Name:    "format-options",
						Aliases: []string{"o"},
						Usage:   fmt.Sprintf("Extra options passed to the formatter, valid options: %s", outputs.FormatOptions()),
						Sources: nonEmptyEnvVars("SYVER_FMT_OPTIONS", "GOSS_FMT_OPTIONS"),
					},
					&cli.DurationFlag{
						Name:    "cache",
						Aliases: []string{"c"},
						Usage:   "Time to cache the results",
						Value:   5 * time.Second,
						Sources: nonEmptyEnvVars("SYVER_CACHE", "GOSS_CACHE"),
					},
					// serve redeclares log-level without the root's "l"
					// alias, which belongs to listen-addr here. urfave/cli
					// does not apply an inherited flag that shares any name
					// with a local one, so without this serve accepted no
					// form of log-level at all. See logLevelFromCLI.
					logLevelFlag("loglevel", "L"),
					&cli.StringFlag{
						Name:    "listen-addr",
						Aliases: []string{"l"},
						Value:   ":8080",
						Usage:   "Address to listen on [ip]:port",
						Sources: nonEmptyEnvVars("SYVER_LISTEN", "GOSS_LISTEN"),
					},
					&cli.StringFlag{
						Name:    "endpoint",
						Aliases: []string{"e"},
						Value:   "/healthz",
						Usage:   "Endpoint to expose",
						Sources: nonEmptyEnvVars("SYVER_ENDPOINT", "GOSS_ENDPOINT"),
					},
					// SYVER_* only, deliberately: there is no GOSS_TLS_* pair,
					// because a goss name would promise compatibility with an
					// upstream design that differs from this one.
					&cli.StringFlag{
						Name:      "tls-cert",
						Usage:     "Serve over HTTPS using this PEM certificate file, which may hold the full chain (requires --tls-key)",
						Sources:   nonEmptyEnvVars("SYVER_TLS_CERT"),
						Validator: notEmptyTLSFlag("tls-cert"),
					},
					&cli.StringFlag{
						Name:      "tls-key",
						Usage:     "Unencrypted PEM private key for --tls-cert (requires --tls-cert)",
						Sources:   nonEmptyEnvVars("SYVER_TLS_KEY"),
						Validator: notEmptyTLSFlag("tls-key"),
					},
					&cli.IntFlag{
						Name:      "max-concurrent",
						Usage:     "Max number of tests to run concurrently, at least 1",
						Value:     50,
						Sources:   nonEmptyEnvVars("SYVER_MAX_CONCURRENT", "GOSS_MAX_CONCURRENT"),
						Validator: syver.ValidateMaxConcurrent,
					},
					&cli.StringFlag{
						Name:    "discover",
						Usage:   "Syverfile with discovery: tests to run before the main -g gossfile",
						Sources: nonEmptyEnvVars("SYVER_DISCOVER", "GOSS_DISCOVER"),
					},
					hostIDFlag(),
					labelFlag(),
				},
				// No interrupt check: a signal is how a supervisor stops a
				// server, and the graceful shutdown exits 0.
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := alphaGate(c); err != nil {
						return err
					}
					return syver.Serve(ctx, newRuntimeConfigFromCLI(c))
				},
			},
			{
				Name:    "render",
				Aliases: []string{"r"},
				Usage:   "render gossfile after imports",
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:    "debug",
						Aliases: []string{"d"},
						Usage:   "Print debugging info when rendering",
					},
					&cli.StringFlag{
						Name:    "discover",
						Usage:   "Syverfile with discovery: tests to run before the main -g gossfile",
						Sources: nonEmptyEnvVars("SYVER_DISCOVER", "GOSS_DISCOVER"),
					},
					&cli.BoolFlag{
						Name:  "no-discover",
						Usage: "Run no discovery: tests; every register the spec declares renders as false",
					},
				},
				Action: renderAction,
			},
			{
				Name:    "autoadd",
				Aliases: []string{"aa"},
				Usage:   "automatically add all matching resource to the test suite",
				Action: func(ctx context.Context, c *cli.Command) error {
					if err := alphaGate(c); err != nil {
						return err
					}
					return syver.AutoAddResources(resolveSpecPath(c), c.Args().Slice(), newRuntimeConfigFromCLI(c))
				},
			},
			{
				Name:    "add",
				Aliases: []string{"a"},
				Usage:   "add a resource to the test suite",
				Flags: []cli.Flag{
					&cli.StringSliceFlag{
						Name:  "exclude-attr",
						Usage: "Exclude the following attributes when adding a new resource",
					},
				},
				Commands: addSubcommands(),
			},
		},
	}
	return prepareApp(app)
}

// validateAction runs `syver validate`. The result goes to the command's
// Writer; errors go to the same stream for the human formats and nagios
// (outputs.ErrorsToStdout) and to its ErrWriter for every other format.
func validateAction(ctx context.Context, c *cli.Command) error {
	if err := alphaGate(c); err != nil {
		return err
	}
	cfg := newRuntimeConfigFromCLI(c)
	cfg.OutputWriter = c.Root().Writer
	cfg.ErrWriter = c.Root().ErrWriter
	// Before the spec loads, so --color and --no-color also govern an error
	// printed before any check runs.
	if cfg.NoColor != nil {
		color.NoColor = *cfg.NoColor
	}
	errOut := cfg.ErrWriter
	toStdout := outputs.ErrorsToStdout(cfg.OutputFormat)
	if toStdout {
		errOut = cfg.OutputWriter
	}

	code, err := syver.Validate(ctx, cfg)

	// An interrupt wins over every other outcome: the result already printed
	// stays, and the exit status says it was interrupted.
	if icode, ok := interruptCode(ctx); ok {
		writeErrorLine(errOut, toStdout, fmt.Sprintf("interrupted (%v)", context.Cause(ctx)))
		return exitWith(icode)
	}
	if err != nil {
		writeErrorLine(errOut, toStdout, err.Error())
	}
	if cfg.OutputFormat == "nagios" {
		code = nagiosExitCode(code, err)
	}
	if code != 0 {
		return exitWith(code)
	}
	return nil
}

// nagiosExitCode keeps validate's exit status inside the Nagios plugin range
// (0 OK, 1 WARNING, 2 CRITICAL, 3 UNKNOWN) and in agreement with the status
// line. A spec that cannot be read (78) and any other error that stops the run
// (1 with an error) are UNKNOWN; a --retry-timeout that runs out (3) printed
// a GOSS CRITICAL status line, so it is CRITICAL.
func nagiosExitCode(code int, err error) int {
	switch {
	case code == 78:
		return 3
	case code == 1 && err != nil:
		return 3
	case code == 3:
		return 2
	}
	return code
}

// writeErrorLine writes "Error: <msg>". On stdout it is red unless colour is
// off, as it always was; on stderr it is never coloured.
func writeErrorLine(w io.Writer, toStdout bool, msg string) {
	if toStdout {
		_, _ = color.New(color.FgRed).Fprintf(w, "Error: %s\n", msg)
		return
	}
	fmt.Fprintf(w, "Error: %s\n", msg)
}

// renderAction runs `syver render`, writing to the command's Writer.
func renderAction(ctx context.Context, c *cli.Command) error {
	if err := alphaGate(c); err != nil {
		return err
	}
	j, err := syver.RenderJSON(ctx, newRuntimeConfigFromCLI(c))
	// Interrupted: print nothing rendered, since discovery: checks cut short
	// would have rendered as not discovered.
	if icode, ok := interruptCode(ctx); ok {
		writeErrorLine(c.Root().ErrWriter, false, fmt.Sprintf("interrupted (%v)", context.Cause(ctx)))
		return exitWith(icode)
	}
	if err != nil {
		return err
	}
	fmt.Fprint(c.Root().Writer, j)
	return nil
}

func main() {
	app := newApp()

	addAlphaFlagIfNeeded(app)
	// Cancel on SIGINT/SIGTERM rather than relying on the process dying. The
	// context reaches system/command.go's exec, so Ctrl-C stops in-flight
	// commands instead of leaving them running until they finish on their own.
	// notifyContext records which signal it was, so validate and render can
	// exit 130 or 143, and restores the default disposition after the first
	// signal, so a second one terminates the process.
	ctx, stop := notifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := app.Run(ctx, os.Args)
	stop()
	os.Exit(finish(err, os.Stderr))
}

func addAlphaFlagIfNeeded(cmd *cli.Command) {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		cmd.Flags = append(cmd.Flags, &cli.StringFlag{
			Name:    "use-alpha",
			Usage:   "goss on macOS/Windows is alpha-quality. Set to 1 to use anyway.",
			Sources: nonEmptyEnvVars("SYVER_USE_ALPHA", "GOSS_USE_ALPHA"),
			Value:   "0",
		})
	}
}

// alphaGate refuses to run on macOS and Windows unless --use-alpha=1 (or
// SYVER_USE_ALPHA/GOSS_USE_ALPHA) is set. It logs why and returns an exit
// status of 1 for main to exit with.
func alphaGate(c *cli.Command) error {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		if c.String("use-alpha") != "1" {
			// Advertise the SYVER_ name: it is what the docs tell people to
			// set, and it is the one this flag reads first. GOSS_USE_ALPHA
			// keeps working -- see the Sources chain above -- it just is not
			// what a new user should be told to type.
			howto := map[string]string{
				"darwin":  "export SYVER_USE_ALPHA=1",
				"windows": "In cmd:        set SYVER_USE_ALPHA=1\nIn powershell: $env:SYVER_USE_ALPHA=1\nIn bash:       export SYVER_USE_ALPHA=1",
			}
			log.Printf(`Terminating.

To bypass this and use the binary anyway:

%s`, howto[runtime.GOOS])
			return exitWith(1)
		}
	}
	return nil
}
