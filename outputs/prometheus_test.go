package outputs

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrometheusOutput(t *testing.T) {
	testCases := map[string]struct {
		results         []resource.TestResult
		formatOptions   []string
		expectedMetrics []string
	}{
		"all-success-single-type": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 20`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 20`,
				`goss_tests_outcomes_total{outcome="pass",type="command"} 2`,
				`syver_tests_outcomes_total{outcome="pass",type="command"} 2`,
				`goss_tests_run_duration_milliseconds{outcome="pass"}`,
				`syver_tests_run_duration_milliseconds{outcome="pass"}`,
				`goss_tests_run_outcomes_total{outcome="pass"} 1`,
				`syver_tests_run_outcomes_total{outcome="pass"} 1`,
			},
		},
		"all-skip-single-type": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SKIP,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SKIP,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 20`,
				`syver_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 20`,
				`goss_tests_outcomes_total{outcome="skip",type="command"} 2`,
				`syver_tests_outcomes_total{outcome="skip",type="command"} 2`,
				`goss_tests_run_duration_milliseconds{outcome="skip"}`,
				`syver_tests_run_duration_milliseconds{outcome="skip"}`,
				`goss_tests_run_outcomes_total{outcome="skip"} 1`,
				`syver_tests_run_outcomes_total{outcome="skip"} 1`,
			},
		},
		"all-fail-single-type": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 20`,
				`syver_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 20`,
				`goss_tests_outcomes_total{outcome="fail",type="command"} 2`,
				`syver_tests_outcomes_total{outcome="fail",type="command"} 2`,
				`goss_tests_run_duration_milliseconds{outcome="fail"}`,
				`syver_tests_run_duration_milliseconds{outcome="fail"}`,
				`goss_tests_run_outcomes_total{outcome="fail"} 1`,
				`syver_tests_run_outcomes_total{outcome="fail"} 1`,
			},
		},
		"all-unknown-single-type": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.UNKNOWN,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.UNKNOWN,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 20`,
				`syver_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 20`,
				`goss_tests_outcomes_total{outcome="unknown",type="command"} 2`,
				`syver_tests_outcomes_total{outcome="unknown",type="command"} 2`,
				`goss_tests_run_duration_milliseconds{outcome="unknown"}`,
				`syver_tests_run_duration_milliseconds{outcome="unknown"}`,
				`goss_tests_run_outcomes_total{outcome="unknown"} 1`,
				`syver_tests_run_outcomes_total{outcome="unknown"} 1`,
			},
		},
		"all-success-multiple-types": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
				{
					ResourceType: "File",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="file"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="file"} 10`,
				`goss_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="pass",type="file"} 1`,
				`syver_tests_outcomes_total{outcome="pass",type="file"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="pass"}`,
				`syver_tests_run_duration_milliseconds{outcome="pass"}`,
				`goss_tests_run_outcomes_total{outcome="pass"} 1`,
				`syver_tests_run_outcomes_total{outcome="pass"} 1`,
			},
		},
		"various-results-single-type": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SKIP,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.UNKNOWN,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="fail"}`,
				`syver_tests_run_duration_milliseconds{outcome="fail"}`,
				`goss_tests_run_outcomes_total{outcome="fail"} 1`,
				`syver_tests_run_outcomes_total{outcome="fail"} 1`,
			},
		},
		"various-results-multiple-types": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
				{
					ResourceType: "File",
					Duration:     10 * time.Millisecond,
					Result:       resource.SKIP,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
				{
					ResourceType: "File",
					Duration:     10 * time.Millisecond,
					Result:       resource.UNKNOWN,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="skip",type="file"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="skip",type="file"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="unknown",type="file"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="unknown",type="file"} 10`,
				`goss_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="skip",type="file"} 1`,
				`syver_tests_outcomes_total{outcome="skip",type="file"} 1`,
				`goss_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="unknown",type="file"} 1`,
				`syver_tests_outcomes_total{outcome="unknown",type="file"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="fail"}`,
				`syver_tests_run_duration_milliseconds{outcome="fail"}`,
				`goss_tests_run_outcomes_total{outcome="fail"} 1`,
				`syver_tests_run_outcomes_total{outcome="fail"} 1`,
			},
		},
		"unknown-skip": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.UNKNOWN,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SKIP,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="unknown"}`,
				`syver_tests_run_duration_milliseconds{outcome="unknown"}`,
				`goss_tests_run_outcomes_total{outcome="unknown"} 1`,
				`syver_tests_run_outcomes_total{outcome="unknown"} 1`,
			},
		},
		"unknown-fail": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.UNKNOWN,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="fail"}`,
				`syver_tests_run_duration_milliseconds{outcome="fail"}`,
				`goss_tests_run_outcomes_total{outcome="fail"} 1`,
				`syver_tests_run_outcomes_total{outcome="fail"} 1`,
			},
		},
		"unknown-success": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.UNKNOWN,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="unknown"}`,
				`syver_tests_run_duration_milliseconds{outcome="unknown"}`,
				`goss_tests_run_outcomes_total{outcome="unknown"} 1`,
				`syver_tests_run_outcomes_total{outcome="unknown"} 1`,
			},
		},
		"skip-unknown": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SKIP,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.UNKNOWN,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="unknown"}`,
				`syver_tests_run_duration_milliseconds{outcome="unknown"}`,
				`goss_tests_run_outcomes_total{outcome="unknown"} 1`,
				`syver_tests_run_outcomes_total{outcome="unknown"} 1`,
			},
		},
		"skip-fail": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SKIP,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="fail"}`,
				`syver_tests_run_duration_milliseconds{outcome="fail"}`,
				`goss_tests_run_outcomes_total{outcome="fail"} 1`,
				`syver_tests_run_outcomes_total{outcome="fail"} 1`,
			},
		},
		"skip-success": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SKIP,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="pass"}`,
				`syver_tests_run_duration_milliseconds{outcome="pass"}`,
				`goss_tests_run_outcomes_total{outcome="pass"} 1`,
				`syver_tests_run_outcomes_total{outcome="pass"} 1`,
			},
		},
		"fail-unknown": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.UNKNOWN,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="fail"}`,
				`syver_tests_run_duration_milliseconds{outcome="fail"}`,
				`goss_tests_run_outcomes_total{outcome="fail"} 1`,
				`syver_tests_run_outcomes_total{outcome="fail"} 1`,
			},
		},
		"fail-skip": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SKIP,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="fail"}`,
				`syver_tests_run_duration_milliseconds{outcome="fail"}`,
				`goss_tests_run_outcomes_total{outcome="fail"} 1`,
				`syver_tests_run_outcomes_total{outcome="fail"} 1`,
			},
		},
		"fail-success": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="fail"}`,
				`syver_tests_run_duration_milliseconds{outcome="fail"}`,
				`goss_tests_run_outcomes_total{outcome="fail"} 1`,
				`syver_tests_run_outcomes_total{outcome="fail"} 1`,
			},
		},
		"success-unknown": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.UNKNOWN,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="unknown",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="unknown",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="unknown"}`,
				`syver_tests_run_duration_milliseconds{outcome="unknown"}`,
				`goss_tests_run_outcomes_total{outcome="unknown"} 1`,
				`syver_tests_run_outcomes_total{outcome="unknown"} 1`,
			},
		},
		"success-skip": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SKIP,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="skip",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="skip",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="pass"}`,
				`syver_tests_run_duration_milliseconds{outcome="pass"}`,
				`goss_tests_run_outcomes_total{outcome="pass"} 1`,
				`syver_tests_run_outcomes_total{outcome="pass"} 1`,
			},
		},
		"success-fail": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
				{
					ResourceType: "Command",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
			},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",type="command"} 10`,
				`goss_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="fail",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",type="command"} 1`,
				`goss_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="fail",type="command"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="fail"}`,
				`syver_tests_run_duration_milliseconds{outcome="fail"}`,
				`goss_tests_run_outcomes_total{outcome="fail"} 1`,
				`syver_tests_run_outcomes_total{outcome="fail"} 1`,
			},
		},
		"no-results": {
			results: []resource.TestResult{},
			expectedMetrics: []string{
				`goss_tests_run_duration_milliseconds{outcome="unknown"}`,
				`syver_tests_run_duration_milliseconds{outcome="unknown"}`,
				`goss_tests_run_outcomes_total{outcome="unknown"} 1`,
				`syver_tests_run_outcomes_total{outcome="unknown"} 1`,
			},
		},
		"verbose": {
			results: []resource.TestResult{
				{
					ResourceType: "Command",
					ResourceId:   "some command here",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
				{
					ResourceType: "Command",
					ResourceId:   "something else here",
					Duration:     10 * time.Millisecond,
					Result:       resource.SUCCESS,
				},
				{
					ResourceType: "File",
					ResourceId:   "/path/to/file",
					Duration:     10 * time.Millisecond,
					Result:       resource.FAIL,
				},
			},
			formatOptions: []string{foVerbose},
			expectedMetrics: []string{
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",resource_id="some command here",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",resource_id="some command here",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="pass",resource_id="some command here",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",resource_id="some command here",type="command"} 1`,
				`goss_tests_outcomes_duration_milliseconds{outcome="pass",resource_id="something else here",type="command"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="pass",resource_id="something else here",type="command"} 10`,
				`goss_tests_outcomes_total{outcome="pass",resource_id="something else here",type="command"} 1`,
				`syver_tests_outcomes_total{outcome="pass",resource_id="something else here",type="command"} 1`,
				`goss_tests_outcomes_duration_milliseconds{outcome="fail",resource_id="/path/to/file",type="file"} 10`,
				`syver_tests_outcomes_duration_milliseconds{outcome="fail",resource_id="/path/to/file",type="file"} 10`,
				`goss_tests_outcomes_total{outcome="fail",resource_id="/path/to/file",type="file"} 1`,
				`syver_tests_outcomes_total{outcome="fail",resource_id="/path/to/file",type="file"} 1`,
				`goss_tests_run_duration_milliseconds{outcome="fail"}`,
				`syver_tests_run_duration_milliseconds{outcome="fail"}`,
				`goss_tests_run_outcomes_total{outcome="fail"} 1`,
				`syver_tests_run_outcomes_total{outcome="fail"} 1`,
			},
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			buf := &bytes.Buffer{}
			outputer := &Prometheus{}
			config := util.OutputConfig{
				FormatOptions: testCase.formatOptions,
			}

			defer resetMetrics()

			exitCode := outputer.Output(buf, makeResults(testCase.results...), config)
			assert.Equal(t, 0, exitCode)

			output := buf.String()
			t.Log(output)
			for _, metric := range testCase.expectedMetrics {
				assert.Contains(t, output, metric)
			}
		})
	}
}

