package syver

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/fatih/color"
	"github.com/onsi/gomega/format"

	"github.com/krameff/syver/internal/hostinfo"
	"github.com/krameff/syver/outputs"
	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
)

func getSyverConfig(varsFiles []string, varsInline string, specFile string, discovered map[string]bool) (cfg *SyverConfig, err error) {
	return loadSyverConfig(varsFiles, varsInline, specFile, discovered, false)
}

func getSyverConfigPeek(varsFiles []string, varsInline string, specFile string) (*SyverConfig, error) {
	return loadSyverConfig(varsFiles, varsInline, specFile, nil, true)
}

func loadSyverConfig(varsFiles []string, varsInline string, specFile string, discovered map[string]bool, peek bool) (cfg *SyverConfig, err error) {
	// quietDecode suppresses the alias-collision WARN during peek passes --
	// see the quietDecode declaration in store.go for why. Reset via defer
	// so it never leaks into a later, non-peek call.
	quietDecode = peek
	defer func() { quietDecode = false }()

	var path, source, origin string
	var syverConfig SyverConfig

	if peek {
		currentTemplateFilter, err = NewPeekTemplateFilter(varsFiles, varsInline)
	} else {
		currentTemplateFilter, err = NewTemplateFilter(varsFiles, varsInline, discovered)
	}
	if err != nil {
		return nil, err
	}

	if specFile == "-" {
		source = "STDIN"
		// os.Stdin is a non-seekable stream -- loadSyverConfig runs twice per
		// validate invocation (peek, then the real load), so a naive
		// io.ReadAll(os.Stdin) here would exhaust the stream on the first call
		// and return 0 bytes on the second. readStdinOnce buffers it once and
		// replays the same bytes to every caller.
		data, err := readStdinOnce()
		if err != nil {
			return nil, err
		}
		outStoreFormat, err = getStoreFormatFromData(data)
		if err != nil {
			return nil, err
		}

		syverConfig, origin, err = readJSONData(data, true, source, "")
		if err != nil {
			return nil, err
		}
	} else {
		source = specFile
		path = filepath.Dir(specFile)
		outStoreFormat, err = getStoreFormatFromFileName(specFile)
		if err != nil {
			return nil, err
		}

		syverConfig, origin, err = readJSONFile(specFile, "")
		if err != nil {
			return nil, err
		}
	}

	syverConfig, err = mergeJSONData(syverConfig, 0, path, origin)
	if err != nil {
		return nil, err
	}

	if len(syverConfig.Resources()) == 0 && syverConfig.Discovery.IsEmpty() {
		return nil, fmt.Errorf("found 0 tests, source: %v", source)
	}

	return &syverConfig, nil
}

// checkFormatOptions normalises c.FormatOptions in place, so the outputters
// see the trimmed names, then warns about options that will have no effect.
// An option no format knows always draws a WARN listing every valid option;
// the run continues, because refusing to start over an option that used to be
// silently accepted would break existing units and scripts. With warnIgnored
// set it also warns about options the chosen format does not honour; serve
// passes false, because a request can negotiate a different format through its
// Accept header and the option may apply to that one.
func checkFormatOptions(c *util.Config, warnIgnored bool) {
	c.FormatOptions = outputs.NormalizeFormatOptions(c.FormatOptions)
	unknown, ignored := outputs.CheckFormatOptions(c.OutputFormat, c.FormatOptions)
	for _, opt := range unknown {
		log.Printf("[WARN] unknown format option %q has no effect; valid options: %s",
			opt, strings.Join(outputs.FormatOptions(), ", "))
	}
	if warnIgnored {
		for _, opt := range ignored {
			if strings.EqualFold(opt, includeHostOption) {
				continue // its own WARN below
			}
			log.Printf("[WARN] format option %q has no effect on the %s format", opt, c.OutputFormat)
		}
		// validate writes the host block by default; include_host is serve's
		// opt-in, so here it changes nothing.
		if util.IsValueInList(includeHostOption, c.FormatOptions) {
			log.Printf("[WARN] format option %q only applies to serve; validate writes the host block by default", includeHostOption)
		}
	}
}

// The format options that govern the host and run blocks.
const (
	includeHostOption = "include_host"
	excludeHostOption = "exclude_host"
)

// discoverHost is hostinfo.Discover; a variable so a test can count calls.
var discoverHost = hostinfo.Discover

