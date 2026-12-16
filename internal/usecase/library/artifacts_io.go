package library

import (
	"github.com/mutex-solutions/cadenza/internal/media"
)

// MaxCanvasBody is the longest canvas body, in characters.
const MaxCanvasBody = 100000

// MaxDrafts is how many canvas drafts one owner may keep at once; the
// drafts list always holds all of them.
const MaxDrafts = 200

// UploadArtifactInput adds one or more files as one artifact (R1). The
// files must be uploaded first (the upload call).
type UploadArtifactInput struct {
	// Title defaults to the first file's name.
	Title string          `json:"title,omitempty"`
	Files []media.FileRef `json:"files"`
	// RetryID makes the call safe to repeat: the same id returns the first
	// result.
	RetryID string `json:"retry_id,omitempty"`
	// Rule, MachineID and Hidden are who can read the upload from the moment
	// it exists (R15, R17, R24a), applied in the same transaction. An omitted
	// Rule follows the access level and Hidden is false, as before.
	Rule      string `json:"rule,omitempty"`
	MachineID string `json:"machine_id,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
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

// DraftInput saves a canvas draft (R2, R3). Without an id it starts a new
// draft: of a new canvas, or of the canvas ArtifactID names, which has at
// most one draft (saving another updates it).
type DraftInput struct {
	ID         string          `json:"id,omitempty"`
	ArtifactID string          `json:"artifact_id,omitempty"`
	Title      string          `json:"title"`
	Body       string          `json:"body"`
	Files      []media.FileRef `json:"files,omitempty"`
}

// DraftOutput is the draft just saved.
type DraftOutput struct {
	ID        string `json:"id"`
	UpdatedAt int64  `json:"updated_at"`
}

// DraftView is a canvas draft: private to the owner, never readable by agents
// and never copied anywhere. Body is Markdown; files attached inside it are
// written as ![name](file:<sha256>).
type DraftView struct {
	ID string `json:"id"`
	// ArtifactID is the canvas this draft changes; empty for a new canvas.
	ArtifactID string          `json:"artifact_id,omitempty"`
	Title      string          `json:"title"`
	Body       string          `json:"body"`
	Files      []media.FileRef `json:"files"`
	CreatedAt  int64           `json:"created_at"`
	UpdatedAt  int64           `json:"updated_at"`
}

// DraftSummary is a draft as the library lists it: what it is called and
// when it changed, without its content.
type DraftSummary struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id,omitempty"`
	Title      string `json:"title"`
	UpdatedAt  int64  `json:"updated_at"`
}

// DraftList is the owner's drafts, newest change first.
type DraftList struct {
	Drafts []DraftSummary `json:"drafts"`
}
