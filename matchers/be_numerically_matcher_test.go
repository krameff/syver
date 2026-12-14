package matchers

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A YAML `.inf` or `.nan` reaches BeNumerically as a float64 that
// encoding/json refuses. MarshalJSON must render it as the string outputs
// already use for such values, or json output drops the whole result.
func TestBeNumericallyMarshalJSONNonFinite(t *testing.T) {
	for _, tc := range []struct {
		value float64
		want  string
	}{
		{math.Inf(1), `{"eq":"+Inf"}`},
		{math.Inf(-1), `{"eq":"-Inf"}`},
		{math.NaN(), `{"eq":"NaN"}`},
		{2.5, `{"eq":2.5}`},
	} {
		b, err := json.Marshal(BeNumerically("eq", tc.value))
		require.NoError(t, err, "value %v", tc.value)
		assert.Equal(t, tc.want, string(b))
	}
}