func makeResults(results ...resource.TestResult) <-chan []resource.TestResult {
	out := make(chan []resource.TestResult)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		out <- append([]resource.TestResult{}, results...)
	}()

	go func() {
		wg.Wait()
		close(out)
	}()
	return out
}

func resetMetrics() {
	registry = nil
}

func TestCanChangeOverallOutcome(t *testing.T) {
	testCases := map[string]map[string]bool{
		resource.OutcomePass: {
			resource.OutcomePass:    true,
			resource.OutcomeSkip:    false,
			resource.OutcomeFail:    true,
			resource.OutcomeUnknown: true,
		},
		resource.OutcomeSkip: {
			resource.OutcomePass:    true,
			resource.OutcomeSkip:    true,
			resource.OutcomeFail:    true,
			resource.OutcomeUnknown: true,
		},
		resource.OutcomeFail: {
			resource.OutcomePass:    false,
			resource.OutcomeSkip:    false,
			resource.OutcomeFail:    false,
			resource.OutcomeUnknown: false,
		},
		resource.OutcomeUnknown: {
			resource.OutcomePass:    false,
			resource.OutcomeSkip:    false,
			resource.OutcomeFail:    true,
			resource.OutcomeUnknown: false,
		},
	}
	for current, expectations := range testCases {
		for result, canChange := range expectations {
			t.Run(fmt.Sprintf("%s/%s", current, result), func(t *testing.T) {
				assert.Equalf(t, canChange, canChangeOverallOutcome(current, result), "canChangeOverallOutcome(%v, %v)", current, result)
			})
		}
	}
}

