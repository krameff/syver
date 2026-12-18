package syver

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fatih/color"
	"github.com/krameff/syver/outputs"
	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/system"
	"github.com/krameff/syver/util"
	"github.com/patrickmn/go-cache"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func Serve(ctx context.Context, c *util.Config) error {
	err := setLogLevel(c)
	if err != nil {
		return err
	}
	// Before newHealthHandler, which runs discovery and can execute commands:
	// a mistyped key path should cost nothing but the error.
	tlsConfig, err := serveTLSConfig(c)
	if err != nil {
		return err
	}
	endpoint := c.Endpoint
	health, err := newHealthHandler(ctx, c)
	if err != nil {
		return err
	}
	// A dedicated mux rather than DefaultServeMux: the global one is process-wide
	// shared state, so registering into it makes a second Serve call in the same
	// process panic on the duplicate pattern, and lets anything else linked in
	// register routes on our listener.
	mux := http.NewServeMux()
	mux.Handle(endpoint, health)
	// Serve the outputs package's private registry, not the default global one.
	// The goss_tests_* metrics are registered into the private registry via
	// promauto.With(registry), so promhttp.Handler() (default registry) exposed
	// none of them and /metrics always returned zero matches. Initialised eagerly
	// with the process-level format options so label cardinality is deterministic
	// rather than set by whichever request happens to arrive first.
	mux.Handle("/metrics", promhttp.HandlerFor(
		outputs.MetricsRegistry(util.OutputConfig{FormatOptions: c.FormatOptions}),
		promhttp.HandlerOpts{},
	))

	// http.ListenAndServe uses a zero-value Server, which has no deadlines at
	// all. On an endpoint that is unauthenticated by design, that lets a client
	// open a connection and dribble its request headers forever, pinning a
	// goroutine and a descriptor per connection (Slowloris).
	//
	// WriteTimeout is deliberately left unset. How long a response takes is
	// decided by the spec under test, and a `command` resource can legitimately
	// run for minutes; a write deadline would cut the body mid-flight and turn a
	// slow pass into a truncated failure that looks like the server broke. The
	// read-side and idle deadlines cost nothing here, because requests to this
	// endpoint carry no body.
	srv := &http.Server{
		Addr:              c.ListenAddress,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
		TLSConfig:         tlsConfig,
		// Built here, after setLogLevel, because it captures the standard
		// logger's output, which is the level filter only from then on.
		ErrorLog: newServeErrorLog(),
	}

	// ListenAndServe blocks and never looks at a context, so without this the
	// process ignores SIGINT/SIGTERM entirely (main's handler suppresses the
	// default disposition) and has to be SIGKILLed. Worse than a hang: baseCtx
	// is that same context, so every check after the signal fails with
	// "context canceled" and the endpoint serves 503 to every probe while
	// refusing to exit -- a container burning its whole termination grace
	// period while reporting itself unhealthy.
	shutdownErr := make(chan error, 1)
	go func() {
		<-ctx.Done()
		log.Printf("[INFO] Shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		shutdownErr <- srv.Shutdown(shutdownCtx)
	}()

	// The certificate is already in TLSConfig, so ListenAndServeTLS takes no
	// file names. With NextProtos unset it also offers HTTP/2.
	if tlsConfig != nil {
		log.Printf("[INFO] Starting to listen on: %s (https)", c.ListenAddress)
		err = srv.ListenAndServeTLS("", "")
	} else {
		log.Printf("[INFO] Starting to listen on: %s", c.ListenAddress)
		err = srv.ListenAndServe()
	}
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-shutdownErr
}

// serveTLSConfig returns serve's TLS config, or nil when neither file is set.
// The pair is loaded here, before discovery and before the listener binds, so a
// missing, unreadable or mismatched pair fails at startup.
//
// Only MinVersion is set. Cipher suites, key exchange groups, session tickets
// and HTTP/2 stay at the Go defaults, which move forward with the toolchain;
// MinVersion is spelled out so the floor is visible here.
func serveTLSConfig(c *util.Config) (*tls.Config, error) {
	certSet, keySet := c.ServeCertFile != "", c.ServeKeyFile != ""
	switch {
	case !certSet && !keySet:
		return nil, nil
	case !keySet:
		return nil, errors.New("serving https needs both --tls-cert and --tls-key (or SYVER_TLS_CERT and SYVER_TLS_KEY); only --tls-cert is set")
	case !certSet:
		return nil, errors.New("serving https needs both --tls-cert and --tls-key (or SYVER_TLS_CERT and SYVER_TLS_KEY); only --tls-key is set")
	}
	// The wrapped error says which of missing file, permission denied,
	// unparseable PEM or key mismatch it was; the paths say which files, and
	// are not secret. It does not say "encrypted" for an encrypted key (it
	// reports an ASN.1 or length error instead), so that case is named here.
	cert, err := tls.LoadX509KeyPair(c.ServeCertFile, c.ServeKeyFile)
	if err != nil {
		if keyFileIsEncrypted(c.ServeKeyFile) {
			return nil, fmt.Errorf("loading tls key pair (--tls-cert %q, --tls-key %q): the private key is encrypted; serve needs an unencrypted PEM key", c.ServeCertFile, c.ServeKeyFile)
		}
		return nil, fmt.Errorf("loading tls key pair (--tls-cert %q, --tls-key %q): %w", c.ServeCertFile, c.ServeKeyFile, err)
	}
	leaf := cert.Leaf
	if leaf == nil {
		if leaf, err = x509.ParseCertificate(cert.Certificate[0]); err != nil {
			return nil, fmt.Errorf("parsing tls certificate (--tls-cert %q): %w", c.ServeCertFile, err)
		}
	}
	logServeCertificate(leaf, time.Now())
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}, nil
}

