package template

import (
	"encoding/json"
	"strings"
	"testing"
)

// upper is a renderer that shows it ran: it wraps the source.
type upper struct{}

func (upper) Render(md string) string { return "<p>" + strings.ToUpper(md) + "</p>" }

// A stored View keeps its markdown sources and gets HTML made here: HTML
// from wherever the View was made is dropped, in every markdown field.
func TestRerenderRemakesMarkdownHTML(t *testing.T) {
	in := `{"template":"t","slots":[` +
		`{"name":"a","block":"text","label":"A","value":{"md":"hi","html":"<script>x</script>"}},` +
		`{"name":"b","block":"callout","label":"B","value":{"tone":"info","text":{"md":"note","html":"<img onerror=x>"}}},` +
		`{"name":"c","block":"list","label":"C","value":[{"md":"one","html":"<script>"}]},` +
		`{"name":"d","block":"checklist","label":"D","value":[{"text":{"md":"do","html":"<script>"},"done":true}]},` +
		`{"name":"e","block":"choices","label":"E","value":[{"title":"X","text":{"md":"why","html":"<script>"}}]},` +
		`{"name":"f","block":"metrics","label":"F","value":[{"label":"n","value":3}]},` +
		`{"name":"g","block":"nonsense","label":"G","value":"<script>"}]}`
	out, err := Rerender(json.RawMessage(in), upper{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{`"html":"<p>HI</p>"`, `"html":"<p>NOTE</p>"`, `"html":"<p>ONE</p>"`, `"html":"<p>DO</p>"`,
		`"html":"<p>WHY</p>"`, `"done":true`, `"value":3`, `"tone":"info"`} {
		if !strings.Contains(s, want) {
			t.Errorf("want %s in %s", want, s)
		}
	}
	if strings.Contains(s, "<script") || strings.Contains(s, "onerror") || strings.Contains(s, "nonsense") {
		t.Errorf("foreign HTML or an unknown block kept: %s", s)
	}
	if _, err := Rerender(json.RawMessage(`[1]`), upper{}); err == nil {
		t.Error("data that isn't a View was accepted")
	}
}
