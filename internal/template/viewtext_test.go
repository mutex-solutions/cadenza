package template

import (
	"encoding/json"
	"testing"
)

func TestViewText(t *testing.T) {
	view := json.RawMessage(`{"template":"note","slots":[
		{"name":"summary","block":"text","label":"Summary","value":{"md":"It **works**.","html":"<p>It <b>works</b>.</p>"}},
		{"name":"shots","block":"gallery","label":"Screens","value":[{"file":{"sha256":"aa","name":"home.webp"},"caption":"Home"}]},
		{"name":"empty","block":"text","label":"Empty","value":null}]}`)
	want := "Summary\nIt **works**.\n\nScreens\nHome\n"
	if got := ViewText(view); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := ViewText(json.RawMessage(`not json`)); got != "" {
		t.Errorf("unreadable view: %q", got)
	}
}
