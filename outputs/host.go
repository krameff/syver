package outputs

import (
	"slices"
	"strings"
	"time"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
)

// StructuredRun is the run block of json and structured output: the Syver
// version, the spec, and when the run's checks started and ended. The times
// are omitted when no result carries one.
type StructuredRun struct {
	SyverVersion string    `json:"syver-version"`
	Spec         string    `json:"spec"`
	StartTime    time.Time `json:"start-time,omitzero"`
	EndTime      time.Time `json:"end-time,omitzero"`
}

// hostBlock returns the host block a format writes, or nil: nil when the
// caller set no Host, or when -o exclude_host is given. Labels and
// fingerprint-signals are never written as null.
func hostBlock(c util.OutputConfig) *util.HostInfo {
	if c.Host == nil || util.IsValueInList(foExcludeHost, c.FormatOptions) {
		return nil
	}
	h := *c.Host
	if h.Labels == nil {
		h.Labels = map[string]string{}
	}
	if h.FingerprintSignals == nil {
		h.FingerprintSignals = []string{}
	}
	return &h
}

// runSpan is the earliest non-zero start and latest non-zero end among the
// results written. Zero times are skipped here only: the summary's
// total-duration keeps its own rule.
type runSpan struct {
	start, end time.Time
}

func (r *runSpan) add(tr resource.TestResult) {
	if !tr.StartTime.IsZero() && (r.start.IsZero() || tr.StartTime.Before(r.start)) {
		r.start = tr.StartTime
	}
	if !tr.EndTime.IsZero() && (r.end.IsZero() || tr.EndTime.After(r.end)) {
		r.end = tr.EndTime
	}
}

// runBlock returns the run block a format writes, or nil when the caller set
// no Run.
func runBlock(c util.OutputConfig, span runSpan) *StructuredRun {
	if c.Run == nil {
		return nil
	}
	return &StructuredRun{
		SyverVersion: c.Run.SyverVersion,
		Spec:         c.Run.Spec,
		StartTime:    span.start,
		EndTime:      span.end,
	}
}

// junitHostProperty is one suite-level <property>.
type junitHostProperty struct {
	name, value string
}

// junitSuiteProperties lists the suite properties for the host and run
// blocks, in a fixed order: syver.host.* then syver.run.*, labels sorted by
// key.
func junitSuiteProperties(host *util.HostInfo, run *StructuredRun) []junitHostProperty {
	var props []junitHostProperty
	if host != nil {
		props = append(props,
			junitHostProperty{"syver.host.id", host.ID},
			junitHostProperty{"syver.host.id-source", host.IDSource},
			junitHostProperty{"syver.host.fingerprint", host.Fingerprint},
			junitHostProperty{"syver.host.fingerprint-signals", strings.Join(host.FingerprintSignals, ",")},
			junitHostProperty{"syver.host.hostname", host.Hostname},
			junitHostProperty{"syver.host.os", host.OS},
			junitHostProperty{"syver.host.arch", host.Arch},
			junitHostProperty{"syver.host.container", boolString(host.Container)},
		)
		keys := make([]string, 0, len(host.Labels))
		for k := range host.Labels {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			props = append(props, junitHostProperty{"syver.host.label." + k, host.Labels[k]})
		}
	}
	if run != nil {
		props = append(props,
			junitHostProperty{"syver.run.syver-version", run.SyverVersion},
			junitHostProperty{"syver.run.spec", run.Spec},
		)
		if !run.StartTime.IsZero() {
			props = append(props, junitHostProperty{"syver.run.start-time", run.StartTime.Format(time.RFC3339Nano)})
		}
		if !run.EndTime.IsZero() {
			props = append(props, junitHostProperty{"syver.run.end-time", run.EndTime.Format(time.RFC3339Nano)})
		}
	}
	return props
}

func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
