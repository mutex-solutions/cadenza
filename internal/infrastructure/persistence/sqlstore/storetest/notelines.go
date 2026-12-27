package storetest

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// lineText renders a note line by line, and counts how often.
type lineText struct{ notes *int }

func (lineText) Render(md string) string { return md }

func (l lineText) RenderNote(md string, _ map[string]string) string {
	*l.notes++
	return strings.ReplaceAll(md, "\n", "<br>")
}

// testOldNotesGetLines: a note stored before notes kept their lines shows them
// at once, in every version, and only its first read makes and stores them.
func testOldNotesGetLines(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	made := 0
	w.render = lineText{&made}
	w.restart()
	canvas := w.canvas()
	_, err := w.publish("a", w.save("a", "", canvas, "one\ntwo").ID)
	must(t, err)
	stored := func() []library.Post {
		t.Helper()
		posts, err := s.Library().ListPosts(ctx, owner, canvas)
		must(t, err)
		return posts
	}
	for _, p := range stored() {
		p.SummaryHTML = p.Summary // as before
		must(t, s.Library().SetPostHTML(ctx, &p))
		other := p
		other.Owner, other.SummaryHTML = kernel.OwnerID("o_other"), "not theirs"
		must(t, s.Library().SetPostHTML(ctx, &other))
	}
	made = 0
	for read := range 2 {
		v, err := w.lib.ThreadView(ctx, owner, canvas)
		must(t, err)
		if len(v.Posts) != 2 || v.Posts[0].SummaryHTML != "base" || v.Posts[1].SummaryHTML != "one<br>two" || v.Posts[1].Summary != "one\ntwo" {
			t.Fatalf("read %d shows %+v", read+1, v.Posts)
		}
		if made != 2 {
			t.Fatalf("read %d: %d versions made again so far, want each of the 2 once", read+1, made)
		}
	}
	if html, note := library.ShownHTML(stored()[1].SummaryHTML); !note || html != "one<br>two" {
		t.Fatalf("stored %q", stored()[1].SummaryHTML)
	}
}
