package template

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/pace"
)

// A chart or diagram of any shape is looked through quickly, and told about
// a few mistakes.
func TestLargeChartsAndDiagramsAreCheckedQuickly(t *testing.T) {
	if said := Undrawn(json.RawMessage(`{"slots":[{"block":"diagram","value":{"mermaid":"flowchart TD\nA[x] --> B[y];\nC[a@b]\nD[x];E[c@d]"}}]}`)); len(said) != 2 {
		t.Errorf("both labels with an @ are told about: %q", said)
	}
	charts := map[int]map[string]string{1: largeCharts(1), parts: largeCharts(parts)}
	for name := range charts[1] {
		quick(t, name, func(part int) string {
			return `{"template":"t","slots":[{"name":"c","block":"chart","value":` + charts[part][name] + `}]}`
		})
	}
	diagram := func(name, head, unit string) {
		quick(t, name, func(part int) string {
			source, err := json.Marshal(head + "\n" + strings.Repeat(unit, 100_000/part/len(unit)))
			if err != nil {
				t.Fatal(err)
			}
			return `{"template":"t","slots":[{"name":"d","block":"diagram","value":{"mermaid":` + string(source) + `}}]}`
		})
	}
	for name, unit := range map[string]string{
		"labels": "A[x]\n", "labels on a line": "A[x];", "shapes on a line": "A((x));", "arrows": "A-->B-->", "words on arrows": "A -- x --> ", "groups": "subgraph a\n", "settings": "A@{ a: b }\n",
		"quotes": `"a"`, "bars": "A-->|x|B\n", "brackets": "A((x))\n", "ids": "a:::b ", "ends": "end\n",
	} {
		diagram(name, "flowchart TD", unit)
	}
	for _, kind := range []string{"sequenceDiagram\nA->>B: x; y\n", "sequenceDiagram\nloop z\n", "classDiagram\nclass a {\n", "erDiagram\na {\n", "erDiagram\na ||--o{ b : c\n", "erDiagram\na ||--o{ b\n", "pie\n\"a\" : 1\n", "pie\na : 1\n"} {
		head, unit, _ := strings.Cut(kind, "\n")
		diagram(kind, head, unit)
	}
}

// largeCharts are charts of several shapes, each about 1/part of the largest.
func largeCharts(part int) map[string]string {
	nested := `{"mark":"bar"}`
	for i := range 8000 / part {
		nested = fmt.Sprintf(`{"spec":%s,"k%d":1}`, nested, i)
	}
	list := func(n int, one string) string {
		return strings.TrimSuffix(strings.Repeat(one+",", n), ",")
	}
	numbered := func(n int, one string) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, one+",", i)
		}
		return strings.TrimSuffix(b.String(), ",")
	}
	long := strings.Repeat("k", 40)
	return map[string]string{
		"nested views":         nested,
		"unknown channels":     `{"mark":"bar","data":{"values":[{"x":1}]},"encoding":{` + numbered(20000/part, `"k%d":1`) + `}}`,
		"unknown fields":       `{"mark":"bar","data":{"values":[{` + numbered(8000/part, `"a%d":1`) + `}]},"encoding":{` + numbered(5000/part, `"k%d":{"field":"a1"}`) + `}}`,
		"views with one name":  `{"layer":[` + list(4500/part, `{"`+long+`":1,"mark":"bar"}`) + `]}`,
		"views of one dataset": `{"datasets":{"t":[` + numbered(12000/part, `{"a%d":1}`) + `]},"layer":[` + list(3000/part, `{"data":{"name":"t"},"mark":"bar"}`) + `]}`,
		"a long name of a row": `{"data":{"values":[{"` + strings.Repeat("a ", 60000/part) + `":1}]},"layer":[` + list(3000/part, `{"mark":"bar","encoding":{"x":{"field":"b"}}}`) + `]}`,
	}
}

// parts is how many small views have the size of a whole one.
const parts = 4

// quick fails when a view takes long and more than its share: four of a quarter
// of its size take as long on a busy machine, too.
func quick(t *testing.T, name string, view func(part int) string) {
	t.Helper()
	whole, quarter := json.RawMessage(view(1)), json.RawMessage(view(parts))
	if said := Undrawn(whole); len(said) > maxUndrawn {
		t.Errorf("%s: named %d mistakes", name, len(said))
	}
	long, short := time.Hour, time.Hour
	for range 5 { // in turns: a slow moment meets both
		start := time.Now()
		Undrawn(whole)
		long = min(long, time.Since(start))
		if long <= pace.Within(300*time.Millisecond) {
			return
		}
		start = time.Now()
		for range parts {
			Undrawn(quarter)
		}
		short = min(short, time.Since(start))
	}
	if long > 3*short { // what grows with the square takes four times as long
		t.Errorf("%s: %d bytes took %s, as much in %d parts %s", name, len(whole), long, parts, short)
	}
}
