package template

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// The viewer's test draws the same file with the real Mermaid, so what is said
// here is true: every diagram with a mistake is refused, every other one isn't.
func TestMermaidMistakes(t *testing.T) {
	b, err := os.ReadFile("testdata/mermaid.json")
	if err != nil {
		t.Fatal(err)
	}
	var diagrams []struct{ Name, Source, Mistake, Corrected string }
	if err := json.Unmarshal(b, &diagrams); err != nil {
		t.Fatal(err)
	}
	first := func(source string) string {
		if found := mermaidMistakes(source); len(found) > 0 {
			return fmt.Sprintf("line %d: %s; %s", found[0].line, found[0].what, found[0].fix)
		}
		return ""
	}
	for _, d := range diagrams {
		if got := first(d.Source); got != d.Mistake {
			t.Errorf("%s:\n got %s\nwant %s", d.Name, got, d.Mistake)
		}
		if got := first(d.Corrected); d.Corrected != "" && got != "" {
			t.Errorf("%s: the correction is refused: %s", d.Name, got)
		}
	}
}

// The viewer's test draws the same file with the real Vega: a chart with a
// mistake is refused there, every other one is drawn.
func TestChartsThatMakeTooManyRows(t *testing.T) {
	b, err := os.ReadFile("testdata/chart-rows.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Most   int
		Charts []struct {
			Name, Mistake string
			Spec          map[string]any
		}
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	if file.Most != maxMadeRows {
		t.Errorf("the viewer's limit is %d rows, this one %d", file.Most, maxMadeRows)
	}
	for _, c := range file.Charts {
		got := ""
		for _, m := range chartMistakes(c.Spec) {
			got += m.what
		}
		if got != c.Mistake {
			t.Errorf("%s:\n got %s\nwant %s", c.Name, got, c.Mistake)
		}
	}
}

func TestChartMistakes(t *testing.T) {
	const rows = `"data":{"values":[{"x":"a","y":1}]}`
	for spec, want := range map[string][]string{
		`{"mark":"bar",` + rows + `,"encoding":{"x":{"field":"x"},"y":{"field":"y"}}}`: nil,
		`{"mark":"line"}`: {"the chart has no data", `the chart has no "encoding"`},
		`{"mrak":"line",` + rows + `,"encodng":{}}`:                                                                            {`a chart has no field "encodng"`, `a chart has no field "mrak"`, "the chart has no mark"},
		`{"mark":"bar",` + rows + `,"encoding":{"X":{"field":"x"}}}`:                                                           {`"encoding" has no "X"`},
		`{"mark":"bar",` + rows + `,"encoding":{"y":{"field":"cost"}}}`:                                                        {`"y" shows the field "cost", which no row of the data has`},
		`{"mark":"colum",` + rows + `,"encoding":{"x":{"field":"x"}}}`:                                                         {`there is no mark "colum"`},
		`{"mark":"bar","data":{"values":[]},"encoding":{"x":{"field":"x"}}}`:                                                   {"the chart has no data"},
		`{"mark":"bar","data":{"url":"https://example.com/a.csv"},"encoding":{"x":{"field":"x"}}}`:                             {`"data" has a "url", and a chart loads nothing from the network`},
		`{"mark":"bar","data":[{"x":1}],"encoding":{"x":{"field":"x"}}}`:                                                       {`"data" is not an object`},
		`{"mark":"bar","data":{"name":"t"},"datasets":{"t":[{"x":1}]},"encoding":{"x":{"field":"x"}}}`:                         nil,
		`{"mark":"bar","data":{"name":"u"},"datasets":{"t":[{"x":1}]},"encoding":{"x":{"field":"x"}}}`:                         {`"datasets" has no "u", which "data" names`},
		`{"layer":[{"mark":"line","encoding":{"x":{"field":"x"}}},{"mark":"rule","encoding":{"y":{"datum":3}}}],` + rows + `}`: nil,
		`{"layer":[{"mark":"line","encoding":{"x":{"field":"x"}}},{"mark":"point","encoding":{"x":{"field":"x"}}}]}`:           {"the chart has no data"},
		`{"encoding":{"x":{"field":"x"}},"layer":[{"mark":"line"},{"mark":"point"}],` + rows + `}`:                             nil,
		`{"repeat":["x","y"],"spec":{"mark":"bar","encoding":{"x":{"field":{"repeat":"repeat"}}}},` + rows + `}`:               nil,
		`{"mark":"bar","transform":[{"calculate":"1","as":"one"}],` + rows + `,"encoding":{"x":{"field":"one"}}}`:              nil,
		`{"mark":"bar","data":{"values":"a,b\n1,2","format":{"type":"csv"}},"encoding":{"x":{"field":"a"}}}`:                   nil,
		`{"mark":"line","data":{"sequence":{"start":0,"stop":9,"as":"n"}},"encoding":{"x":{"field":"n"}}}`:                     nil,
		`{"mark":{"type":"text","text":"Hi"},"data":{"values":[{}]}}`:                                                          nil,
		`{"$schema":"https://vega.github.io/schema/vega/v6.json","marks":[],"signals":[]}`:                                     nil,
	} {
		var chart map[string]any
		if err := json.Unmarshal([]byte(spec), &chart); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range chartMistakes(chart) {
			got = append(got, m.what)
			if m.fix == "" {
				t.Errorf("%s: no next step", m.what)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", spec, got, want)
		}
	}
}

func TestBuiltInExamplesAreDrawn(t *testing.T) {
	defs := Builtins()
	for _, d := range defs {
		view, err := d.Render(d.Example, upperRenderer{})
		if err != nil {
			continue // its files are local paths
		}
		if got := Undrawn(view); got != nil {
			t.Errorf("%s: %q", d.Name, got)
		}
	}
}

func TestUndrawnNamesThePartAndTheLine(t *testing.T) {
	view := `{"template":"plan","slots":[{"name":"flow","block":"diagram","value":{"mermaid":"flowchart TD\n A[Save (draft)] --> B"}},{"name":"cost","block":"chart","value":{"mrak":"bar"}},{"name":"n","block":"text","value":{"md":"diagram"}}]}`
	got := strings.Join(Undrawn(json.RawMessage(view)), "\n")
	for _, want := range []string{`diagram "flow", line 2: A[Save (draft)] has brackets inside its label; write A["Save (draft)"]`, `chart "cost": a chart has no field "mrak"; did you mean "mark"?`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if got := Undrawn(nil); got != nil {
		t.Errorf("a file has nothing to draw: %q", got)
	}
}

// Any text can come as a diagram: reading it ends, and quickly.
func FuzzMermaid(f *testing.F) {
	f.Add("flowchart TD\n A[x (y)] -- z --> B@{ a: \"b\" }\n subgraph q\n end")
	f.Add("sequenceDiagram\n A->>B: x; y\n loop z")
	f.Add("---\n---\nflowchart TD;A>x]")
	f.Fuzz(func(t *testing.T, source string) {
		for _, m := range mermaidMistakes(source) {
			if m.line < 1 || m.line > strings.Count(source, "\n")+strings.Count(source, "\r")+1 || m.fix == "" {
				t.Errorf("line %d of %q: %s", m.line, source, m.what)
			}
		}
	})
}