// keyFileIsEncrypted reports whether the key file holds a PEM block that is
// encrypted: PKCS#8 "ENCRYPTED PRIVATE KEY", or a legacy block with a
// "Proc-Type: 4,ENCRYPTED" header. Only block types and headers are read, and
// nothing from the file reaches a message. An unreadable file reports false,
// leaving the load error to explain it.
func keyFileIsEncrypted(path string) bool {
	rest, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return false
		}
		if block.Type == "ENCRYPTED PRIVATE KEY" || strings.Contains(block.Headers["Proc-Type"], "ENCRYPTED") {
			return true
		}
	}
}

// logServeCertificate says at startup which certificate serve presents and
// until when. An expired or not-yet-valid certificate makes every client fail
// its handshake, and those failures log only at DEBUG, so it is a WARN here;
// serve still starts, as replacing the files and restarting is the fix.
func logServeCertificate(leaf *x509.Certificate, now time.Time) {
	ips := make([]string, 0, len(leaf.IPAddresses))
	for _, ip := range leaf.IPAddresses {
		ips = append(ips, ip.String())
	}
	// %q, not %v, for the DNS names: the x509 parser accepts a newline in a
	// DNS SAN, so a crafted certificate could otherwise forge a log line.
	log.Printf("[INFO] Serving https with certificate subject %q, DNS names %q, IP addresses %v, valid until %s",
		leaf.Subject.String(), leaf.DNSNames, ips, leaf.NotAfter.UTC().Format(time.RFC3339))
	switch {
	case now.Before(leaf.NotBefore):
		log.Printf("[WARN] The tls certificate is not valid until %s; clients will reject it",
			leaf.NotBefore.UTC().Format(time.RFC3339))
	case now.After(leaf.NotAfter):
		log.Printf("[WARN] The tls certificate expired at %s; clients will reject it",
			leaf.NotAfter.UTC().Format(time.RFC3339))
	}
}