// hostAndRun builds the host and run blocks for format. The run block is
// written by every format that writes the host block; the host is discovered
// only when it will be written: never for a format without the block, nor
// with -o exclude_host. Labels and the override are validated again here for
// library callers, which bypass the flags' Validators.
func hostAndRun(ctx context.Context, c *util.Config, format string) (*util.HostInfo, *util.RunInfo, error) {
	if !outputs.WritesHostBlock(format) {
		return nil, nil, nil
	}
	labels, err := ParseLabels(c.Labels)
	if err != nil {
		return nil, nil, err
	}
	if c.HostID != "" {
		if err := ValidateHostID(c.HostID); err != nil {
			return nil, nil, err
		}
	}
	run := &util.RunInfo{SyverVersion: appVersionOf(c), Spec: specForOutput(c.Spec)}
	if util.IsValueInList(excludeHostOption, c.FormatOptions) {
		return nil, run, nil
	}
	host := discoverHost(ctx, c.HostID, labels)
	return &host, run, nil
}

// appVersionOf is the version the run block reports: what `syver --version`
// prints, else the stamped util.Version, else "(devel)".
func appVersionOf(c *util.Config) string {
	switch {
	case c.AppVersion != "":
		return c.AppVersion
	case util.Version != "":
		return util.Version
	}
	return "(devel)"
}

// specForOutput is the spec path the run block reports: absolute, without
// resolving symlinks; "-" (stdin) and "" stay as they are.
func specForOutput(spec string) string {
	if spec == "" || spec == "-" {
		return spec
	}
	abs, err := filepath.Abs(spec)
	if err != nil {
		return spec
	}
	return abs
}

func getOutputer(c *bool, format string) (outputs.Outputer, error) {
	if c != nil && *c {
		color.NoColor = true
	}
	if c != nil && !*c {
		color.NoColor = false
	}

	return outputs.GetOutputer(format)
}

// ValidateResults performs validation and provides programmatic access to validation results
// no retries or outputs are supported
func ValidateResults(ctx context.Context, c *util.Config) (results <-chan []resource.TestResult, err error) {
	syverConfig, err := loadSyverConfigWithDiscover(ctx, c)
	if err != nil {
		return nil, err
	}

	sys := system.New(c.PackageManager)

	return runValidation(ctx, sys, *syverConfig, c.DisabledResourceTypes, c.MaxConcurrent)
}

// Validate performs validation, writes formatted output to stdout by default
// and supports retries and more, this is the full featured Validate used
// by the CLI invocation and will produce output to StdOut.  Use
// ValidateResults for programmatic access
func Validate(ctx context.Context, c *util.Config) (code int, err error) {
	err = setLogLevel(c)
	if err != nil {
		return 1, err
	}
	// Before the spec loads, so the warnings come first rather than after the
	// discovery: checks loading runs.
	checkFormatOptions(c, true)
	syverConfig, err := loadSyverConfigWithDiscover(ctx, c)
	if err != nil {
		return 78, err
	}
	return ValidateConfig(ctx, c, syverConfig)
}

