package access

import (
	"encoding/json"
	"os"
	"testing"
)

// What shows nothing in an agent's words shows nothing in a name either: both
// have the one table that the apps read too.
func TestANameThatShowsNothingIsNone(t *testing.T) {
	b, err := os.ReadFile("../../pkg/keywire/testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Text struct{ Blank []string } `json:"agent_text"`
	}
	if err := json.Unmarshal(b, &table); err != nil || len(table.Text.Blank) == 0 {
		t.Fatalf("%d blank ones, %v", len(table.Text.Blank), err)
	}
	for _, blank := range append(table.Text.Blank, "\u0378", "\ue000", "\U000f0000") { // the last three have no picture
		for _, name := range []string{blank, blank + " " + blank, blank + "\u0301"} {
			if got := clipName(name); got != "" {
				t.Errorf("%q is kept as %q", name, got)
			}
		}
	}
}
