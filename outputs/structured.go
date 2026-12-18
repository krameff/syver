package outputs

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
)

// Structured is a output formatter that logs into a StructuredOutput structure
type Structured struct{}

func (r Structured) ValidOptions() []*formatOption {
	return []*formatOption{
		{name: foPretty},
		{name: foSort},
		{name: foExcludeHost},
		{name: foIncludeHost},
	}
}

// StructuredTestResult is an individual test result with additional human friendly summary
type StructuredTestResult struct {
	resource.TestResult
	SummaryLine        string `json:"summary-line"`
	SummaryLineCompact string `json:"summary-line-compact"`
}

// StructureTestSummary holds summary information about a test run
type StructureTestSummary struct {
	TestCount     int           `json:"test-count"`
	Failed        int           `json:"failed-count"`
	TotalDuration time.Duration `json:"total-duration"`
}

// StructuredOutput is the full output structure for the structured output format
type StructuredOutput struct {
	Results     []StructuredTestResult `json:"results"`
	Summary     StructureTestSummary   `json:"summary"`
	SummaryLine string                 `json:"summary-line"`
	// Host and Run are written only when the caller set them (see
	// util.OutputConfig), so without them the document is unchanged.
	Host *util.HostInfo `json:"host,omitempty"`
	Run  *StructuredRun `json:"run,omitempty"`
}

// String represents human friendly representation of the test summary
func (s *StructureTestSummary) String() string {
	return fmt.Sprintf("Count: %d, Failed: %d, Duration: %.3fs", s.TestCount, s.Failed, s.TotalDuration.Seconds())
}

// Output processes output from tests into StructuredOutput written to w as a string
func (r Structured) Output(w io.Writer, results <-chan []resource.TestResult, outConfig util.OutputConfig) (exitCode int) {
	includeRaw := !util.IsValueInList(foExcludeRaw, outConfig.FormatOptions)

	sort := util.IsValueInList(foSort, outConfig.FormatOptions)
	results = getResults(results, sort)

	result := &StructuredOutput{
		Results: []StructuredTestResult{},
		Summary: StructureTestSummary{},
	}

	var startTime time.Time
	var endTime time.Time
	var span runSpan
	for resultGroup := range results {
		for _, testResult := range resultGroup {
			span.add(testResult)
			if startTime.IsZero() || testResult.StartTime.Before(startTime) {
				startTime = testResult.StartTime
			}
			if endTime.IsZero() || testResult.EndTime.After(endTime) {
				endTime = testResult.EndTime
			}
			// Nothing upstream sets TestResult.Successful for a check that
			// ran, so it would read false on every result. Use json's rule.
			testResult.Successful = testResult.Result != resource.FAIL
			r := StructuredTestResult{
				TestResult:         testResult,
				SummaryLine:        humanizeResult(testResult, false, includeRaw),
				SummaryLineCompact: humanizeResult(testResult, true, includeRaw),
			}

			if testResult.Result == resource.FAIL {
				result.Summary.Failed++
			}

			result.Summary.TestCount++

			result.Results = append(result.Results, r)
		}
	}

	result.Summary.TotalDuration = endTime.Sub(startTime)
	result.SummaryLine = result.Summary.String()
	result.Host = hostBlock(outConfig)
	result.Run = runBlock(outConfig, span)

	marshal := json.Marshal
	if util.IsValueInList(foPretty, outConfig.FormatOptions) {
		marshal = func(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }
	}
	j, err := marshalJSONSafe(marshal, result, func() any {
		for i := range result.Results {
			result.Results[i].TestResult = jsonSafeResult(result.Results[i].TestResult)
		}
		return result
	})
	if err != nil {
		// One result the encoder still refuses would blank the whole
		// document. Replace just that result with a failed entry naming it.
		replaceUnrenderable(result)
		j, err = marshal(result)
	}
	if err != nil {
		log.Printf("[ERROR] structured output: %v", err)
		return 1
	}

	fmt.Fprintln(w, string(j))

	// Every other formatter in this package reports failure through the exit
	// code; structured was the sole outlier, ending with a bare `return 0` since
	// the file was created (upstream a17ce0f, 2020). The count was being
	// computed above and then discarded, which made `validate --format
	// structured` exit 0 on a failing spec, and -- because serve negotiates the
	// format from the request's Accept header -- let a client flip /healthz to
	// 200 on a host where every check was failing.
	if result.Summary.Failed > 0 {
		log.Printf("[DEBUG] FAIL SUMMARY: %s", result.SummaryLine)
		return 1
	}

	log.Printf("[DEBUG] OK SUMMARY: %s", result.SummaryLine)
	return 0
}

// replaceUnrenderable gives every result the non-finite treatment, then
// swaps each one json.Marshal still rejects for a failed entry carrying its
// type, id, property and title, with the reason in Err, and recounts the
// summary so it agrees with the entries.
func replaceUnrenderable(out *StructuredOutput) {
	for i, r := range out.Results {
		r.TestResult = jsonSafeResult(r.TestResult)
		out.Results[i] = r
		_, err := json.Marshal(r)
		if err == nil {
			continue
		}
		tr := r.TestResult
		log.Printf("[ERROR] structured output: cannot render result %s %s: %v", tr.ResourceType, tr.ResourceId, err)
		if tr.Result != resource.FAIL {
			out.Summary.Failed++
		}
		reason := resource.ValidateError(unrenderableReason(err))
		out.Results[i] = StructuredTestResult{TestResult: resource.TestResult{
			ResourceType: tr.ResourceType,
			ResourceId:   tr.ResourceId,
			Property:     tr.Property,
			Title:        tr.Title,
			Result:       resource.FAIL,
			Successful:   false,
			Err:          &reason,
			StartTime:    tr.StartTime,
			EndTime:      tr.EndTime,
			Duration:     tr.Duration,
		}}
	}
	out.SummaryLine = out.Summary.String()
}