// serveErrorLogWriter gives http.Server's own messages a level. With a nil
// ErrorLog they went to the standard logger unprefixed, and an unprefixed line
// passes the level filter at every -L. Over HTTPS that matters: every TCP-only
// load balancer probe, port scan and plain-HTTP client produces a TLS
// handshake error, so those would print continuously at any level.
//
//   - a handler panic, with its stack, is [ERROR], so it survives -L ERROR.
//     HTTP/1 logs it as "http: panic serving" and HTTP/2 as "http2: panic
//     serving", so the match is on "panic serving";
//   - a TLS handshake error is [DEBUG]: one per such connection, and nothing
//     server-side can stop the client causing it;
//   - anything else is [WARN].
//
// http.Server writes each message, stack included, in one call, so the prefix
// lands once at its start, which is where the level filter looks.
type serveErrorLogWriter struct {
	out io.Writer
}

func (w serveErrorLogWriter) Write(p []byte) (int, error) {
	level := "[WARN] "
	switch {
	case bytes.Contains(p, []byte("panic serving")):
		level = "[ERROR] "
	case bytes.Contains(p, []byte("TLS handshake error")):
		level = "[DEBUG] "
	}
	line := make([]byte, 0, len(level)+len(p))
	line = append(line, level...)
	line = append(line, p...)
	if _, err := w.out.Write(line); err != nil {
		return 0, err
	}
	return len(p), nil
}

// newServeErrorLog builds serve's http.Server ErrorLog. It captures the
// standard logger's output as it is now, so call it after setLogLevel, which
// installs the level filter there; built before, it would bypass the filter.
func newServeErrorLog() *log.Logger {
	return log.New(serveErrorLogWriter{out: log.Writer()}, "", 0)
}

// color.NoColor is a package global in fatih/color, and this used to assign it
// on every call. Serve() constructs exactly one handler so production never
// noticed, but any two callers racing here is a write-write data race on that
// global -- which is precisely what the parallel tests in this package do, and
// what `go test -race` reports against the unguarded version.
//
// The assignment is idempotent, so doing it once is equivalent. sync.Once also
// establishes happens-before for every later caller, so no output goroutine can
// be reading the flag while the first writer sets it.
var noColorOnce sync.Once

func newHealthHandler(ctx context.Context, c *util.Config) (*healthHandler, error) {
	noColorOnce.Do(func() { color.NoColor = true })
	cache := cache.New(c.Cache, 30*time.Second)

	// serve is unauthenticated, so the host and run blocks are written only
	// when the operator asks with -o include_host, and the host is discovered
	// (once, here) only then. Every format that writes the blocks is
	// discovered for, since a request can negotiate any of them.
	var host *util.HostInfo
	var run *util.RunInfo
	if util.IsValueInList(includeHostOption, outputs.NormalizeFormatOptions(c.FormatOptions)) {
		var err error
		host, run, err = hostAndRun(ctx, c, "json")
		if err != nil {
			return nil, err
		}
	}

	// Discovery runs once, here, and its results hold for the life of the
	// server; requests re-run the checks, not the discovery phase.
	discovered, err := resolveDiscovered(ctx, c, true)
	if err != nil {
		return nil, err
	}
	cfg, err := getSyverConfig(c.VarsFiles, c.VarsInline, c.Spec, discovered)
	if err != nil {
		return nil, err
	}

	checkFormatOptions(c, false)
	output, err := getOutputer(c.NoColor, c.OutputFormat)
	if err != nil {
		return nil, err
	}

	health := &healthHandler{
		baseCtx:       ctx,
		c:             c,
		syverConfig:   *cfg,
		outputer:      output,
		cache:         cache,
		syverMu:       &sync.Mutex{},
		maxConcurrent: c.MaxConcurrent,
		writeTimeout:  serveResponseWriteTimeout,
		host:          host,
		run:           run,
	}
	return health, nil
}

type res struct {
	body       bytes.Buffer
	statusCode int
}
type healthHandler struct {
	c             *util.Config
	syverConfig   SyverConfig
	outputer      outputs.Outputer
	cache         *cache.Cache
	syverMu       *sync.Mutex
	maxConcurrent int
	// writeTimeout is serveResponseWriteTimeout, read once here so request
	// goroutines never touch the package variable.
	writeTimeout time.Duration

	// host and run are set only with -o include_host; nil writes no block.
	host *util.HostInfo
	run  *util.RunInfo

	// baseCtx is the server's context, not any one request's. fillCache runs a
	// single shared sweep and hands the same result to every waiter, so scoping
	// it to r.Context() would let one client hanging up cancel the work the
	// other waiters are blocked on -- turning a disconnect into a failed probe
	// for everybody else. Cancelling the server cancels the sweep; cancelling a
	// request does not.
	baseCtx context.Context
}

