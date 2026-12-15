package library

import "github.com/mutex-solutions/cadenza/internal/media"

// Snapshot is the latest published version of an artifact, frozen for a
// copy (ADR-0022): what the sharing context sends.
type Snapshot struct {
	Title   string
	Kind    string // librarydomain.KindPost: a copy is shown as an agent's work is
	Author  string // permissiondomain.AuthorOwner, or the agent's name
	Version int
	Summary string
	Post    PostView
	// Files are the version's attached files, to copy along.
	Files []media.FileRef
	// Own is true when the agent asking may continue the artifact: it made
	// it, so it may publish it (R29). Always false for the owner's reads.
	Own bool
}
