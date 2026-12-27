package mcptools

import (
	"encoding/json"
	"strings"
	"testing"
)

// Models often send an object as text. The error names the argument.
func TestAnObjectGivenAsTextIsNamed(t *testing.T) {
	for _, remote := range []bool{false, true} {
		cs, _ := connect(t, remote)
		for _, c := range [][3]string{
			{"post", `{"title":"S","template":"note","data":"{\"body\":\"x\"}"}`, `data must be an object, not text: write {"key": …} without quotes around it`},
			{"post", `{"title":"S","template":"note","data":["x"]}`, "data must be an object"},
			{"add-template", `{"definition":"{}"}`, "definition must be an object, not text"},
			{"post", `{"title":"S","file_refs":["{}"]}`, "file_refs[0] must be an object, not text"},
			{"post", `{"title":"S","questions":["Go?"]}`, "question 1 is plain text"},
		} {
			r := call(t, cs, c[0], json.RawMessage(c[1]))
			if !r.IsError || !strings.Contains(text(r), c[2]) {
				t.Errorf("%s: want %s, got %s", c[1], c[2], text(r))
			}
		}
	}
}