func (h healthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	outputFormat, outputer, matchedPrefix, err := h.negotiateResponseContentType(r)
	if err != nil {
		log.Printf("[DEBUG] Using process-level output-format: %s", err)
		outputFormat = h.c.OutputFormat
		outputer = h.outputer
		// matchedPrefix is preserved from negotiateResponseContentType's
		// error return (see comment there) -- it already reflects the
		// client's attempted prefix family, or syver- if none.
	}
	negotiatedContentType := h.responseContentType(outputFormat, matchedPrefix)

	log.Printf("[TRACE] %v: requesting health probe", r.RemoteAddr)
	resp := h.processAndEnsureCached(negotiatedContentType, outputer)
	// Bound the WRITE of the response, set only now that the checks are done
	// so the checks themselves are never time-limited. Over HTTP/2 a client
	// can advertise a zero flow-control window: the body write then blocks
	// forever, holding this handler goroutine, and neither the idle timer
	// (which only runs with no open streams) nor any server timeout ends it,
	// since WriteTimeout is deliberately unset (see Serve). Past the deadline
	// HTTP/2 resets the stream and HTTP/1 fails the write. The error is
	// ignored: both ResponseWriters support it, and a writer that did not
	// would just be unbounded, as before.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(h.writeTimeout))
	w.Header().Set("Content-Type", negotiatedContentType)
	// Set explicitly because the response is flushed below, before the handler
	// returns, which would otherwise switch HTTP/1 to chunked encoding.
	w.Header().Set("Content-Length", strconv.Itoa(resp.body.Len()))
	w.WriteHeader(resp.statusCode)
	// A health response fits in the server's buffer, so a write the deadline
	// cuts off fails at the flush, not in WriteTo; flushing here, rather than
	// after the handler returns, is what lets the failure be seen and logged.
	// DEBUG, not WARN: a hostile client could produce one per stalled stream.
	_, err = resp.body.WriteTo(w)
	if err == nil {
		err = http.NewResponseController(w).Flush()
	}
	if err != nil {
		log.Printf("[DEBUG] %v: writing response failed (status %d): %v", r.RemoteAddr, resp.statusCode, err)
		return
	}
	log.Printf("[DEBUG] %v: status %d", r.RemoteAddr, resp.statusCode)
}

func (h healthHandler) processAndEnsureCached(negotiatedContentType string, outputer outputs.Outputer) res {
	var tra [][]resource.TestResult
	cacheKey := "res"
	tmp, found := h.cachedResults(cacheKey)
	if found {
		log.Printf("[TRACE] Returning cached[%s].", cacheKey)
		tra = tmp.([][]resource.TestResult)
	} else {
		tra = h.fillCache(cacheKey)
	}
	trc := testResultArrayToChan(tra)
	return h.output(trc, outputer, anyFailed(tra))
}

// anyFailed reads the verdict from the results themselves.
//
// The health status must not be derived from the outputter's exit code. That
// number answers "did this format render successfully", which for most formats
// coincides with the verdict but for prometheus deliberately does not: it is an
// encoding, its outcome lives in a label value, and it correctly returns 0 even
// when every check failed. Deriving the status from it meant a client could ask
// for `Accept: application/vnd.goss-prometheus` and get 200 from a host where
// nothing passed -- the same inversion that `structured` had, one header over.
// Metrics have their own endpoint now (/metrics), so /healthz has no reason to
// inherit an encoder's return value.
func anyFailed(tra [][]resource.TestResult) bool {
	for _, group := range tra {
		for _, r := range group {
			if r.Result == resource.FAIL {
				return true
			}
		}
	}
	return false
}

