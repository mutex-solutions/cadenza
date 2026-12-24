package library

import "github.com/mutex-solutions/cadenza/internal/media"

// Snapshot is the latest published version of an artifact, frozen for a
// copy: what the sharing context sends.
type Snapshot struct {
	Title   string
	Kind    string // the artifact's: a post, a canvas or an upload
	Author  string // permissiondomain.AuthorOwner, or the agent's name
	Version int
	// Number is Version counted as the apps' tabs do: without the posts that
	// are only a question.
	Number  int
	Summary string
	Post    PostView
	// Files are the version's attached files, to copy along.
	Files []media.FileRef
	// Own is true when the agent asking may continue the artifact: it made
	// it, so it may publish it. Always false for the owner's reads.
	Own bool
}
