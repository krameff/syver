package outputs

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
)

type JUnit struct{}

func (r JUnit) ValidOptions() []*formatOption {
	return []*formatOption{
		{name: foSort},
		{name: foExcludeHost},
		{name: foIncludeHost},
	}
}

func (r JUnit) Output(w io.Writer, results <-chan []resource.TestResult,
	outConfig util.OutputConfig) (exitCode int) {
	includeRaw := !util.IsValueInList(foExcludeRaw, outConfig.FormatOptions)

	sort := util.IsValueInList(foSort, outConfig.FormatOptions)
	results = getResults(results, sort)

	forceNoColor()
	var testCount, failed, skipped int

	// ISO8601 timeformat
	timestamp := time.Now().Format(time.RFC3339)

	summary := make(map[int]string)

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
			duration := strconv.FormatFloat(testResult.Duration.Seconds(), 'f', 3, 64)
			summary[testCount] = "<testcase name=\"" +
				testResult.ResourceType + " " +
				escapeString(testResult.ResourceId) + " " +
				testResult.Property + "\" " +
				"time=\"" + duration + "\">\n"
			summary[testCount] += junitProperties(testResult.Meta)
			if testResult.Result == resource.FAIL {
				summary[testCount] += "<system-err>" +
					escapeString(humanizeResult(testResult, true, includeRaw)) +
					"</system-err>\n"
				summary[testCount] += "<failure>" +
					escapeString(humanizeResult(testResult, true, includeRaw)) +
					"</failure>\n</testcase>\n"

				failed++
			} else {
				if testResult.Result == resource.SKIP {
					if testResult.SkipReason != "" {
						summary[testCount] += "<skipped message=\"" + escapeString(testResult.SkipReason) + "\"/>"
					} else {
						summary[testCount] += "<skipped/>"
					}
					skipped++
				}
				summary[testCount] += "<system-out>" +
					escapeString(humanizeResult(testResult, true, includeRaw)) +
					"</system-out>\n</testcase>\n"
			}
			testCount++
		}
	}

	duration := endTime.Sub(startTime)
	host := hostBlock(outConfig)
	// The standard hostname attribute, when there is a valid host name.
	hostnameAttr := ""
	if host != nil && host.Hostname != "" {
		hostnameAttr = " hostname=\"" + escapeString(host.Hostname) + "\""
	}
	fmt.Fprintln(w, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>")
	fmt.Fprintf(w, "<testsuite name=\"goss\" errors=\"0\" tests=\"%d\" "+
		"failures=\"%d\" skipped=\"%d\" time=\"%.3f\" timestamp=\"%s\"%s>\n",
		testCount, failed, skipped, duration.Seconds(), timestamp, hostnameAttr)
	// Suite properties come before the first testcase, where the JUnit XML
	// schema puts them.
	if props := junitSuiteProperties(host, runBlock(outConfig, span)); len(props) > 0 {
		fmt.Fprintln(w, "<properties>")
		for _, p := range props {
			fmt.Fprintf(w, "<property name=\"%s\" value=\"%s\"/>\n", escapeString(p.name), escapeString(p.value))
		}
		fmt.Fprintln(w, "</properties>")
	}

	for i := 0; i < testCount; i++ {
		fmt.Fprintf(w, "%s", summary[i])
	}

	fmt.Fprintln(w, "</testsuite>")

	if failed > 0 {
		return 1
	}

	return 0
}

func escapeString(str string) string {
	buffer := new(bytes.Buffer)
	xml.EscapeText(buffer, []byte(str))
	return buffer.String()
}
