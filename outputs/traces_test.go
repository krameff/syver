package outputs

import (
	"bytes"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/krameff/syver/matchers"
	"github.com/krameff/syver/resource"
)

type traceOrdering struct{}

func (traceOrdering) Manager() string                     { return "apk" }
func (traceOrdering) ValidateOperand(string) error        { return nil }
func (traceOrdering) Compare(string, string) (int, error) { return 0, nil }

// T-A10, the trace half: a trace line prints a bound version-constraint as
// the constraint, as it was written, not as a struct.
//
// REVERT-PROOF: removing BeVersionConstraintMatcher.String prints
// "&{fakeOmegaMatcher:{} Constraint:>= 8.5.0 ...}" instead.
func TestTraceLinePrintsVersionConstraint(t *testing.T) {
	buf := &bytes.Buffer{}
	log.SetOutput(buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	m := matchers.BeVersionConstraint(">= 8.5.0", traceOrdering{})
	logTrace("TRACE", "SUCCESS", resource.TestResult{
		ResourceType:  "Package",
		ResourceId:    "curl",
		Property:      "version",
		MatcherResult: matchers.MatcherResult{Expected: m, Actual: []string{"8.5.0-r0"}},
	}, false)
	if !strings.Contains(buf.String(), "(version version-constraint: >= 8.5.0 [8.5.0-r0])") {
		t.Errorf("trace line = %q", buf.String())
	}
}