func ValidateConfig(ctx context.Context, c *util.Config, syverConfig *SyverConfig) (code int, err error) {
	if c.OutputFormat == "discovery" {
		return validateDiscoveryConfig(ctx, c, syverConfig)
	}

	// Needed for contains-elements
	format.UseStringerRepresentation = true
	// Once, before the retry loop: every attempt reports the same host.
	host, run, err := hostAndRun(ctx, c, c.OutputFormat)
	if err != nil {
		return 1, err
	}
	outputConfig := util.OutputConfig{
		FormatOptions: c.FormatOptions,
		Host:          host,
		Run:           run,
	}

	sys := system.New(c.PackageManager)
	outputer, err := getOutputer(c.NoColor, c.OutputFormat)
	if err != nil {
		return 1, err
	}

	var ofh io.Writer = os.Stdout
	if c.OutputWriter != nil {
		ofh = c.OutputWriter
	}
	var efh io.Writer = os.Stderr
	if c.ErrWriter != nil {
		efh = c.ErrWriter
	}

	retryTimeout := c.RetryTimeout
	retrying := retryTimeout != 0
	// The human formats print every attempt and the retry lines between them on
	// stdout, as they always have. Every other format prints one attempt's
	// result, and one line per earlier attempt on efh, so stdout stays a single
	// document.
	humanProgress := outputs.ProgressToStdout(c.OutputFormat)
	i := 1
	startTime := retryNow()
	for {
		out, err := runValidation(ctx, sys, *syverConfig, c.DisabledResourceTypes, c.MaxConcurrent)
		if err != nil {
			return 1, err
		}
		w, flush := attemptWriter(c.OutputFormat, retrying, ofh)
		var counts <-chan attemptCounts
		if retrying && !humanProgress {
			out, counts = countResults(out)
		}
		exitCode := outputer.Output(w, out, outputConfig)
		// end publishes the held-back attempt and returns code and err, unless
		// that write fails: then the run fails, as an unbuffered write failure
		// would.
		end := func(code int, err error) (int, error) {
			if ferr := flush(); ferr != nil {
				return writeFailureCode(c.OutputFormat), fmt.Errorf("writing output: %w", ferr)
			}
			return code, err
		}
		if !retrying || exitCode == 0 {
			return end(exitCode, nil)
		}
		// Interrupted while this attempt ran: its result is the one to keep, and
		// no retry line, in any format, may promise an attempt that will not
		// happen.
		if err := ctx.Err(); err != nil {
			return end(3, err)
		}
		elapsed := retryNow().Sub(startTime)
		sleep, retry := nextRetrySleepFn(elapsed, c.Sleep, retryTimeout)
		if !retry {
			return end(3, fmt.Errorf("timeout of %s reached before tests entered a passing state", retryTimeout))
		}
		if humanProgress {
			_, _ = color.New(color.FgRed).Fprintf(ofh, "%s\n\n\n", retryLine(sleep, elapsed, retryTimeout))
		} else {
			n := <-counts
			fmt.Fprintf(efh, "Attempt #%d: Count: %d, Failed: %d, Skipped: %d. %s\n",
				i, n.count, n.failed, n.skipped, retryLine(sleep, elapsed, retryTimeout))
		}
		sys = system.New(c.PackageManager)
		if err := retrySleep(ctx, sleep); err != nil {
			// The attempt just held back is the last one that completed.
			return end(3, err)
		}
		i++
		if humanProgress {
			fmt.Fprintf(ofh, "Attempt #%d:\n", i)
		}
	}
}

// attemptWriter returns where one validate attempt renders its result, and a
// flush that publishes it and reports a failed write. Without --retry-timeout,
// and for the formats that print every attempt (ProgressToStdout), that is out
// itself and the flush does nothing, so output streams exactly as before.
// Otherwise the attempt renders into a buffer, and only the attempt the loop
// ends on is flushed to out. Every format buffered here reads its whole result
// before writing, so holding the output back changes no timing.
func attemptWriter(format string, retry bool, out io.Writer) (io.Writer, func() error) {
	if !retry || outputs.ProgressToStdout(format) {
		return out, func() error { return nil }
	}
	var buf bytes.Buffer
	return &buf, func() error {
		_, err := buf.WriteTo(out)
		return err
	}
}

// writeFailureCode is the exit code for a result that could not be written:
// -1 for prometheus, which is what its own failed write returns, and 1 for
// every other format.
func writeFailureCode(format string) int {
	if format == "prometheus" {
		return -1
	}
	return 1
}

// attemptCounts is the tally of one attempt, for its line on stderr.
type attemptCounts struct {
	count, failed, skipped int
}

// countResults passes results through unchanged and, once in is drained,
// sends their tally on the returned channel. The tally is counted from the
// results, not parsed back out of the rendered document.
func countResults(in <-chan []resource.TestResult) (<-chan []resource.TestResult, <-chan attemptCounts) {
	out := make(chan []resource.TestResult)
	done := make(chan attemptCounts, 1)
	go func() {
		var n attemptCounts
		for group := range in {
			for _, r := range group {
				n.count++
				switch r.Result {
				case resource.FAIL:
					n.failed++
				case resource.SKIP:
					n.skipped++
				}
			}
			out <- group
		}
		close(out)
		done <- n
	}()
	return out, done
}

// nextRetrySleep decides, after a failed attempt, whether validate -r tries
// again and how long it sleeps first. --retry-timeout is a deadline measured
// from the start of the first attempt: while time is left, sleep --sleep or
// only what is left, whichever is shorter, so the last attempt starts at the
// deadline; once the deadline has passed, stop.
func nextRetrySleep(elapsed, sleep, timeout time.Duration) (time.Duration, bool) {
	remaining := timeout - elapsed
	if remaining <= 0 {
		return 0, false
	}
	return min(sleep, remaining), true
}

