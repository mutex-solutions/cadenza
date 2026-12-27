package mcptools

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNestedArgumentPaths(t *testing.T) {
	for _, remote := range []bool{false, true} {
		cs, _ := connect(t, remote)
		for questions, want := range map[string]string{
			`{"text":"Pick","choices":["x",3]}`: "questions[0].choices[1] must be a string",
			`{"choices":["x","y"]}`:             "questions[0].text is required",
			`{"text":"First"},{"text":42}`:      "questions[1].text must be a string",
		} {
			r := call(t, cs, "post", json.RawMessage(`{"title":"Plan","template":"note","data":{"body":"Plan"},"questions":[`+questions+`]}`))
			if !r.IsError || !strings.Contains(text(r), want) {
				t.Errorf("want %s, got %s", want, text(r))
			}
		}
	}
}
