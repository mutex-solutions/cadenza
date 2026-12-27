package library

import "github.com/mutex-solutions/cadenza/internal/media"

// Snapshot is the latest published version of an artifact, frozen for a
// copy: what the sharing context sends. It names nobody who made it.
type Snapshot struct {
	Title   string
	Kind    string // the artifact's: a post, a canvas or an upload
	Version int
	// Number is Version counted as the apps' tabs do: without the posts that
	// are only a question.
	Number  int
	Summary string
	// Lines: the text is a note's, read line by line (NoteHTML).
	Lines bool
	Post  PostView
	// Files are the version's attached files, to copy along.
	Files []media.FileRef
	// Own is true when the agent asking may continue the artifact: it made
	// it. Always false for the owner's reads.
	Own bool
}

// PageCount is how many pages the version has, 0 without pages. A post takes
// one set of them.
func (s Snapshot) PageCount() int {
	atts := make([]Attachment, 0, len(s.Post.Attachments))
	for _, a := range s.Post.Attachments {
		atts = append(atts, Attachment{Template: a.Template, View: a.Data})
	}
	return pageCount(atts)
}

// pageCount is how many pages a version with these attachments has.
func pageCount(atts []Attachment) int {
	for _, a := range atts {
		if n := len(layoutOf(a).Pages); n > 0 {
			return n
		}
	}
	return 0
}