// runDurationValues returns the goss_ and syver_ run_duration_milliseconds
// sample values for outcome, as printed.
func runDurationValues(t *testing.T, out, outcome string) (gossV, syverV string) {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		for prefix, dst := range map[string]*string{"goss": &gossV, "syver": &syverV} {
			head := prefix + `_tests_run_duration_milliseconds{outcome="` + outcome + `"} `
			if strings.HasPrefix(line, head) {
				*dst = strings.TrimPrefix(line, head)
			}
		}
	}
	require.NotEmpty(t, gossV, "no goss run duration in:\n%s", out)
	require.NotEmpty(t, syverV, "no syver run duration in:\n%s", out)
	return gossV, syverV
}

// TestPrometheusRunDurationSameForBothPrefixes: the run duration is read
// once, so goss_ and syver_ carry the same value. The clock advances 1 ms per
// read, so a second read shows up as a 1 ms difference.
func TestPrometheusRunDurationSameForBothPrefixes(t *testing.T) {
	defer resetMetrics()
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	tick := start.Add(5 * time.Millisecond)
	orig := promNow
	promNow = func() time.Time { tick = tick.Add(time.Millisecond); return tick }
	t.Cleanup(func() { promNow = orig })

	buf := &bytes.Buffer{}
	code := Prometheus{}.Output(buf, makeResults(resource.TestResult{
		ResourceType: "Command", Result: resource.SUCCESS, StartTime: start, Duration: time.Millisecond,
	}), util.OutputConfig{})
	assert.Equal(t, 0, code)
	gossV, syverV := runDurationValues(t, buf.String(), resource.OutcomePass)
	assert.Equal(t, "6", gossV, "one read of the clock, 6 ms after the start")
	assert.Equal(t, gossV, syverV)
}

// TestPrometheusZeroResultsAddsZero: with no result there is no start time,
// and the run duration adds 0 rather than the time since year 1. The CLI
// refuses a spec with no tests, so only a unit test reaches this.
func TestPrometheusZeroResultsAddsZero(t *testing.T) {
	defer resetMetrics()
	buf := &bytes.Buffer{}
	code := Prometheus{}.Output(buf, makeResults(), util.OutputConfig{})
	assert.Equal(t, 0, code)
	gossV, syverV := runDurationValues(t, buf.String(), resource.OutcomeUnknown)
	assert.Equal(t, "0", gossV)
	assert.Equal(t, "0", syverV)
}
