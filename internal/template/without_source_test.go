// A page for readers keeps each Markdown field's rendered copy and drops its source.

package template

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWithoutSource(t *testing.T) {
	in := `{"template":"t","slots":[
		{"block":"text","value":{"md":"source","html":"rendered"}},
		{"block":"callout","value":{"tone":"info","text":{"md":"source","html":"rendered"}}},
		{"block":"list","value":[{"md":"source","html":"rendered"}]},
		{"block":"checklist","value":[{"text":{"md":"source","html":"rendered"},"done":true}]},
		{"block":"choices","value":[{"title":"A","text":{"md":"source","html":"rendered"}},{"title":"B"}]},
		{"block":"chart","value":{"data":{"values":[{"md":"column","html":"data","n":9007199254740993}]}}},
		{"block":"text","value":{"md":"shown as plain text"}}]}`
	out, err := WithoutSource(json.RawMessage(in))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.ReplaceAll(in, `"md":"source",`, "")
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
	if _, err := WithoutSource(json.RawMessage(`"not a view"`)); err == nil {
		t.Fatal("data that is not a view was accepted")
	}
}