// serveResponseWriteTimeout bounds how long writing one health response may
// take, not how long the checks may run. A health response is small, so a
// healthy client finishes in well under a second. A variable rather than a
// constant only so a test can shorten it; newHealthHandler reads it once.
var serveResponseWriteTimeout = 30 * time.Second

// cacheMissLogFormat is logged on every cache miss, which under a health probe
// is every cache interval. It carries a level so the log filter can hold it
// back at the default INFO: an unprefixed line passes logutils' filter at every
// level, including WARN and ERROR, so without one `serve` wrote it continuously
// and `-L` could not silence it.
const cacheMissLogFormat = "[DEBUG] Stale cache[%s], running tests"

// cacheDisabledLog replaces it when --cache is zero or less, where there is no
// cache to be stale.
const cacheDisabledLog = "[DEBUG] Cache disabled, running tests"

// fillCache runs the validation and stores the result, serializing concurrent
// misses so that a burst of probes arriving on a cold or just-expired cache
// triggers one sweep of the system rather than one per request.
//
// syverMu has been carried since upstream (as gossMu) but was allocated and
// never taken, so that amplification was live: N simultaneous requests ran N
// full validations, each shelling out to the same package managers and
// services. It is a pointer, so every value-receiver copy of healthHandler
// shares the one mutex.
func (h healthHandler) fillCache(cacheKey string) [][]resource.TestResult {
	h.syverMu.Lock()
	defer h.syverMu.Unlock()

	// Re-check under the lock. Whichever request won the race has already
	// stored its result, and the rest should return it rather than redo the
	// work they queued for.
	if tmp, found := h.cachedResults(cacheKey); found {
		log.Printf("[TRACE] Returning cached[%s], filled while waiting.", cacheKey)
		return tmp.([][]resource.TestResult)
	}

	if h.cacheEnabled() {
		log.Printf(cacheMissLogFormat, cacheKey)
	} else {
		log.Print(cacheDisabledLog)
	}
	tra := h.validate(h.baseCtx)
	if h.cacheEnabled() {
		h.cache.SetDefault(cacheKey, tra)
	}
	return tra
}

// cacheEnabled reports whether results are cached at all. go-cache reads a
// zero or negative default expiration as "never expire", so storing under
// `--cache 0s` would have served the first result for the life of the
// process. A duration of zero or less instead means every request runs the
// checks.
func (h healthHandler) cacheEnabled() bool {
	return h.c.Cache > 0
}

func (h healthHandler) cachedResults(cacheKey string) (any, bool) {
	if !h.cacheEnabled() {
		return nil, false
	}
	return h.cache.Get(cacheKey)
}

func (h healthHandler) output(trc <-chan []resource.TestResult, outputer outputs.Outputer, failed bool) res {
	var b bytes.Buffer
	outputConfig := util.OutputConfig{
		FormatOptions: h.c.FormatOptions,
		Host:          h.host,
		Run:           h.run,
	}
	// The outputter still writes the body; its return value is deliberately
	// ignored for the status. See anyFailed.
	_ = outputer.Output(&b, trc, outputConfig)
	resp := res{
		body: b,
	}
	if failed {
		resp.statusCode = http.StatusServiceUnavailable
	} else {
		resp.statusCode = http.StatusOK
	}
	return resp
}
func (h healthHandler) validate(ctx context.Context) [][]resource.TestResult {
	sys := system.New(h.c.PackageManager)
	res := make([][]resource.TestResult, 0)
	tr, err := runValidation(ctx, sys, h.syverConfig, h.c.DisabledResourceTypes, h.maxConcurrent)
	if err != nil {
		// Returning the empty set here used to answer 200 having run zero checks:
		// no results means no failures, so every verdict rule -- including the
		// results-based one -- reads it as healthy, and the error was dropped
		// without a log line, so nothing anywhere said otherwise. The triggers are
		// all static properties of the spec (unknown or ambiguous depends-on ref,
		// invalid ref syntax, duplicate resource ref, dependency cycle), so it is
		// permanent from process start, and fillCache caches the green answer.
		//
		// A synthetic failing result makes the endpoint 503 and puts the reason in
		// the body, where an operator looking at a failing probe will actually see
		// it. `validate` already exits 1 on the same error; this makes serve agree.
		log.Printf("[ERROR] Validation could not run: %s", err)
		return [][]resource.TestResult{{{
			Successful:   false,
			Result:       resource.FAIL,
			ResourceType: "Syverfile",
			ResourceId:   h.c.Spec,
			Property:     "validation",
			Err:          resource.NewValidateError(err),
		}}}
	}
	for i := range tr {
		res = append(res, i)
	}
	return res
}

