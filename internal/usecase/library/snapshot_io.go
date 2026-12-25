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
	Post    PostView
	// Files are the version's attached files, to copy along.
	Files []media.FileRef
	// Own is true when the agent asking may continue the artifact: it made
	// it. Always false for the owner's reads.
	Own bool
}
