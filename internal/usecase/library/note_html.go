package library

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// noteMark starts the stored HTML of a note, which has a line for each line of
// its text. HTML stored before notes had them lacks it, and is made again when
// the note is read (renewNotes). It never leaves the server: ShownHTML takes
// it off.
const noteMark = "<!--lines-->"

// noteRenderer is a Renderer that keeps a note's lines
// (markdown.Renderer.RenderNote).
type noteRenderer interface {
	RenderNote(markdown string, files map[string]string) string
}

// NoteHTML renders the text of a note for storing: each line typed is a line
// read, as in the editor. Whoever stores it shows ShownHTML of it.
func NoteHTML(r Renderer, body string, files []media.FileRef) string {
	if body == "" {
		return ""
	}
	if nr, ok := r.(noteRenderer); ok {
		return noteMark + nr.RenderNote(body, fileTargets(files))
	}
	return noteMark + RenderWithFiles(r, body, files)
}

// ShownHTML is stored HTML as a reader gets it, and whether it is a note's.
func ShownHTML(stored string) (html string, note bool) { return strings.CutPrefix(stored, noteMark) }

// renewNotes makes posts ready to read: their HTML as shown, that of a note's
// versions from before notes kept their lines made again. It is then stored,
// so only the first read of a note pays for it; a read goes on without.
func (s *Service) renewNotes(ctx context.Context, t *Thread, posts []Post) {
	var renewed []Post
	for i := range posts {
		p := &posts[i]
		if html, note := ShownHTML(p.SummaryHTML); note {
			p.SummaryHTML, p.lines = html, true
			continue
		}
		if !t.isNote() || p.Summary == "" {
			continue
		}
		stored := NoteHTML(s.render, p.Summary, attachedFiles(*p))
		renewed = append(renewed, Post{ID: p.ID, Owner: p.Owner, SummaryHTML: stored})
		p.SummaryHTML, p.lines = ShownHTML(stored)
	}
	if len(renewed) == 0 {
		return
	}
	err := s.store.InTx(ctx, func(r Repo) error {
		for i := range renewed {
			if err := r.SetPostHTML(ctx, &renewed[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.log.WarnContext(ctx, "storing a note's lines failed", "artifact", t.ID, "error", err)
	}
}