func testResultArrayToChan(tra [][]resource.TestResult) <-chan []resource.TestResult {
	c := make(chan []resource.TestResult)
	go func(c chan []resource.TestResult) {
		defer close(c)

		for _, i := range tra {
			c <- i
		}
	}(c)

	return c
}

const (
	// https://en.wikipedia.org/wiki/Media_type
	mediaTypePrefixGoss  = "application/vnd.goss-"
	mediaTypePrefixSyver = "application/vnd.syver-"
)

// negotiateResponseContentType accepts both vnd.goss- and vnd.syver-
// prefixed Accept headers and remembers which one the client actually
// used, so responseContentType can echo it back rather than always
// emitting one or the other.
//
// A client that sent no vendor-specific Accept header expressed no
// preference, so there is nothing to echo. In that case we keep emitting
// the legacy goss- prefix: PLAN section 4's compatibility table marks this
// row "echo the client's" and does NOT mark it a hard break, and the most
// common real caller (a health probe that never sets Accept at all) would
// otherwise see its Content-Type change silently. Clients that do ask for
// vnd.syver- still get vnd.syver- echoed back.
func (h healthHandler) negotiateResponseContentType(r *http.Request) (string, outputs.Outputer, string, error) {
	acceptHeader := r.Header[http.CanonicalHeaderKey("Accept")]
	var outputer outputs.Outputer
	outputName := ""
	matchedPrefix := mediaTypePrefixGoss
	for _, acceptCandidate := range acceptHeader {
		acceptCandidate = strings.TrimSpace(acceptCandidate)
		switch {
		case strings.HasPrefix(acceptCandidate, mediaTypePrefixGoss):
			outputName = strings.TrimPrefix(acceptCandidate, mediaTypePrefixGoss)
			matchedPrefix = mediaTypePrefixGoss
		case strings.HasPrefix(acceptCandidate, mediaTypePrefixSyver):
			outputName = strings.TrimPrefix(acceptCandidate, mediaTypePrefixSyver)
			matchedPrefix = mediaTypePrefixSyver
		case strings.EqualFold("application/json", acceptCandidate) || strings.EqualFold("text/json", acceptCandidate):
			outputName = "json"
			matchedPrefix = mediaTypePrefixGoss
		default:
			outputName = ""
			matchedPrefix = mediaTypePrefixGoss
		}
		var err error
		candidate, err := outputs.GetOutputer(outputName)
		if err != nil {
			// Do not clobber an outputer an earlier candidate already
			// resolved -- a later invalid Accept value used to null it out
			// and force a fallback even though a valid format was found.
			continue
		}
		outputer = candidate
		break
	}
	if outputer == nil {
		// matchedPrefix still reflects whichever prefix family the client
		// attempted (or the syver- default if none was recognizable at
		// all), so a caller falling back to the process-level format can
		// still echo the client's attempted family rather than always
		// defaulting to syver-.
		return "", nil, matchedPrefix, fmt.Errorf("accept header on request missing or invalid")
	}

	return outputName, outputer, matchedPrefix, nil
}

func (h healthHandler) responseContentType(outputName, matchedPrefix string) string {
	if outputName == "json" {
		return "application/json"
	}
	if outputName == "prometheus" {
		return "text/plain; version=0.0.4"
	}

	return fmt.Sprintf("%s%s", matchedPrefix, outputName)
}
