package sharing

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/markdown"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A copy of a note shows its lines, also one stored before notes kept them; a
// copy of what an agent posted is as before.
func TestCopiesOfNotesKeepTheirLines(t *testing.T) {
	const text, note, joined = "- [ ] book\nAdded later", "<ul>\n<li><input disabled=\"\" type=\"checkbox\"> book</li>\n</ul>\n<p>Added later</p>\n",
		"<ul>\n<li><input disabled=\"\" type=\"checkbox\"> book\nAdded later</li>\n</ul>\n"
	s := &Service{d: Deps{Renderer: markdown.New()}}
	for _, c := range []struct {
		what, kind string
		lines      bool
		want       string
	}{
		{"a note", librarydomain.KindCanvas, false, note},
		{"an agent's post", librarydomain.KindPost, false, joined},
		{"a note opened from a file", librarydomain.KindUpload, true, note},
		{"another file", librarydomain.KindUpload, false, joined},
	} {
		content := CopyContent{Title: "T", Kind: c.kind, Version: 1, Summary: text, Post: library.PostView{SummaryHTML: "<script>"}}
		copied := &Copy{Content: s.safe(content, c.lines)}
		if page, app := s.Readable(copied).Post.SummaryHTML, s.viewable(copied).Post.SummaryHTML; page != c.want || app != c.want {
			t.Errorf("%s: the page has %q, the app %q, want %q", c.what, page, app, c.want)
		}
		if same, err := sameContent(copied.Content, content); !same || err != nil {
			t.Errorf("%s: only the HTML made here differs, and the copy counts as changed (%v)", c.what, err)
		}
	}
	old := &Copy{Content: CopyContent{Kind: librarydomain.KindCanvas, Summary: text, Post: library.PostView{SummaryHTML: joined}}}
	if got := s.Readable(old).Post.SummaryHTML; got != note {
		t.Errorf("a note's copy from before shows %q, want %q", got, note)
	}
	if got := s.viewable(old).Post.SummaryHTML; got != note {
		t.Errorf("a note's copy from before shows in the app %q, want %q", got, note)
	}
}
