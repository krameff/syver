package outputs

import (
	"io"
	"strings"
	"time"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/common/expfmt"
)

const (
	labelType       = "type"
	labelOutcome    = "outcome"
	labelResourceId = "resource_id"
)

var (
	registry      *prometheus.Registry
	testOutcomes  *prometheus.CounterVec
	testDurations *prometheus.CounterVec
	runOutcomes   *prometheus.CounterVec
	runDuration   *prometheus.CounterVec

	// syver-namespaced mirrors of the goss_* metrics above, dual-emitted
	// alongside them for one major version per the compatibility contract
	// (plan §4/§5.6). Same labels, same values, populated at every point
	// the goss_* counters are.
	testOutcomesSyver  *prometheus.CounterVec
	testDurationsSyver *prometheus.CounterVec
	runOutcomesSyver   *prometheus.CounterVec
	runDurationSyver   *prometheus.CounterVec
)

// promNow is the clock the run duration is read from; a test replaces it.
var promNow = time.Now

// Prometheus renders metrics in prometheus.io text-format https://prometheus.io/docs/instrumenting/exposition_formats/#text-based-format
type Prometheus struct{}

// ValidOptions is a list of valid format options for prometheus
func (r Prometheus) ValidOptions() []*formatOption {
	return []*formatOption{
		{name: foVerbose},
	}
}

// Output converts the results into the prometheus text-format.
func (r Prometheus) Output(w io.Writer, results <-chan []resource.TestResult,
	outConfig util.OutputConfig) (exitCode int) {
	verbose := util.IsValueInList(foVerbose, outConfig.FormatOptions)

	if registry == nil {
		setupMetrics(verbose)
	}

	overallOutcome := resource.OutcomeUnknown
	// The first result of the whole run seeds the overall outcome. Seeding
	// at the first result of each group instead let a later passing group
	// overwrite an earlier failure.
	seeded := false
	var startTime time.Time
	for resultGroup := range results {
		for _, tr := range resultGroup {
			if startTime.IsZero() || tr.StartTime.Before(startTime) {
				startTime = tr.StartTime
			}
			resType := strings.ToLower(tr.ResourceType)
			outcome := tr.ToOutcome()
			if verbose {
				resId := tr.ResourceId
				testOutcomes.WithLabelValues(resType, outcome, resId).Inc()
				testDurations.WithLabelValues(resType, outcome, resId).Add(float64(tr.Duration.Milliseconds()))
				testOutcomesSyver.WithLabelValues(resType, outcome, resId).Inc()
				testDurationsSyver.WithLabelValues(resType, outcome, resId).Add(float64(tr.Duration.Milliseconds()))
			} else {
				testOutcomes.WithLabelValues(resType, outcome).Inc()
				testDurations.WithLabelValues(resType, outcome).Add(float64(tr.Duration.Milliseconds()))
				testOutcomesSyver.WithLabelValues(resType, outcome).Inc()
				testDurationsSyver.WithLabelValues(resType, outcome).Add(float64(tr.Duration.Milliseconds()))
			}
			if !seeded || canChangeOverallOutcome(overallOutcome, outcome) {
				overallOutcome = outcome
				seeded = true
			}
		}
	}

	// Read the clock once, so goss_ and syver_ carry the same value. With no
	// result there is no start time, and the run adds 0 rather than the time
	// since year 1.
	var runMillis float64
	if !startTime.IsZero() {
		runMillis = float64(promNow().Sub(startTime).Milliseconds())
	}
	runOutcomes.WithLabelValues(overallOutcome).Inc()
	runDuration.WithLabelValues(overallOutcome).Add(runMillis)
	runOutcomesSyver.WithLabelValues(overallOutcome).Inc()
	runDurationSyver.WithLabelValues(overallOutcome).Add(runMillis)

	metricsFamilies, err := registry.Gather()
	if err != nil {
		return -1
	}

	encoder := expfmt.NewEncoder(w, expfmt.NewFormat(expfmt.TypeTextPlain))
	for _, mf := range metricsFamilies {
		err := encoder.Encode(mf)
		if err != nil {
			return -1
		}
	}

	return 0
}

// MetricsRegistry returns the private registry that the prometheus outputter
// records into, initialising it if it does not exist yet.
//
// It exists so `serve`'s /metrics endpoint can expose the same metrics the
// prometheus output format produces. Previously serve.go handed /metrics the
// default global registry, which these metrics are never registered into (they
// go into the private registry created below), so /metrics could only ever
// return zero occurrences of goss_tests_outcomes_total.
//
// Note the label cardinality is fixed by whichever caller initialises the
// registry first — the same first-call-wins behaviour Output() already had.
// Callers should pass the process-level OutputConfig so this is deterministic.
func MetricsRegistry(outConfig util.OutputConfig) *prometheus.Registry {
	if registry == nil {
		setupMetrics(util.IsValueInList(foVerbose, outConfig.FormatOptions))
	}
	return registry
}

func setupMetrics(verbose bool) {
	registry = prometheus.NewRegistry()
	factory := promauto.With(registry)

	var testLabels []string
	if verbose {
		testLabels = []string{labelType, labelOutcome, labelResourceId}
	} else {
		testLabels = []string{labelType, labelOutcome}
	}

	testOutcomes = factory.NewCounterVec(prometheus.CounterOpts{
		Namespace: "goss",
		Subsystem: "tests",
		Name:      "outcomes_total",
		Help:      "The number of test-outcomes from this run.",
	}, testLabels)
	testDurations = factory.NewCounterVec(prometheus.CounterOpts{
		Namespace: "goss",
		Subsystem: "tests",
		Name:      "outcomes_duration_milliseconds",
		Help:      "The duration of tests from this run. Note; tests run concurrently.",
	}, testLabels)
	runOutcomes = factory.NewCounterVec(prometheus.CounterOpts{
		Namespace: "goss",
		Subsystem: "tests",
		Name:      "run_outcomes_total",
		Help:      "The outcomes of this run as a whole.",
	}, []string{labelOutcome})
	runDuration = factory.NewCounterVec(prometheus.CounterOpts{
		Namespace: "goss",
		Subsystem: "tests",
		Name:      "run_duration_milliseconds",
		Help:      "The end-to-end duration of this run.",
	}, []string{labelOutcome})

	testOutcomesSyver = factory.NewCounterVec(prometheus.CounterOpts{
		Namespace: "syver",
		Subsystem: "tests",
		Name:      "outcomes_total",
		Help:      "The number of test-outcomes from this run.",
	}, testLabels)
	testDurationsSyver = factory.NewCounterVec(prometheus.CounterOpts{
		Namespace: "syver",
		Subsystem: "tests",
		Name:      "outcomes_duration_milliseconds",
		Help:      "The duration of tests from this run. Note; tests run concurrently.",
	}, testLabels)
	runOutcomesSyver = factory.NewCounterVec(prometheus.CounterOpts{
		Namespace: "syver",
		Subsystem: "tests",
		Name:      "run_outcomes_total",
		Help:      "The outcomes of this run as a whole.",
	}, []string{labelOutcome})
	runDurationSyver = factory.NewCounterVec(prometheus.CounterOpts{
		Namespace: "syver",
		Subsystem: "tests",
		Name:      "run_duration_milliseconds",
		Help:      "The end-to-end duration of this run.",
	}, []string{labelOutcome})
}

func canChangeOverallOutcome(current, result string) bool {
	switch current {
	case resource.OutcomeSkip:
		return true
	case resource.OutcomeFail:
		return false
	case resource.OutcomePass:
		return result != resource.OutcomeSkip
	default:
		return result == resource.OutcomeFail
	}
}
