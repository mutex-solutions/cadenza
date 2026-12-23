package library

import (
	"github.com/mutex-solutions/cadenza/internal/media"
)

// MaxCanvasBody is the longest canvas body, in characters.
const MaxCanvasBody = 100000

// MaxDrafts is how many canvas drafts one owner may keep at once; the
// drafts list always holds all of them.
const MaxDrafts = 200

// UploadArtifactInput adds one or more files as one artifact. The
// files must be uploaded first (the upload call).
type UploadArtifactInput struct {
	// Title defaults to the first file's name.
	Title string          `json:"title,omitempty"`
	Files []media.FileRef `json:"files"`
	// RetryID makes the call safe to repeat: the same id returns the first
	// result.
	RetryID string `json:"retry_id,omitempty"`
	// Rule, MachineID and Hidden are who can read the upload from the moment
	// it exists, applied in the same transaction. An omitted Rule follows the
	// access level and Hidden is false.
	Rule      string `json:"rule,omitempty"`
	MachineID string `json:"machine_id,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
	// ClientID and ClientName are the phone or browser the upload came from;
	// the server sets them from who is signed in.
	ClientID   string `json:"-"`
	ClientName string `json:"-"`
}

// PublishOutput is the artifact and the version just published.
type PublishOutput struct {
	ArtifactID string `json:"artifact_id"`
	PostID     string `json:"post_id"`
	Version    int    `json:"version"`
	// Rule, MachineID and Hidden echo the audience in effect for an upload.
	Rule      string `json:"rule,omitempty"`
	MachineID string `json:"machine_id,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
}

// DraftInput saves a canvas draft. Without an id it starts a new
// draft: of a new canvas, or of the canvas ArtifactID names, which has at
// most one draft (saving another updates it).
type DraftInput struct {
	ID         string          `json:"id,omitempty"`
	ArtifactID string          `json:"artifact_id,omitempty"`
	Title      string          `json:"title"`
	Body       string          `json:"body"`
	Files      []media.FileRef `json:"files,omitempty"`
	// Revision is the saved draft this text was made from: 0 when there was
	// none. The save is refused when another one came in between; without it
	// the save replaces whatever is there.
	Revision *int64 `json:"revision,omitempty"`
	// ClientID and ClientName are the phone or browser the save came from;
	// the server sets them from who is signed in. A new draft keeps them.
	ClientID   string `json:"-"`
	ClientName string `json:"-"`
}

// DraftOutput is the draft just saved.
type DraftOutput struct {
	ID        string `json:"id"`
	UpdatedAt int64  `json:"updated_at"`
	// Revision advances on every save; send it with the next one.
	Revision int64 `json:"revision"`
}

// DraftView is a canvas draft: private to the owner, never readable by agents
// and never copied anywhere. Body is Markdown; files attached inside it are
// written as ![alt](name) or ![alt](file:<sha256>).
type DraftView struct {
	ID string `json:"id"`
	// ArtifactID is the canvas this draft changes; empty for a new canvas.
	ArtifactID string          `json:"artifact_id,omitempty"`
	Title      string          `json:"title"`
	Body       string          `json:"body"`
	Files      []media.FileRef `json:"files"`
	CreatedAt  int64           `json:"created_at"`
	UpdatedAt  int64           `json:"updated_at"`
	// Revision advances on every save; send it with yours.
	Revision int64 `json:"revision"`
}

// DraftSummary is a draft as the library lists it: what it is called and
// when it changed, without its content.
type DraftSummary struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id,omitempty"`
	Title      string `json:"title"`
	UpdatedAt  int64  `json:"updated_at"`
	// ClientID and ClientName are the phone or browser it was started on;
	// empty when that isn't known.
	ClientID   string `json:"client_id,omitempty"`
	ClientName string `json:"client_name,omitempty"`
}

// DraftList is the owner's drafts, newest change first.
type DraftList struct {
	Drafts []DraftSummary `json:"drafts"`
}
