package library

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// longDrawing makes n bytes of HTML of any text, and counts how often it does.
type longDrawing struct{ n, ran int }

func (d *longDrawing) Render(string) string {
	d.ran++
	return strings.Repeat("x", d.n)
}

// What an opened artifact unfolds to is counted over all of it, its Markdown and
// its filled templates, and one that stands in several places counts in each.
// Too much text is refused before any is drawn, too much HTML as it is made.
func TestAnOpenedArtifactIsBoundedInTotal(t *testing.T) {
	filled := func(places, chars int) Imported {
		in := Imported{Title: "Plan", Body: "words"}
		view := json.RawMessage(`{"template":"note","version":1,"slots":[{"name":"body","block":"text","label":"","value":{"md":"` + strings.Repeat("a", chars) + `"}}]}`)
		for i := range places {
			in.Blocks = append(in.Blocks, ImportedBlock{Index: i, Data: json.RawMessage(`{}`), View: view})
		}
		return in
	}
	limits := unfoldLimits{source: 30_000, drawn: 100_000}
	for name, c := range map[string]struct {
		in     Imported
		html   int
		ok     bool
		atMost int // texts drawn
	}{
		"one long text":                {filled(1, 20_000), 1, true, 2},
		"the same text in 20 places":   {filled(20, 20_000), 1, false, 0},
		"20 texts with much HTML":      {filled(20, 10), 4_000, true, 21},
		"templates with too much HTML": {filled(20, 10), 40_000, false, 3},
		"Markdown with the rest of it": {filled(2, 10), 40_000, false, 3},
	} {
		d := &longDrawing{n: c.html}
		_, err := (&Service{render: d, unfolds: limits}).checkImported(c.in)
		if (err == nil) != c.ok || err != nil && !kernel.Is(err, kernel.KindInvalid) || d.ran > c.atMost {
			t.Errorf("%s: %v, drew %d texts, want at most %d", name, err, d.ran, c.atMost)
		}
	}
}

// An export says of a filled template with too many lists what opening the file
// would say.
func TestAFilledTemplateWithTooManyListsIsNotExported(t *testing.T) {
	long := `{"template":"x","slots":[{"name":"l","block":"list","value":[` + strings.Repeat("{},", 100_000) + `{}]}]}`
	for name, c := range map[string]struct{ data, view, problem string }{
		"neither": {`{}`, `{"template":"x","slots":[]}`, ""},
		"view":    {`{}`, long, TooManyLists},
		"data":    {long, `{"template":"x","slots":[]}`, TooManyLists},
	} {
		if _, problem := (&Service{render: &longDrawing{}}).readBlock(json.RawMessage(c.data), json.RawMessage(c.view)); problem != c.problem {
			t.Errorf("%s: %q, want %q", name, problem, c.problem)
		}
	}
}
