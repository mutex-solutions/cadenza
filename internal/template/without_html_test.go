// Agent output keeps the whole template except for rendered copies of Markdown.

package template

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWithoutHTML(t *testing.T) {
	in := `{"template":"t","slots":[
		{"block":"text","value":{"md":"**Heading**","html":"rendered"}},
		{"block":"callout","value":{"tone":"info","text":{"md":"Note","html":"rendered"}}},
		{"block":"list","value":[{"md":"Item","html":"rendered"}]},
		{"block":"checklist","value":[{"text":{"md":"Do","html":"rendered"},"done":true}]},
		{"block":"choices","value":[{"title":"A","text":{"md":"Why","html":"rendered"}},{"title":"B"}]},
		{"block":"chart","value":{"data":{"values":[{"md":"column","html":"data","n":9007199254740993}]}}},
		{"block":"text","value":{"html":"only copy"}}]}`
	out, err := WithoutHTML(json.RawMessage(in))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.ReplaceAll(in, `,"html":"rendered"`, "")
	var expected any
	dec := json.NewDecoder(strings.NewReader(want))
	dec.UseNumber()
	if err := dec.Decode(&expected); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(expected)
	if err != nil || string(out) != string(b) {
		t.Fatalf("got %s, want %s (%v)", out, b, err)
	}
}
