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
	nested := `{"mark":"bar"}`
	for i := range 8000 {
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
	if said := Undrawn(json.RawMessage(`{"slots":[{"block":"diagram","value":{"mermaid":"flowchart TD\nA[x] --> B[y];\nC[a@b]\nD[x];E[c@d]"}}]}`)); len(said) != 2 {
		t.Errorf("both labels with an @ are told about: %q", said)
	}
	long := strings.Repeat("k", 40)
	for name, value := range map[string]string{
		"nested views":         nested,
		"unknown channels":     `{"mark":"bar","data":{"values":[{"x":1}]},"encoding":{` + numbered(20000, `"k%d":1`) + `}}`,
		"unknown fields":       `{"mark":"bar","data":{"values":[{` + numbered(8000, `"a%d":1`) + `}]},"encoding":{` + numbered(5000, `"k%d":{"field":"a1"}`) + `}}`,
		"views with one name":  `{"layer":[` + list(4500, `{"`+long+`":1,"mark":"bar"}`) + `]}`,
		"views of one dataset": `{"datasets":{"t":[` + numbered(12000, `{"a%d":1}`) + `]},"layer":[` + list(3000, `{"data":{"name":"t"},"mark":"bar"}`) + `]}`,
		"a long name of a row": `{"data":{"values":[{"` + strings.Repeat("a ", 60000) + `":1}]},"layer":[` + list(3000, `{"mark":"bar","encoding":{"x":{"field":"b"}}}`) + `]}`,
	} {
		quick(t, name, `{"template":"t","slots":[{"name":"c","block":"chart","value":`+value+`}]}`)
	}
	for name, unit := range map[string]string{
		"labels": "A[x]\n", "labels on a line": "A[x];", "shapes on a line": "A((x));", "arrows": "A-->B-->", "words on arrows": "A -- x --> ", "groups": "subgraph a\n", "settings": "A@{ a: b }\n",
		"quotes": `"a"`, "bars": "A-->|x|B\n", "brackets": "A((x))\n", "ids": "a:::b ", "ends": "end\n",
	} {
		source, err := json.Marshal("flowchart TD\n" + strings.Repeat(unit, 100_000/len(unit)))
		if err != nil {
			t.Fatal(err)
		}
		quick(t, name, `{"template":"t","slots":[{"name":"d","block":"diagram","value":{"mermaid":`+string(source)+`}}]}`)
	}
	for _, kind := range []string{"sequenceDiagram\nA->>B: x; y\n", "sequenceDiagram\nloop z\n", "classDiagram\nclass a {\n", "erDiagram\na {\n", "erDiagram\na ||--o{ b : c\n", "erDiagram\na ||--o{ b\n", "pie\n\"a\" : 1\n", "pie\na : 1\n"} {
		head, unit, _ := strings.Cut(kind, "\n")
		source, _ := json.Marshal(head + "\n" + strings.Repeat(unit, 100_000/len(unit)))
		quick(t, kind, `{"template":"t","slots":[{"name":"d","block":"diagram","value":{"mermaid":`+string(source)+`}}]}`)
	}
}

func quick(t *testing.T, name, view string) {
	t.Helper()
	var said []string
	took := time.Hour
	for range 3 { // the machine may be busy with something else
		start := time.Now()
		said = Undrawn(json.RawMessage(view))
		took = min(took, time.Since(start))
	}
	t.Logf("%s: %d bytes, %d mistakes, %s", name, len(view), len(said), took)
	if took > pace.Within(300*time.Millisecond) || len(said) > maxUndrawn {
		t.Errorf("%s: %d bytes took %s and named %d mistakes", name, len(view), took, len(said))
	}
}