// retryLine is the line printed before a retry. A shortened sleep is
// rounded to the millisecond for display; the loop sleeps the exact value.
func retryLine(sleep, elapsed, timeout time.Duration) string {
	return fmt.Sprintf("Retrying in %s (elapsed/timeout time: %.3fs/%s)", sleep.Round(time.Millisecond), elapsed.Seconds(), timeout)
}

// The retry loop's decision, clock and sleep. Variables so a test can drive
// the loop without a wall clock.
var (
	nextRetrySleepFn = nextRetrySleep
	retryNow         = time.Now
	retrySleep       = sleepOrDone
)

// sleepOrDone sleeps for d, or returns ctx's error as soon as ctx ends.
// `validate -r 60s` used to die instantly on Ctrl-C via the default signal
// disposition, which main's handler now suppresses; without this it would sit
// out the full retry interval before noticing.
func sleepOrDone(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func validateDiscoveryConfig(ctx context.Context, c *util.Config, syverConfig *SyverConfig) (code int, err error) {
	sys := system.New(c.PackageManager)
	discovered, err := validateDiscovery(ctx, sys, *syverConfig, c.MaxConcurrent)
	if err != nil {
		return 1, err
	}
	// Interrupted: a check cut short reads as not discovered, so the registers
	// would be wrong. Print nothing.
	if err := ctx.Err(); err != nil {
		return 1, fmt.Errorf("discovery interrupted: %w", err)
	}

	var ofh io.Writer = os.Stdout
	if c.OutputWriter != nil {
		ofh = c.OutputWriter
	}

	outputConfig := util.OutputConfig{
		FormatOptions: c.FormatOptions,
	}
	discoveryOutput := outputs.Discovery{}
	return discoveryOutput.Output(ofh, discovered, outputConfig), nil
}

// ValidateMaxConcurrent rejects a --max-concurrent below 1. It is the flag's
// Validator on both validate and serve.
func ValidateMaxConcurrent(n int) error {
	if n < 1 {
		return fmt.Errorf("--max-concurrent must be at least 1, got %d", n)
	}
	return nil
}

// workerCount is how many workers a run starts: five per CPU, capped at
// maxConcurrent, and never fewer than one. Zero workers would check nothing and
// report success, so the floor holds even for a library caller that sets
// util.Config.MaxConcurrent directly and bypasses ValidateMaxConcurrent.
func workerCount(maxConcurrent int) int {
	return max(1, min(runtime.NumCPU()*5, maxConcurrent))
}

func runValidation(ctx context.Context, sys *system.System, syverConfig SyverConfig, skipList []string, maxConcurrent int) (<-chan []resource.TestResult, error) {
	resources := syverConfig.Resources()
	applyDisabledTypes(resources, skipList)

	var out <-chan []resource.TestResult
	if hasDependencies(resources) {
		var err error
		if out, err = validateWithDependencies(ctx, sys, resources, maxConcurrent); err != nil {
			return nil, err
		}
	} else {
		out = validateParallel(ctx, sys, resources, maxConcurrent)
	}
	return dropEmptyGroups(out), nil
}

// dropEmptyGroups passes every result group through except an empty one.
//
// A resource that checks nothing returns no results: one that sets no
// attribute, or whose only attributes are empty lists (isSetWarnEmpty warns and
// skips each). Its group carries no result and so no verdict, and a consumer
// that reads a group's first result, as the documentation format and the sort
// option did, panicked on it. Dropping it here, the one place validate, serve
// and ValidateResults all read from, means no consumer has to know the case
// exists. The outputs tolerate it as well, for callers that feed them directly.
func dropEmptyGroups(in <-chan []resource.TestResult) <-chan []resource.TestResult {
	out := make(chan []resource.TestResult)
	go func() {
		defer close(out)
		for group := range in {
			if len(group) > 0 {
				out <- group
			}
		}
	}()
	return out
}

func validateParallel(ctx context.Context, sys *system.System, resources []resource.Resource, maxConcurrent int) <-chan []resource.TestResult {
	out := make(chan []resource.TestResult)
	in := make(chan resource.Resource)

	go func() {
		for _, t := range resources {
			in <- t
		}
		close(in)
	}()

	var wg sync.WaitGroup
	for i := 0; i < workerCount(maxConcurrent); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range in {
				// ValidateSafe, not Validate: these are bare goroutines and a
				// panic in any resource would otherwise kill the process. See
				// resource/panic.go.
				out <- resource.ValidateSafe(ctx, f, sys)
			}
		}()
	}

	go func() {
		wg.Wait()
		close(out)
	}()

	return out
}
