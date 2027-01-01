package publicpage

import (
	"encoding/json"
	"strings"
	"testing"
)

// The page without scripts shows a number as it was written, also one with
// more digits than a float holds.
func TestPageShowsNumbersAsWritten(t *testing.T) {
	for _, n := range []string{"9007199254740993", "12345678901234567890", "0.12345678901234567891", "1e400", "-0", "120", "1250.5"} {
		for block, value := range map[string]string{
			"table":   `{"columns":["Id","Name"],"rows":[[` + n + `,"007"]]}`,
			"metrics": `[{"label":"Id","value":` + n + `,"before":` + n + `},{"label":"Text","value":"1,000"}]`,
			"chart":   `{"mark":"bar","data":{"values":[{"id":` + n + `,"k":"a"}]}}`,
		} {
			raw := json.RawMessage(`{"slots":[{"name":"s","block":"` + block + `","value":` + value + `}]}`)
			got := string(slotsHTML(raw, &drawnPage{base: "/p/s"}))
			if !strings.Contains(got, ">"+n+"<") {
				t.Errorf("%s: %s is missing in %s", block, n, got)
			}
			if block == "metrics" && (!strings.Contains(got, "was "+n+"<") || !strings.Contains(got, ">1,000<")) {
				t.Errorf("metrics: %s before, or 1,000, is missing in %s", n, got)
			}
		}
	}
}
