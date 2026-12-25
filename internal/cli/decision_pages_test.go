package cli

import (
	"bytes"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The decisions before a page are read with its decisions_before, from the
// CLI and over its MCP server.
func TestOpenGivesTheDecisionsBefore(t *testing.T) {
	w := newWorld(t)
	w.login()
	posted := w.mustRun("post", "--title", "Plan", w.writeFile("a.html", []byte("<p>x")))
	art := posted["thread"].(string)
	for range 201 {
		_, err := w.Library.AddReply(t.Context(), w.owner, library.ReplyInput{PostID: posted["post"].(string), Kind: librarydomain.ReplyNote, Text: "note"})
		must(t, err)
	}
	for page, more := 0, true; more; page++ {
		items, _ := w.mustRun("inbox")["items"].([]any)
		if more = len(items) > 0; page > 20 {
			t.Fatal("the inbox never empties")
		}
	}
	latest := w.mustRun("open", art)
	before, _ := latest["decisions_before"].(string)
	eq(t, "the latest page", []any{len(latest["decisions"].([]any)), before != ""}, []any{200, true})
	eq(t, "the page before", len(w.mustRun("open", art, "--before", before)["decisions"].([]any)), 1)

	b := &localBackend{a: w.app(&bytes.Buffer{}), f: &flags{}}
	out, err := b.Open(t.Context(), mcptools.OpenArgs{Artifact: art, DecisionsBefore: before})
	must(t, err)
	eq(t, "the page before over MCP", len(out.(opened).Decisions), 1)
}
