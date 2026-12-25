package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Once the answers are picked up, open still tells a no from a question left
// out: as a table, as JSON and over MCP.
func TestOpenTellsANoFromASkip(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>x"))
	posted := w.mustRun("post", "--title", "Plan", "a.html", "--ask",
		"@"+w.writeFile("asks.json", []byte(`[{"text":"Rename it?","proposal":"Call it Pay"},{"text":"Which colour?"}]`)))
	art, qs := posted["thread"].(string), posted["questions"].([]any)
	for i, in := range []library.AnswerInput{{Decision: spec.DecisionReject, Note: "Too short"}, {Skip: true}} {
		_, err := w.Library.Answer(t.Context(), w.owner, qs[i].(string), in)
		must(t, err)
	}
	w.mustRun("wait", posted["post"].(string))

	wantDecided := func(how string, raw []byte) {
		t.Helper()
		var got struct{ Decisions []spec.Decision }
		must(t, json.Unmarshal(raw, &got))
		eq(t, how+": how many decisions", len(got.Decisions), 2)
		no, skip := got.Decisions[0], got.Decisions[1]
		eq(t, how, []any{no.Decision, no.Note, no.Skipped, skip.Decision, skip.Skipped}, []any{spec.DecisionReject, "Too short", false, "", true})
	}
	out, _ := w.run("open", art)
	wantDecided("JSON", []byte(out))

	b := &localBackend{a: w.app(&bytes.Buffer{}), f: &flags{}}
	over, err := b.Open(t.Context(), mcptools.OpenArgs{Artifact: art})
	must(t, err)
	raw, err := json.Marshal(over)
	must(t, err)
	wantDecided("MCP", raw)

	var text bytes.Buffer
	a := w.app(&text)
	a.JSON = false
	eq(t, "open for a person: exit", a.Run([]string{"open", art}), 0)
	_, table, _ := strings.Cut(text.String(), "Decisions:\n")
	rows := strings.Split(table, "\n")
	if len(rows) < 3 || !strings.Contains(rows[0], "Decision") || !strings.Contains(rows[0], "Skipped") ||
		!strings.Contains(rows[1], "reject") || !strings.Contains(rows[2], "yes") {
		t.Fatalf("the table:\n%s", text.String())
	}
}
