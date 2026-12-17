package hostinfo

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/krameff/syver/outputs"
	"github.com/krameff/syver/resource"
	"github.com/krameff/syver/util"
)

// TestNoRawIdentifierInOutput (T-O7): with a known machine identifier, DMI
// UUID and MACs, the json, structured and junit output of the resolved host
// block contains none of them in any case, with or without dashes or colons.
//
// REVERT-PROOF: making appSpecificID return its input fails every format on
// the machine identifier.
func TestNoRawIdentifierInOutput(t *testing.T) {
	macs := []string{"52:54:00:12:34:56", "00:1a:2b:3c:4d:5e"}
	cases := []Signals{
		{MachineID: testMachineID, MachineIDSource: SourceMachineID, DMIUUID: testDMIUUID, MACs: macs, Hostname: "web-01"},
		{MachineID: testDMIUUID, MachineIDSource: SourceMachineGUID, MACs: macs, Hostname: "web-01"},
		{DMIUUID: testDMIUUID, MACs: macs, Hostname: "web-01"},
	}
	var raw []string
	for _, v := range append([]string{testMachineID, testDMIUUID}, macs...) {
		raw = append(raw, strings.ToLower(v), strings.ToLower(strings.NewReplacer("-", "", ":", "").Replace(v)))
	}
	for _, s := range cases {
		h := resolve(s, "", map[string]string{"env": "prod"}, "linux", "amd64")
		for _, format := range []string{"json", "structured", "junit"} {
			o, err := outputs.GetOutputer(format)
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			o.Output(&buf, oneResult(), util.OutputConfig{Host: &h, Run: &util.RunInfo{SyverVersion: "0.24.0", Spec: "/s.yaml"}})
			out := strings.ToLower(buf.String())
			assert.Contains(t, out, h.ID, "%s: the id is written", format)
			for _, r := range raw {
				assert.NotContains(t, out, r, "%s (id-source %s) writes a raw identifier", format, h.IDSource)
			}
		}
	}
}

func oneResult() <-chan []resource.TestResult {
	c := make(chan []resource.TestResult, 1)
	c <- []resource.TestResult{{ResourceType: "File", ResourceId: "/a", Property: "exists", Result: resource.SUCCESS}}
	close(c)
	return c
}
